package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

const themeXML = `<style name="t"><entry type="Background" style="#ffffff bg:#000000"/><entry type="Keyword" style="bold #ff0000"/><entry type="Comment" style="italic"/></style>`

// lexerXML is a lexer named name that lexes "a" with the lexer calls.
func lexerXML(name, calls string) string {
	return `<lexer><config><name>` + name + `</name></config><rules><state name="root"><rule pattern="a"><using lexer="` + calls + `"/></rule></state></rules></lexer>`
}

func bases(files []string) string {
	var out []string
	for _, f := range files {
		out = append(out, filepath.Base(f))
	}
	return strings.Join(out, " ")
}

// TestInputs checks that lexers and themes are told apart in any order,
// that a file named twice counts once and that the lexers called come
// along. ERB delegates to HTML, which calls CSS and JavaScript.
func TestInputs(t *testing.T) {
	files := map[string]string{"theme.xml": themeXML, "bad.xml": "<lexer>", "note.xml": "text"}
	for _, f := range []string{"abap", "css", "erb", "html", "javascript", "json", "ruby"} {
		files[f+".xml"] = f + ".xml"
	}
	dir := xmlDir(t, files)
	for _, tc := range []struct{ files, lexers, themes string }{
		{"json.xml", "json.xml", ""},
		{"theme.xml", "", "theme.xml"},
		{"theme.xml json.xml ./json.xml abap.xml", "json.xml abap.xml", "theme.xml"},
		{"css.xml erb.xml", "css.xml erb.xml html.xml ruby.xml javascript.xml", ""},
		{"bad.xml", "bad.xml", ""},
	} {
		var named []string
		for _, f := range strings.Fields(tc.files) {
			named = append(named, dir+"/"+f)
		}
		in := inputsOf(t, named...)
		if l, th := bases(in.lexers), bases(in.themes); l != tc.lexers || th != tc.themes {
			t.Errorf("%s: lexers %q and themes %q, want %q and %q", tc.files, l, th, tc.lexers, tc.themes)
		}
	}
}

// TestInputsTwoDirs checks which lexer answers a call when two directories
// have one: the file named, else that of the directory named first.
func TestInputsTwoDirs(t *testing.T) {
	a := xmlDir(t, map[string]string{"x.xml": lexerXML("X", "Y"), "y.xml": lexerXML("Y", "Y")})
	b := xmlDir(t, map[string]string{"z.xml": lexerXML("Z", "Y"), "y.xml": lexerXML("Y", "Y")})
	for _, tc := range []struct{ files, want []string }{
		{[]string{a + "/x.xml", b + "/z.xml"}, []string{a + "/x.xml", b + "/z.xml", a + "/y.xml"}},
		{[]string{b + "/z.xml", a + "/x.xml"}, []string{b + "/z.xml", a + "/x.xml", b + "/y.xml"}},
		{[]string{a + "/x.xml", b + "/y.xml"}, []string{a + "/x.xml", b + "/y.xml"}},
	} {
		if got := inputsOf(t, tc.files...).lexers; !slices.Equal(got, tc.want) {
			t.Errorf("%v: got %v, want %v", tc.files, got, tc.want)
		}
	}
}

// TestWriteAll checks what each command writes, and that a wrong FILE
// keeps everything from being written.
func TestWriteAll(t *testing.T) {
	dir := xmlDir(t, map[string]string{"theme.xml": themeXML, "abnf.xml": "abnf.xml", "c#.xml": "c#.xml", "go.xml": "go.xml", "note.xml": "text"})
	run := func(cmd string, files ...string) (string, syscall.Errno) {
		out := filepath.Join(t.TempDir(), "out")
		for i := range files {
			files[i] = filepath.Join(dir, files[i])
		}
		return out, writeAll(args{cmd: cmd, out: out, names: files})
	}
	for _, tc := range []struct {
		cmd, files string
		want       string
	}{
		{"go", "go.xml c#.xml theme.xml", "LICENSE.reglex c_ go go_template theme.css"},
		{"dump", "abnf.xml c#.xml theme.xml", "LICENSE.reglex abnf.rlx c#.rlx theme.css"},
		{"js", "abnf.xml theme.xml", "LICENSE.reglex abnf.js all.js page.js reglex.js tables.js theme.css"},
		{"c", "theme.xml", "LICENSE.reglex theme.css"},
		{"js", "theme.xml", "LICENSE.reglex theme.css"},
	} {
		out, code := run(tc.cmd, strings.Fields(tc.files)...)
		if code != 0 {
			t.Errorf("%s %s: errno %d", tc.cmd, tc.files, code)
			continue
		}
		if got := strings.Join(names(t, out), " "); got != tc.want {
			t.Errorf("%s %s: got %s, want %s", tc.cmd, tc.files, got, tc.want)
		}
	}
	for _, tc := range []struct {
		file string
		want syscall.Errno
	}{
		{"nonesuch.xml", syscall.ENOENT},
		{"note.xml", syscall.EINVAL},
		{".", syscall.EISDIR},
	} {
		out, code := run("js", "abnf.xml", tc.file)
		if code != tc.want {
			t.Errorf("%s: errno %d, want %d", tc.file, code, tc.want)
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("%s: OUT was made", tc.file)
		}
	}
	// A glob without OUT before it must not harm its first file.
	first := filepath.Join(dir, "abnf.xml")
	if code := writeAll(args{cmd: "js", out: first, names: []string{filepath.Join(dir, "go.xml")}}); code != syscall.ENOTDIR {
		t.Errorf("OUT a file: errno %d, want ENOTDIR", code)
	}
}
