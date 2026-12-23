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
	n, groups := 0, 0
	// With no room in the sink, the code stops after one match it gives
	// itself, so each position is asked by itself.
	g := &rt.Sink{}
	for _, p := range pairs {
		g.Lexer, g.Run = p.gen, &rt.Run{}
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
					ru := &rt.Rule{}
					var m *rt.M
					if want >= 0 {
						ru = p.gen.States[state][want]
					}
					if want >= 0 && d.Grouped != nil && d.Grouped[want] {
						m = &rt.M{Text: text}
						m.Reset(ru.Regs, pos)
						if !ru.Match(m, pos) {
							t.Errorf("%s %s at %d: rule %d does not match", p.file, state, pos, want)
							continue
						}
						wantEnd = m.Regs[1]
					}
					if at > pos || m != nil && wantEnd > pos { // a match whose tokens the code gave
						if at > pos {
							w, end = want, at
						}
						stays := len(ru.Moves) == 0 || ru.Moves[0].Pop == 0 && ru.Moves[0].Check
						var give []rt.Span
						if e := ru.Emit; m != nil && ru.Tokens != nil {
							give = ru.Tokens(p.gen, &rt.Run{}, e, nil, text, m.Regs)
							groups++
						} else if e != nil && e.Type != chroma.Ignore {
							give = []rt.Span{{Type: int32(e.Type), Start: int32(pos), End: int32(wantEnd)}}
						}
						if stays != (at > pos) || !slices.Equal(g.Out, give) {
							t.Errorf("%s %s at %d: code gives %v for rule %d, want %v", p.file, state, pos, g.Out, want, give)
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
	t.Logf("%d automata as Go, %d matches of rules with groups", n, groups)
}
