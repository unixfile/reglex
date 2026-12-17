package main

import (
	"unicode"

	"github.com/dlclark/regexp2/v2/syntax"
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
)

const (
	atLineStart = iota
	atLineEnd
	atTextStart
	atTextEnd
	atLastLineEnd
	atRuleStart
	atWordEdge
	atNoWordEdge
)

type inst struct {
	op   op
	x, y int
	back bool // char and same: move left
	not  bool // look: the body must fail
	fold bool // same: ignore case
	class
}

// class is a set of characters: ch, all but ch, or a set of regexp2's.
type class struct {
	ch    rune
	other bool
	set   *syntax.CharSet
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
}

type branch struct{ pc, pos, trail int }
type change struct{ reg, old int }

type machine struct {
	*prog
	text  []rune
	start int
	regs  []int
	stack []branch
	trail []change
	steps int
	limit int // steps allowed, maxSteps when 0
}

// maxSteps bounds one match by default, where chroma allows 2 s. A match
// that reaches the bound fails, and over reports it.
const maxSteps = 5_000_000

func (m *machine) over() bool {
	if m.limit == 0 {
		return m.steps > maxSteps
	}
	return m.steps > m.limit
}

// match runs p on text at pos and returns the groups' registers, or nil.
func (m *machine) match(p *prog, text []rune, pos int) []int {
	m.prog, m.text, m.start, m.steps = p, text, pos, 0
	m.stack, m.trail = m.stack[:0], m.trail[:0]
	m.regs = m.regs[:0]
	for range p.regs {
		m.regs = append(m.regs, -1)
	}
	if _, ok := m.run(0, pos); !ok {
		return nil
	}
	return m.regs[:2*p.groups]
}

func (m *machine) set(reg, v int) {
	m.trail = append(m.trail, change{reg, m.regs[reg]})
	m.regs[reg] = v
}

func (m *machine) undo(to int) {
	for i := len(m.trail) - 1; i >= to; i-- {
		m.regs[m.trail[i].reg] = m.trail[i].old
	}
	m.trail = m.trail[:to]
}

func (m *machine) run(pc, pos int) (int, bool) {
	base, mark := len(m.stack), len(m.trail)
	for {
		m.steps++
		if m.over() {
			return 0, false
		}
		in := &m.code[pc]
		ok := false
		switch in.op {
		case opChar:
			if in.back {
				if ok = pos > 0 && in.has(m.text[pos-1]); ok {
					pos--
				}
			} else if ok = pos < len(m.text) && in.has(m.text[pos]); ok {
				pos++
			}
			pc++
		case opSplit:
			m.stack = append(m.stack, branch{in.y, pos, len(m.trail)})
			pc, ok = in.x, true
		case opJmp:
			pc, ok = in.x, true
		case opMatch:
			m.stack = m.stack[:base]
			return pos, true
		case opSave:
			m.set(in.x, pos)
			pc, ok = pc+1, true
		case opCap:
			from := m.regs[in.y]
			m.set(2*in.x, min(from, pos))
			m.set(2*in.x+1, max(from, pos))
			pc, ok = pc+1, true
		case opMoved:
			if ok = true; pos != m.regs[in.x] {
				pc = in.y
			} else {
				pc++
			}
		case opLook:
			before := len(m.trail)
			_, found := m.run(in.x, pos)
			if found && in.not {
				m.undo(before)
			}
			pc, ok = in.y, found != in.not
		case opCut:
			var to int
			if to, ok = m.run(in.x, pos); ok {
				pc, pos = in.y, to
			}
		case opSame:
			pos, ok = m.same(in, pos)
			pc++
		case opAt:
			ok = m.at(in.x, pos)
			pc++
		}
		if ok {
			continue
		}
		if len(m.stack) == base || m.over() {
			m.stack = m.stack[:base]
			m.undo(mark)
			return 0, false
		}
		b := m.stack[len(m.stack)-1]
		m.stack = m.stack[:len(m.stack)-1]
		m.undo(b.trail)
		pc, pos = b.pc, b.pos
	}
}

func (m *machine) same(in *inst, pos int) (int, bool) {
	from, to := m.regs[2*in.x], m.regs[2*in.x+1]
	if from < 0 {
		return pos, false
	}
	n := to - from
	at, next := pos, pos+n
	if in.back {
		at, next = pos-n, pos-n
	}
	if at < 0 || at+n > len(m.text) {
		return pos, false
	}
	for i := range n {
		a, b := m.text[from+i], m.text[at+i]
		if a != b && !(in.fold && unicode.ToLower(a) == unicode.ToLower(b)) {
			return pos, false
		}
	}
	return next, true
}

func (m *machine) at(where, pos int) bool {
	t := m.text
	switch where {
	case atLineStart:
		return pos == 0 || t[pos-1] == '\n'
	case atLineEnd:
		return pos == len(t) || t[pos] == '\n'
	case atTextStart:
		return pos == 0
	case atTextEnd:
		return pos == len(t)
	case atLastLineEnd:
		return pos == len(t) || pos == len(t)-1 && t[pos] == '\n'
	case atRuleStart:
		return pos == m.start
	}
	edge := (pos > 0 && syntax.IsWordChar(t[pos-1])) != (pos < len(t) && syntax.IsWordChar(t[pos]))
	return edge == (where == atWordEdge)
}
