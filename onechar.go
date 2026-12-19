package main

// oneChar gives the set of characters p matches when every way through p
// takes one character, tested only by its set, and then matches; else
// nil. Such a rule matches at any position where the next character is
// in the set, and nowhere else, so rt may take a run of them in one round.
func oneChar(p *prog) *runeSet {
	out := &runeSet{}
	type at struct {
		pc   int
		took bool
	}
	seen := map[at]bool{}
	var walk func(pc int, took bool) bool
	walk = func(pc int, took bool) bool {
		if seen[at{pc, took}] {
			return true
		}
		if seen[at{pc, took}] = true; len(seen) > firstCap {
			return false
		}
		in := &p.code[pc]
		switch in.op {
		case opChar:
			if took || in.back {
				return false
			}
			out = out.union(in.class.runes())
			return walk(pc+1, true)
		case opSplit:
			return walk(in.x, took) && walk(in.y, took)
		case opJmp:
			return walk(in.x, took)
		case opSave, opCap:
			return walk(pc+1, took)
		case opAt:
			// \G holds where the rule is tried.
			return !took && in.x == atRuleStart && walk(pc+1, took)
		case opMatch:
			return took
		}
		return false
	}
	if !walk(0, false) || out.empty() {
		return nil
	}
	return out
}
