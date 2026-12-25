package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// TestChromaFiles checks the copy of chroma's XML files, and that the
// binary holds all of it, against the chroma of go.mod.
func TestChromaFiles(t *testing.T) {
	embedded := chromaXML(t)
	for kind, dir := range map[string]string{"lexers": embedded, "styles": filepath.Join(embedded, "..", "..", "styles")} {
		want, err := filepath.Glob(filepath.Join(dir, "*.xml"))
		if err != nil || len(want) == 0 {
			t.Fatalf("%s: no XML files, %v", dir, err)
		}
		got := builtins(kind)
		if g, w := bases(got), bases(want); g != w {
			t.Errorf("chroma/%s holds other files than chroma: got %s, want %s", kind, g, w)
			continue
		}
		for i, f := range got {
			g, err := readInput(f)
			if err != nil {
				t.Fatal(err)
			}
			if w, err := os.ReadFile(want[i]); err != nil || string(g) != string(w) {
				t.Errorf("%s is not chroma's: %v", f, err)
			}
		}
	}
}

func TestFindInput(t *testing.T) {
	for _, tc := range []struct{ arg, file, trouble string }{
		{"json", builtin + "lexers/json.xml", ""},
		{"c#", builtin + "lexers/c#.xml", ""},
		{"abap", builtin + "lexers/abap.xml", ""},
		{"styles/abap", builtin + "styles/abap.xml", ""},
		{"json.xml", "json.xml", ""},
		{"./a//json.xml", filepath.Join("a", "json.xml"), ""},
		{"styles/mine.xml", filepath.Join("styles", "mine.xml"), ""},
		{"chroma://lexers/json.xml", filepath.Join("chroma:", "lexers", "json.xml"), ""},
		{"/dev/fd/3", filepath.FromSlash("/dev/fd/3"), ""},
		{"golang", "", "chroma has no XML lexer golang; its name here is go"},
		{"JSON", "", "chroma has no XML lexer JSON; its name here is json"},
		{"github", "", "chroma has no XML lexer github; the theme is styles/github"},
		{"haxe", "", "chroma has no XML lexer haxe"},
		{"", "", "chroma has no XML lexer "},
		{"styles/", "", "chroma has no theme "},
		{"styles/../lexers/json", "", "chroma has no theme ../lexers/json"},
	} {
		if file, trouble := findInput(tc.arg); file != tc.file || trouble != tc.trouble {
			t.Errorf("%q: got %q and %q, want %q and %q", tc.arg, file, trouble, tc.file, tc.trouble)
		}
	}
}

// TestBuiltinInputs checks which lexers a command line brings, where files
// on disk stand beside chroma's.
func TestBuiltinInputs(t *testing.T) {
	dir := xmlDir(t, map[string]string{
		"x.xml":    lexerXML("X", "JSON"),
		"y.xml":    lexerXML("Y", "CSS"),
		"json.xml": lexerXML("JSON", "JSON"),
	})
	x, y, own := filepath.Join(dir, "x.xml"), filepath.Join(dir, "y.xml"), filepath.Join(dir, "json.xml")
	css, json := builtin+"lexers/css.xml", builtin+"lexers/json.xml"
	for _, tc := range []struct{ names, want []string }{
		{[]string{"json", "json"}, []string{json}},
		{[]string{"html"}, []string{builtin + "lexers/html.xml", css, builtin + "lexers/javascript.xml"}},
		{[]string{x}, []string{x, own}},
		{[]string{y}, []string{y, css}},
		{[]string{x, "json"}, []string{x, json}},
	} {
		if got := inputsOf(t, tc.names...).lexers; !slices.Equal(got, tc.want) {
			t.Errorf("%v: got %v, want %v", tc.names, got, tc.want)
		}
	}

	in, code := readInputs([]string{own, "styles/github"}, true)
	n := len(builtins("lexers"))
	if code != 0 || len(in.lexers) != n || len(in.themes) != 1 {
		t.Fatalf("--all: errno %d, %d lexers and %d themes, want %d and 1", code, len(in.lexers), len(in.themes), n)
	}
	if !slices.Contains(in.lexers, own) || slices.Contains(in.lexers, json) {
		t.Error("--all: a file on disk does not take the place of chroma's of its name")
	}
	if f := in.index.called("json"); f != own {
		t.Errorf("--all: a call to json goes to %s, want %s", f, own)
	}
}

// TestWriteBuiltin checks that naming a lexer writes what its file does,
// and that an unknown name keeps everything from being written.
func TestWriteBuiltin(t *testing.T) {
	src := chromaXML(t)
	for _, cmd := range commands {
		a, b := filepath.Join(t.TempDir(), "out"), filepath.Join(t.TempDir(), "out")
		for out, names := range map[string][]string{
			a: {"erb", "styles/github"},
			b: {filepath.Join(src, "erb.xml"), filepath.Join(src, "..", "..", "styles", "github.xml")},
		} {
			if code := writeAll(args{cmd: cmd, out: out, names: names}); code != 0 {
				t.Fatalf("%s %v: errno %d", cmd, names, code)
			}
		}
		run(t, ".", "diff", "-r", a, b)
	}
	out := filepath.Join(t.TempDir(), "out")
	if code := writeAll(args{cmd: "js", out: out, names: []string{"json", "nonesuch"}}); code != syscall.ENOENT {
		t.Errorf("an unknown name: errno %d, want ENOENT", code)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("an unknown name: OUT was made")
	}
	if !strings.Contains(usage, "styles/github") {
		t.Error("the help does not show how to name a theme")
	}
}
