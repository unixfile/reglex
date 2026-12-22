//go:build gen

package main

import (
	"slices"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// TestDFACode checks that each automaton written as Go gives what its
// tables give, at every position of the lexer's samples.
func TestDFACode(t *testing.T) {
	pairs, _ := load()
	n := 0
	// With no room in the sink, the code stops after one match it gives
	// itself, so each position is asked by itself.
	g := &rt.Sink{}
	for _, p := range pairs {
		for state, d := range p.gen.Automata {
			if d.Code == nil {
				continue
			}
			n++
			for _, text := range p.texts {
				for pos := 0; pos <= len(text); pos++ {
					g.Out = g.Out[:0]
					w, end, at := d.Code(d, text, pos, g)
					want, wantEnd := -1, -1
					if d.Named != nil {
						want, wantEnd = d.RunEnd(text, pos)
					} else {
						want = d.Run(text, pos)
					}
					if at > pos { // a match whose token the code gave
						w, end = want, at
						ru := p.gen.States[state][want]
						var give []chroma.Token
						if e := ru.Emit; e != nil && e.Type != chroma.Ignore {
							give = []chroma.Token{{Type: e.Type, Value: text[pos:at]}}
						}
						if len(ru.Moves) > 0 && !ru.Moves[0].Check || !slices.Equal(g.Out, give) {
							t.Errorf("%s %s at %d: code gives %v for rule %d", p.file, state, pos, g.Out, want)
						}
					}
					if w != want || end != wantEnd {
						t.Errorf("%s %s at %d: code gives %d %d, tables %d %d", p.file, state, pos, w, end, want, wantEnd)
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
