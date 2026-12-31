package main

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/rt"
)

// TestPool checks that a text's spans and tokens do not depend on the texts
// lexed before it or beside it, whose working memory it takes over: those of
// other lexers, one that panicked and one whose tokens were not all read.
func TestPool(t *testing.T) {
	const x = `<lexer><config><name>T</name></config><rules>
<state name="root">
<rule pattern="(a)(b)?(?=.*c)"><bygroups><token type="Keyword"/><token type="Name"/></bygroups></rule>
<rule pattern="!"><using lexer="no such lexer"/></rule>
</state>
</rules></lexer>`
	l, err := readLexer(strings.NewReader(x), nil)
	if err != nil {
		t.Fatal(err)
	}
	bad := l.runtime(vm)
	// With a registry, a call that finds nothing panics in chroma.
	bad.SetRegistry(chroma.NewLexerRegistry())
	if _, _, err := bad.Spans("ababac!ab"); err == nil {
		t.Fatal("a call of a lexer that is not there gives no error")
	}

	type sample struct {
		l    *rt.Lexer
		file string
		text string
		want []chroma.Token
	}
	pairs, _ := load()
	var samples []sample
	for i, p := range pairs {
		// The instructions are slow, and a part of the lexers tells enough.
		if generated == nil && i%4 != 0 {
			continue
		}
		for _, text := range p.texts[:min(2, len(p.texts))] {
			// Tokens lexes with a Run of its own, which is new.
			want, r, trouble := mineOf(p.lexer(), text, 0)
			if trouble == "" && len(r.Slow) == 0 {
				samples = append(samples, sample{p.lexer(), p.file, text, want})
			}
		}
	}
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Go(func() {
			var spans []rt.Span
			for i := range samples {
				// Each worker goes through them from another place.
				s := samples[(i+w*len(samples)/4)%len(samples)]
				var src string
				var err error
				if src, spans, err = s.l.SpansAppend(spans[:0], s.text); err != nil {
					t.Errorf("%s: %v", s.file, err)
				}
				var toks []chroma.Token
				for _, x := range spans {
					toks = append(toks, chroma.Token{Type: chroma.TokenType(x.Type), Value: src[x.Start:x.End]})
				}
				if !slices.Equal(merge(toks), s.want) {
					t.Errorf("%s: the spans of %d bytes differ from those with new memory", s.file, len(s.text))
				}
				it, err := s.l.Tokenise(s.text)
				if err != nil {
					t.Error(err)
					continue
				}
				for range it {
					break
				}
				if i%16 == w {
					bad.Spans("ababac!ab")
				}
				if got := merge(slices.Collect(it)); !slices.Equal(got, s.want) {
					t.Errorf("%s: the tokens of %d bytes differ from those with new memory", s.file, len(s.text))
				}
			}
		})
	}
	wg.Wait()
	t.Logf("%d texts", len(samples))
}
