//go:build c

package main

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/native"
	"github.com/unixfile/reglex/rt/html"
)

// TestNativeHTML compares the HTML that the C gives for each lexer's
// samples, whole and damaged, with that of package rt/html.
func TestNativeHTML(t *testing.T) {
	pairs, _ := load()
	byName := map[string]*pair{}
	for _, p := range pairs {
		byName[p.mine.name] = p
	}
	n := 0
	for _, p := range pairs {
		r := rand.New(rand.NewPCG(1, uint64(len(p.file))))
		c := &cSide{nativeLexer(p.mine.name), byName}
		l := p.lexer()
		texts := []string{"", "\n", "\r\n\r", "a", "\xff\xe2\x82 \xed\xa0\x80 \xf4\x90\x80\x80 \xc0\x80 \xf0\x9f\x98\x80\xf0"}
		for _, text := range p.texts {
			texts = append(texts, text)
			// Some bytes anything, and the end cut off anywhere.
			b := []byte(text[:r.IntN(len(text)+1)])
			for range len(b) / 50 {
				b[r.IntN(len(b))] = byte(r.IntN(256))
			}
			texts = append(texts, string(b))
		}
		for _, text := range texts {
			if _, run, trouble := mineOf(l, text, 0); trouble != "" || len(run.Slow) > 0 {
				continue
			}
			for _, lines := range []bool{true, false} {
				want := html.AppendInline(nil, l, text)
				if lines {
					want = html.Append(nil, l, text)
				}
				got, trouble := c.l.HTML(text, lines, c.find)
				if trouble != "" || got != string(want) {
					i := 0
					for i < min(len(got), len(want)) && got[i] == want[i] {
						i++
					}
					t.Errorf("%s, %d bytes, lines %v: trouble %q, differs at %d: %.80q, want %.80q", p.file, len(text), lines, trouble, i, got[i:], want[i:])
				}
				n++
			}
		}
	}
	t.Logf("%d texts", n)
}

// TestNativeHTMLTokens compares the C's HTML of tokens made at random with
// that of chroma's formatter: of every type and some chroma lacks, with
// neighbours of one type, empty tokens and tokens past the 256 characters
// that the C makes room for at a time.
func TestNativeHTMLTokens(t *testing.T) {
	types := append(chroma.TokenTypeValues(), 1099, 3199, 9999, 12399, -31, -40)
	r := rand.New(rand.NewPCG(1, 2))
	alphabet := []string{"a", " ", "\n", "\n", "\r", "\x00", "&", "<", ">", "'", "\"", "é", "名", "😀", strings.Repeat("&", 255), strings.Repeat("x", 256)}
	for range 50_000 {
		var toks []chroma.Token
		few := []chroma.TokenType{types[r.IntN(len(types))], types[r.IntN(len(types))], types[r.IntN(len(types))]}
		for range r.IntN(12) {
			var b strings.Builder
			for range r.IntN(6) {
				b.WriteString(alphabet[r.IntN(len(alphabet))])
			}
			toks = append(toks, chroma.Token{Type: few[r.IntN(3)], Value: b.String()})
		}
		for i, f := range htmlForms {
			want := chromaHTML(t, f.ref, toks)
			if got := native.HTMLOf(toks, i == 0); got != want {
				t.Fatalf("%s HTML of %q:\n%s\nwant\n%s", f.name, toks, got, want)
			}
		}
	}
}
