package main

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/unixfile/reglex/rt"
)

// letters is a builder with n classes: a letter each from a on, with every
// other character in the last one.
func letters(n int) *automatonBuilder {
	b := &automatonBuilder{classes: n, ranges: []rune{128, 0x10ffff}, rclass: []int{n - 1}}
	for r := range b.ascii {
		b.ascii[r] = n - 1
		if c := r - 'a'; c >= 0 && c < n {
			b.ascii[r] = c
		}
	}
	return b
}

func (t *table) clone() *table {
	out := &table{slices.Clone(t.start), nil, slices.Clone(t.win), slices.Clone(t.named), slices.Clone(t.flags)}
	for _, row := range t.rows {
		out.rows = append(out.rows, slices.Clone(row))
	}
	return out
}

// run reads text from pos one character at a time and gives what Run and
// RunEnd are to give.
func (t *table) run(b *automatonBuilder, text string, pos int) (named, w, end int) {
	s := t.start[b.classes]
	if pos > 0 {
		s = t.start[b.ascii[text[pos-1]]]
	}
	named, end = -2, -1
	for {
		if t.named != nil && named == -2 {
			named = int(t.named[s])
		}
		if t.rows[s] == nil {
			break
		}
		c := b.classes
		if pos < len(text) {
			c = b.ascii[text[pos]]
		}
		s = t.rows[s][c]
		if t.flags != nil && t.flags[s]&rt.Accept != 0 {
			end = pos
		}
		pos++
	}
	w = int(t.win[s])
	if t.named == nil {
		named = w
	}
	if t.flags == nil || t.flags[s]&rt.Exact == 0 {
		end = -1
	}
	return named, w, end
}

// randomTable makes an automaton of random moves as the builders make
// them: the end of the text settles, and a state names a rule only where
// every way on settles on it.
func randomTable(r *rand.Rand, classes int, whole bool) *table {
	settled, reading := 2+r.IntN(5), 1+r.IntN(12)
	t := &table{}
	for range settled {
		w := r.IntN(4) - 1
		t.win = append(t.win, int16(w))
		t.rows = append(t.rows, nil)
		if whole {
			t.named = append(t.named, int16(w))
			f := uint8(r.IntN(2)) * rt.Accept
			if w >= 0 && r.IntN(3) > 0 {
				f |= rt.Exact
			}
			t.flags = append(t.flags, f)
		}
	}
	for range reading {
		// Few targets make states that move alike.
		var to []int
		for range 1 + r.IntN(3) {
			to = append(to, r.IntN(settled+reading))
		}
		var row []int
		for range classes {
			row = append(row, to[r.IntN(len(to))])
		}
		t.win = append(t.win, undecided)
		t.rows = append(t.rows, append(row, r.IntN(settled)))
		if whole {
			t.named = append(t.named, undecided)
			t.flags = append(t.flags, uint8(r.IntN(2))*rt.Accept)
		}
	}
	for range classes + 1 {
		t.start = append(t.start, r.IntN(settled+reading))
	}
	if !whole {
		return t
	}
	for s := range t.rows {
		seen := map[int]bool{s: true}
		wins := map[int16]bool{}
		for todo := []int{s}; len(todo) > 0; {
			at := todo[0]
			todo = todo[1:]
			if t.rows[at] == nil {
				wins[t.win[at]] = true
			}
			for _, n := range t.rows[at] {
				if !seen[n] {
					seen[n] = true
					todo = append(todo, n)
				}
			}
		}
		if len(wins) == 1 && r.IntN(2) == 0 {
			for w := range wins {
				t.named[s] = w
			}
		}
	}
	return t
}

// An automaton made small gives what the one it was made from gives, on
// random automata and texts.
func TestMinimizeKeepsWhatItGives(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	fewer, past := 0, 0
	for i := range 4000 {
		classes, whole := 1+r.IntN(5), i%4 > 0
		b, in := letters(classes), randomTable(r, classes, whole)
		d := in.clone().dfa(b)
		if len(d.Win) < len(in.win) {
			fewer++
		}
		if slices.ContainsFunc(d.Flags, func(f uint8) bool { return f&rt.Past != 0 }) {
			past++
		}
		for range 20 {
			text := make([]byte, r.IntN(9))
			for i := range text {
				text[i] = 'a' + byte(r.IntN(classes))
			}
			for pos := range len(text) + 1 {
				named, w, end := in.run(b, string(text), pos)
				if got := d.Run(string(text), pos); got != named {
					t.Fatalf("automaton %d, %q at %d: Run gives %d, want %d\n%+v", i, text, pos, got, named, in)
				}
				if !whole {
					continue
				}
				gw, gend, exact := d.RunEnd(string(text), pos)
				if !exact {
					gend = -1
				}
				if gw != w || gend != end {
					t.Fatalf("automaton %d, %q at %d: RunEnd gives %d %d, want %d %d\n%+v", i, text, pos, gw, gend, w, end, in)
				}
			}
		}
	}
	if fewer < 1000 || past < 100 {
		t.Errorf("only %d automata lost states and %d settle early", fewer, past)
	}
}

func TestSettleEarly(t *testing.T) {
	const u = undecided
	// State 0 reads one character of class 0 into state 1, from where
	// everything leads to state 2, which notes the end and settles.
	in := &table{
		start: []int{0, 0, 0},
		rows:  [][]int{{1, 3, 3}, {2, 2, 2}, nil, nil},
		win:   []int16{u, u, 0, -1},
		named: []int16{u, 0, 0, -1},
		flags: []uint8{0, 0, rt.Accept | rt.Exact, 0},
	}
	in.settleEarly()
	if in.rows[1] != nil || in.win[1] != 0 || in.flags[1] != rt.Exact|rt.Past {
		t.Errorf("state 1 has row %v, win %d, flags %d, want it settled on 0 past its character", in.rows[1], in.win[1], in.flags[1])
	}
	if in.rows[0] == nil {
		t.Error("the start settled, and no character led to it")
	}
	// A start keeps its row even where every class leads to one state.
	in = &table{start: []int{0, 0}, rows: [][]int{{1, 1}, nil}, win: []int16{u, 0}, named: []int16{0, 0}, flags: []uint8{0, rt.Accept | rt.Exact}}
	in.settleEarly()
	if in.rows[0] == nil {
		t.Error("a start with one way on settled")
	}
}

func TestDropEnds(t *testing.T) {
	const u = undecided
	// States 0 and 1 differ only in the end state 1 notes, and every way
	// on from it notes a later one.
	in := &table{
		start: []int{0, 0},
		rows:  [][]int{{1, 2}, {1, 2}, nil},
		win:   []int16{u, u, 0},
		named: []int16{0, 0, 0},
		flags: []uint8{0, rt.Accept, rt.Accept | rt.Exact},
	}
	in.dropEnds()
	if want := []uint8{0, 0, rt.Accept | rt.Exact}; !slices.Equal(in.flags, want) {
		t.Errorf("flags %v, want %v", in.flags, want)
	}
	if in.merge(); len(in.rows) != 2 {
		t.Errorf("%d states after merging, want 2", len(in.rows))
	}
	// The end state 1 notes is given where the text goes on with class 1.
	in = &table{
		start: []int{0, 0, 0},
		rows:  [][]int{{1, 2, 2}, {1, 2, 2}, nil},
		win:   []int16{u, u, 0},
		named: []int16{0, 0, 0},
		flags: []uint8{0, rt.Accept, rt.Exact},
	}
	in.dropEnds()
	if in.flags[1] != rt.Accept {
		t.Error("an end that is given was dropped")
	}
}

func TestClasses(t *testing.T) {
	const u = undecided
	// Classes 0 and 2 move alike and are followed alike, 1 moves like them
	// but starts elsewhere, 3 is the end of the text.
	in := &table{start: []int{0, 1, 0, 0}, rows: [][]int{{2, 2, 2, 3}, {3, 3, 3, 3}, nil, nil}, win: []int16{u, u, 0, -1}}
	if got, want := in.classes(), []int{0, 1, 0, 2}; !slices.Equal(got, want) {
		t.Errorf("classes %v, want %v", got, want)
	}
	if want := []int{0, 1, 0}; !slices.Equal(in.start, want) {
		t.Errorf("start %v, want %v", in.start, want)
	}
	if want := []int{2, 2, 3}; !slices.Equal(in.rows[0], want) {
		t.Errorf("row %v, want %v", in.rows[0], want)
	}
}
