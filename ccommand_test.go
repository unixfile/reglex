package main

import (
	"bytes"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// chromaXML gives the directory of chroma's XML lexers.
func chromaXML(t *testing.T) string {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/alecthomas/chroma/v3").Output()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(strings.TrimSpace(string(out)), "lexers", "embedded")
}

// xmlDir makes a directory of XML files, each a copy of one of chroma's
// or the text given.
func xmlDir(t *testing.T, files map[string]string) string {
	src := chromaXML(t)
	dir := t.TempDir()
	for name, from := range files {
		b := []byte(from)
		if strings.HasSuffix(from, ".xml") {
			var err error
			if b, err = os.ReadFile(filepath.Join(src, from)); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func names(t *testing.T, dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	return out
}

// TestCCommand checks that reglex c writes a directory that a C compiler
// builds alone, and that its lexer runs.
func TestCCommand(t *testing.T) {
	dir := xmlDir(t, map[string]string{"abnf.xml": "abnf.xml", "abap.xml": "abap.xml"})
	out := filepath.Join(t.TempDir(), "c")
	if code := cAll(dir, out, cCodeStates); code != 0 {
		t.Fatalf("errno %d", code)
	}
	want := []string{"abap.c", "abnf.c", "all.c", "reglex.h", "rt.c", "tables.c"}
	if got := names(t, out); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	rt, _ := os.ReadFile("crt/rt.c")
	if got, _ := os.ReadFile(filepath.Join(out, "rt.c")); !bytes.Equal(got, rt) {
		t.Error("rt.c is not crt/rt.c")
	}
	all, _ := os.ReadFile(filepath.Join(out, "all.c"))
	if !bytes.Contains(all, []byte("&rx_lexer_abap,\n\t&rx_lexer_abnf,\n")) {
		t.Errorf("all.c lists not both lexers in order:\n%s", all)
	}
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("no cc")
	}
	main := filepath.Join(t.TempDir(), "main.c")
	os.WriteFile(main, []byte(`#include "reglex.h"
#include <stdio.h>

int main(void) {
	const char *s = "rule = \"a\"\n";
	int32_t text[64], n = 0;
	for (; s[n]; n++)
		text[n] = s[n];
	rx_run r = {0};
	if (rx_tokens(&r, rx_find_lexer("ABNF"), text, n, 0) != 0)
		return 1;
	printf("%d\n", r.out.n);
	rx_run_free(&r);
	return 0;
}
`), 0o644)
	bin := filepath.Join(t.TempDir(), "main")
	args := []string{"-std=c11", "-w", "-I", out, main}
	for _, f := range want {
		if strings.HasSuffix(f, ".c") {
			args = append(args, filepath.Join(out, f))
		}
	}
	if b, err := exec.Command("cc", append(args, "-o", bin)...).CombinedOutput(); err != nil {
		t.Fatalf("cc: %v\n%s", err, b)
	}
	b, err := exec.Command(bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(b)); got == "0" {
		t.Error("ABNF gave no tokens")
	}
}

// TestCCommandNames checks that a file whose C name is taken is left out
// with EEXIST, and the rest are written.
func TestCCommandNames(t *testing.T) {
	dir := xmlDir(t, map[string]string{"a_b.xml": "abnf.xml", "a-b.xml": "abnf.xml", "rt.xml": "abap.xml", "abap.xml": "abap.xml"})
	out := t.TempDir()
	if code := cAll(dir, out, cCodeStates); code != syscall.EEXIST {
		t.Fatalf("errno %d, want EEXIST", code)
	}
	want := []string{"a_b.c", "abap.c", "all.c", "reglex.h", "rt.c", "tables.c"}
	if got := names(t, out); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	rt, _ := os.ReadFile("crt/rt.c")
	if got, _ := os.ReadFile(filepath.Join(out, "rt.c")); !bytes.Equal(got, rt) {
		t.Error("rt.xml's C took the runtime's rt.c")
	}
}

// TestCCommandTrouble checks that a file that does not translate gives
// EINVAL and the rest are written, and that a directory without XML files
// gives ENOENT and writes nothing.
func TestCCommandTrouble(t *testing.T) {
	dir := xmlDir(t, map[string]string{"bad.xml": "<lexer>", "abap.xml": "abap.xml"})
	out := t.TempDir()
	if code := cAll(dir, out, cCodeStates); code != syscall.EINVAL {
		t.Fatalf("errno %d, want EINVAL", code)
	}
	want := []string{"abap.c", "all.c", "reglex.h", "rt.c", "tables.c"}
	if got := names(t, out); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	out = filepath.Join(t.TempDir(), "c")
	if code := cAll(t.TempDir(), out, cCodeStates); code != syscall.ENOENT {
		t.Fatalf("errno %d, want ENOENT", code)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("an empty directory made OUT")
	}
}

// TestCCommandCodeStates checks that --code-states decides which of
// abap's three automata are written as code: none at 0, the two under
// the default cap, and all three at max. The others are tables at 0, and
// rows over any other cap.
func TestCCommandCodeStates(t *testing.T) {
	dir := xmlDir(t, map[string]string{"abap.xml": "abap.xml"})
	for _, tc := range []struct{ states, code, tables, rows int }{
		{0, 0, 3, 0},
		{cCodeStates, 2, 0, 1},
		{math.MaxInt, 3, 0, 0},
	} {
		out := filepath.Join(t.TempDir(), "c")
		if code := cAll(dir, out, tc.states); code != 0 {
			t.Fatalf("%d: errno %d", tc.states, code)
		}
		src, err := os.ReadFile(filepath.Join(out, "abap.c"))
		if err != nil {
			t.Fatal(err)
		}
		var code, tables, rows int
		for _, line := range strings.Split(string(src), "\n") {
			switch {
			case !strings.HasPrefix(line, "static const rx_dfa "):
			case strings.Contains(line, "_run, "):
				code++
			case strings.Contains(line, "_rows, "):
				rows++
			default:
				tables++
			}
		}
		if code != tc.code || tables != tc.tables || rows != tc.rows {
			t.Errorf("%d: %d automata as code, %d as tables and %d as rows, want %d, %d and %d", tc.states, code, tables, rows, tc.code, tc.tables, tc.rows)
		}
	}
}

// TestCCommandLangs checks that --lang writes the lexers named and those
// they call, and nothing when a name is unknown. ERB delegates to HTML,
// which calls CSS and JavaScript.
func TestCCommandLangs(t *testing.T) {
	files := map[string]string{"bad.xml": "<lexer>"}
	for _, f := range []string{"abap", "abnf", "c#", "css", "erb", "html", "javascript", "json", "rpm_spec", "ruby"} {
		files[f+".xml"] = f + ".xml"
	}
	dir := xmlDir(t, files)
	runtime := []string{"all.c", "reglex.h", "rt.c", "tables.c"}
	for _, tc := range []struct {
		langs, want []string
	}{
		{[]string{"ABNF"}, []string{"abnf.c"}},
		{[]string{"c#"}, []string{"c_.c"}},
		{[]string{"csharp"}, []string{"c_.c"}},
		{[]string{"json.xml", "abap", "ABAP"}, []string{"abap.c", "json.c"}},
		{[]string{"ERB"}, []string{"css.c", "erb.c", "html.c", "javascript.c", "ruby.c"}},
	} {
		out := filepath.Join(t.TempDir(), "c")
		if code := cAll(dir, out, 0, tc.langs...); code != 0 {
			t.Errorf("%v: errno %d", tc.langs, code)
			continue
		}
		want := slices.Sorted(slices.Values(append(slices.Clone(runtime), tc.want...)))
		if got := names(t, out); !slices.Equal(got, want) {
			t.Errorf("%v: got %v, want %v", tc.langs, got, want)
		}
		all, _ := os.ReadFile(filepath.Join(out, "all.c"))
		if n := bytes.Count(all, []byte("\t&rx_lexer_")); n != len(tc.want) {
			t.Errorf("%v: all.c lists %d lexers, want %d", tc.langs, n, len(tc.want))
		}
	}
	out := filepath.Join(t.TempDir(), "c")
	if code := cAll(dir, out, 0, "ABNF", "nonesuch"); code != syscall.ENOENT {
		t.Errorf("an unknown name: errno %d, want ENOENT", code)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("an unknown name made OUT")
	}
	if code := cAll(dir, out, 0, "bad"); code != syscall.EINVAL {
		t.Errorf("a file that does not translate: errno %d, want EINVAL", code)
	}
}

// TestCCallNames checks that the C alone, with no resolver, finds a lexer
// that a call names by another case or an alias: HTML calls JavaScript by
// "Javascript", and Markdown a code block's lexer by its text.
func TestCCallNames(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no cc")
	}
	out := filepath.Join(t.TempDir(), "c")
	if code := cAll(chromaXML(t), out, 0, "HTML", "Markdown", "JSON"); code != 0 {
		t.Fatalf("errno %d", code)
	}
	main := filepath.Join(t.TempDir(), "main.c")
	os.WriteFile(main, []byte(`#include "reglex.h"
#include <stdio.h>

/* numbers counts the number tokens of text, which only the called lexer
   gives. */
static int numbers(const char *name, const char *s) {
	int32_t text[128], n = 0;
	for (; s[n]; n++)
		text[n] = s[n];
	rx_run r = {0};
	if (rx_tokens(&r, rx_find_lexer(name), text, n, 0) != 0) {
		printf("%s: %s\n", name, r.trouble);
		return -1;
	}
	int count = 0;
	for (int32_t i = 0; i < r.out.n; i++)
		count += r.out.t[i].type / 100 == 32;
	rx_run_free(&r);
	return count;
}

int main(void) {
	int html = numbers("html", "<script>let x = 1</script>\n");
	int md = numbers("md", "`+"```JSON\\n[1, 2]\\n```\\n"+`");
	printf("%d %d\n", html, md);
	return 0;
}
`), 0o644)
	src, err := filepath.Glob(filepath.Join(out, "*.c"))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "main")
	if b, err := exec.Command(cc, append([]string{"-std=c11", "-w", "-I", out, main, "-o", bin}, src...)...).CombinedOutput(); err != nil {
		t.Fatalf("cc: %v\n%s", err, b)
	}
	b, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(b)); got != "1 2" {
		t.Errorf("numbers in HTML's script and Markdown's JSON: got %s, want 1 2", got)
	}
}
