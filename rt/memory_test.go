package rt

import (
	"math/rand"
	"strings"
	"testing"
)

// TestComes asks for the texts of groups, short and long, at places of a random
// text in any order, and compares each answer with a plain search.
func TestComes(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	needs := []*Need{
		{Group: 1},
		{Group: 1, Stop: [2]uint64{1 << '\n'}},
		{Group: 1, Stop: [2]uint64{0, 1 << ('b' - 64)}},
		{Group: 1, Pre: "b", Stop: [2]uint64{1 << '\n'}},
		{Group: 1, Pre: "b", Post: "a"},
	}
	yes, no := 0, 0
	for range 300 {
		var b strings.Builder
		for b.Len() < 600 {
			b.WriteString(strings.Repeat("a", rnd.Intn(150)))
			b.WriteString([]string{"b", "\n", "b\n", "é"}[rnd.Intn(4)])
		}
		text := b.String()
		m := &M{Text: text, Regs: make([]int, 4)}
		from, to := 0, 0
		for range 300 {
			need := needs[rnd.Intn(len(needs))]
			if rnd.Intn(3) == 0 {
				from = rnd.Intn(len(text))
				to = from + rnd.Intn(min(150, len(text)-from)+1)
			} else if to > from {
				to--
			}
			m.Regs[2], m.Regs[3] = from, to
			pos := to + rnd.Intn(len(text)-to+1)
			end := len(text)
			for i := pos; i < len(text) && end == len(text); i++ {
				if c := text[i]; c < 128 && need.Stop[c>>6]>>(c&63)&1 != 0 {
					end = i
				}
			}
			whole, want := need.Pre+text[from:to]+need.Post, false
			for i := pos; i <= end && !want; i++ {
				want = strings.HasPrefix(text[i:], whole)
			}
			if got := m.comes(need, pos); got != want {
				t.Fatalf("%q from %d to %d with %+v at %d: %v", text, from, to, *need, pos, got)
			}
			if want {
				yes++
			} else {
				no++
			}
		}
	}
	if yes < 1000 || no < 1000 {
		t.Errorf("%d come and %d do not", yes, no)
	}
}

// TestNotesWait takes a match on through a long text, three steps to a byte. It
// notes no split as long as it goes on, and does once it goes over the same
// text again.
func TestNotesWait(t *testing.T) {
	m := &M{Text: strings.Repeat("a", 100_000)}
	ru := &Rule{Regs: 2}
	m.begin(ru, 0)
	goOver := func() (noted int) {
		for pos := range len(m.Text) {
			for pc := range 3 {
				if m.Step() && m.Spent() {
					t.Fatalf("out of steps at %d", pos)
				}
				m.Been(pc, pos, 3, nil)
			}
		}
		return len(m.noted)
	}
	if n := goOver(); n > 0 || m.size > 0 {
		t.Errorf("%d splits noted on the way through", n)
	}
	for range 8 {
		goOver()
	}
	if len(m.noted) == 0 {
		t.Error("no split noted after eight more times")
	}
	// A match that fails after so many steps has the next one note at once.
	m.Keep(0)
	m.judge(false)
	m.begin(ru, 1)
	if m.after != 0 {
		t.Errorf("the next match notes after %d steps", m.after)
	}
}
