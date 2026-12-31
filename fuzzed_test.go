package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// fuzzNames gives the lexers by the names that the texts of the fuzzing go by:
// that of the lexer in small letters, with _ for all but letters and digits.
func fuzzNames() map[string]*pair {
	byName := map[string]*pair{}
	pairs, _ := load()
	plain := regexp.MustCompile(`[^a-z0-9]`)
	for _, p := range pairs {
		byName[plain.ReplaceAllString(strings.ToLower(p.ref.Config().Name), "_")] = p
	}
	return byName
}

// Each text of testdata/faults/LEXER, where fuzzing once found other tokens in
// one of the targets, has chroma's tokens.
func TestFaultTexts(t *testing.T) {
	byName := fuzzNames()
	files, err := filepath.Glob("testdata/faults/*/*")
	if err != nil || len(files) == 0 {
		t.Fatalf("no texts: %v", err)
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		p := byName[filepath.Base(filepath.Dir(file))]
		if p == nil {
			t.Errorf("%s: no such lexer", file)
			continue
		}
		if v, detail, _ := verdict(p, string(text)); v != "same" {
			t.Errorf("%s: %s: %s", file, v, detail)
		}
	}
}
