package main

import (
	"encoding/binary"
	"slices"
	"sync"
	"unicode"

	"github.com/unixfile/reglex/rt"
)

// An automaton tells, for a state, the first of its rules that may match
// at a position, by reading the text once from there. It reads what each
// rule's instructions could match, with three things widened so that it
// never rules out a rule that matches: a look whose body is more than one
// character passes, a cut lets its body backtrack, and a same matches any
// text. A look of one character, the edges of lines and words and the
// start of the text are decided from the characters around the position.
// The loop then runs the rule the automaton names, and the rules after it
// if that one fails, so the tokens are those of trying every rule in
// order.

// maxBehind bounds the sets of looks behind that the automaton decides.
// A look behind at another set passes.
const maxBehind = 24

// maxStates bounds the automaton of one state. A state whose automaton
// would be larger has none, and its rules are tried in order.
const maxStates = 6000

// thread is a rule's place in its instructions: the rule's index in the
// state, and pc.
type thread uint64

func th(rule, pc int) thread      { return thread(uint64(rule)<<32 | uint64(uint32(pc))) }
func (t thread) rule() int        { return int(t >> 32) }
func (t thread) pc() int          { return int(uint32(t)) }
func (t thread) at(pc int) thread { return th(t.rule(), pc) }

// dstate is a state of the automaton: the threads waiting for the next
// character, what the character before it was, whether nothing has been
// read, and the first rule found to match so far.
type dstate struct {
	threads []thread
	prev    int // the signature of the character before
	start   bool
	best    int // a rule that may match, or -1
}

const (
	noClass   = -1 // before the start, or past the end, of the text
	undecided = -2
)

// automatonBuilder holds the classes of characters of one state's rules.
type automatonBuilder struct {
	rules  []*prog
	cutEnd []map[int]int // for each rule, the match that ends a cut's body, and where the run goes on
	setAt  [][]int       // for each rule, the set of each character instruction
	needOf map[thread]int

	sets   []*runeSet
	setOf  map[string]int
	word   int   // the index of the set of word characters
	nl     int   // the index of the set of \n
	behind []int // the sets of the one-character looks behind

	classes int
	in      [][]bool // in[set][class]
	ascii   [128]int
	ranges  []rune // sorted pairs past ASCII, which cover every character
	rclass  []int
}

var wordSet = sync.OnceValue(func() *runeSet {
	s := &runeSet{}
	in := false
	for r := range rune(unicode.MaxRune + 1) {
		has := rt.IsWordChar(r)
		if r < 128 {
			if has {
				s.ascii[r>>6] |= 1 << (r & 63)
			}
			continue
		}
		if has != in {
			if has {
				s.ranges = append(s.ranges, r)
			} else {
				s.ranges = append(s.ranges, r-1)
			}
			in = has
		}
	}
	if in {
		s.ranges = append(s.ranges, unicode.MaxRune)
	}
	return s
})

func (b *automatonBuilder) addSet(s *runeSet) int {
	k := s.key()
	if i, ok := b.setOf[k]; ok {
		return i
	}
	b.setOf[k] = len(b.sets)
	b.sets = append(b.sets, s)
	return len(b.sets) - 1
}

// lookChar gives the instruction of a look whose body is one character,
// or nil.
func lookChar(p *prog, in *inst) *inst {
	if in.x+1 < len(p.code) && p.code[in.x].op == opChar && p.code[in.x+1].op == opMatch {
		return &p.code[in.x]
	}
	return nil
}

// newAutomaton builds the automaton of a state's rules, or gives nil when
// it would have more than maxStates states.
func newAutomaton(rules []*prog) *rt.DFA {
	b := newBuilder(rules)
	return b.build()
}

// newBuilder gathers the sets of rules' instructions and splits the
// characters into classes.
func newBuilder(rules []*prog) *automatonBuilder {
	b := &automatonBuilder{rules: rules, setOf: map[string]int{}, needOf: map[thread]int{}}
	b.word = b.addSet(wordSet())
	b.nl = b.addSet(&runeSet{ascii: [2]uint64{1 << '\n', 0}})
	behind := map[int]bool{}
	for _, p := range rules {
		ends := map[int]int{}
		at := make([]int, len(p.code))
		for _, pc := range reachAll(p) {
			in := &p.code[pc]
			switch in.op {
			case opChar:
				at[pc] = b.addSet(in.class.runes())
			case opCut:
				ends[in.y-1] = in.y
			case opLook:
				if c := lookChar(p, in); c != nil {
					i := b.addSet(c.class.runes())
					at[in.x] = i
					if c.back && !behind[i] && len(b.behind) < maxBehind {
						behind[i] = true
						b.behind = append(b.behind, i)
					}
				}
			}
		}
		b.cutEnd = append(b.cutEnd, ends)
		b.setAt = append(b.setAt, at)
	}
	b.partition()
	return b
}

// reachAll lists the instructions a run from 0 can come to, with the
// bodies of cuts and of looks of one character.
func reachAll(p *prog) []int {
	seen := map[int]bool{}
	stack := []int{0}
	for len(stack) > 0 {
		pc := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[pc] {
			continue
		}
		seen[pc] = true
		in := &p.code[pc]
		switch in.op {
		case opSplit:
			stack = append(stack, in.x, in.y)
		case opJmp:
			stack = append(stack, in.x)
		case opMatch, opSame:
		case opMoved:
			stack = append(stack, pc+1, in.y)
		case opLook:
			if lookChar(p, in) != nil {
				seen[in.x] = true
			}
			stack = append(stack, in.y)
		case opCut:
			stack = append(stack, in.x, in.y)
		default:
			stack = append(stack, pc+1)
		}
	}
	return slices.Sorted(func(yield func(int) bool) {
		for pc := range seen {
			if !yield(pc) {
				return
			}
		}
	})
}

// partition splits the characters into classes: two characters share a
// class when every set holds both or neither.
func (b *automatonBuilder) partition() {
	sigOf := map[string]int{}
	var sigs [][]bool
	classOf := func(sig []bool) int {
		k := make([]byte, len(sig))
		for i, v := range sig {
			if v {
				k[i] = 1
			}
		}
		if c, ok := sigOf[string(k)]; ok {
			return c
		}
		sigOf[string(k)] = len(sigs)
		sigs = append(sigs, sig)
		return len(sigs) - 1
	}
	for r := range rune(128) {
		sig := make([]bool, len(b.sets))
		for i, s := range b.sets {
			sig[i] = s.ascii[r>>6]&(1<<(r&63)) != 0
		}
		b.ascii[r] = classOf(sig)
	}
	// The edges of every range past ASCII cut the rest into pieces.
	cuts := []rune{128}
	for _, s := range b.sets {
		for i := 0; i < len(s.ranges); i += 2 {
			cuts = append(cuts, s.ranges[i], s.ranges[i+1]+1)
		}
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)
	pos := make([]int, len(b.sets)) // a cursor into each set's ranges
	for i, lo := range cuts {
		if lo > unicode.MaxRune {
			break
		}
		hi := rune(unicode.MaxRune)
		if i+1 < len(cuts) {
			hi = cuts[i+1] - 1
		}
		sig := make([]bool, len(b.sets))
		for k, s := range b.sets {
			for pos[k] < len(s.ranges) && s.ranges[pos[k]+1] < lo {
				pos[k] += 2
			}
			sig[k] = pos[k] < len(s.ranges) && s.ranges[pos[k]] <= lo
		}
		c := classOf(sig)
		if n := len(b.ranges); n > 0 && b.rclass[n/2-1] == c && b.ranges[n-1]+1 == lo {
			b.ranges[n-1] = hi
			continue
		}
		b.ranges = append(b.ranges, lo, hi)
		b.rclass = append(b.rclass, c)
	}
	b.classes = len(sigs)
	b.in = make([][]bool, len(b.sets))
	for k := range b.sets {
		b.in[k] = make([]bool, b.classes)
		for c, sig := range sigs {
			b.in[k][c] = sig[k]
		}
	}
}

// has reports whether class c is in set k; noClass is in none.
func (b *automatonBuilder) has(k, c int) bool { return c >= 0 && b.in[k][c] }

// signature sums up the character before the position, c, as far as the
// checks of the rules ask about it: a bit for no character, for \n, for a
// word character, and for each set of a look behind.
func (b *automatonBuilder) signature(c int) int {
	if c == noClass {
		return 1
	}
	sig := 0
	if b.has(b.nl, c) {
		sig |= 2
	}
	if b.has(b.word, c) {
		sig |= 4
	}
	for i, k := range b.behind {
		if b.has(k, c) {
			sig |= 8 << i
		}
	}
	return sig
}

// step runs the threads of d past the next character, of class next or
// noClass at the end. It gives the threads waiting after it, and the
// first rule that may match before it.
func (b *automatonBuilder) step(d *dstate, next int) ([]thread, int) {
	best := d.best
	seen := map[thread]bool{}
	var out []thread
	prevNL, prevWord, prevNone := d.prev&2 != 0, d.prev&4 != 0, d.prev&1 != 0
	nextNL := b.has(b.nl, next)
	nextWord := b.has(b.word, next)
	var walk func(t thread)
	walk = func(t thread) {
		if seen[t] || best >= 0 && t.rule() >= best {
			return
		}
		seen[t] = true
		p := b.rules[t.rule()]
		pc := t.pc()
		in := &p.code[pc]
		switch in.op {
		case opChar:
			if next != noClass && b.has(b.setAt[t.rule()][pc], next) {
				out = append(out, t.at(pc+1))
			}
		case opSplit:
			walk(t.at(in.x))
			walk(t.at(in.y))
		case opJmp:
			walk(t.at(in.x))
		case opSave, opCap:
			walk(t.at(pc + 1))
		case opMoved:
			walk(t.at(pc + 1))
			walk(t.at(in.y))
		case opMatch:
			if y, ok := b.cutEnd[t.rule()][pc]; ok {
				walk(t.at(y))
			} else {
				best = t.rule()
			}
		case opSame:
			best = t.rule()
		case opCut:
			walk(t.at(in.x))
		case opLook:
			c := lookChar(p, in)
			if c == nil {
				walk(t.at(in.y))
				break
			}
			k := b.setAt[t.rule()][in.x]
			found, known := b.has(k, next), true
			if c.back {
				found, known = b.behindHas(k, d.prev)
			}
			if !known || found != in.not {
				walk(t.at(in.y))
			}
		case opAt:
			ok := false
			switch in.x {
			case rt.LineStart:
				ok = prevNone || prevNL
			case rt.LineEnd, rt.LastLineEnd:
				ok = next == noClass || nextNL
			case rt.TextStart:
				ok = prevNone
			case rt.TextEnd:
				ok = next == noClass
			case rt.RuleStart:
				ok = d.start
			case rt.WordEdge:
				ok = prevWord != nextWord
			case rt.NoWordEdge:
				ok = prevWord == nextWord
			}
			if ok {
				walk(t.at(pc + 1))
			}
		}
	}
	// Threads of earlier rules go first, so that a match of an earlier
	// rule cuts the later ones off.
	for _, t := range d.threads {
		walk(t)
	}
	if best >= 0 {
		out = slices.DeleteFunc(out, func(t thread) bool { return t.rule() >= best })
	}
	slices.Sort(out)
	return slices.Compact(out), best
}

// needs gives the bits of the signature of the character before that
// the threads can ask about before they read the next character.
func (b *automatonBuilder) needs(threads []thread) int {
	mask := 0
	for _, t := range threads {
		mask |= b.need(t)
	}
	return mask
}

func (b *automatonBuilder) need(t thread) int {
	if m, ok := b.needOf[t]; ok {
		return m
	}
	mask := 0
	seen := map[int]bool{}
	p := b.rules[t.rule()]
	var walk func(pc int)
	walk = func(pc int) {
		if seen[pc] {
			return
		}
		seen[pc] = true
		in := &p.code[pc]
		switch in.op {
		case opSplit:
			walk(in.x)
			walk(in.y)
		case opJmp:
			walk(in.x)
		case opSave, opCap:
			walk(pc + 1)
		case opMoved:
			walk(pc + 1)
			walk(in.y)
		case opMatch:
			if y, ok := b.cutEnd[t.rule()][pc]; ok {
				walk(y)
			}
		case opCut:
			walk(in.x)
		case opLook:
			if c := lookChar(p, in); c != nil && c.back {
				mask |= 1
				for i, k := range b.behind {
					if k == b.setAt[t.rule()][in.x] {
						mask |= 8 << i
					}
				}
			}
			walk(in.y)
		case opAt:
			switch in.x {
			case rt.LineStart:
				mask |= 1 | 2
			case rt.TextStart:
				mask |= 1
			case rt.WordEdge, rt.NoWordEdge:
				mask |= 1 | 4
			}
			walk(pc + 1)
		}
	}
	walk(t.pc())
	b.needOf[t] = mask
	return mask
}

// behindHas reports whether the character a signature sums up is in the
// set of a look behind, and whether the signature tells.
func (b *automatonBuilder) behindHas(k, sig int) (bool, bool) {
	if sig&1 != 0 {
		return false, true
	}
	for i, kk := range b.behind {
		if kk == k {
			return sig&(8<<i) != 0, true
		}
	}
	return false, false
}

func (d *dstate) key() string {
	buf := make([]byte, 0, 8*len(d.threads)+12)
	buf = binary.AppendVarint(buf, int64(d.prev))
	buf = binary.AppendVarint(buf, int64(d.best))
	if d.start {
		buf = append(buf, 1)
	} else {
		buf = append(buf, 0)
	}
	for _, t := range d.threads {
		buf = binary.AppendUvarint(buf, uint64(t))
	}
	return string(buf)
}

// decided gives the rule d settles on, -1 for none, or undecided while
// threads of two rules before its best can still match. Once one rule
// alone is left before the best, the automaton names it: its matcher
// tells the rest faster than the automaton would read it.
func (d *dstate) decided() int {
	if len(d.threads) == 0 {
		return d.best
	}
	if d.threads[0].rule() == d.threads[len(d.threads)-1].rule() {
		return d.threads[0].rule()
	}
	return undecided
}

func (b *automatonBuilder) build() *rt.DFA {
	var states []*dstate
	index := map[string]int{}
	add := func(d *dstate) (int, bool) {
		// What came before matters only where a thread still asks.
		k := d.key()
		if i, ok := index[k]; ok {
			return i, true
		}
		if len(states) >= maxStates {
			return 0, false
		}
		index[k] = len(states)
		states = append(states, d)

		return len(states) - 1, true
	}
	var first []thread
	for ri := range b.rules {
		first = append(first, th(ri, 0))
	}
	end := b.classes // the class of the end of the text
	out := &rt.DFA{End: uint16(end)}
	for r := range 128 {
		out.ASCII[r] = uint16(b.ascii[r])
	}
	out.Ranges = b.ranges
	for _, c := range b.rclass {
		out.RangeClass = append(out.RangeClass, uint16(c))
	}
	// One start for each class before the position, and the last for
	// none.
	for c := 0; c <= b.classes; c++ {
		prev := noClass
		if c < b.classes {
			prev = c
		}
		i, ok := add(&dstate{threads: first, prev: b.signature(prev) & b.needs(first), start: true, best: -1})
		if !ok {
			return nil
		}
		out.Start = append(out.Start, uint16(i))
	}
	for s := 0; s < len(states); s++ {
		d := states[s]
		var row []uint16
		var settled []bool
		w := d.decided()
		if w == undecided {
			row = make([]uint16, b.classes+1)
			settled = make([]bool, b.classes+1)
			for c := 0; c <= b.classes; c++ {
				next := noClass
				if c < b.classes {
					next = c
				}
				threads, best := b.step(d, next)
				nd := &dstate{threads: threads, prev: b.signature(next) & b.needs(threads), best: best}
				if w := nd.decided(); w != undecided || next == noClass {
					// A settled state needs nothing of the past.
					if w == undecided {
						w = best
					}
					nd = &dstate{best: w}
				}
				i, ok := add(nd)
				if !ok {
					return nil
				}
				row[c] = uint16(i)
				settled[c] = states[i].decided() != undecided
			}
		}
		out.Win = append(out.Win, int16(w))
		out.AddRow(row, settled)
	}
	out.Done()
	return out
}
