package main

import (
	"maps"
	"slices"

	"github.com/unixfile/reglex/rt"
)

// markMemo sets memo on each split whose outcome the position alone decides,
// so that a run that comes to it a second time at a position fails at once:
// the first visit was done, since within a run the position only moves one way
// and a loop round that takes nothing leaves the loop. As the text stays the
// same, that holds for the later matches of the rule too, see rt.M.Keep.
//
// The outcome also depends on what the instructions from there on read before
// they set it: the start of a loop's round, the rule's own start, or the text
// of a group that they match again. The end of a group reads where it began,
// but that decides what is captured and not whether the run fails, so it
// counts only where something matches the group again. The start of a round
// does not count where settledRounds says that it decides nothing. A split that
// depends on the text of groups alone gets them as of.
func (p *prog) markMemo() {
	// One register more stands for the rule's start.
	regs := p.regs + 1
	words := (regs + 63) / 64
	live := make([][]uint64, len(p.code))
	for i := range live {
		live[i] = make([]uint64, words)
	}
	read := func(set []uint64, r int) { set[r/64] |= 1 << (r % 64) }
	has := func(set []uint64, r int) bool { return set[r/64]>>(r%64)&1 != 0 }
	for changed := true; changed; {
		changed = false
		for pc := len(p.code) - 1; pc >= 0; pc-- {
			in := &p.code[pc]
			next := make([]uint64, words)
			from := func(pcs ...int) {
				for _, q := range pcs {
					for w := range next {
						next[w] |= live[q][w]
					}
				}
			}
			switch in.op {
			case opChar:
				from(pc + 1)
			case opAt:
				from(pc + 1)
				if in.x == atRuleStart {
					read(next, p.regs)
				}
			case opSplit:
				from(in.x, in.y)
			case opJmp:
				from(in.x)
			case opMatch:
			case opSave:
				from(pc + 1)
				next[in.x/64] &^= 1 << (in.x % 64)
			case opCap:
				from(pc + 1)
				again := has(next, 2*in.x)
				for _, r := range []int{2 * in.x, 2*in.x + 1} {
					next[r/64] &^= 1 << (r % 64)
				}
				if again {
					read(next, in.y)
				}
			case opMoved:
				from(pc+1, in.y)
				read(next, in.x)
			case opLook, opCut:
				// The body's writes are not counted, which can only keep
				// a register live.
				from(in.x, in.y)
			case opSame:
				from(pc + 1)
				read(next, 2*in.x)
				read(next, 2*in.x+1)
			}
			for w := range next {
				if next[w] != live[pc][w] {
					live[pc], changed = next, true
					break
				}
			}
		}
	}
	settled := p.settledRounds()
	for pc := range p.code {
		in := &p.code[pc]
		if in.op != opSplit {
			continue
		}
		in.memo, in.of = true, nil
		for r := range regs {
			switch {
			case !has(live[pc], r) || settled(pc, r):
			case r >= 2*p.groups:
				in.memo = false
			case r%2 == 0:
				in.of = append(in.of, r/2)
			}
		}
		if !in.memo {
			in.of = nil
		}
	}
	must := p.markNeed()
	p.markOpen(must)
	p.markAll()
	p.markYes()
}

// settledRounds gives a function that reports whether the start of a loop's
// round, in register r, decides nothing at pc: opMoved alone reads it, and on
// all ways to pc either something was taken since the round began, so that the
// round has moved, or nothing was, so that it began at the position itself.
//
// Where some ways to a split took something and others nothing, a run can come
// back to it at a position in the next round, with the first visit not done. So
// such a split must not have memo.
func (p *prog) settledRounds() func(pc, r int) bool {
	const (
		still   = 1 << iota // nothing was taken since the round began
		moved               // something was
		unknown             // the round began elsewhere, or not at all
	)
	round := make([]bool, p.regs+1)
	for _, in := range p.code {
		if in.op == opMoved {
			round[in.x] = true
		}
	}
	for _, in := range p.code {
		if in.op == opCap {
			round[in.y] = false
		}
	}
	// at holds what may be so of each register before each instruction.
	at := make([][]uint8, len(p.code))
	for pc := range at {
		at[pc] = make([]uint8, p.regs+1)
	}
	todo := []int{}
	to := func(pc int, now []uint8) {
		changed := false
		for r, s := range now {
			if at[pc][r]|s != at[pc][r] {
				at[pc][r] |= s
				changed = true
			}
		}
		if changed {
			todo = append(todo, pc)
		}
	}
	start := slices.Repeat([]uint8{unknown}, p.regs+1)
	to(0, start)
	for len(todo) > 0 {
		pc := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		in, now := &p.code[pc], slices.Clone(at[pc])
		// take has what may be still move too, and surely says that it does.
		take := func(surely bool) {
			for r, s := range now {
				if s&still != 0 {
					now[r] |= moved
					if surely {
						now[r] &^= still
					}
				}
			}
		}
		switch in.op {
		case opMatch:
		case opChar:
			take(true)
			to(pc+1, now)
		case opSame:
			take(false)
			to(pc+1, now)
		case opSave:
			now[in.x] = still
			to(pc+1, now)
		case opSplit:
			to(in.x, now)
			to(in.y, now)
		case opJmp:
			to(in.x, now)
		case opMoved:
			to(pc+1, now)
			to(in.y, now)
		case opLook, opCut:
			to(in.x, start)
			for _, q := range p.within(in.x) {
				if b := &p.code[q]; b.op == opSave {
					now[b.x] = unknown
				}
			}
			if in.op == opCut {
				take(false)
			}
			to(in.y, now)
		default:
			to(pc+1, now)
		}
	}
	return func(pc, r int) bool { return round[r] && (at[pc][r] == still || at[pc][r] == moved) }
}

// markYes sets yes on the splits and the match of the body of each look of
// which only counts whether it matches, since it keeps no group. A split there
// that has led to a match does so again.
func (p *prog) markYes() {
	groups := func(pc int) bool {
		return slices.ContainsFunc(p.within(pc), func(pc int) bool { return p.code[pc].op == opCap })
	}
	for pc := range p.code {
		in := &p.code[pc]
		if in.op != opLook || !in.not && groups(in.x) {
			continue
		}
		for _, q := range reach(p, in.x, nil) {
			if at := &p.code[q]; at.op == opSplit && at.memo || at.op == opMatch {
				at.yes = true
			}
		}
	}
}

// markNeed sets need on each split with memo from which every way to a match
// matches one group again, forwards and as it is. Where the group's text does
// not come again in the text, such a split fails. It returns by instruction
// the groups that every way from there matches again.
func (p *prog) markNeed() []map[int]bool {
	// must holds, by instruction, the groups that every way from there matches
	// again as they are there, all of them until a way shows otherwise.
	must := make([]map[int]bool, len(p.code))
	all := map[int]bool{}
	for pc := range p.code {
		if in := &p.code[pc]; in.op == opSame && !in.back && !in.fold {
			all[in.x] = true
		}
	}
	if len(all) == 0 {
		return nil
	}
	for pc := range must {
		must[pc] = all
	}
	both := func(a, b map[int]bool, any bool) map[int]bool {
		out := map[int]bool{}
		for g := range all {
			if a[g] && b[g] || any && (a[g] || b[g]) {
				out[g] = true
			}
		}
		return out
	}
	for changed := true; changed; {
		changed = false
		for pc := len(p.code) - 1; pc >= 0; pc-- {
			in := &p.code[pc]
			var next map[int]bool
			switch in.op {
			case opMatch:
				next = nil
			case opSplit:
				next = both(must[in.x], must[in.y], false)
			case opJmp:
				next = must[in.x]
			case opMoved:
				next = both(must[pc+1], must[in.y], false)
			case opLook:
				// A look back tests text before the split.
				if next = must[in.y]; !in.not && !p.looksBack(in.x) {
					next = both(next, must[in.x], true)
				}
			case opCut:
				next = both(must[in.y], must[in.x], true)
			case opCap:
				next = maps.Clone(must[pc+1])
				delete(next, in.x)
			default:
				next = must[pc+1]
				if in.op == opSame && !in.back && !in.fold {
					next = both(next, map[int]bool{in.x: true}, true)
				}
			}
			if len(next) != len(must[pc]) {
				must[pc], changed = next, true
			}
		}
	}
	for pc := range p.code {
		if in := &p.code[pc]; in.op == opSplit && in.memo {
			for _, g := range in.of {
				if must[pc][g] {
					in.need = p.needOf(g)
					in.need.Stop = p.stopOf(pc, g)
					break
				}
			}
		}
	}
	return must
}

// markOpen sets memo and need on each split inside a group that every way to
// a match ends and then matches again. What the group has taken by then starts
// its text, so where that does not come again, no longer text does, and the
// split fails. The need names the register with the start of the group. Such a
// split notes nothing: its outcome depends on that start.
func (p *prog) markOpen(must []map[int]bool) {
	if must == nil {
		return
	}
	// open holds, by instruction, the groups that every way from there ends
	// and matches again, each with the register of its start.
	open := make([]map[int]int, len(p.code))
	known := make([]bool, len(p.code)) // whether open says anything yet
	for changed := true; changed; {
		changed = false
		for pc := len(p.code) - 1; pc >= 0; pc-- {
			in := &p.code[pc]
			next, ok := map[int]int{}, true
			// from takes what all the ways of pcs have in common, and leaves
			// out those that say nothing yet.
			from := func(pcs ...int) {
				ok = false
				for _, q := range pcs {
					if !known[q] {
						continue
					}
					if !ok {
						next, ok = maps.Clone(open[q]), true
						continue
					}
					maps.DeleteFunc(next, func(g, r int) bool { return open[q][g] != r })
				}
			}
			unset := func(r int) {
				maps.DeleteFunc(next, func(_, have int) bool { return have == r })
			}
			switch in.op {
			case opMatch:
			case opSplit:
				from(in.x, in.y)
			case opJmp:
				from(in.x)
			case opMoved:
				from(pc+1, in.y)
			case opLook, opCut:
				from(in.y)
				for _, q := range p.within(in.x) {
					if at := &p.code[q]; at.op == opSave {
						unset(at.x)
					}
				}
			case opSave:
				from(pc + 1)
				unset(in.x)
			case opCap:
				from(pc + 1)
				delete(next, in.x)
				if must[pc+1][in.x] {
					next[in.x] = in.y
				}
			default:
				from(pc + 1)
			}
			if ok && (!known[pc] || !maps.Equal(next, open[pc])) {
				open[pc], known[pc], changed = next, true, true
			}
		}
	}
	for pc := range p.code {
		in := &p.code[pc]
		if in.op != opSplit || in.memo {
			continue
		}
		for _, g := range slices.Sorted(maps.Keys(open[pc])) {
			// Without the literals before it, each length would need a search
			// of its own.
			if need := p.needOf(g); need.Pre != "" {
				need.Post, need.From = "", open[pc][g]
				in.memo, in.of, in.need = true, []int{g}, need
				break
			}
		}
	}
}

// looksBack reports whether the body of a look at pc moves left.
func (p *prog) looksBack(pc int) bool {
	return slices.ContainsFunc(p.within(pc), func(pc int) bool { return p.code[pc].back })
}

// within lists the instructions that a run from pc may come to, those in the
// bodies of looks and cuts too.
func (p *prog) within(pc int) []int {
	out := reach(p, pc, nil)
	for i := 0; i < len(out); i++ {
		if in := &p.code[out[i]]; in.op == opLook || in.op == opCut {
			for _, q := range reach(p, in.x, nil) {
				if !slices.Contains(out, q) {
					out = append(out, q)
				}
			}
		}
	}
	return out
}

// stopOf gives the characters below 128 that no way from pc can take before it
// matches group g again.
func (p *prog) stopOf(pc, g int) [2]uint64 {
	var takes [2]uint64
	for todo, seen := []int{pc}, map[int]bool{}; len(todo) > 0; {
		pc := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[pc] {
			continue
		}
		seen[pc] = true
		switch in := &p.code[pc]; in.op {
		case opChar:
			if in.back {
				return [2]uint64{}
			}
			takes[0] |= in.ascii[0]
			takes[1] |= in.ascii[1]
			todo = append(todo, pc+1)
		case opSplit:
			todo = append(todo, in.x, in.y)
		case opJmp:
			todo = append(todo, in.x)
		case opMoved:
			todo = append(todo, pc+1, in.y)
		case opAt, opSave, opCap:
			todo = append(todo, pc+1)
		case opLook:
			// A look takes nothing.
			todo = append(todo, in.y)
		case opSame:
			if in.x != g || in.back || in.fold {
				return [2]uint64{}
			}
		default:
			return [2]uint64{}
		}
	}
	return [2]uint64{^takes[0], ^takes[1]}
}

// needOf gives the text of group g with the characters that every way to an
// instruction that matches it again has just taken, and those that follow.
func (p *prog) needOf(g int) *rt.Need {
	need := &rt.Need{Group: g}
	at := -1
	for pc := range p.code {
		if in := &p.code[pc]; in.op == opSame && in.x == g {
			if at >= 0 || in.back || in.fold {
				return need
			}
			at = pc
		}
	}
	// The instructions that others than the one before may lead to.
	led := map[int]bool{}
	for pc := range p.code {
		switch in := &p.code[pc]; in.op {
		case opSplit, opLook, opCut:
			led[in.x], led[in.y] = true, true
		case opJmp:
			led[in.x] = true
		case opMoved:
			led[in.y] = true
		}
	}
	lit := func(pc int) (string, bool) {
		if pc < 0 || pc >= len(p.code) {
			return "", false
		}
		in := &p.code[pc]
		one := in.set == nil && in.named == nil && !in.other && in.ch >= 0
		return string(in.ch), in.op == opChar && !in.back && one
	}
	// Notes of groups between them take no character.
	quiet := func(pc int) bool { return p.code[pc].op == opSave || p.code[pc].op == opCap }
	for pc := at; !led[pc]; {
		if pc--; pc < 0 {
			break
		}
		if c, ok := lit(pc); ok {
			need.Pre = c + need.Pre
		} else if !quiet(pc) {
			break
		}
	}
	for pc := at + 1; pc < len(p.code); pc++ {
		if c, ok := lit(pc); ok {
			need.Post += c
		} else if !quiet(pc) {
			break
		}
	}
	if need.Pre == "" {
		// The runtime looks for the text of the group alone.
		need.Post = ""
	}
	return need
}

// markAll sets all on the split of each loop that may take all it can.
func (p *prog) markAll() {
	for pc := range p.code {
		if possessive(p, pc) {
			p.code[pc+1].all = true
		}
	}
}
