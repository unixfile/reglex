package rt

import "unicode/utf8"

// DFA is the automaton of a state, which reglex builds: from a position
// it reads the text and gives the first of the state's rules that may
// match there, or -1 when none can. Characters fall into classes, End is
// the class of the end of the text, and a state is a row of the next
// state for each class: the row's default, except for its listed
// classes.
type DFA struct {
	ASCII      [128]uint16
	Ranges     []rune   // sorted pairs of first and last past ASCII
	RangeClass []uint16 // the class of each pair
	Other      uint16   // the class of a character in no pair
	End        uint16
	// Start is the state to begin in, by the class of the character
	// before the position, and last for none.
	Start []uint16
	// Win is the rule a state settles on, -1 for none, or -2 while it
	// reads on.
	Win []int16
	// Row s lists classes Keys[Off[s]:Off[s+1]] with their states in
	// Next, and for the other classes it is the template that starts at
	// Dense[Tmpl[s]]. Rows share templates.
	Off   []uint32
	Keys  []uint16
	Next  []uint16
	Tmpl  []int32
	Dense []uint16

	templates map[string]int32 // while rows are added
}

// maxKeys is the most classes a row lists before it is a template of its
// own.
const maxKeys = 8

// AddRow adds the row of the next state, next[c] for each class c, for
// the state after those already added. Where settled[c] holds, next[c] is
// a state that reads no further. A settled state has no row: next is nil.
func (d *DFA) AddRow(next []uint16, settled []bool) {
	if len(d.Off) == 0 {
		d.Off = append(d.Off, 0)
		d.templates = map[string]int32{}
	}
	if next == nil {
		d.Tmpl = append(d.Tmpl, 0)
		d.Off = append(d.Off, uint32(len(d.Keys)))
		return
	}
	// The template holds the states that read no further, and the row
	// lists the rest, unless they are too many.
	tmpl := make([]uint16, len(next))
	var keys []int
	for c, n := range next {
		if settled[c] {
			tmpl[c] = n
		} else {
			keys = append(keys, c)
		}
	}
	if len(keys) > maxKeys {
		copy(tmpl, next)
		keys = nil
	}
	b := make([]byte, 2*len(tmpl))
	for i, n := range tmpl {
		b[2*i], b[2*i+1] = byte(n), byte(n>>8)
	}
	at, ok := d.templates[string(b)]
	if !ok {
		at = int32(len(d.Dense))
		d.templates[string(b)] = at
		d.Dense = append(d.Dense, tmpl...)
	}
	d.Tmpl = append(d.Tmpl, at)
	for _, c := range keys {
		d.Keys = append(d.Keys, uint16(c))
		d.Next = append(d.Next, next[c])
	}
	d.Off = append(d.Off, uint32(len(d.Keys)))
}

// Done drops what AddRow kept for itself.
func (d *DFA) Done() { d.templates = nil }

// class gives the class of the character at pos and its length.
func (d *DFA) class(t string, pos int) (uint16, int) {
	if pos < len(t) && t[pos] < utf8.RuneSelf {
		return d.ASCII[t[pos]], 1
	}
	return d.classSlow(t, pos)
}

func (d *DFA) classSlow(t string, pos int) (uint16, int) {
	if pos >= len(t) {
		return d.End, 0
	}
	r, n := utf8.DecodeRuneInString(t[pos:])
	return d.classOf(r), n
}

func (d *DFA) classOf(r rune) uint16 {
	if r < utf8.RuneSelf {
		if r < 0 {
			return d.End
		}
		return d.ASCII[r]
	}
	lo, hi := 0, len(d.Ranges)/2
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if d.Ranges[2*mid] <= r {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo > 0 && r <= d.Ranges[2*lo-1] {
		return d.RangeClass[lo-1]
	}
	return d.Other
}

// Run gives the first rule that may match in t at pos, or -1.
func (d *DFA) Run(t string, pos int) int {
	s := d.Start[len(d.Start)-1]
	if pos > 0 {
		if c := t[pos-1]; c < utf8.RuneSelf {
			s = d.Start[d.ASCII[c]]
		} else {
			r, _ := utf8.DecodeLastRuneInString(t[:pos])
			s = d.Start[d.classOf(r)]
		}
	}
	for {
		if w := d.Win[s]; w != -2 {
			return int(w)
		}
		var c uint16
		if pos < len(t) && t[pos] < utf8.RuneSelf {
			c = d.ASCII[t[pos]]
			pos++
		} else {
			var n int
			c, n = d.classSlow(t, pos)
			pos += n
		}
		next := d.Dense[int(d.Tmpl[s])+int(c)]
		for i, end := d.Off[s], d.Off[s+1]; i < end; i++ {
			if d.Keys[i] == c {
				next = d.Next[i]
				break
			}
		}
		s = next
	}
}
