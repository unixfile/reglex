package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
)

// TestSpans checks that the tokens made from Spans are chroma's on each
// lexer's samples, as they are and without their last newline, and that
// the spans' text is the text given where no lexer made one.
func TestSpans(t *testing.T) {
	pairs, _ := load()
	n, made := 0, 0
	for _, p := range pairs {
		l := p.lexer()
		for _, text := range p.texts {
			for _, text := range []string{text, text + "\r\n", text[:max(0, len(text)-1)]} {
				want, r, trouble := mineOf(l, text, 0)
				if trouble != "" || len(r.Slow) > 0 {
					continue
				}
				src, spans := l.Spans(text)
				var toks []chroma.Token
				for _, s := range spans {
					toks = append(toks, chroma.Token{Type: chroma.TokenType(s.Type), Value: src[s.Start:s.End]})
				}
				if !slices.Equal(merge(toks), want) {
					t.Errorf("%s: the spans of %d bytes differ from the tokens", p.file, len(text))
				}
				given := string([]rune(lf(text)))
				if !strings.HasPrefix(src, given) {
					t.Errorf("%s: the source of the spans does not start with the text", p.file)
				}
				n++
				if len(src) > len(given) {
					made++
				}
			}
		}
	}
	t.Logf("%d texts, %d with text a lexer made", n, made)
}
