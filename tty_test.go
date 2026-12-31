package main

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/formatters"
	"github.com/alecthomas/chroma/v3/styles"

	"github.com/unixfile/reglex/rt"
	"github.com/unixfile/reglex/rt/tty"
)

// chroma's formatters that package tty takes.
var ttyForms = []struct {
	name string
	ref  chroma.Formatter
}{
	{"terminal", formatters.TTY},
	{"terminal16", formatters.TTY16},
	{"terminal256", formatters.TTY256},
	{"terminal16m", formatters.TTY16m},
}

func chromaTTY(t testing.TB, f chroma.Formatter, style *chroma.Style, toks []chroma.Token) string {
	var b bytes.Buffer
	if err := f.Format(&b, style, slices.Values(merge(toks))); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// TestTTY compares each lexer's samples for the terminal with chroma's
// formatters byte for byte.
func TestTTY(t *testing.T) {
	pairs, _ := load()
	style := styles.Get("monokai")
	var writers []*tty.Writer
	for _, f := range ttyForms {
		w, err := tty.New(f.ref, style)
		if err != nil {
			t.Fatal(err)
		}
		writers = append(writers, w)
	}
	n := 0
	var dst []byte
	for _, p := range pairs {
		l := p.lexer()
		for _, text := range p.texts {
			if _, r, trouble := mineOf(l, text, 0); trouble != "" || len(r.Slow) > 0 {
				continue
			}
			src, spans, err := l.Spans(text)
			if err != nil {
				t.Errorf("%s: %v", p.file, err)
				continue
			}
			for i, f := range ttyForms {
				want := chromaTTY(t, f.ref, style, spanTokens(src, spans))
				dst = writers[i].AppendSpans(append(dst[:0], "before"...), src, spans)
				if string(dst) != "before"+want {
					t.Errorf("%s: %s of %d bytes differs from chroma's", p.file, f.name, len(text))
				}
			}
			if got := writers[0].Append(nil, l, text); string(got) != string(writers[0].AppendSpans(nil, src, spans)) {
				t.Errorf("%s: Append and AppendSpans differ", p.file)
			}
			n++
		}
	}
	t.Logf("%d texts", n)
}

// TestTTYSpans compares spans made at random with chroma's formatters, in
// each of chroma's styles: of every type and some chroma lacks, with
// neighbours of one type, empty spans, spans that leave out text or go back in
// it, and line ends of both kinds anywhere.
func TestTTYSpans(t *testing.T) {
	types := append(chroma.TokenTypeValues(), 1099, 3199, 9999, 12345, -31, -40)
	r := rand.New(rand.NewPCG(1, 2))
	alphabet := []string{"a", "b", " ", "\n", "\n", "\r", "\r\n", "\x00", "é", "名", "some text without any"}
	for _, name := range styles.Names() {
		style := styles.Get(name)
		for _, f := range ttyForms {
			w, err := tty.New(f.ref, style)
			if err != nil {
				t.Fatal(err)
			}
			for range 40 {
				var b strings.Builder
				var spans []rt.Span
				few := []chroma.TokenType{types[r.IntN(len(types))], types[r.IntN(len(types))], types[r.IntN(len(types))]}
				for range r.IntN(12) {
					start := b.Len()
					for range r.IntN([]int{5, 5, 5, 40}[r.IntN(4)]) {
						b.WriteString(alphabet[r.IntN(len(alphabet))])
					}
					// Text left out ends in no carriage return, whose line end
					// would then be in another span.
					if r.IntN(10) > 0 || strings.HasSuffix(b.String(), "\r") {
						spans = append(spans, rt.Span{Type: int32(few[r.IntN(3)]), Start: int32(start), End: int32(b.Len())})
					} else {
						b.WriteByte('.')
					}
				}
				if len(spans) > 3 && r.IntN(4) == 0 {
					spans[1], spans[3] = spans[3], spans[1]
				}
				src := b.String()
				want := chromaTTY(t, f.ref, style, spanTokens(src, spans))
				if got := string(w.AppendSpans(make([]byte, 0, r.IntN(1500)), src, spans)); got != want {
					t.Fatalf("%s in %s of %v in %q:\n%q\nwant\n%q", f.name, name, spans, src, got, want)
				}
			}
		}
	}
}
