package main

import (
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/rt"
)

// TestSpans checks that the tokens made from Spans are chroma's on each
// lexer's samples, as they are and without their last newline, and that
// the spans' text is the text given where no lexer made one. It checks too
// that SpansAppend gives the same spans in a list used before, and after
// those a list holds, which it leaves as they are.
func TestSpans(t *testing.T) {
	pairs, _ := load()
	n, made := 0, 0
	var used, long []rt.Span
	for _, p := range pairs {
		l := p.lexer()
		for _, text := range p.texts {
			for _, text := range []string{text, text + "\r\n", text[:max(0, len(text)-1)]} {
				want, r, trouble := mineOf(l, text, 0)
				if trouble != "" || len(r.Slow) > 0 {
					continue
				}
				src, spans, err := l.Spans(text)
				if err != nil {
					t.Errorf("%s: %v", p.file, err)
				}
				var again string
				if again, used, err = l.SpansAppend(used[:0], text); err != nil || again != src || !slices.Equal(used, spans) {
					t.Errorf("%s: SpansAppend to a used list differs from Spans on %d bytes", p.file, len(text))
				}
				if len(long) > 1<<16 {
					long = long[:0]
				}
				held := slices.Clone(long)
				if again, long, err = l.SpansAppend(long, text); err != nil || again != src || !slices.Equal(long[:len(held)], held) || !slices.Equal(long[len(held):], spans) {
					t.Errorf("%s: SpansAppend after %d spans differs from Spans on %d bytes", p.file, len(held), len(text))
				}
				var toks []chroma.Token
				for _, s := range spans {
					toks = append(toks, chroma.Token{Type: s.TokenType(), Value: src[s.Start:s.End]})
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

// broken is a lexer of another's that gives no tokens: an error where fail is
// one, else a panic.
type broken struct {
	chroma.Lexer
	fail any
}

func (b broken) Config() *chroma.Config { return &chroma.Config{Name: "broken"} }

func (b broken) Tokenise(string, ...chroma.TokeniseOption) (iter.Seq[chroma.Token], error) {
	if err, ok := b.fail.(error); ok {
		return nil, err
	}
	return func(func(chroma.Token) bool) { panic(b.fail) }, nil
}

func (b broken) SetRegistry(*chroma.LexerRegistry) chroma.Lexer { return b }

// TestSpansErrors checks that Spans and SpansAppend give an error where
// chroma panics, with the text and the list as they were given, and that a
// lexer lexes the next text after it.
func TestSpansErrors(t *testing.T) {
	const x = `<lexer><config><name>x</name></config><rules><state name="root">
<rule pattern="[a-z]"><token type="Name"/></rule>
<rule pattern="!"><using lexer="broken"/></rule>
<rule pattern="\)"><token type="Punctuation"/><pop depth="1"/><pop depth="1"/></rule>
</state></rules></lexer>`
	parsed, err := readLexer(strings.NewReader(x), nil)
	if err != nil {
		t.Fatal(err)
	}
	l := parsed.runtime(vm)
	reg := chroma.NewLexerRegistry()
	l.SetRegistry(reg)
	held := []rt.Span{{Type: 1, Start: 2, End: 3}}
	check := func(text, says string) {
		t.Helper()
		out := append(make([]rt.Span, 0, 100), held...)
		src, spans, err := l.SpansAppend(out, text)
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%q gives the error %v, want %q", text, err, says)
		}
		if src != text || !slices.Equal(spans, held) {
			t.Errorf("%q: with the error come %q and %v", text, src, spans)
		}
		if src, spans, err := l.Spans("ab"); err != nil || src != "ab" || len(spans) == 0 {
			t.Errorf("after %q, ab gives %q, %v and %v", text, src, spans, err)
		}
	}
	check("a!b\r\n", "no such lexer")
	check("ab)a", "pop of an empty stack")
	reg.Register(broken{fail: errors.New("no tokens")})
	check("a!b", "the lexer broken: no tokens")
	reg = chroma.NewLexerRegistry()
	l.SetRegistry(reg)
	reg.Register(broken{fail: "it broke"})
	check("a!b", "the lexer broken: it broke")
}
