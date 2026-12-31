package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// Tokenise, which hands tokens over in batches as it lexes, gives the
// tokens of Tokens, all of them or as many as its caller takes.
func TestTokenise(t *testing.T) {
	pairs, _ := load()
	long := 0
	for _, p := range pairs {
		if p.texts == nil {
			continue
		}
		l := p.lexer()
		text := strings.Join(p.texts, "\n")
		want := l.Tokens(&rt.Run{}, lf(text), false)
		it, err := l.Tokenise(text)
		if err != nil {
			t.Fatal(err)
		}
		got := slices.Collect(it)
		if !slices.Equal(got, want) {
			t.Errorf("%s: Tokenise gives %d tokens, Tokens %d", p.file, len(got), len(want))
			continue
		}
		if len(want) <= 2*600 {
			continue
		}
		long++
		var some []chroma.Token
		for tok := range it {
			if some = append(some, tok); len(some) == 600 {
				break
			}
		}
		if !slices.Equal(some, want[:600]) {
			t.Errorf("%s: the first 600 tokens differ when the caller stops", p.file)
		}
	}
	if long == 0 {
		t.Error("no text has enough tokens to stop early")
	}
	t.Logf("%d languages stop early", long)
}

// Bad UTF-8 grows to three bytes for each of its own, so a text under the
// limit may pass it. Tokenise says so before it gives any token, and Spans
// before it copies the text.
func TestTokeniseTooLong(t *testing.T) {
	pairs, _ := load()
	l := pairs[0].lexer()
	text := strings.Repeat("\xff", rt.MaxText/3+1)
	if _, err := l.Tokenise(text); err == nil {
		t.Errorf("no error for %d bytes of bad UTF-8", len(text))
	}
	if _, _, err := l.Spans(text); err == nil {
		t.Errorf("no error from Spans for %d bytes of bad UTF-8", len(text))
	}
	if _, err := l.Tokenise(text[:rt.MaxText/3]); err != nil {
		t.Error(err)
	}
}
