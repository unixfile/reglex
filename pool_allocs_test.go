//go:build !race

package main

import (
	"strings"
	"testing"
)

// TestPoolAllocs checks that a text lexed into a list used again needs no
// new memory, once one before it has been lexed, nor does its HTML in a
// buffer used again, and that Tokenise needs little. The race detector makes sync.Pool drop some of what it is given.
func TestPoolAllocs(t *testing.T) {
	const x = `<lexer><config><name>T</name></config><rules>
<state name="root">
<rule pattern="\s+"><token type="Text"/></rule>
<rule pattern="&#34;{3}(?:\\.|&#34;(?!&#34;&#34;)|[^&#34;\\])*&#34;{3}"><token type="LiteralString"/></rule>
<rule pattern="(a)(b)?(?=.*c)"><bygroups><token type="Keyword"/><token type="Name"/></bygroups></rule>
<rule pattern="\("><token type="Punctuation"/><push/></rule>
<rule pattern="\)"><token type="Punctuation"/><pop depth="1"/></rule>
<rule pattern="[a-z]"><token type="Name"/></rule>
</state>
</rules></lexer>`
	l, err := readLexer(strings.NewReader(x), nil)
	if err != nil {
		t.Fatal(err)
	}
	mine := l.runtime(vm)
	const text = "ab (a (b)) \"\"\"x\\\"y\"\"\" abc\n"
	_, spans, err := mine.Spans(text)
	if err != nil {
		t.Fatal(err)
	}
	if n := testing.AllocsPerRun(1000, func() { _, spans, _ = mine.SpansAppend(spans[:0], text) }); n != 0 {
		t.Errorf("SpansAppend allocates %v times for %d bytes", n, len(text))
	}
	var dst []byte
	for _, f := range htmlForms {
		dst = f.lex(dst[:0], mine, text)
		if n := testing.AllocsPerRun(1000, func() { dst = f.lex(dst[:0], mine, text) }); n != 0 {
			t.Errorf("the %s HTML allocates %v times for %d bytes", f.name, n, len(text))
		}
	}
	res := testing.Benchmark(func(b *testing.B) {
		for b.Loop() {
			it, err := mine.Tokenise(text)
			if err != nil {
				b.Fatal(err)
			}
			for range it {
			}
		}
	})
	if n := res.AllocedBytesPerOp(); n > 1024 {
		t.Errorf("Tokenise allocates %d bytes for %d", n, len(text))
	}
}
