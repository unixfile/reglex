package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
	"github.com/unixfile/reglex/rt"
)

// BenchmarkFiles times chroma, the instructions, with the tag gen the
// generated Go, and with the tag c the C lexers, from a source to its
// tokens, on each file in the directory REGLEX_BENCH names, eg
// testdata/bench. The lexer is chroma's for the file's name. The C lexers
// are timed through cgo to Go's tokens, c-cgo, and in C alone, c.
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
	byName := map[string]*pair{}
	for _, p := range pairs {
		byName[p.mine.name] = p
	}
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
		type side struct {
			name string
			run  func(b *testing.B, text string)
		}
		lexer := func(name string, l chroma.Lexer) side {
			return side{name, func(b *testing.B, text string) { tokens(b, l, text) }}
		}
		sides := []side{lexer("chroma", p.ref), lexer("vm", p.vm)}
		if p.gen != nil {
			sides = append(sides, lexer("gen", p.gen))
		}
		if p.nat != nil {
			sides = append(sides, side{"c-cgo", func(_ *testing.B, text string) { p.nat.Tokens(&rt.Run{}, text, false) }})
			run, free := cTimer(p, byName, text)
			defer free()
			sides = append(sides, side{"c", func(*testing.B, string) { run() }})
		}
		for _, s := range sides {
			b.Run("lang="+name+"/lexer="+s.name, func(b *testing.B) {
				s.run(b, "x\n")
				b.ReportAllocs()
				for b.Loop() {
					s.run(b, text)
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

// BenchmarkChunks times the generated Go, or the instructions without the
// tag gen, on each file in REGLEX_BENCH repeated and cut at the first line
// start from REGLEX_CHUNK_LEN bytes, default 4 MiB, lexed whole and in
// chunks.
func BenchmarkChunks(b *testing.B) {
	dir := os.Getenv("REGLEX_BENCH")
	if dir == "" {
		b.Skip("REGLEX_BENCH names no directory")
	}
	size := 4 << 20
	if v := os.Getenv("REGLEX_CHUNK_LEN"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			b.Fatalf("REGLEX_CHUNK_LEN %q is no length in bytes", v)
		}
		size = n
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		b.Fatal(err)
	}
	pairs, _ := load()
	defer func(n int) { rt.ChunkMin = n }(rt.ChunkMin)
	for _, f := range files {
		l := lexers.Match(f.Name())
		if f.IsDir() || l == nil {
			continue
		}
		name := l.Config().Name
		i := slices.IndexFunc(pairs, func(p *pair) bool { return p.mine.name == name })
		if i < 0 {
			continue
		}
		lx := pairs[i].vm
		if pairs[i].gen != nil {
			lx = pairs[i].gen
		}
		src, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			b.Fatal(err)
		}
		one := string(src)
		if !strings.HasSuffix(one, "\n") {
			one += "\n"
		}
		text := strings.Repeat(one, size/len(one)+1)
		if nl := strings.IndexByte(text[size-1:], '\n'); nl >= 0 {
			text = text[:size+nl]
		}
		for _, side := range []struct {
			name string
			min  int
		}{{"whole", 0}, {"chunks", 1}} {
			b.Run("lang="+name+"/lex="+side.name, func(b *testing.B) {
				rt.ChunkMin = side.min
				tokens(b, lx, "x\n")
				for b.Loop() {
					tokens(b, lx, text)
				}
				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/1e6/float64(b.N), "ms/text")
			})
		}
	}
}
