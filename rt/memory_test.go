package rt

import (
	"strings"
	"testing"
)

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
