package main

import (
	"bytes"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	chromahtml "github.com/alecthomas/chroma/v3/formatters/html"
	"github.com/alecthomas/chroma/v3/styles"

	"github.com/unixfile/reglex/rt"
	"github.com/unixfile/reglex/rt/html"
)

// The forms of the HTML, by chroma's formatter and by reglex.
var htmlForms = []struct {
	name  string
	ref   *chromahtml.Formatter
	write func(dst []byte, src string, spans []rt.Span) []byte
	lex   func(dst []byte, l *rt.Lexer, text string) []byte
}{
	{"block", chromahtml.New(chromahtml.WithClasses(true)), html.AppendSpans, html.Append},
	{"inline", chromahtml.New(chromahtml.WithClasses(true), chromahtml.PreventSurroundingPre(true)), html.AppendSpansInline, html.AppendInline},
}

// chromaHTML gives the HTML of chroma's formatter for toks, merged.
func chromaHTML(t testing.TB, f *chromahtml.Formatter, toks []chroma.Token) string {
	var b bytes.Buffer
	if err := f.Format(&b, styles.Fallback, slices.Values(merge(toks))); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func spanTokens(src string, spans []rt.Span) []chroma.Token {
	var toks []chroma.Token
	for _, s := range spans {
		toks = append(toks, chroma.Token{Type: chroma.TokenType(s.Type), Value: src[s.Start:s.End]})
	}
	return toks
}

// TestHTML compares the HTML of each lexer's samples with chroma's
// formatter byte for byte, and on the files of real projects in the
// directory REGLEX_CORPUS names, when it is set.
func TestHTML(t *testing.T) {
	pairs, _ := load()
	var files map[*pair][]corpusFile
	dir := os.Getenv("REGLEX_CORPUS")
	if dir != "" {
		files, _ = corpusFiles(t, dir, pairs)
	}
	n := 0
	var dst []byte
	for _, p := range pairs {
		l := p.lexer()
		texts := slices.Clone(p.texts)
		more, _ := corpusTexts(t, dir, files[p], func(s []sample) bool { return len(s) == 40 })
		for _, s := range more {
			texts = append(texts, s.text)
		}
		for _, text := range texts {
			if _, r, trouble := mineOf(l, text, 0); trouble != "" || len(r.Slow) > 0 {
				continue
			}
			src, spans := l.Spans(text)
			for _, f := range htmlForms {
				want := chromaHTML(t, f.ref, spanTokens(src, spans))
				dst = f.lex(append(dst[:0], "before"...), l, text)
				if string(dst) != "before"+want {
					t.Errorf("%s: the %s HTML of %d bytes differs from chroma's", p.file, f.name, len(text))
				}
			}
			n++
		}
	}
	t.Logf("%d texts", n)
}

// TestHTMLSpans compares the HTML of spans made at random with chroma's
// formatter: of every type and some chroma lacks, with neighbours of one
// type, empty spans, spans that leave out text, line ends anywhere,
// characters that HTML escapes and characters past ASCII.
func TestHTMLSpans(t *testing.T) {
	// A class of any length, for a type too large for the writer's table.
	const long = 12345
	chroma.StandardTypes[long] = strings.Repeat("long&", 20)
	defer delete(chroma.StandardTypes, long)
	types := append(chroma.TokenTypeValues(), 1099, 3199, 9999, long, 12399, -31, -40)
	r := rand.New(rand.NewPCG(1, 2))
	alphabet := []string{"a", "b", " ", "\n", "\n", "\r", "\x00", "&", "<", ">", "'", "\"", "é", "名", "&amp;", "some text without any"}
	for range 100_000 {
		var b strings.Builder
		var spans []rt.Span
		few := []chroma.TokenType{types[r.IntN(len(types))], types[r.IntN(len(types))], types[r.IntN(len(types))]}
		for range r.IntN(12) {
			start := b.Len()
			most := 5
			if r.IntN(8) == 0 {
				most = 40
			}
			for range r.IntN(most) {
				b.WriteString(alphabet[r.IntN(len(alphabet))])
			}
			if r.IntN(10) > 0 {
				spans = append(spans, rt.Span{Type: int32(few[r.IntN(3)]), Start: int32(start), End: int32(b.Len())})
			}
		}
		src := b.String()
		for _, f := range htmlForms {
			want := chromaHTML(t, f.ref, spanTokens(src, spans))
			// A buffer with some room, which the HTML may outgrow anywhere.
			if got := string(f.write(make([]byte, 0, r.IntN(1500)), src, spans)); got != want {
				t.Fatalf("%s HTML of %v in %q:\n%s\nwant\n%s", f.name, spans, src, got, want)
			}
		}
	}
}

// BenchmarkHTML times the HTML of each language's samples, or of its files
// in the directory REGLEX_CORPUS names: by chroma's formatter from chroma's
// tokens and from reglex's, and by reglex's writer.
func BenchmarkHTML(b *testing.B) {
	pairs, _ := load()
	dir := os.Getenv("REGLEX_CORPUS")
	var files map[*pair][]corpusFile
	if dir != "" {
		files, _ = corpusFiles(b, dir, pairs)
	}
	for _, p := range pairs {
		texts := p.texts
		if dir != "" {
			var samples []sample
			samples, _ = corpusBytes(b, dir, files[p], envCount(b, "REGLEX_CORPUS_BYTES", 1_000_000))
			texts = nil
			for _, s := range samples {
				texts = append(texts, s.text)
			}
		}
		if len(texts) == 0 {
			continue
		}
		size := 0
		for _, text := range texts {
			size += len(text)
		}
		l := p.lexer()
		format := func(from chroma.Lexer) func(text string) {
			var out bytes.Buffer
			return func(text string) {
				out.Reset()
				toks, err := from.Tokenise(text)
				if err == nil {
					err = htmlForms[0].ref.Format(&out, styles.Fallback, toks)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		}
		var dst []byte
		for _, s := range []struct {
			name string
			run  func(text string)
		}{
			{"chroma", format(p.ref)},
			{"tokens", format(l)},
			{"html", func(text string) { dst = html.Append(dst[:0], l, text) }},
		} {
			b.Run("lang="+p.mine.name+"/writer="+s.name, func(b *testing.B) {
				b.SetBytes(int64(size))
				b.ReportAllocs()
				for b.Loop() {
					for _, text := range texts {
						s.run(text)
					}
				}
			})
		}
	}
}
