package main

// markMemo sets memo on each split from which the rest of its run reads
// no register before it writes it. From such a split the run's outcome
// depends on the position alone, so a run that comes to the split at a
// position a second time has failed there before: the first visit was
// done, since within a run the position only moves one way and a loop
// round that takes nothing leaves the loop. The VM then fails at once.
func (p *prog) markMemo() {
	words := (p.regs + 63) / 64
	live := make([][]uint64, len(p.code))
	for i := range live {
		live[i] = make([]uint64, words)
	}
	read := func(set []uint64, r int) { set[r/64] |= 1 << (r % 64) }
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
			case opChar, opAt:
				from(pc + 1)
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
				for _, r := range []int{2 * in.x, 2*in.x + 1} {
					next[r/64] &^= 1 << (r % 64)
				}
				read(next, in.y)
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
	for pc := range p.code {
		if in := &p.code[pc]; in.op == opSplit {
			in.memo = !anyBit(live[pc])
		}
	}
}

func anyBit(set []uint64) bool {
	for _, w := range set {
		if w != 0 {
			return true
		}
	}
	return false
}
