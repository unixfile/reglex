package main

import (
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"testing"
)

var rare = []rune("é\u200d\u0130\u0131ßλЖ中😀\u00a0\u2028«»→")

func (c *class) pick(rnd *rand.Rand) rune {
	if c.set == nil && c.named == nil && !c.other {
		return max(c.ch, ' ')
	}
	if rnd.IntN(12) == 0 {
		if r := rare[rnd.IntN(len(rare))]; c.has(r) {
			return r
		}
	}
	start := rnd.IntN(96)
	for i := range 128 {
		// Printable characters first, then the control characters.
		r := rune(' ' + (start+i)%96)
		if i >= 96 {
			r = rune(i - 96)
		}
		if c.has(r) && (r != 127 || i > 90) {
			return r
		}
	}
	if c.set != nil {
		if cs := c.set.GetSetChars(50); len(cs) > 0 {
			return cs[rnd.IntN(len(cs))]
		}
	}
	if c.named != nil && len(c.named.runes.ranges) > 0 {
		return c.named.runes.ranges[0]
	}
	for _, r := range rare {
		if c.has(r) {
			return r
		}
	}
	return 'x'
}

// generate walks p's instructions and gives a text its characters accept.
// It ignores at and look, so some texts do not match; those test failure.
func generate(p *prog, rnd *rand.Rand) string {
	var out []rune
	regs := make([]int, p.regs)
	left := 400
	var walk func(pc int)
	walk = func(pc int) {
		for ; left > 0; left-- {
			in := &p.code[pc]
			switch in.op {
			case opMatch:
				return
			case opChar:
				if in.ch >= 0 {
					out = append(out, in.pick(rnd))
				}
				pc++
			case opSplit:
				if pc = in.x; rnd.IntN(2) == 0 {
					pc = in.y
				}
			case opJmp:
				pc = in.x
			case opSave:
				regs[in.x] = len(out)
				pc++
			case opCap:
				regs[2*in.x], regs[2*in.x+1] = regs[in.y], len(out)
				pc++
			case opMoved:
				if pc++; regs[in.x] != len(out) {
					pc = in.y
				}
			case opLook:
				if !in.not && rnd.IntN(3) == 0 {
					walk(in.x)
				}
				pc = in.y
			case opCut:
				walk(in.x)
				pc = in.y
			case opSame:
				out = append(out, out[regs[2*in.x]:regs[2*in.x+1]]...)
				pc++
			case opAt:
				if in.x == atLineEnd && rnd.IntN(2) == 0 {
					out = append(out, '\n')
				}
				pc++
			}
		}
	}
	walk(0)
	return string(out)
}

const texts = 150

// Every language on texts made from its own rules, following its states.
func TestGenerated(t *testing.T) {
	pairs, _ := load()
	compareAll(t, generatedJobs(pairs))
}

func generatedJobs(pairs []*pair) []job {
	var jobs []job
	for _, p := range pairs {
		h := fnv.New64a()
		h.Write([]byte(p.file))
		rnd := rand.New(rand.NewPCG(h.Sum64(), 1))
		for n := range texts {
			s, stack := "", []string{"root"}
			for range 40 {
				rules := p.mine.states[stack[len(stack)-1]]
				if len(rules) == 0 {
					break
				}
				ru := rules[rnd.IntN(len(rules))]
				s += generate(ru.prog, rnd)
				for _, mv := range ru.moves {
					switch {
					case mv.saved != 0:
					case mv.pop > 0:
						stack = stack[:max(1, len(stack)-mv.pop)]
					case mv.state == "":
						stack = append(stack, stack[len(stack)-1])
					default:
						stack = append(stack, mv.state)
					}
				}
				if rnd.IntN(4) == 0 {
					s += []string{" ", "\n", ";", "(", "\""}[rnd.IntN(5)]
				}
			}
			jobs = append(jobs, job{p, sample{fmt.Sprintf("generated %d", n), s}})
		}
	}
	return jobs
}
