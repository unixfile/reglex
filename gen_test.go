package main

import (
	"go/token"
	"regexp"
	"strings"
	"testing"
)

// A bygroups rule with one emitter for each group, none of them bygroups,
// gets Go that appends its tokens and skips empty groups; any other rule
// keeps rt's walk of its emitter.
func TestGroupTokens(t *testing.T) {
	const x = `<lexer><config><name>T</name></config><rules><state name="root">
<rule pattern="(a)(\s*)(b)"><bygroups><token type="Keyword"/><token type="Text"/><token type="Name"/></bygroups></rule>
<rule pattern="(c)(d)"><bygroups><token type="Keyword"/><token type="Ignore"/></bygroups></rule>
<rule pattern="(e)(f)"><bygroups><token type="Keyword"/><usingself state="root"/></bygroups></rule>
<rule pattern="i"><token type="Text"/></rule>
</state></rules></lexer>`
	l, err := readLexer(strings.NewReader(x), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := writeGo(l, "lexer")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	funcs := map[string]string{}
	for _, f := range regexp.MustCompile(`(?s)func (_e\d+)\(.*?\n}\n`).FindAllStringSubmatch(src, -1) {
		funcs[f[1]] = f[0]
	}
	for _, c := range []struct {
		pattern string
		has     []string // what the rule's function holds, nil for no function
		lacks   []string
	}{
		{"(a)(\\s*)(b)", []string{"chroma.Keyword", "chroma.Text", "chroma.Name", "regs[6], regs[7]; a >= 0 && b > a"}, nil},
		{"(c)(d)", []string{"chroma.Keyword"}, []string{"Ignore", "regs[4]"}},
		{"(e)(f)", []string{"l.EmitGroup(r, out, e.Kids[1], t, regs, 2)"}, nil},
		{"i", nil, nil},
	} {
		m := regexp.MustCompile(`(?s)Pattern: "[^"]*` + regexp.QuoteMeta(strings.ReplaceAll(c.pattern, `\`, `\\`)) + `[^"]*".*?\n}\n`).FindString(src)
		if m == "" {
			t.Fatalf("%s: no rule in\n%s", c.pattern, src)
		}
		name := ""
		if f := regexp.MustCompile(`Tokens:\s+(_e\d+)`).FindStringSubmatch(m); f != nil {
			name = f[1]
		}
		if (name != "") != (c.has != nil) {
			t.Errorf("%s: Tokens %q, want a function: %v", c.pattern, name, c.has != nil)
			continue
		}
		for _, s := range c.has {
			if !strings.Contains(funcs[name], s) {
				t.Errorf("%s: %s lacks %q:\n%s", c.pattern, name, s, funcs[name])
			}
		}
		for _, s := range c.lacks {
			if strings.Contains(funcs[name], s) {
				t.Errorf("%s: %s holds %q:\n%s", c.pattern, name, s, funcs[name])
			}
		}
	}
}

// TestGoPackage checks that every lexer's package can be imported by name.
func TestGoPackage(t *testing.T) {
	for dir, want := range map[string]string{"json": "json", "go": "golexer", "c_": "c_", "main": "mainlexer", "3d": "dlexer", "_": "lexer"} {
		if got := goPackage(dir); got != want || !token.IsIdentifier(got) {
			t.Errorf("%s: package %s, want %s", dir, got, want)
		}
	}
}
