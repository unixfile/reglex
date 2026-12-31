package rt

import (
	"sync"
	"unicode/utf8"
)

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
	// Named, when not nil, is the rule Run gives at a state: the first
	// that may match once one rule's threads are left, or -2 while it
	// reads on. An automaton with Named follows the matches of some rules
	// past that point, and Win settles where RunEnd stops.
	Named []int16
	// Flags holds Accept, Exact and Past for each state, when Named is not
	// nil.
	Flags []uint8
	// Saves and Late, for reglex alone, hold the slots of groups that are
	// set to the position on the way into a state, and past the character
	// that led there.
	Saves, Late [][]int
	// Grouped, when not nil, marks the rules whose groups' tokens Code gives
	// itself, and those that end in a look where Code alone knows the end.
	Grouped []bool
	// Row s is the template that starts at Dense[Tmpl[s]], a state for each
	// class. Where the template holds listed, the row has the class among
	// Keys[Off[s]:Off[s+1]] and its state in Next. Rows share templates.
	Off   []uint32
	Keys  []uint16
	Next  []uint16
	Tmpl  []int32
	Dense []uint16

	// Code, when not nil, is the automaton written as Go. It gives what
	// RunEnd gives at a position at, and what Run gives when Named is nil.
	// at is pos, or past matches from pos on that give a token or none and
	// leave the stack: it adds their tokens to g itself, up to g's bounds,
	// where it gives -1.
	Code func(d *DFA, t string, pos int, g *Sink) (w, end, at int)

	templates map[string]int32 // while rows are added

	loopOnce sync.Once
	loops    []*[2]uint64 // the ASCII bytes after which each state stays, or nil

	// lazy, when not nil, takes the place of all above but Named, which is
	// not nil then.
	lazy *lazyDFA
}

// Sink is where an automaton as code puts the tokens it can give itself,
// until the position Limit or Batch tokens. A run of matches of one
// character goes on to End.
type Sink struct {
	Out               []Span
	Limit, Batch, End int
	// Lexer and Run are those the state's rules call other lexers with.
	Lexer *Lexer
	Run   *Run
	state *cstate
	// m counts what the automata read in vain, by the number at of the state,
	// of states.
	m          *M
	at, states int
}

// Emit adds the spans that e, an emitter of one group, gives for t from
// from to to.
func (g *Sink) Emit(e *Emitter, t string, from, to int) {
	g.Out = g.Lexer.emit(g.Run, g.Out, e, t, []int{from, to})
}

// More gives where the run of rule i of the state that ends at pos so far
// ends.
func (g *Sink) More(i int, t string, pos int) int {
	if g.state == nil {
		return pos
	}
	return g.state.run(i, t, pos, g.End, g)
}

// runEnd is RunEnd as Code is called.
func (d *DFA) runEnd(t string, pos int, g *Sink) (w, end, at int) {
	w, end, far := d.runFar(t, pos)
	if far-max(end, pos) > FarAhead {
		g.Waste(far - max(end, pos))
	}
	return w, end, pos
}

// Waste notes that the state's automaton read n characters past what it
// matched. Where it is to be left for that, its code hands the loop what it
// has, since the bounds of g then hold no more tokens.
func (g *Sink) Waste(n int) {
	if g.m != nil && g.m.waste(g.states, g.at, n) {
		g.Batch = 0
	}
}

// The flags of a state.
const (
	// Accept: a match ends at the position before the character that led
	// to the state.
	Accept = 1 << iota
	// Exact: the state settles on a rule whose match ends where the last
	// state with Accept says.
	Exact
	// Past: the state settles, and the match ends past the character that
	// led to it.
	Past
)

// listed stands in a template for a class whose state the row lists.
const listed = 0xffff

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
			tmpl[c] = listed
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

// ClassSlow gives the class of the character at pos and its length, for
// the end of the text and characters past ASCII.
func (d *DFA) ClassSlow(t string, pos int) (uint16, int) { return d.classSlow(t, pos) }

// ClassBefore gives the class of the character before pos, for one past
// ASCII.
func (d *DFA) ClassBefore(t string, pos int) uint16 {
	r, _ := utf8.DecodeLastRuneInString(t[:pos])
	return d.classOf(r)
}

// Step gives the state after s on class c.
func (d *DFA) Step(s int, c uint16) int { return int(d.step(uint16(s), c)) }

func (d *DFA) step(s, c uint16) uint16 {
	n := d.Dense[int(d.Tmpl[s])+int(c)]
	if n != listed {
		return n
	}
	i := d.Off[s]
	for d.Keys[i] != c {
		i++
	}
	return d.Next[i]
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
	w, _ := d.name(t, pos)
	return w
}

// run is Run for the loop: g notes what it reads far ahead.
func (d *DFA) run(t string, pos int, g *Sink) int {
	w, far := d.name(t, pos)
	if far-pos > FarAhead {
		g.Waste(far - pos)
	}
	return w
}

// name is Run, and gives how far it read.
func (d *DFA) name(t string, pos int) (w, far int) {
	win := d.Win
	if d.Named != nil {
		if d.lazy != nil {
			w, _, far := d.lazy.runEnd(t, pos)
			return w, far
		}
		win = d.Named
	}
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
		if w := win[s]; w != -2 {
			return int(w), pos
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
		s = d.step(s, c)
	}
}

// RunEnd gives the rule Win settles on from pos, as Run does, or -1. When
// end is not -1, the rule matches from pos to end.
func (d *DFA) RunEnd(t string, pos int) (w, end int) {
	w, end, _ = d.runFar(t, pos)
	return w, end
}

// runFar is RunEnd, and gives how far it read.
func (d *DFA) runFar(t string, pos int) (w, end, far int) {
	if d.lazy != nil {
		return d.lazy.runEnd(t, pos)
	}
	d.loopOnce.Do(d.findLoops)
	s := d.Start[len(d.Start)-1]
	if pos > 0 {
		if c := t[pos-1]; c < utf8.RuneSelf {
			s = d.Start[d.ASCII[c]]
		} else {
			r, _ := utf8.DecodeLastRuneInString(t[:pos])
			s = d.Start[d.classOf(r)]
		}
	}
	end = -1
	for {
		if w := d.Win[s]; w != -2 {
			switch f := d.Flags[s]; {
			case f&Exact == 0:
				end = -1
			case f&Past != 0:
				end = pos
			}
			return int(w), end, pos
		}
		if l := d.loops[s]; l != nil {
			// Stay in s over a run of its bytes, as a matcher's loop does.
			from := pos
			for pos < len(t) && t[pos] < utf8.RuneSelf && l[t[pos]>>6]>>(t[pos]&63)&1 != 0 {
				pos++
			}
			if pos > from && d.Flags[s]&Accept != 0 {
				end = pos - 1
			}
		}
		var c uint16
		n := 1
		if pos < len(t) && t[pos] < utf8.RuneSelf {
			c = d.ASCII[t[pos]]
		} else {
			c, n = d.classSlow(t, pos)
		}
		s = d.step(s, c)
		if d.Flags[s]&Accept != 0 {
			end = pos
		}
		pos += n
	}
}

// findLoops notes, for each state that reads on, the ASCII bytes after
// which it is in the same state.
func (d *DFA) findLoops() {
	d.loops = make([]*[2]uint64, len(d.Win))
	for s := range d.Win {
		if d.Win[s] != -2 {
			continue
		}
		var l [2]uint64
		for c := range 128 {
			if int(d.step(uint16(s), d.ASCII[c])) == s {
				l[c>>6] |= 1 << (c & 63)
			}
		}
		if l != [2]uint64{} {
			d.loops[s] = &l
		}
	}
}
