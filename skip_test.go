package main

import (
	"testing"

	"github.com/unixfile/reglex/rt"
)

// A loop is skipped over only where one ASCII character can end it.
func TestLoopStop(t *testing.T) {
	for _, c := range []struct {
		pattern string
		want    string
	}{
		{`/\*[\w\W]*?\*/`, "*"},
		{`/\*(.|\n)*?\*/`, ""},
		{`(?s)/\*.*?\*/`, "*"},
		{`/\*.*?\*/`, ""},
		{`a[\w\W]*b`, "b"},
		{`a[^b]*?[bc]`, ""},
		{`a[^é]*?b`, ""},
		{`a[\w\W]*?é`, ""},
		{`a[\w\W]*?`, ""},
	} {
		p, err := compile(`\G(?:`+c.pattern+`)`, false)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for pc := range p.code {
			if b, ok := loopStop(p, pc); ok {
				got += string(rune(b))
			}
		}
		if got != c.want {
			t.Errorf("%s: skips to %q, want %q", c.pattern, got, c.want)
		}
	}
}

// Skip counts a step for each character, so a match runs out of them where
// it did without it.
func TestSkipCounts(t *testing.T) {
	const text = "aé名😀b*c"
	for limit := 1; limit < 10; limit++ {
		m := &rt.M{Text: text, Limit: limit}
		m.Reset(0, 0)
		pos := m.Skip(0, '*')
		if text[pos] != '*' {
			t.Fatalf("Skip stops at %d", pos)
		}
		if got, want := m.Tick(), limit < 6; got != want {
			t.Errorf("limit %d: out of steps %v, want %v", limit, got, want)
		}
		if pos := m.Skip(pos+1, '*'); pos != len(text) {
			t.Errorf("Skip without one more stops at %d of %d", pos, len(text))
		}
	}
}
