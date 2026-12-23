package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/alecthomas/chroma/v3"
)

// untracked is a lexer with more looks behind than an automaton tracks.
// Its last look behind is one the automaton lets pass, in a rule that ends
// in a look ahead, and abcx reads on while that look is decided.
func untracked() string {
	rules := ""
	for i := range maxBehind {
		rules += fmt.Sprintf("<rule pattern=\"(?&lt;=%c)Z\"><token type=\"Keyword\"/></rule>\n", 'A'+i)
	}
	return `<lexer><config><name>T</name></config><rules><state name="root">
` + rules + `<rule pattern="(?&lt;=y)(a)(b)(?=cd)"><bygroups><token type="NameClass"/><token type="NameFunction"/></bygroups></rule>
<rule pattern="abcx"><token type="Comment"/></rule>
<rule pattern="[^\n]"><token type="Text"/></rule>
<rule pattern="\n"><token type="TextWhitespace"/></rule>
</state></rules></lexer>`
}

// TestGeneratedRules checks the generated Go and C, the C with automata as
// code and in tables, against chroma on rules that no XML file of chroma's
// has. The C's header is read with near and far defined as nothing, as
// windows.h defines them.
func TestGeneratedRules(t *testing.T) {
	for _, c := range []struct{ name, xml, text string }{
		// A rule of one character calls the lexer once for each.
		{"one character to a lexer", `<lexer><config><name>T</name></config><rules>
<state name="root">
<rule pattern="[a-z]"><usingself state="word"/></rule>
<rule pattern="\s"><token type="Text"/></rule>
</state>
<state name="word">
<rule pattern="if"><token type="Keyword"/></rule>
<rule pattern="[a-z]"><token type="Name"/></rule>
</state>
</rules></lexer>`, "if x\n"},
		{"a look behind that is not tracked", untracked(), "abcd qabcd yabcd abcx yabce\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ref, err := chroma.NewXMLLexer(fstest.MapFS{"t.xml": {Data: []byte(c.xml)}}, "t.xml")
			if err != nil {
				t.Fatal(err)
			}
			want := ""
			for _, tok := range merge(chromaTokens(ref, c.text, false)) {
				want += strings.Repeat(fmt.Sprintf("%d ", int(tok.Type)), len(tok.Value))
			}
			check := func(side, got string) {
				if got != want {
					t.Errorf("%s: a type for each character\n%s\nwant\n%s", side, got, want)
				}
			}
			check("Go", runGo(t, c.xml, c.text))
			for _, states := range []int{0, cCodeStates} {
				check(fmt.Sprintf("C with --code-states=%d", states), runC(t, c.xml, c.text, states))
			}
		})
	}
}

// TestCStack checks that calls inside each other up to RX_MAX_DEPTH fit in
// a stack of 1 MiB, where a group and where a whole match goes to another
// lexer, with automata as code and in tables.
func TestCStack(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no cc")
	}
	dir := xmlDir(t, map[string]string{"t.xml": `<lexer><config><name>T</name></config><rules>
<state name="root">
<rule pattern="(a)(.*)"><bygroups><token type="Keyword"/><usingself state="root"/></bygroups></rule>
<rule pattern="b.*"><usingself state="b"/></rule>
</state>
<state name="b">
<rule pattern="b"><token type="Name"/><push state="root"/></rule>
</state>
</rules></lexer>`})
	for _, states := range []int{0, cCodeStates} {
		out := filepath.Join(t.TempDir(), "c")
		if code := cAll(dir, out, states); code != 0 {
			t.Fatalf("errno %d", code)
		}
		src, err := filepath.Glob(filepath.Join(out, "*.c"))
		if err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(t.TempDir(), "stack")
		args := append([]string{"-std=c11", "-O2", "-w", "-I", out, "testdata/c/stack.c", "-o", bin}, src...)
		if b, err := exec.Command(cc, append(args, "-lpthread")...).CombinedOutput(); err != nil {
			t.Fatalf("cc: %v\n%.4000s", err, b)
		}
		if b, err := exec.Command(bin).CombinedOutput(); err != nil {
			t.Errorf("--code-states=%d: %v\n%s", states, err, b)
		}
	}
}

// runGo writes the lexer xml as Go and gives the type of each character of
// text.
func runGo(t *testing.T, xml, text string) string {
	t.Helper()
	l, err := readLexer(strings.NewReader(xml), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := writeGo(l, "main")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	lexer, main := filepath.Join(dir, "lexer.go"), filepath.Join(dir, "main.go")
	src := fmt.Sprintf(`package main

import (
	"fmt"

	"github.com/unixfile/reglex/rt"
)

func main() {
	for _, tok := range rt.Registered("T").Tokens(&rt.Run{}, %q, false) {
		for range tok.Value {
			fmt.Printf("%%d ", int(tok.Type))
		}
	}
}
`, text)
	for name, b := range map[string][]byte{lexer: b, main: []byte(src)} {
		if err := os.WriteFile(name, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command("go", "run", main, lexer).CombinedOutput()
	if err != nil {
		t.Fatalf("go run: %v\n%.4000s", err, out)
	}
	return string(out)
}

// runC is runGo for the C with automata of up to states states as code.
func runC(t *testing.T, xml, text string, states int) string {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no cc")
	}
	out := filepath.Join(t.TempDir(), "c")
	if code := cAll(xmlDir(t, map[string]string{"t.xml": xml}), out, states); code != 0 {
		t.Fatalf("errno %d", code)
	}
	main := filepath.Join(t.TempDir(), "main.c")
	src := fmt.Sprintf(`#define near
#define far
#include "reglex.h"
#include <stdio.h>

int main(void) {
	const char *s = %q;
	int32_t text[128], n = 0;
	for (; s[n]; n++)
		text[n] = s[n];
	rx_run r = {0};
	if (rx_tokens(&r, rx_find_lexer("T"), text, n, 0) != 0) {
		printf("%%s", r.trouble);
		return 1;
	}
	for (int32_t i = 0; i < r.out.n; i++)
		for (int32_t k = r.out.t[i].start; k < r.out.t[i].end; k++)
			printf("%%d ", (int)r.out.t[i].type);
	rx_run_free(&r);
	return 0;
}
`, text)
	if err := os.WriteFile(main, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(out, "*.c"))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "main")
	if b, err := exec.Command(cc, append([]string{"-std=c11", "-w", "-I", out, main, "-o", bin}, files...)...).CombinedOutput(); err != nil {
		t.Errorf("cc: %v\n%.2000s", err, b)
		return ""
	}
	b, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return string(b)
}
