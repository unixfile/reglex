package rt

import "math"

// Search is a pattern to look for in a text.
type Search struct {
	Prog  *Prog
	Regs  int  // the registers Prog works with
	First *Set // every character a match can start with, or nil when not known
}

// In reports whether the pattern matches anywhere in text.
func (s *Search) In(text string) bool {
	m, startOnly := newM(text, math.MaxInt), s.startOnly()
	for pos := 0; ; {
		c, n := m.Char(pos)
		if s.First == nil || s.First.Has(c) {
			m.Reset(s.Regs, pos)
			if s.Prog.Match(m, pos) {
				return true
			}
		}
		if pos == len(text) || startOnly {
			return false
		}
		pos += n
	}
}

// startOnly reports whether the pattern matches at the start of a text alone.
func (s *Search) startOnly() bool {
	in := &s.Prog.Code[0]
	for i := 0; in.Op == OpSave && i+1 < len(s.Prog.Code); {
		i++
		in = &s.Prog.Code[i]
	}
	return in.Op == OpAt && in.X == TextStart
}
