package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/unixfile/reglex/rt"
)

// A group captures only where something reads it: every group with
// every, else group 0 and the groups a backreference names. The groups
// keep their numbers either way.
func TestCompileGroups(t *testing.T) {
	for _, c := range []struct {
		pattern string
		every   bool
		text    string
		want    string // each group's text, - where it is unset
	}{
		{`\G(a)(b)`, true, "ab", "ab a b"},
		{`\G(a)(b)`, false, "ab", "ab - -"},
		{`\G(a)(b)\1`, false, "aba", "aba a -"},
		{`\G(a)((b)\3)`, false, "abb", "abb - - b"},
		{`\G(?<x>a)(b)\k<x>`, false, "aba", "aba - a"},
		{`\G(?<x>a)(b)\k<x>`, true, "aba", "aba b a"},
		{`\G(a(?=(b)))b`, false, "ab", "ab - -"},
		{`\G(?:(a)|b)+`, false, "ab", "ab -"},
		{`\G(?i)(a)\1`, false, "aA", "aA a"},
	} {
		p, err := compile(c.pattern, c.every)
		if err != nil {
			t.Errorf("%s: %v", c.pattern, err)
			continue
		}
		m := &rt.M{Text: c.text}
		m.Reset(p.regs, 0)
		if !p.match(m, 0) {
			t.Errorf("%s on %q: no match", c.pattern, c.text)
			continue
		}
		var got []string
		for g := range p.groups {
			if from := m.Regs[2*g]; from < 0 {
				got = append(got, "-")
			} else {
				got = append(got, c.text[from:m.Regs[2*g+1]])
			}
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s, every %v, on %q: got %s, want %s", c.pattern, c.every, c.text, s, c.want)
		}
	}
}

// A rule captures each group when its emitter reads them, and group 0
// and the groups its backreferences name when it does not.
func TestRuleGroups(t *testing.T) {
	const x = `<lexer><config><name>T</name></config><rules><state name="root">
<rule pattern="(a)(b)"><token type="Keyword"/></rule>
<rule pattern="(c)(d)"><bygroups><token type="Name"/><token type="Text"/></bygroups></rule>
<rule pattern="(e)(f)"><usingbygroup><sublexer_name_group>1</sublexer_name_group><code_group>2</code_group><emitters><token type="Name"/><token type="Text"/></emitters></usingbygroup></rule>
<rule pattern="(g)(h)\1"><token type="Text"/></rule>
<rule pattern="(i)(j)"><usingself state="root"/></rule>
<rule pattern="(k)(l)"><push state="root"/></rule>
</state></rules></lexer>`
	l, err := readLexer(strings.NewReader(x), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"[0]", "[0 1 2]", "[0 1 2]", "[0 1]", "[0]", "[0]"}
	for i, ru := range l.states["root"] {
		var got []int
		for g, ok := range captured(ru.prog) {
			if ok {
				got = append(got, g)
			}
		}
		if s := fmt.Sprint(got); s != want[i] || ru.prog.groups != 3 {
			t.Errorf("%s: captures %s of %d groups, want %s of 3", ru.pattern, s, ru.prog.groups, want[i])
		}
	}
	// Group 0's save is the only one left.
	code := l.states["root"][0].prog.code
	if n := len(slices.DeleteFunc(slices.Clone(code), func(in inst) bool { return in.op != opSave })); n != 1 {
		t.Errorf("a rule that captures group 0 alone saves %d positions", n)
	}
}
