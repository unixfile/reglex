// Package rt runs lexers made from chroma's XML files: the loop of states
// and the state a rule's matcher works in.
package rt

import "unicode"

// MaxSteps bounds one match by default, where chroma allows 2 s.
const MaxSteps = 5_000_000

// Branch is an untried way on: an instruction, a position and the length
// of the trail to go back to.
type Branch struct{ PC, Pos, Trail int }

type change struct{ reg, old int }

// M is what a matcher works on: the text, the position the rule starts
// at, and the registers of its groups and saves.
type M struct {
	Text  []rune
	Start int
	Regs  []int
	Stack []Branch
	trail []change
	steps int
	Limit int // steps a match may take, MaxSteps when 0
	slow  bool
	seen  [][]uint64 // a bitmap of positions for each split Seen noted
	noted []uint64   // the splits and positions Seen noted, in order
}

// Reset readies m for a match of a rule with n registers at pos.
func (m *M) Reset(n, pos int) {
	m.Start, m.steps, m.slow = pos, 0, false
	m.Stack, m.trail = m.Stack[:0], m.trail[:0]
	m.Regs = m.Regs[:0]
	for range n {
		m.Regs = append(m.Regs, -1)
	}
}

// Slow reports whether the last match ran out of steps.
func (m *M) Slow() bool { return m.slow }

// SetSlow marks the last match as one that ran out of steps.
func (m *M) SetSlow() { m.slow = true }

// Tick counts a step and reports whether the match ran out of them.
func (m *M) Tick() bool {
	m.steps++
	limit := m.Limit
	if limit == 0 {
		limit = MaxSteps
	}
	if m.steps > limit {
		m.slow = true
	}
	return m.slow
}

// MemoAfter is the steps a match takes before Seen keeps count. A match
// that ends sooner pays nothing for it.
const MemoAfter = 10_000

// Enter starts a run of a matcher's instructions: the match, or the body
// of a look or a cut. Leave with its result ends the run and forgets what
// Seen noted in it. A body runs once at a time, so the splits Seen notes
// belong to one run.
func (m *M) Enter() int { return len(m.noted) }

// Leave ends the run that Enter gave mark.
func (m *M) Leave(mark int) {
	if len(m.noted) == mark {
		return
	}
	for _, k := range m.noted[mark:] {
		pc, pos := k>>32, uint32(k)
		m.seen[pc][pos>>6] &^= 1 << (pos & 63)
	}
	m.noted = m.noted[:mark]
}

// Seen reports whether the run has come to the split at pc at pos before,
// once the match has taken MemoAfter steps, and notes it.
func (m *M) Seen(pc, pos int) bool {
	if m.steps < MemoAfter {
		return false
	}
	for len(m.seen) <= pc {
		m.seen = append(m.seen, nil)
	}
	if len(m.seen[pc])*64 <= len(m.Text) {
		m.seen[pc] = make([]uint64, len(m.Text)/64+1)
	}
	w, bit := &m.seen[pc][pos>>6], uint64(1)<<(pos&63)
	if *w&bit != 0 {
		return true
	}
	*w |= bit
	m.noted = append(m.noted, uint64(pc)<<32|uint64(pos))
	return false
}

// Push notes a way on to try if the current one fails.
func (m *M) Push(pc, pos int) {
	m.Stack = append(m.Stack, Branch{pc, pos, len(m.trail)})
}

// Pop takes the last way on and undoes what was set since it was noted.
func (m *M) Pop() Branch {
	b := m.Stack[len(m.Stack)-1]
	m.Stack = m.Stack[:len(m.Stack)-1]
	m.Undo(b.Trail)
	return b
}

// Mark is the length of the trail, for Undo.
func (m *M) Mark() int { return len(m.trail) }

// Set sets a register, so that Undo can put it back.
func (m *M) Set(reg, v int) {
	m.trail = append(m.trail, change{reg, m.Regs[reg]})
	m.Regs[reg] = v
}

// Group sets group n to run from register from to pos.
func (m *M) Group(n, from, pos int) {
	f := m.Regs[from]
	m.Set(2*n, min(f, pos))
	m.Set(2*n+1, max(f, pos))
}

// Undo puts back the registers set since the trail had length to.
func (m *M) Undo(to int) {
	for i := len(m.trail) - 1; i >= to; i-- {
		m.Regs[m.trail[i].reg] = m.trail[i].old
	}
	m.trail = m.trail[:to]
}

// Same matches the text of group n again at pos, leftwards if back.
func (m *M) Same(n int, back, fold bool, pos int) (int, bool) {
	from, to := m.Regs[2*n], m.Regs[2*n+1]
	if from < 0 {
		return pos, false
	}
	k := to - from
	at, next := pos, pos+k
	if back {
		at, next = pos-k, pos-k
	}
	if at < 0 || at+k > len(m.Text) {
		return pos, false
	}
	for i := range k {
		a, b := m.Text[from+i], m.Text[at+i]
		if a != b && !(fold && unicode.ToLower(a) == unicode.ToLower(b)) {
			return pos, false
		}
	}
	return next, true
}

// Places for At.
const (
	LineStart = iota
	LineEnd
	TextStart
	TextEnd
	LastLineEnd
	RuleStart
	WordEdge
	NoWordEdge
)

// At reports whether pos is at the place where.
func (m *M) At(where, pos int) bool {
	t := m.Text
	switch where {
	case LineStart:
		return pos == 0 || t[pos-1] == '\n'
	case LineEnd:
		return pos == len(t) || t[pos] == '\n'
	case TextStart:
		return pos == 0
	case TextEnd:
		return pos == len(t)
	case LastLineEnd:
		return pos == len(t) || pos == len(t)-1 && t[pos] == '\n'
	case RuleStart:
		return pos == m.Start
	}
	edge := (pos > 0 && IsWordChar(t[pos-1])) != (pos < len(t) && IsWordChar(t[pos]))
	return edge == (where == WordEdge)
}

// Next is the character at pos, or -1 past the end.
func (m *M) Next(pos int) rune {
	if pos < len(m.Text) {
		return m.Text[pos]
	}
	return -1
}

// InRanges reports whether r lies in one of the ranges, given as sorted
// pairs of first and last.
func InRanges(r rune, ranges []rune) bool {
	lo, hi := 0, len(ranges)/2
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if ranges[2*mid] <= r {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo > 0 && r <= ranges[2*lo-1]
}

// IsWordChar is regexp2's test for \w and \b.
func IsWordChar(r rune) bool {
	return unicode.In(r, unicode.L, unicode.Mn, unicode.Nd, unicode.Pc) || r == '\u200D' || r == '\u200C'
}

// Set is a set of characters: a bitmap of ASCII and sorted pairs of first
// and last for the rest.
type Set struct {
	ASCII  [2]uint64
	Ranges []rune
}

// Has reports whether r is in s. It is false for -1, past the end.
func (s *Set) Has(r rune) bool {
	if uint32(r) < 128 {
		return s.ASCII[r>>6]&(1<<(r&63)) != 0
	}
	return r >= 0 && InRanges(r, s.Ranges)
}

// Lit reports whether the text at pos starts with s.
func (m *M) Lit(pos int, s string) bool {
	t := m.Text
	for _, r := range s {
		if pos >= len(t) || t[pos] != r {
			return false
		}
		pos++
	}
	return true
}
