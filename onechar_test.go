package main

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// A rule has a One only when every way through it takes one character
// of a set and then matches.
func TestOneChar(t *testing.T) {
	for _, c := range []struct {
		pattern string
		want    string // the set's ASCII characters and whether it holds é, or -
	}{
		{`.|\n`, "all é"},
		{`(.|\n)`, "all é"},
		{`[\s\S]`, "all é"},
		{`.`, "all but \\n é"},
		{`[ab]|c`, "abc"},
		{`a`, "a"},
		{`ab`, "-"},
		{`a?`, "-"},
		{`a+`, "-"},
		{`a|`, "-"},
		{`a|bc`, "-"},
		{`^a`, "-"},
		{`\ba`, "-"},
		{`a$`, "-"},
		{`(?=a).`, "-"},
		{`(?<=a).`, "-"},
		{`(a)\1`, "-"},
		{`(?>a)`, "-"},
	} {
		p, err := compile(c.pattern, false)
		if err != nil {
			t.Errorf("%s: %v", c.pattern, err)
			continue
		}
		got := "-"
		if o := oneChar(p); o != nil {
			s := &rt.Set{ASCII: o.ascii, Ranges: o.ranges}
			var b strings.Builder
			for r := range rune(128) {
				if s.Has(r) {
					b.WriteRune(r)
				}
			}
			switch got = b.String(); {
			case len(got) == 128:
				got = "all"
			case len(got) == 127 && !s.Has('\n'):
				got = "all but \\n"
			}
			if s.Has('é') {
				got += " é"
			}
		}
		if got != c.want {
			t.Errorf("%s: got %s, want %s", c.pattern, got, c.want)
		}
	}
}

// A rule that takes any one character gives a run of them as one token
// where no earlier rule can match, and the merged tokens stay chroma's.
func TestRuns(t *testing.T) {
	const x = `<lexer><config><name>T</name></config><rules>
<state name="root">
<rule pattern="\s(\*)\w+\1"><token type="GenericEmph"/></rule>
<rule pattern="&lt;!--.*?--&gt;"><token type="Comment"/></rule>
<rule pattern="#"><token type="Keyword"/><push state="hash"/></rule>
<rule pattern="[0-9]"><token type="LiteralNumber"/></rule>
<rule pattern="\$"><token type="Name"/><push state="dollar"/></rule>
<rule pattern="\."><token type="Punctuation"/></rule>
<rule pattern="!"/>
<rule pattern="[^\n]"><token type="Text"/></rule>
<rule pattern="\n"><token type="TextWhitespace"/></rule>
</state>
<state name="hash">
<rule pattern="\n"><token type="TextWhitespace"/><pop depth="1"/></rule>
<rule pattern=".|\n"><token type="Comment"/></rule>
</state>
<state name="dollar">
<rule pattern="(?&lt;=\$)\{"><token type="Punctuation"/></rule>
<rule pattern="\}"><token type="Punctuation"/><pop depth="1"/></rule>
<rule pattern="."><token type="NameVariable"/></rule>
</state>
</rules></lexer>`
	const text = "plain words *em* and <b> <!-- c --> é ü 12..5! ## a hash $${var}x\nnext line\n"
	l, err := readLexer(strings.NewReader(x), nil)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := chroma.NewXMLLexer(fstest.MapFS{"t.xml": {Data: []byte(x)}}, "t.xml")
	if err != nil {
		t.Fatal(err)
	}
	want := merge(chromaTokens(ref, text, false))
	raw := len(chromaTokens(ref, text, false))
	for _, side := range []struct {
		name string
		l    *rt.Lexer
	}{
		{"instructions", l.runtime(vm)},
		{"no automata", func() *rt.Lexer {
			r := l.runtime(vm)
			r.MakeAutomata = nil
			return r
		}()},
	} {
		toks := side.l.Tokens(&rt.Run{}, text, false)
		if got := merge(toks); !slices.Equal(got, want) {
			t.Errorf("%s: merged tokens\n%v\nwant\n%v", side.name, got, want)
		}
		if len(toks) >= raw/2 {
			t.Errorf("%s: %d tokens, chroma %d", side.name, len(toks), raw)
		}
		// The text before the first space is one round. The automaton
		// sees that no emphasis starts at the space before "words"; the
		// lists of first characters alone do not.
		first := "plain words"
		if side.name == "no automata" {
			first = "plain"
		}
		if toks[0].Value != first {
			t.Errorf("%s: first token %q, want %q", side.name, toks[0].Value, first)
		}
	}
	// Rules that take one character, a move or none, a token or none.
	var lines []string
	for state, rules := range l.runtime(vm).States {
		for _, ru := range rules {
			if ru.One != nil {
				lines = append(lines, state+" "+strings.TrimPrefix(ru.Pattern, `\G(?m)`))
			}
		}
	}
	slices.Sort(lines)
	if got, want := strings.Join(lines, "\n"), "dollar (?:.)\ndollar (?:\\})\nhash (?:.|\\n)\nhash (?:\\n)\nroot (?:!)\nroot (?:#)\nroot (?:[0-9])\nroot (?:[^\\n])\nroot (?:\\$)\nroot (?:\\.)\nroot (?:\\n)"; got != want {
		t.Errorf("rules with a One:\n%s\nwant\n%s", got, want)
	}
}
