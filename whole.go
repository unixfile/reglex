package main

import (
	"encoding/binary"
	"slices"
	"strings"

	"github.com/unixfile/reglex/rt"
)

// The automaton of a state can follow a rule to the end of its match,
// where the rule gives one token and its instructions do nothing the
// automaton cannot decide exactly. Its threads then stay in the order
// regexp2 tries them, and a match cuts every thread after it, as a
// backtracking matcher that stops at its first match would never reach
// them. The end of the match that leads is the end of the rule's match,
// so the loop needs no matcher for that rule.

// markPC is the pc of a marker: a thread that has matched. A marker is
// always the last thread of a state, and the runtime keeps its end.
const markPC = 1<<32 - 1

// followable reports whether the automaton can follow ru's match to its
// end: ru gives one token or none or its whole match to another lexer, and
// the automaton decides each of its instructions exactly. A cut that regexp2 inserts never changes a match,
// so it counts as a plain group; a cut the pattern writes may. A look
// ahead of more than one character is followed where it ends the pattern.
func followable(ru *rule) bool {
	if e := ru.emit; e != nil && e.kind != "token" && e.kind != "using" && e.kind != "usingself" {
		return false
	}
	return followsExactly(ru, true)
}

// followsExactly reports whether the automaton decides each of ru's
// instructions exactly. With looks that holds for a look ahead of more than
// one character that ends the pattern, which newWhole follows.
func followsExactly(ru *rule, looks bool) bool {
	if strings.Contains(ru.pattern, "(?>") {
		return false
	}
	p := ru.prog
	for pc := range p.code {
		in := &p.code[pc]
		switch in.op {
		case opChar:
			if in.back && !(pc > 0 && p.code[pc-1].op == opLook && lookChar(p, &p.code[pc-1]) == in) {
				return false
			}
		case opSame, opMoved:
			return false
		case opLook:
			if lookChar(p, in) == nil && !(looks && endsInLook(p, in)) {
				return false
			}
		case opAt:
			// \Z holds before a last \n only; the automaton allows any.
			if in.x == atLastLineEnd {
				return false
			}
		}
	}
	return true
}

// endsInLook reports whether in is a look ahead with which a match of p
// ends, eg the one of \w+(?=\s*\(), and whose body has no look of more
// than one character itself.
func endsInLook(p *prog, in *inst) bool {
	if in.not {
		return false
	}
	ends := map[int]int{}
	for i := range p.code {
		if c := &p.code[i]; c.op == opCut {
			ends[c.y-1] = c.y
		}
	}
	for pc := in.y; ; {
		c := &p.code[pc]
		if c.op == opSave || c.op == opCap {
			pc++
		} else if c.op == opJmp {
			pc = c.x
		} else if y, ok := ends[pc]; ok {
			pc = y
		} else if c.op == opMatch {
			break
		} else {
			return false
		}
	}
	for _, pc := range reachFrom(p, in.x) {
		if c := &p.code[pc]; c.op == opLook && lookChar(p, c) == nil {
			return false
		}
	}
	return true
}

// wstate is a state of an automaton that follows matches: its threads in
// the order they are tried, with at most one marker last.
type wstate struct {
	threads []thread
	prev    int
	start   bool
	accept  bool  // a marker came about on the way in
	win     int   // the rule a settled state gives, or undecided
	exact   bool  // the end of win's match is the end the runtime keeps
	saves   []int // the slots set to the position on the way in, sorted
}

func (d *wstate) key() string {
	buf := make([]byte, 0, 8*len(d.threads)+16)
	buf = binary.AppendVarint(buf, int64(d.win))
	for _, f := range []bool{d.start, d.accept, d.exact} {
		if f {
			buf = append(buf, 1)
		} else {
			buf = append(buf, 0)
		}
	}
	buf = binary.AppendUvarint(buf, uint64(len(d.saves)))
	for _, s := range d.saves {
		buf = binary.AppendUvarint(buf, uint64(s))
	}
	if d.win != undecided {
		return string(buf)
	}
	buf = binary.AppendVarint(buf, int64(d.prev))
	for _, t := range d.threads {
		buf = binary.AppendUvarint(buf, uint64(t))
	}
	return string(buf)
}

// named gives the first rule of d that may match once every rule before
// it is ruled out and one rule's threads are left, else undecided.
func (d *wstate) named() int {
	if d.win != undecided {
		return d.win
	}
	r := d.threads[0].rule()
	for _, t := range d.threads {
		if t.pc() != markPC && t.rule() != r {
			return undecided
		}
	}
	return r
}

// settle sets win when d reads no further: no thread is left, a marker
// leads, or one rule is left that the automaton does not follow.
func (d *wstate) settle(follow []bool) {
	ts := d.threads
	switch {
	case len(ts) == 0:
		d.win = -1
	case ts[0].pc() == markPC:
		d.win, d.exact = ts[0].rule(), follow[ts[0].rule()]
	default:
		r := ts[0].rule()
		for _, t := range ts {
			if t.rule() != r {
				return
			}
		}
		if !follow[r] {
			d.win = r
		}
	}
	if d.win != undecided {
		d.threads, d.prev, d.start = nil, 0, false
	}
}

// looksOn is a rule's program for newWhole, in which the look a match ends
// in is an opEnds, so that the threads run through its body. past holds
// the instructions of the bodies: a thread there has the end of its match
// behind it. It is nil for a rule without such a look.
type looksOn struct {
	past map[int]bool
}

// lookOn gives p as newWhole runs it, and its looksOn.
func lookOn(p *prog) (*prog, *looksOn) {
	var out *prog
	var l *looksOn
	for pc := range p.code {
		in := &p.code[pc]
		if in.op != opLook || lookChar(p, in) != nil {
			continue
		}
		if out == nil {
			out = &prog{code: slices.Clone(p.code), groups: p.groups, regs: p.regs}
			l = &looksOn{past: map[int]bool{}}
		}
		out.code[pc] = inst{op: opEnds, x: in.x}
		for _, k := range reachFrom(p, in.x) {
			l.past[k] = true
		}
	}
	if out == nil {
		return p, nil
	}
	return out, l
}

// wstep runs the threads of d in order at a position, where the next
// character is of class next, or noClass at the end. It gives the threads
// past the character, and whether a match ends at the position: one that
// came about, or one that will if the look it ends in matches. With groups
// it also gives, for each thread, the slots of its rule that it set on the
// way.
//
// The runtime keeps one end, the last noted. So a match that ends here
// must not leave a thread with an earlier end; where it does, clash is the
// rule of such a look, which cannot be followed, and else it is -1.
func (b *automatonBuilder) wstep(d *wstate, next int, groups []*grouping) (threads []thread, saved []uint64, ends bool, clash int) {
	seen := map[thread]bool{}
	var out []thread
	var sets []uint64
	stopped := false
	// Whether the thread has no end yet, one noted before or one here.
	const (
		open = iota
		before
		here
	)
	var has [3]bool
	end := open
	// The match of a rule with a slot for its end does not use the end the
	// rules share.
	own := func(t thread) bool {
		g := groups != nil && groups[t.rule()] != nil
		return g && groups[t.rule()].end >= 0
	}
	note := func(t thread) {
		if !own(t) {
			has[end] = true
		}
	}
	// A thread that goes on where one before it does can never match first.
	got := map[thread]bool{}
	writes := func(t thread) uint64 {
		if groups == nil || groups[t.rule()] == nil || t.pc() == markPC {
			return 0
		}
		return groups[t.rule()].writes[t.pc()]
	}
	prevNL, prevWord, prevNone := d.prev&2 != 0, d.prev&4 != 0, d.prev&1 != 0
	nextNL := b.has(b.nl, next)
	nextWord := b.has(b.word, next)
	var walk func(t thread, w uint64)
	walk = func(t thread, w uint64) {
		if stopped || seen[t] {
			return
		}
		seen[t] = true
		if t.pc() == markPC {
			out, sets = append(out, t), append(sets, w)
			has[before] = has[before] || b.follow[t.rule()] && !own(t)
			stopped = true
			return
		}
		p := b.rules[t.rule()]
		pc := t.pc()
		in := &p.code[pc]
		w |= writes(t)
		switch in.op {
		case opChar:
			if next != noClass && b.has(b.setAt[t.rule()][pc], next) {
				if to := t.at(b.onward(t.rule(), pc+1, groups)); !got[to] {
					got[to] = true
					out, sets = append(out, to), append(sets, w)
					note(t)
					// It matches at the next position whatever comes there, so
					// no thread after it is reached.
					stopped = b.sure(to)
				}
			}
		case opSplit:
			walk(t.at(in.x), w)
			walk(t.at(in.y), w)
		case opJmp:
			walk(t.at(in.x), w)
		case opSave, opCap:
			walk(t.at(pc+1), w)
		case opMoved:
			walk(t.at(pc+1), w)
			walk(t.at(in.y), w)
		case opMatch:
			if y, ok := b.cutEnd[t.rule()][pc]; ok {
				walk(t.at(y), w)
				break
			}
			// Nothing reads the end of a rule that is not followed.
			out, sets = append(out, t.at(markPC)), append(sets, w)
			stopped = true
			if end == open && b.follow[t.rule()] {
				end = here
			}
			note(t)
		case opSame:
			out, sets = append(out, t.at(markPC)), append(sets, w)
			stopped = true
		case opEnds:
			end = here
			walk(t.at(in.x), w)
			end = open
		case opCut:
			walk(t.at(in.x), w)
		case opLook:
			c := lookChar(p, in)
			if c == nil {
				walk(t.at(in.y), w)
				break
			}
			k := b.setAt[t.rule()][in.x]
			found, known := b.has(k, next), true
			if c.back {
				found, known = b.behindHas(k, d.prev)
			}
			if !known || found != in.not {
				walk(t.at(in.y), w)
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
				walk(t.at(pc+1), w)
			}
		}
	}
	for _, t := range d.threads {
		end = open
		if l := b.looks[t.rule()]; l != nil && t.pc() != markPC && l.past[t.pc()] {
			end = before
		}
		walk(t, 0)
	}
	clash = -1
	if has[before] && has[here] {
		for _, t := range out {
			if b.looks[t.rule()] != nil && !own(t) {
				clash = t.rule()
			}
		}
	}
	return out, sets, has[here], clash
}

// onward gives the instruction a run of rule r at pc comes to past those
// that only lead on and set no slot, so that threads that do the same from there are one.
func (b *automatonBuilder) onward(r, pc int, groups []*grouping) int {
	for groups == nil || groups[r] == nil || groups[r].writes[pc] == 0 {
		switch in := &b.rules[r].code[pc]; in.op {
		case opJmp, opCut:
			pc = in.x
		case opSave, opCap:
			pc++
		default:
			return pc
		}
	}
	return pc
}

// sure reports whether t matches where it is, on some way that asks
// nothing of the text there.
func (b *automatonBuilder) sure(t thread) bool {
	if ok, known := b.isSure[t]; known {
		return ok
	}
	b.isSure[t] = false // for a way that comes back to t
	ok := false
	switch in := &b.rules[t.rule()].code[t.pc()]; in.op {
	case opSplit:
		ok = b.sure(t.at(in.x)) || b.sure(t.at(in.y))
	case opJmp, opCut:
		ok = b.sure(t.at(in.x))
	case opSave, opCap:
		ok = b.sure(t.at(t.pc() + 1))
	case opMatch:
		y, cut := b.cutEnd[t.rule()][t.pc()]
		ok = !cut || b.sure(t.at(y))
	}
	b.isSure[t] = ok
	return ok
}

func (b *automatonBuilder) wneeds(ts []thread) int {
	mask := 0
	for _, t := range ts {
		if t.pc() != markPC {
			mask |= b.need(t)
		}
	}
	return mask
}

// newWhole builds the automaton of a state's rules that follows the
// matches of the rules follow marks, or gives nil when it would have more
// than maxStates states. It does without the marks of rules it finds it
// cannot follow.
func newWhole(rules []*prog, follow []bool) *rt.DFA {
	follow = slices.Clone(follow)
	for {
		d, clash := newWholeGroups(rules, follow, nil)
		if clash < 0 {
			return d
		}
		follow[clash] = false
	}
}

// newWholeGroups is newWhole, and follows the rules that groups holds with
// their groups. Where two threads of such a rule would need different
// values of a slot, or a look that ends a match a second end, it gives the
// rule as clash, which is else -1.
func newWholeGroups(progs []*prog, follow []bool, groups []*grouping) (dfa *rt.DFA, clash int) {
	rules := slices.Clone(progs)
	looks := make([]*looksOn, len(rules))
	for r, p := range progs {
		if follow[r] {
			rules[r], looks[r] = lookOn(p)
		}
	}
	b := newBuilder(rules)
	// A look behind at a set the automaton does not track passes, so its
	// rule cannot be followed.
	follow = slices.Clone(follow)
	b.follow, b.looks, b.isSure = follow, looks, map[thread]bool{}
	for r, p := range rules {
		for pc := range p.code {
			in := &p.code[pc]
			if in.op == opLook && lookChar(p, in) != nil && p.code[in.x].back && !slices.Contains(b.behind, b.setAt[r][in.x]) {
				follow[r] = false
			}
		}
	}
	var states []*wstate
	index := map[string]int{}
	add := func(d *wstate) (int, bool) {
		if d.win == undecided {
			d.settle(follow)
		}
		if d.win != undecided && len(d.saves) > 0 {
			d.saves = slices.DeleteFunc(d.saves, func(s int) bool {
				return d.win < 0 || groups[d.win] == nil || s < groups[d.win].base || s >= groups[d.win].base+groups[d.win].slots
			})
		}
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
	for ri := range rules {
		first = append(first, th(ri, 0))
	}
	out := &table{}
	for c := 0; c <= b.classes; c++ {
		prev := noClass
		if c < b.classes {
			prev = c
		}
		i, ok := add(&wstate{threads: first, prev: b.signature(prev) & b.wneeds(first), start: true, win: undecided})
		if !ok {
			return nil, -1
		}
		out.start = append(out.start, i)
	}
	for s := 0; s < len(states); s++ {
		d := states[s]
		var row []int
		if d.win == undecided {
			row = make([]int, b.classes+1)
			for c := 0; c <= b.classes; c++ {
				next := noClass
				if c < b.classes {
					next = c
				}
				ts, sets, acc, clash := b.wstep(d, next, groups)
				if clash >= 0 {
					return nil, clash
				}
				nd := &wstate{threads: ts, prev: b.signature(next) & b.wneeds(ts), accept: acc, win: undecided}
				if groups != nil {
					if nd.saves, clash = savesOf(ts, sets, groups); clash >= 0 {
						return nil, clash
					}
				}
				if next == noClass {
					// Past the end only a marker is left.
					nd.threads = slices.DeleteFunc(ts, func(t thread) bool { return t.pc() != markPC })
					nd.settle(follow)
				}
				i, ok := add(nd)
				if !ok {
					return nil, -1
				}
				row[c] = i
			}
		}
		out.win = append(out.win, int16(d.win))
		out.named = append(out.named, int16(d.named()))
		var f uint8
		if d.accept {
			f |= rt.Accept
		}
		if d.exact {
			f |= rt.Exact
		}
		out.flags = append(out.flags, f)
		out.rows = append(out.rows, row)
		out.saves = append(out.saves, d.saves)
	}
	return out.dfa(b), -1
}

// savesOf gives the slots the threads ts set that they may read as they
// are, or the first rule of which one thread set a slot that another
// needs as it was.
func savesOf(ts []thread, sets []uint64, groups []*grouping) (saves []int, clash int) {
	set, kept := map[int]uint64{}, map[int]uint64{}
	for i, t := range ts {
		g := groups[t.rule()]
		if g == nil {
			continue
		}
		needs := g.atMatch
		if t.pc() != markPC {
			needs = g.needs[t.pc()]
		}
		set[t.rule()] |= sets[i] & needs
		kept[t.rule()] |= needs &^ sets[i]
	}
	for r, w := range set {
		if w&kept[r] != 0 {
			return nil, r
		}
		for s := range groups[r].slots {
			if w>>s&1 != 0 {
				saves = append(saves, groups[r].base+s)
			}
		}
	}
	slices.Sort(saves)
	return saves, -1
}

// endsInLooks reports whether p has a look of more than one character.
func endsInLooks(p *prog) bool {
	_, l := lookOn(p)
	return l != nil
}

// dropLooks takes the marks from the rules that end in a look of more than
// one character, and reports whether there were any. Without them an
// automaton has fewer states.
func dropLooks(progs []*prog, follow []bool) bool {
	had := false
	for r, p := range progs {
		if follow[r] && endsInLooks(p) {
			follow[r], had = false, true
		}
	}
	return had
}

// automatonOf builds the automaton of a state's rules: one that follows
// the matches of the rules it can, where one is followable and it fits,
// else one that only names the first rule that may match.
func automatonOf(rules []*rule) *rt.DFA {
	var progs []*prog
	follow := make([]bool, len(rules))
	for i, ru := range rules {
		progs = append(progs, ru.prog)
		follow[i] = followable(ru)
	}
	if slices.Contains(follow, true) {
		if d := newWhole(progs, follow); d != nil {
			return d
		}
		if dropLooks(progs, follow) && slices.Contains(follow, true) {
			if d := newWhole(progs, follow); d != nil {
				return d
			}
		}
	}
	return newAutomaton(progs)
}
