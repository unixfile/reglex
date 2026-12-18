package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
)

// BenchmarkFiles times chroma, the instructions and, with the tag gen, the
// generated Go from a source to its tokens, on each file in the directory
// REGLEX_BENCH names, eg hueview's testdata/bench. The lexer is chroma's
// for the file's name.
func BenchmarkFiles(b *testing.B) {
	dir := os.Getenv("REGLEX_BENCH")
	if dir == "" {
		b.Skip("REGLEX_BENCH names no directory")
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		b.Fatal(err)
	}
	pairs, _ := load()
	for _, f := range files {
		l := lexers.Match(f.Name())
		if f.IsDir() || l == nil {
			continue
		}
		name := l.Config().Name
		i := slices.IndexFunc(pairs, func(p *pair) bool { return p.mine.name == name })
		if i < 0 {
			b.Logf("%s: %s is not translated", f.Name(), name)
			continue
		}
		p := pairs[i]
		src, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			b.Fatal(err)
		}
		text := string(src)
		lines := strings.Count(text, "\n")
		sides := []struct {
			name string
			l    chroma.Lexer
		}{{"chroma", p.ref}, {"vm", p.vm}}
		if p.gen != nil {
			sides = append(sides, struct {
				name string
				l    chroma.Lexer
			}{"gen", p.gen})
		}
		for _, s := range sides {
			b.Run("lang="+name+"/lexer="+s.name, func(b *testing.B) {
				tokens(b, s.l, "x\n")
				b.ReportAllocs()
				for b.Loop() {
					tokens(b, s.l, text)
				}
				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/1000/float64(b.N)/float64(lines), "µs/line")
			})
		}
	}
}

func tokens(b *testing.B, l chroma.Lexer, text string) []chroma.Token {
	it, err := l.Tokenise(text)
	if err != nil {
		b.Fatal(err)
	}
	return slices.Collect(it)
}
