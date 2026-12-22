package main

import (
	"slices"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// An automaton written as code can note where the groups of a bygroups
// rule lie while it follows the rule's match, so the rule needs no matcher.
// Each edge of a group has a slot, a variable that is set to the position
// when a thread passes the edge, as the end of the match is. The threads
// of a rule share its slots. That gives each match its own groups only
// where no two threads that go on from a position could need different
// values of one slot; a rule where they could is not followed.

// An edge names what a group's edge is read from: a slot, or one of these.
const (
	edgeStart = -1 // the start of the match
	edgeEnd   = -2 // its end
)

// part is a group that gives a token.
type part struct{ typ, from, to int }

// grouping is a rule whose groups an automaton can note.
type grouping struct {
	parts   []part
	slots   int
	writes  []int    // by pc: the slot an instruction sets, or -1
	needs   []uint64 // by pc: the slots a match from there on may read as they are
	atMatch uint64   // the slots a match reads
	base    int      // the rule's first slot in its automaton
}

// groupingOf gives how to note the groups of ru, or nil where it is not a
// bygroups rule of tokens that moves the stack by one state at most, or
// where the shape of its groups is not a plain one.
func groupingOf(ru *rule) *grouping {
	e, p := ru.emit, ru.prog
	if e == nil || e.kind != "bygroups" || len(e.kids) != p.groups-1 || len(ru.moves) > 1 || len(ru.moves) == 1 && ru.moves[0].pop > 1 {
		return nil
	}
	for _, k := range e.kids {
		if k.kind != "token" {
			return nil
		}
	}
	if !followsExactly(ru, false) {
		return nil
	}
	n := len(p.code)
	groupOfReg := map[int]int{}
	for _, in := range p.code {
		if in.op == opCap {
			if g, ok := groupOfReg[in.y]; ok && g != in.x {
				return nil
			}
			groupOfReg[in.y] = in.x
		}
	}
	// after holds the instructions a run may come to past a character.
	after := make([]bool, n)
	entered := make([]bool, n) // by a jump, a split or a cut, not only from the one before
	next := func(pc int) []int {
		switch in := &p.code[pc]; in.op {
		case opSplit:
			return []int{in.x, in.y}
		case opJmp, opCut:
			return []int{in.x}
		case opLook:
			return []int{in.y}
		case opMatch:
			if y := cutEndOf(p, pc); y >= 0 {
				return []int{y}
			}
			return nil
		default:
			return []int{pc + 1}
		}
	}
	for changed := true; changed; {
		changed = false
		for pc := range n {
			for _, to := range next(pc) {
				if (after[pc] || p.code[pc].op == opChar) && !after[to] {
					after[to], changed = true, true
				}
			}
		}
	}
	for pc := range n {
		for _, to := range next(pc) {
			if op := p.code[pc].op; op == opSplit || op == opJmp || op == opCut || op == opLook || op == opMatch {
				entered[to] = true
			}
		}
	}
	// reads reports whether a run from pc may read another character.
	reads := func(pc int) bool {
		seen := map[int]bool{}
		var walk func(pc int) bool
		walk = func(pc int) bool {
			if seen[pc] {
				return false
			}
			seen[pc] = true
			return p.code[pc].op == opChar || slices.ContainsFunc(next(pc), walk)
		}
		return walk(pc)
	}
	g := &grouping{writes: slices.Repeat([]int{-1}, n)}
	from, to := map[int]int{}, map[int]int{} // by group, its edges
	saves, caps := map[int][]int{}, map[int][]int{}
	for pc, in := range p.code {
		switch in.op {
		case opSave:
			x, ok := groupOfReg[in.x]
			if !ok {
				return nil
			}
			saves[x] = append(saves[x], pc)
		case opCap:
			caps[in.x] = append(caps[in.x], pc)
		}
	}
	slot := func(pcs []int) int {
		s := g.slots
		g.slots++
		for _, pc := range pcs {
			g.writes[pc] = s
		}
		return s
	}
	for x := 1; x < p.groups; x++ {
		if len(caps[x]) == 0 {
			continue
		}
		if len(saves[x]) == 0 {
			return nil
		}
		if e.kids[x-1].typ == chroma.Ignore {
			continue
		}
		if !slices.ContainsFunc(caps[x], func(pc int) bool { return reads(pc) }) {
			to[x] = edgeEnd
		} else {
			to[x] = slot(caps[x])
		}
		before := caps[x-1]
		switch pc := saves[x][0]; {
		case !slices.ContainsFunc(saves[x], func(pc int) bool { return after[pc] }):
			from[x] = edgeStart
		case len(saves[x]) == 1 && len(before) == 1 && before[0]+1 == pc && !entered[pc] && to[x-1] >= 0 && e.kids[x-2].typ != chroma.Ignore:
			from[x] = to[x-1]
		default:
			from[x] = slot(saves[x])
		}
		g.parts = append(g.parts, part{int(e.kids[x-1].typ), from[x], to[x]})
	}
	if g.slots > 60 {
		return nil
	}
	// An optional group that takes no part has the end the match before it
	// left, so only groups every match passes are plain.
	for x := 1; x < p.groups; x++ {
		if _, ok := to[x]; ok && canMiss(p, next, caps[x]) {
			if to[x] == edgeEnd || from[x] == edgeStart {
				return nil
			}
		}
	}
	// may holds the slots set on some way to an instruction. The start of a
	// group that took no part is not read, since its end is then none.
	may := make([]uint64, n)
	for changed := true; changed; {
		changed = false
		for pc := range n {
			m := may[pc]
			if s := g.writes[pc]; s >= 0 {
				m |= 1 << s
			}
			for _, to := range next(pc) {
				if may[to]|m != may[to] {
					may[to], changed = may[to]|m, true
				}
			}
		}
	}
	starts := uint64(0)
	for _, pt := range g.parts {
		if pt.from >= 0 {
			starts |= 1 << pt.from
		}
	}
	for _, pt := range g.parts {
		if pt.to >= 0 {
			starts &^= 1 << pt.to
		}
	}
	// needs, backwards from the match: what is read as it is there.
	g.needs = make([]uint64, n)
	all := uint64(1)<<g.slots - 1
	for changed := true; changed; {
		changed = false
		for pc := n - 1; pc >= 0; pc-- {
			var m uint64
			if p.code[pc].op == opMatch && cutEndOf(p, pc) < 0 {
				m = all
			}
			for _, to := range next(pc) {
				m |= g.needs[to]
			}
			if s := g.writes[pc]; s >= 0 {
				m &^= 1 << s
			}
			if m &^= starts &^ may[pc]; m != g.needs[pc] {
				g.needs[pc], changed = m, true
			}
		}
	}
	for pc := range n {
		if p.code[pc].op == opMatch && cutEndOf(p, pc) < 0 {
			g.atMatch |= all &^ (starts &^ may[pc])
		}
	}
	return g
}

// canMiss reports whether p may match on a way past none of pcs.
func canMiss(p *prog, next func(int) []int, pcs []int) bool {
	seen := map[int]bool{}
	var walk func(pc int) bool
	walk = func(pc int) bool {
		if seen[pc] || slices.Contains(pcs, pc) {
			return false
		}
		seen[pc] = true
		if p.code[pc].op == opMatch && cutEndOf(p, pc) < 0 {
			return true
		}
		return slices.ContainsFunc(next(pc), walk)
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
// gives the parts of each rule it follows so, by index, else nil.
func automatonWithGroups(rules []*rule, limit int) (d *rt.DFA, groups []*grouping) {
	var progs []*prog
	follow := make([]bool, len(rules))
	groups = make([]*grouping, len(rules))
	any := false
	for i, ru := range rules {
		progs = append(progs, ru.prog)
		follow[i] = followable(ru)
		if groups[i] = groupingOf(ru); groups[i] != nil {
			follow[i], any = true, true
		}
	}
	for any {
		base := 0
		for _, g := range groups {
			if g != nil {
				g.base = base
				base += g.slots
			}
		}
		d, clash := newWholeGroups(progs, follow, groups)
		if clash >= 0 {
			follow[clash], groups[clash] = false, nil
			any = slices.ContainsFunc(groups, func(g *grouping) bool { return g != nil })
			continue
		}
		if d == nil || len(d.Win) > limit {
			if dropLooks(progs, follow) {
				continue
			}
			break
		}
		return d, groups
	}
	return automatonOf(rules), make([]*grouping, len(rules))
}
