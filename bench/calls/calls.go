// calls SIDE LANGUAGE DIR WARM MEASURE: lex the files of DIR in rounds, first
// for WARM seconds, then in whole rounds for at least MEASURE seconds, and
// print the bytes, the files, the rounds and the nanoseconds a byte, by the
// clock and of all threads. The sides are chroma and reglex-ludicrous, their
// tokens in a list, spans in a list used again, and HTML with classes.
// calls.mjs, calls.py and calls.rb do the same for the other languages.
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/alecthomas/chroma/v3"
	chromahtml "github.com/alecthomas/chroma/v3/formatters/html"
	"github.com/alecthomas/chroma/v3/lexers"
	"github.com/alecthomas/chroma/v3/styles"

	ludicrous "github.com/unixfile/reglex-ludicrous"
	"github.com/unixfile/reglex/rt"
	reglexhtml "github.com/unixfile/reglex/rt/html"
)

func must[T any](v T, err error) T {
	if err != nil {
		fmt.Fprintf(os.Stderr, "E5: %v\n", err)
		os.Exit(5)
	}
	return v
}

func collect(l chroma.Lexer, text string) int {
	var out []chroma.Token
	for t := range must(l.Tokenise(text)) {
		out = append(out, t)
	}
	return len(out)
}

func side(name, lang string) func(text string) int {
	theirs := chroma.Coalesce(lexers.Get(lang))
	plain := lexers.Get(lang)
	ours := ludicrous.Get(lang)
	l, ok := ours.(*ludicrous.Lexer)
	if plain == nil || !ok {
		must(0, fmt.Errorf("no lexer for %s", lang))
	}
	switch name {
	case "chroma":
		return func(text string) int { return collect(plain, text) }
	case "ludicrous":
		return func(text string) int { return collect(ours, text) }
	case "ludicrous-spans":
		var spans []ludicrous.Span
		return func(text string) int {
			var err error
			_, spans, err = l.SpansAppend(spans[:0], text)
			must(0, err)
			return len(spans)
		}
	case "chroma-html":
		f := chromahtml.New(chromahtml.WithClasses(true))
		var b bytes.Buffer
		return func(text string) int {
			b.Reset()
			must(0, f.Format(&b, styles.Fallback, must(theirs.Tokenise(text))))
			return b.Len()
		}
	case "ludicrous-html":
		var spans []ludicrous.Span
		var same []rt.Span
		var out []byte
		return func(text string) int {
			src, s, err := l.SpansAppend(spans[:0], text)
			must(0, err)
			spans, same = s, same[:0]
			for _, x := range s {
				same = append(same, rt.Span(x))
			}
			out = reglexhtml.AppendSpans(out[:0], src, same)
			return len(out)
		}
	}
	must(0, fmt.Errorf("no side %s", name))
	return nil
}

func cpu() time.Duration {
	var u syscall.Rusage
	must(0, syscall.Getrusage(syscall.RUSAGE_SELF, &u))
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

func main() {
	if len(os.Args) != 6 {
		fmt.Fprintln(os.Stderr, "E22: usage: calls SIDE LANGUAGE DIR WARM MEASURE")
		os.Exit(22)
	}
	lex := side(os.Args[1], os.Args[2])
	var texts []string
	size := 0
	for _, p := range must(filepath.Glob(filepath.Join(os.Args[3], "*"))) {
		texts = append(texts, string(must(os.ReadFile(p))))
		size += len(texts[len(texts)-1])
	}
	sink := 0
	run := func(secs string) (rounds int, wall, used time.Duration) {
		least := time.Duration(must(strconv.ParseFloat(secs, 64)) * float64(time.Second))
		c, start := cpu(), time.Now()
		for wall < least || rounds == 0 {
			for _, t := range texts {
				sink += lex(t)
			}
			rounds++
			wall = time.Since(start)
		}
		return rounds, wall, cpu() - c
	}
	run(os.Args[4])
	n, wall, used := run(os.Args[5])
	if sink == 0 {
		must(0, fmt.Errorf("no output"))
	}
	per := float64(n) * float64(size)
	fmt.Printf("%d bytes %d files %d rounds %.4g ns/B %.4g cpu-ns/B\n", size, len(texts), n, float64(wall)/per, float64(used)/per)
}
