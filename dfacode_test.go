//go:build gen

package main

import "testing"

// TestDFACode checks that each automaton written as Go gives what its
// tables give, at every position of the lexer's samples.
func TestDFACode(t *testing.T) {
	pairs, _ := load()
	n := 0
	for _, p := range pairs {
		for state, d := range p.gen.Automata {
			if d.Code == nil {
				continue
			}
			n++
			for _, text := range p.texts {
				for pos := 0; pos <= len(text); pos++ {
					w, end, exact := d.Code(d, text, pos)
					want, wantEnd, wantExact := -1, -1, false
					if d.Named != nil {
						want, wantEnd, wantExact = d.RunEnd(text, pos)
					} else {
						want = d.Run(text, pos)
					}
					if w != want || end != wantEnd || exact != wantExact {
						t.Errorf("%s %s at %d: code gives %d %d %v, tables %d %d %v", p.file, state, pos, w, end, exact, want, wantEnd, wantExact)
						break
					}
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no automaton is written as Go")
	}
	t.Logf("%d automata as Go", n)
}
