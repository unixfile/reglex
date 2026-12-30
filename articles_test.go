package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// article finds a language name with an article and no noun after it, eg "the C
// takes" or "the JavaScript." for the C version and the JavaScript version.
var article = regexp.MustCompile(`\b[Tt]he (?:C|Go|JavaScript|Python|Ruby|Rust)(?:['’]s\b|[\])]|[.,:;](?:\s|$)|\s+(?:is|are|was|were|has|have|had|does|may|can|will|takes?|needs?|runs?|gives?|builds?|leaves?|keeps?|holds?|again|alone|too|as|at|by|for|from|in|of|on|that|which|when|with|without|and\s+the\s+(?:C|Go|JavaScript|Python|Ruby|Rust))\b)`)

var tag = regexp.MustCompile(`<[^>]*>`)

// TestDocArticles reads the texts for users. doc/speed.md is a log and stays as
// it was written.
func TestDocArticles(t *testing.T) {
	for _, s := range []string{"the C takes 3 s", "chroma and the C.", "The C's leave out", "as in [the C](c.md)", "the Go and the C timed", "the JavaScript\nwith chroma"} {
		if !article.MatchString(s) {
			t.Errorf("%q passes", s)
		}
	}
	for _, s := range []string{"the C version takes 3 s", "the C and JavaScript versions", "the Go module", "the C compiler", "the generated C takes", "the C++ is"} {
		if m := article.FindString(s); m != "" {
			t.Errorf("%q fails for %q", s, m)
		}
	}
	files := []string{"README.md", "npm/README.md", "python/README.md", "ruby/README.md", "wasm/README.md"}
	for _, p := range []string{"doc/*.md", "ludicrous/module/README.md", "site/*.html"} {
		m, err := filepath.Glob(p)
		if err != nil || len(m) == 0 {
			t.Fatalf("%s: no files, %v", p, err)
		}
		files = append(files, m...)
	}
	for _, name := range files {
		if name == "doc/speed.md" {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		text := tag.ReplaceAllString(string(b), "")
		for _, at := range article.FindAllStringIndex(text, -1) {
			from, to := max(0, at[0]-30), min(len(text), at[1]+30)
			t.Errorf("%s: a language name has an article and no noun: %q", name, strings.ToValidUTF8(text[from:to], ""))
		}
	}
}
