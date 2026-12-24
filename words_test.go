package main

import (
	"fmt"
	"strings"
	"testing"
)

// manyWords gives n words of five letters, eg "aaxyz", with | between.
func manyWords(n int) string {
	var words []string
	for i := range n {
		words = append(words, fmt.Sprintf("%c%cxyz", 'a'+i/26, 'a'+i%26))
	}
	return strings.Join(words, "|")
}

// A list of words is found whatever follows it, also a loop or a choice,
// whose splits are no part of the words.
func TestWordParts(t *testing.T) {
	list := manyWords(30)
	for _, c := range []struct {
		pattern string
		words   int // of the one list, 0 for none
	}{
		{`\G(?:` + list + `)`, 30},
		{`\G(?:` + list + `)-`, 30},
		{`\G(?:` + list + `)\s*-`, 30},
		{`\G(?:` + list + `)\s*(?:$|\s-)`, 30},
		{`\G(?:` + list + `)(?:-|\+)`, 30},
		{`\G(?:^|(?<=-))(?:` + list + `)\s*(?:$|(?=-))`, 30},
		{`\G(?:` + list + `|assa)\s*-`, 31},
		{`\G(?:ab|cd)\s*-`, 0},
	} {
		p, err := compile(c.pattern, false)
		if err != nil {
			t.Fatal(err)
		}
		got := 0
		parts := wordParts(p)
		for _, w := range parts {
			got += len(w.words)
			if w.inside[w.exit] {
				t.Errorf("%.20s...%s: the list goes on at its own instruction %d", c.pattern, c.pattern[max(0, len(c.pattern)-12):], w.exit)
			}
		}
		if got != c.words || len(parts) > 1 {
			t.Errorf("...%s: %d lists of %d words, want one of %d", c.pattern[max(0, len(c.pattern)-12):], len(parts), got, c.words)
		}
	}
}
