// Package rt runs lexers made from chroma's XML files: the loop of states
// and the state a rule's matcher works in.
package rt

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxSteps and StepsPerByte bound one match by default, where chroma allows
// 2 s: MaxSteps steps, and StepsPerByte more for each byte of the text, so
// that a long literal has the steps to reach its end.
const (
	MaxSteps     = 5_000_000
	StepsPerByte = 64
)

// newM gives an M for text whose matches take at most limit steps, or the
// default bound when limit is 0.
func newM(text string, limit int) *M {
	return &M{Text: text, Limit: matchLimit(text, limit)}
}

// matchLimit gives the steps a match in text may take: limit, or where that
// is 0 what MaxSteps and StepsPerByte say.
func matchLimit(text string, limit int) int {
	if limit == 0 {
		limit = int(min(MaxSteps+StepsPerByte*int64(len(text)), math.MaxInt))
	}
	return limit
}

// Branch is an untried way on: an instruction, a position and the length
// of the trail to go back to.
type Branch struct{ PC, Pos, Trail int }

type change struct{ reg, old int }

// M is what a matcher works on: the text, the position the rule starts
// at, and the registers of its groups and saves. The text is valid UTF-8,
// and positions are in bytes, each at the start of a character.
type M struct {
	Text  string
	Start int
	Regs  []int
	Stack []Branch
	trail []change
	steps int
	Limit int // steps a match may take, MaxSteps when 0
	slow  bool
	seen  [][]uint64 // a bitmap of positions for each split Seen noted
	noted []uint64   // the splits and positions Seen noted, in order
	// What Words.Ends works with.
	found []wordEnd
	walk  []wordAt
	ends  []int
}

// Reset readies m for a match of a rule with n registers at pos.
func (m *M) Reset(n, pos int) {
	m.Start, m.steps, m.slow = pos, 0, false
	m.Stack, m.trail = m.Stack[:0], m.trail[:0]
	if cap(m.Regs) < n {
		m.Regs = make([]int, n, 2*n)
	}
	m.Regs = m.Regs[:n]
	for i := copy(m.Regs, unset[:]); i < n; i++ {
		m.Regs[i] = -1
	}
}

// unset is a row of registers that are not set, which Reset copies.
var unset [64]int

func init() {
	for i := range unset {
		unset[i] = -1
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
	return m.steps >= MemoAfter && m.seenSlow(pc, pos)
}

func (m *M) seenSlow(pc, pos int) bool {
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

// Same matches the text of group n again at pos, leftwards if back. A
// group of k characters matches k characters, compared one by one.
func (m *M) Same(n int, back, fold bool, pos int) (int, bool) {
	from, to := m.Regs[2*n], m.Regs[2*n+1]
	if from < 0 {
		return pos, false
	}
	t, g := m.Text, m.Text[from:to]
	if !fold {
		k := len(g)
		if back {
			if pos-k < 0 || t[pos-k:pos] != g {
				return pos, false
			}
			return pos - k, true
		}
		if !strings.HasPrefix(t[pos:], g) {
			return pos, false
		}
		return pos + k, true
	}
	at := pos
	if back {
		for range utf8.RuneCountInString(g) {
			if at == 0 {
				return pos, false
			}
			_, size := utf8.DecodeLastRuneInString(t[:at])
			at -= size
		}
	}
	i := at
	for _, a := range g {
		if i >= len(t) {
			return pos, false
		}
		b, size := utf8.DecodeRuneInString(t[i:])
		if !sameFold(a, b) {
			return pos, false
		}
		i += size
	}
	if back {
		return at, true
	}
	return i, true
}

// sameFold says whether a and b are one character but for case, by Unicode's
// simple folding, as regexp2 does.
func sameFold(a, b rune) bool {
	if a == b {
		return true
	}
	for f := unicode.SimpleFold(a); f != a; f = unicode.SimpleFold(f) {
		if f == b {
			return true
		}
	}
	return false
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
	prev, _ := m.Before(pos)
	edge := IsWordChar(prev) != IsWordChar(m.Next(pos))
	return edge == (where == WordEdge)
}

// Next is the character at pos, or -1 past the end.
func (m *M) Next(pos int) rune {
	if pos < len(m.Text) && m.Text[pos] < utf8.RuneSelf {
		return rune(m.Text[pos])
	}
	return m.nextSlow(pos)
}

func (m *M) nextSlow(pos int) rune {
	if pos < len(m.Text) {
		r, _ := utf8.DecodeRuneInString(m.Text[pos:])
		return r
	}
	return -1
}

// Char is the character at pos and its length in bytes, or -1 and 0
// past the end.
func (m *M) Char(pos int) (rune, int) {
	if pos < len(m.Text) && m.Text[pos] < utf8.RuneSelf {
		return rune(m.Text[pos]), 1
	}
	return m.CharWide(pos)
}

// CharWide is Char where the character at pos is not ASCII.
func (m *M) CharWide(pos int) (rune, int) {
	if pos < len(m.Text) {
		return utf8.DecodeRuneInString(m.Text[pos:])
	}
	return -1, 0
}

// Skip gives the next b, an ASCII character, from pos, or the end of the
// text. Each character on the way counts as a step, as if the loop that
// takes them had tried each.
func (m *M) Skip(pos int, b byte) int {
	rest := m.Text[pos:]
	n := strings.IndexByte(rest, b)
	if n < 0 {
		n = len(rest)
	}
	m.steps += utf8.RuneCountInString(rest[:n])
	return pos + n
}

// Before is the character that ends at pos and its length in bytes, or
// -1 and 0 at the start.
func (m *M) Before(pos int) (rune, int) {
	if pos > 0 {
		if c := m.Text[pos-1]; c < utf8.RuneSelf {
			return rune(c), 1
		}
		return utf8.DecodeLastRuneInString(m.Text[:pos])
	}
	return -1, 0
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

// IsWordChar is regexp2's test for \w and \b. It is false for -1.
func IsWordChar(r rune) bool {
	if r < utf8.RuneSelf {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_'
	}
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
		return s.ASCII[(r>>6)&1]>>(r&63)&1 != 0
	}
	return s.HasWide(r)
}

// HasWide is Has for a character past ASCII, or -1.
func (s *Set) HasWide(r rune) bool { return r >= 0 && InRanges(r, s.Ranges) }

// HasByte reports whether the character that starts with byte c is in
// s, for a set without characters past ASCII.
func (s *Set) HasByte(c byte) bool {
	return c < utf8.RuneSelf && s.ASCII[c>>6]&(1<<(c&63)) != 0
}

// Lit reports whether the text at pos starts with s.
func (m *M) Lit(pos int, s string) bool { return strings.HasPrefix(m.Text[pos:], s) }
