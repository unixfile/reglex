package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/alecthomas/chroma/v3"
)

// fewTypes are the languages whose example has fewer than three types of
// token, with the reason.
var fewTypes = map[string]string{
	"plaintext": "its one rule makes everything text",
}

// withErrors are the languages whose example has error tokens, with the
// reason. The page shows them as the lexer gives them.
var withErrors = map[string]string{
	"cobol":      "a line's end is an error",
	"gnuplot":    "the line's end after a comment and an empty line are errors",
	"org_mode":   "TODO is an error, so that it stands out",
	"pacmanconf": "a line's end is an error",
	"racket":     "the last line's end is an error",
	"termcap":    "the line's end after a comment and an empty line are errors",
	"terminfo":   "the line's end after a comment and an empty line are errors",
}

// TestExamples checks the example of each language on the page, in
// site/examples: its tokens are chroma's, none is an error, and it shows at
// least three types of token. fewTypes and withErrors hold the exceptions.
func TestExamples(t *testing.T) {
	pairs, _ := load()
	files, err := filepath.Glob("site/examples/*")
	if err != nil {
		t.Fatal(err)
	}
	left := map[string]bool{}
	for _, f := range files {
		left[f] = true
	}
	var mu sync.Mutex
	each(pairs, func(p *pair) {
		name := cName(baseName(p.file))
		file := filepath.Join("site/examples", name+".txt")
		b, err := os.ReadFile(file)
		if err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		delete(left, file)
		mu.Unlock()
		text := string(b)
		if v, detail, _ := verdict(p, text); v != "same" {
			t.Errorf("%s: %s: %s", file, v, detail)
			return
		}
		types := map[chroma.TokenType]bool{}
		var bad []string
		toks, _, _ := mineOf(p.tok(), text, 0)
		line := 1
		for _, tok := range toks {
			value := strings.TrimSpace(tok.Value)
			if tok.Type == chroma.Error && (withErrors[name] == "" || value != "" && value != "TODO") {
				bad = append(bad, fmt.Sprintf("line %d %q", line, tok.Value))
			}
			if value != "" {
				types[tok.Type] = true
			}
			line += strings.Count(tok.Value, "\n")
		}
		if len(bad) > 0 {
			t.Errorf("%s: error tokens: %s", file, strings.Join(bad, ", "))
		}
		if few := len(types) < 3; few != (fewTypes[name] != "") {
			t.Errorf("%s: %d types of token, and fewTypes says %q", file, len(types), fewTypes[name])
		}
	})
	for f := range left {
		t.Errorf("%s is the example of no language", f)
	}
}
