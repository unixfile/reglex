package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// An automaton written as code can note where the groups of a bygroups
// rule lie while it follows the rule's match, so the rule needs no matcher.
// An edge of a group that is not at a fixed distance from the start or the
// end of the match has a slot, a variable that is set to the position when
// a thread passes the edge, as the end of the match is. The threads of a
// rule share its slots. That gives each match its own groups only where no
// two threads that go on from a position could need different values of one
// slot; a rule where they could is not followed.
//
// A slot is set as late as it can be: past the edge the thread may have to
// take some single characters before it comes to a choice, and it sets the
// slot before the last of them. In (.*)( )(#.*) both edges of the space are
// noted at the #, so a space that no # follows sets nothing.

// An edge lies off characters after a slot, or after one of these.
const (
	edgeStart = -1 // the start of the match
	edgeEnd   = -2 // its end
)

type edge struct{ at, off int }

// code writes e as an expression of Go and of C alike, where the slots of
// its rule start at base.
func (e edge) code(base int) string {
	s := ""
	switch e.at {
	case edgeStart:
		s = "at"
	case edgeEnd:
		s = "end"
	default:
		s = fmt.Sprintf("e%d", base+e.at)
	}
	if e.off != 0 {
		s += fmt.Sprintf("%+d", e.off)
	}
	return s
}

// part is a group that gives a token of typ, or that the kid of the rule's
// emitter gives to another lexer.
type part struct {
	typ      int
	kid      int // -1 for a token
	from, to edge
	opt      bool // a match may leave the group out, and then to's slot is -1
}

// taken writes the condition under which pt has a text, or "" where it
// always does.
func (pt part) taken(base int) string {
	var out []string
	if pt.opt {
		out = append(out, edge{pt.to.at, 0}.code(base)+" >= 0")
	}
	if pt.from.at != pt.to.at || pt.from.off >= pt.to.off {
		out = append(out, pt.to.code(base)+" > "+pt.from.code(base))
	}
	return strings.Join(out, " && ")
}

// grouping is a rule whose groups an automaton can note.
type grouping struct {
	parts   []part
	slots   int
	writes  []uint64 // by pc: the slots an instruction sets
	needs   []uint64 // by pc: the slots a match from there on may read as they are
	atMatch uint64   // the slots a match reads
	end     int      // the slot of the match's end, or -1 where the automaton's own end is it
	base    int      // the rule's first slot in its automaton
}

// flow is a rule's program as newWhole runs it, seen as a graph.
type flow struct {
	p     *prog
	looks *looksOn
	reach []bool
	preds []int // how many instructions a run may come from
}

func flowOf(ru *rule) *flow {
	p, looks := lookOn(ru.prog)
	f := &flow{p: p, looks: looks, reach: make([]bool, len(p.code)), preds: make([]int, len(p.code))}
	var walk func(pc int)
	walk = func(pc int) {
		if f.reach[pc] {
			return
		}
		f.reach[pc] = true
		for _, to := range f.next(pc) {
			f.preds[to]++
			walk(to)
		}
	}
	walk(0)
	return f
}

// next gives the instructions a run goes on to from pc.
func (f *flow) next(pc int) []int {
	switch in := &f.p.code[pc]; in.op {
	case opSplit:
		return []int{in.x, in.y}
	case opJmp, opCut, opEnds:
		return []int{in.x}
	case opLook:
		return []int{in.y}
	case opMatch:
		if y := cutEndOf(f.p, pc); y >= 0 {
			return []int{y}
		}
		return nil
	default:
		return []int{pc + 1}
	}
}

// matches reports whether the whole match ends at pc.
func (f *flow) matches(pc int) bool {
	return f.p.code[pc].op == opMatch && cutEndOf(f.p, pc) < 0
}

// oneByte reports whether the character instruction in takes only ASCII
// characters, which are as long in the bytes of Go as in the characters
// of C.
func oneByte(in *inst) bool { return len(in.runes().ranges) == 0 }

// Lengths that no number gives.
const (
	unseen = -1 // no way yet
	varied = -2 // ways of different lengths
)

func sameLen(a, b int) int {
	switch {
	case a == unseen || a == b:
		return b
	case b == unseen:
		return a
	}
	return varied
}

// lengths gives, for each instruction, how many characters every way from
// the start to it takes, and how many every way from it to the end of the
// match, where these are fixed.
func (f *flow) lengths() (before, after []int) {
	n := len(f.p.code)
	before, after = slices.Repeat([]int{unseen}, n), slices.Repeat([]int{unseen}, n)
	past := func(pc, d int) int {
		if in := &f.p.code[pc]; in.op == opChar && d >= 0 {
			if !oneByte(in) {
				return varied
			}
			return d + 1
		}
		return d
	}
	before[0] = 0
	for changed := true; changed; {
		changed = false
		for pc := range n {
			if !f.reach[pc] || before[pc] == unseen {
				continue
			}
			for _, to := range f.next(pc) {
				if d := sameLen(before[to], past(pc, before[pc])); d != before[to] {
					before[to], changed = d, true
				}
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for pc := n - 1; pc >= 0; pc-- {
			if !f.reach[pc] {
				continue
			}
			d := unseen
			if f.matches(pc) || f.p.code[pc].op == opEnds {
				d = 0
			} else {
				for _, to := range f.next(pc) {
					if after[to] != unseen {
						d = sameLen(d, past(pc, after[to]))
					}
				}
			}
			if d = sameLen(after[pc], d); d != after[pc] {
				after[pc], changed = d, true
			}
		}
	}
	return before, after
}

// late gives the last instruction at which a run that passes pc can still
// note where pc was, and how many characters it has taken since: one that
// every run from pc comes to and no other run.
func (f *flow) late(pc int) (at, taken int) {
	k := 0
	for cur := pc; ; {
		in := &f.p.code[cur]
		if k == 0 || in.op == opChar {
			at, taken = cur, k
		}
		if in.op == opChar {
			if !oneByte(in) {
				break
			}
			k++
		}
		to := f.next(cur)
		if len(to) != 1 || in.op == opEnds || f.preds[to[0]] != 1 || f.matches(to[0]) {
			break
		}
		cur = to[0]
	}
	return at, taken
}

// groupingOf gives how to note the groups of ru, or nil where it is not a
// bygroups rule that gives each group a token or another lexer and moves
// the stack by one state at most, or where the shape of its groups is not
// a plain one. A rule of one token that ends in a look has no groups; its
// grouping gives the match an end of its own.
func groupingOf(ru *rule) *grouping {
	e, p := ru.emit, ru.prog
	if len(ru.moves) > 1 || len(ru.moves) == 1 && ru.moves[0].pop > 1 || !followsExactly(ru, true) {
		return nil
	}
	byGroups := e != nil && e.kind == "bygroups"
	if byGroups {
		if len(e.kids) != p.groups-1 {
			return nil
		}
		for _, k := range e.kids {
			if k.kind != "token" && k.kind != "using" && k.kind != "usingself" {
				return nil
			}
		}
	} else if e != nil && e.kind != "token" {
		return nil
	}
	f := flowOf(ru)
	p = f.p
	if !byGroups && f.looks == nil {
		return nil
	}
	n := len(p.code)
	g := &grouping{writes: make([]uint64, n), end: -1}
	slots := map[string]int{}
	// slot gives the slot that the instructions pcs set.
	slot := func(pcs []int) int {
		slices.Sort(pcs)
		key := fmt.Sprint(pcs)
		s, ok := slots[key]
		if !ok {
			s = g.slots
			slots[key] = s
			g.slots++
			if s < 60 {
				for _, pc := range pcs {
					g.writes[pc] |= 1 << s
				}
			}
		}
		return s
	}
	if f.looks != nil {
		var ends []int
		for pc := range p.code {
			if f.reach[pc] && p.code[pc].op == opEnds {
				ends = append(ends, pc)
			}
		}
		if f.canMiss(ends) {
			return nil
		}
		g.end = slot(ends)
	}
	if !byGroups {
		if e != nil && e.typ != chroma.Ignore {
			g.parts = []part{{typ: int(e.typ), kid: -1, from: edge{edgeStart, 0}, to: edge{edgeEnd, 0}}}
		}
	} else if !g.groups(ru.prog, f, e, slot) {
		return nil
	}
	if g.slots > 60 {
		return nil
	}
	g.flowNeeds(f)
	return g
}

// groups fills parts with the groups of e, whose edges slot gives slots
// where they need some. It reports whether their shape is a plain one.
func (g *grouping) groups(whole *prog, f *flow, e *emitter, slot func([]int) int) bool {
	p := f.p
	// How many of the looks a match ends in have a group's end after them.
	// No thread comes there, and it is where the match ends.
	last, looks := map[int]int{}, 0
	for pc := range p.code {
		if f.reach[pc] && p.code[pc].op == opEnds {
			looks++
			for _, x := range capsAfter(whole, pc) {
				last[x]++
			}
		}
	}
	groupOfReg := map[int]int{}
	for _, in := range p.code {
		if in.op == opCap {
			if g, ok := groupOfReg[in.y]; ok && g != in.x {
				return false
			}
			groupOfReg[in.y] = in.x
		}
	}
	saves, caps := map[int][]int{}, map[int][]int{}
	for pc, in := range p.code {
		if in.op != opSave && in.op != opCap || !f.reach[pc] {
			continue
		}
		if f.looks != nil && f.looks.past[pc] {
			return false
		}
		if in.op == opCap {
			caps[in.x] = append(caps[in.x], pc)
			continue
		}
		x, ok := groupOfReg[in.x]
		if !ok {
			return false
		}
		saves[x] = append(saves[x], pc)
	}
	before, after := f.lengths()
	fixed := func(pcs []int, lens []int) int {
		d := unseen
		for _, pc := range pcs {
			d = sameLen(d, lens[pc])
		}
		return d
	}
	edgeOf := func(pcs []int, opt bool) edge {
		if !opt {
			if d := fixed(pcs, after); d >= 0 {
				return edge{edgeEnd, -d}
			}
			if d := fixed(pcs, before); d >= 0 {
				return edge{edgeStart, d}
			}
		}
		var to []int
		taken := unseen
		for _, pc := range pcs {
			at, k := f.late(pc)
			to = append(to, at)
			taken = sameLen(taken, k)
		}
		if taken < 0 {
			return edge{slot(slices.Clone(pcs)), 0}
		}
		return edge{slot(to), -taken}
	}
	for x := 1; x < p.groups; x++ {
		k := e.kids[x-1]
		if last[x] > 0 {
			// Its start must be on every way too.
			if last[x] < looks || len(caps[x]) > 0 || len(saves[x]) > 0 && f.canMiss(saves[x]) {
				return false
			}
			if len(saves[x]) == 0 || k.kind == "token" && k.typ == chroma.Ignore {
				continue
			}
			pt := part{typ: int(k.typ), kid: -1, from: edgeOf(saves[x], false), to: edge{edgeEnd, 0}}
			if k.kind != "token" {
				pt.typ, pt.kid = 0, x-1
			}
			g.parts = append(g.parts, pt)
			continue
		}
		if len(caps[x]) == 0 || k.kind == "token" && k.typ == chroma.Ignore {
			continue
		}
		if len(saves[x]) == 0 {
			return false
		}
		pt := part{typ: int(k.typ), kid: -1, opt: f.canMiss(caps[x])}
		if k.kind != "token" {
			pt.typ, pt.kid = 0, x-1
		}
		pt.to = edgeOf(caps[x], pt.opt)
		pt.from = edgeOf(saves[x], false)
		g.parts = append(g.parts, pt)
	}
	return true
}

// capsAfter gives the groups whose ends a match of p passes after the look
// at pc, in which it ends.
func capsAfter(p *prog, pc int) []int {
	var out []int
	for pc = p.code[pc].y; ; {
		switch c := &p.code[pc]; c.op {
		case opSave:
			pc++
		case opCap:
			out = append(out, c.x)
			pc++
		case opJmp:
			pc = c.x
		default:
			if pc = cutEndOf(p, pc); pc < 0 {
				return out
			}
		}
	}
}

// flowNeeds fills needs and atMatch.
func (g *grouping) flowNeeds(f *flow) {
	n := len(f.p.code)
	// may holds the slots set on some way to an instruction. The start of a
	// group that took no part is not read, since its end is then none.
	may := make([]uint64, n)
	for changed := true; changed; {
		changed = false
		for pc := range n {
			if !f.reach[pc] {
				continue
			}
			m := may[pc] | g.writes[pc]
			for _, to := range f.next(pc) {
				if may[to]|m != may[to] {
					may[to], changed = may[to]|m, true
				}
			}
		}
	}
	starts := uint64(0)
	for _, pt := range g.parts {
		if pt.from.at >= 0 {
			starts |= 1 << pt.from.at
		}
	}
	for _, pt := range g.parts {
		if pt.to.at >= 0 {
			starts &^= 1 << pt.to.at
		}
	}
	// needs, backwards from the match: what is read as it is there.
	g.needs = make([]uint64, n)
	all := uint64(1)<<g.slots - 1
	for changed := true; changed; {
		changed = false
		for pc := n - 1; pc >= 0; pc-- {
			if !f.reach[pc] {
				continue
			}
			var m uint64
			if f.matches(pc) {
				m = all
			}
			for _, to := range f.next(pc) {
				m |= g.needs[to]
			}
			m &^= g.writes[pc]
			if m &^= starts &^ may[pc]; m != g.needs[pc] {
				g.needs[pc], changed = m, true
			}
		}
	}
	for pc := range n {
		if f.reach[pc] && f.matches(pc) {
			g.atMatch |= all &^ (starts &^ may[pc])
		}
	}
}

// canMiss reports whether a run may match on a way past none of pcs.
func (f *flow) canMiss(pcs []int) bool {
	seen := map[int]bool{}
	var walk func(pc int) bool
	walk = func(pc int) bool {
		if seen[pc] || slices.Contains(pcs, pc) {
			return false
		}
		seen[pc] = true
		return f.matches(pc) || slices.ContainsFunc(f.next(pc), walk)
	}
	return walk(0)
}

// cutEndOf gives where a run goes on after the match at pc, which ends a
// cut's body, or -1 where it ends the whole match.
func cutEndOf(p *prog, pc int) int {
	for _, in := range p.code {
		if in.op == opCut && in.y-1 == pc {
			return in.y
		}
	}
	return -1
}

// automatonWithGroups is automatonOf for an automaton written as code of
// at most limit states: it also follows the bygroups rules it can. groups
// gives the parts of each rule it follows so, by index, else nil. A rule
// that ends in a look has one too where its end cannot share the
// automaton's with another rule's.
func automatonWithGroups(rules []*rule, limit int) (d *rt.DFA, groups []*grouping) {
	var progs []*prog
	follow := make([]bool, len(rules))
	groups = make([]*grouping, len(rules))
	for i, ru := range rules {
		progs = append(progs, ru.prog)
		follow[i] = followable(ru)
		if ru.emit != nil && ru.emit.kind == "bygroups" {
			groups[i] = groupingOf(ru)
			follow[i] = groups[i] != nil
		}
	}
	for slices.Contains(follow, true) {
		base := 0
		for _, g := range groups {
			if g != nil {
				g.base = base
				base += g.slots
			}
		}
		d, clash := newWholeGroups(progs, follow, groups)
		if clash >= 0 {
			if groups[clash] == nil {
				groups[clash] = groupingOf(rules[clash])
				follow[clash] = groups[clash] != nil
			} else {
				follow[clash], groups[clash] = false, nil
			}
			continue
		}
		if d == nil || len(d.Win) > limit {
			if dropLooks(progs, follow) {
				for i := range groups {
					if !follow[i] {
						groups[i] = nil
					}
				}
				continue
			}
			break
		}
		return d, groups
	}
	return automatonOf(rules), make([]*grouping, len(rules))
}
