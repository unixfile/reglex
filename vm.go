package main

import (
	"github.com/dlclark/regexp2/v2/syntax"
	"github.com/unixfile/reglex/rt"
)

type op uint8

const (
	opChar  op = iota // the next character is in class: move past it
	opSplit           // try x, then y if x fails
	opJmp             // go to x
	opMatch           // done
	opSave            // note the position in register x
	opCap             // group x runs from register y to here
	opMoved           // go to y if the position is past register x
	opLook            // run x without moving, then go on at y
	opCut             // run x, drop its untried branches, go on at y
	opSame            // the text of group x again
	opAt              // the position is at x, one of the at constants
	opEnds            // in newWhole's copies: the match ends here if what follows matches from x
)

const (
	atLineStart   = rt.LineStart
	atLineEnd     = rt.LineEnd
	atTextStart   = rt.TextStart
	atTextEnd     = rt.TextEnd
	atLastLineEnd = rt.LastLineEnd
	atRuleStart   = rt.RuleStart
	atWordEdge    = rt.WordEdge
	atNoWordEdge  = rt.NoWordEdge
)

type inst struct {
	op   op
	x, y int
	back bool     // char and same: move left
	not  bool     // look: the body must fail
	memo bool     // split: fail where the run has been before, see markMemo
	of   []int    // split with memo: and where these groups had the same text
	need *rt.Need // split with memo: what every way on has to match, or nil
	yes  bool     // split with memo and match: in the body of a look, see markYes
	all  bool     // split: take all that the loop takes and go on at y, see markAll
	fold bool     // same: ignore case
	class
}

// class is a set of characters: ch, all but ch, a set of regexp2's, or a
// set read from a listing.
type class struct {
	ch    rune
	other bool
	set   *syntax.CharSet
	named *namedSet
	ascii [2]uint64
}

func newClass(ch rune, other bool, set *syntax.CharSet) class {
	c := class{ch: ch, other: other, set: set}
	for r := range rune(128) {
		if c.slow(r) {
			c.ascii[r>>6] |= 1 << (r & 63)
		}
	}
	return c
}

func (c *class) slow(r rune) bool {
	if c.set != nil {
		return c.set.CharIn(r)
	}
	if c.named != nil {
		return r >= 0 && rt.InRanges(r, c.named.runes.ranges)
	}
	return (r == c.ch) != c.other
}

func (c *class) has(r rune) bool {
	if r >= 0 && r < 128 {
		return c.ascii[r>>6]&(1<<(r&63)) != 0
	}
	return c.slow(r)
}

// prog is a compiled regular expression. Registers 2n and 2n+1 hold
// group n, and the ones after the groups are for save.
type prog struct {
	code   []inst
	groups int
	regs   int
	// ways, when not nil, notes for each instruction whether it has failed
	// and whether it has held, and newWays counts them. The tests set it to
	// see what their texts reach.
	ways    [][2]bool
	newWays int
}

// match runs p at pos on m, reset to p's registers, and leaves the
// groups in m.Regs.
func (p *prog) match(m *rt.M, pos int) bool {
	_, ok := p.run(m, 0, pos)
	return ok
}

func (p *prog) run(m *rt.M, pc, pos int) (int, bool) {
	base, mark := len(m.Stack), m.Mark()
	noted := m.Enter()
	for {
		if m.Tick() {
			m.Leave(noted)
			return 0, false
		}
		in, at := &p.code[pc], pc
		ok := false
		switch in.op {
		case opChar:
			if in.back {
				c, n := m.Before(pos)
				if ok = n > 0 && in.has(c); ok {
					pos -= n
				}
			} else {
				c, n := m.Char(pos)
				if ok = n > 0 && in.has(c); ok {
					pos += n
				}
			}
			pc++
		case opSplit:
			if in.all {
				from, stop := pos, 0
				pos, stop = m.Taken(pc, pos)
				for c, n := m.Char(pos); pos < stop && p.code[in.x].has(c); c, n = m.Char(pos) {
					pos += n
				}
				pos = m.Take(pc, from, pos)
				if p.ways != nil {
					p.way(in.x, false)
					if pos > from {
						p.way(in.x, true)
					}
				}
				pc, ok = in.y, true
				break
			}
			if in.memo {
				if was := m.Been(pc, pos, len(p.code), in.need, in.of...); was == rt.Fails {
					break
				} else if was == rt.Holds && in.yes {
					m.Stack = m.Stack[:base]
					m.Hold(noted)
					return pos, true
				}
			}
			m.Push(in.y, pos)
			pc, ok = in.x, true
		case opJmp:
			pc, ok = in.x, true
		case opMatch:
			m.Stack = m.Stack[:base]
			if in.yes {
				m.Hold(noted)
			}
			m.Leave(noted)
			return pos, true
		case opSave:
			m.Set(in.x, pos)
			pc, ok = pc+1, true
		case opCap:
			m.Group(in.x, in.y, pos)
			pc, ok = pc+1, true
		case opMoved:
			if ok = true; pos != m.Regs[in.x] {
				pc = in.y
			} else {
				pc++
			}
		case opLook:
			before := m.Mark()
			_, found := p.run(m, in.x, pos)
			if found && in.not {
				m.Undo(before)
			}
			pc, ok = in.y, found != in.not
		case opCut:
			var to int
			if to, ok = p.run(m, in.x, pos); ok {
				pc, pos = in.y, to
			}
		case opSame:
			pos, ok = m.Same(in.x, in.back, in.fold, pos)
			pc++
		case opAt:
			ok = m.At(in.x, pos)
			pc++
		}
		if p.ways != nil {
			p.way(at, ok)
		}
		if ok {
			continue
		}
		if len(m.Stack) == base || m.Slow() {
			m.Stack = m.Stack[:base]
			m.Undo(mark)
			m.Keep(noted)
			return 0, false
		}
		b := m.Pop()
		pc, pos = b.PC, b.Pos
	}
}

// way notes that the instruction at pc held or failed.
func (p *prog) way(pc int, held bool) {
	i := 0
	if held {
		i = 1
	}
	if !p.ways[pc][i] {
		p.ways[pc][i] = true
		p.newWays++
	}
}
