package main

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// The loop goes from one whole match straight on to the next, over pushes,
// pops and rules that give no token, and leaves the rest to the long way:
// a pop of the last state or of two, a rule of groups, a match of nothing.
func TestSteps(t *testing.T) {
	const x = `<lexer><config><name>T</name></config><rules>
<state name="root">
<rule pattern="[a-z]+"><token type="Name"/></rule>
<rule pattern="[0-9]"><token type="LiteralNumber"/></rule>
<rule pattern="\("><token type="Punctuation"/><push state="in"/></rule>
<rule pattern="\["><token type="Punctuation"/><push/></rule>
<rule pattern="\]"><token type="Operator"/><pop depth="1"/></rule>
<rule pattern="!"/>
<rule pattern="(@)([a-z])"><bygroups><token type="Keyword"/><token type="NameVariable"/></bygroups></rule>
<rule pattern="=(?=\()"><token type="Operator"/><push state="empty"/></rule>
</state>
<state name="in">
<rule pattern="\("><token type="Punctuation"/><push/></rule>
<rule pattern="\["><push state="in"/></rule>
<rule pattern="\)"><token type="Punctuation"/><pop depth="1"/></rule>
<rule pattern="\]"><token type="Operator"/><pop depth="2"/></rule>
<rule pattern="[a-z]+(?=!)"><token type="NameFunction"/></rule>
<rule pattern="[^()\[\]]"><token type="LiteralString"/></rule>
</state>
<state name="empty">
<rule pattern="[a-z]*"><token type="Comment"/><pop depth="1"/></rule>
</state>
</rules></lexer>`
	l, err := readLexer(strings.NewReader(x), nil)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := chroma.NewXMLLexer(fstest.MapFS{"t.xml": {Data: []byte(x)}}, "t.xml")
	if err != nil {
		t.Fatal(err)
	}
	mine := l.runtime(vm)
	r := rand.New(rand.NewPCG(3, 4))
	const alphabet = "ab1()[]!@= é\n"
	runes := []rune(alphabet)
	for range 5000 {
		var b strings.Builder
		for range r.IntN(30) {
			b.WriteRune(runes[r.IntN(len(runes))])
		}
		text := b.String()
		want := merge(chromaTokens(ref, text, false))
		if got := merge(mine.Tokens(&rt.Run{}, text, false)); !slices.Equal(got, want) {
			t.Fatalf("%q gives\n%v\nwant\n%v", text, got, want)
		}
	}
	// Batches end in the middle of a run of steps.
	long := strings.Repeat("ab1(a!b)[c]", 2000)
	it, err := mine.Tokenise(long)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := slices.Collect(it), mine.Tokens(&rt.Run{}, long, false); !slices.Equal(got, want) {
		t.Errorf("Tokenise gives %d tokens, Tokens %d", len(got), len(want))
	}
}
