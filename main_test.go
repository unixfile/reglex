package main

import (
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	one := []string{"a.xml"}
	for _, tc := range []struct {
		line string
		want args
	}{
		{"", args{dir: ".", codeStates: cCodeStates}},
		{"-C x", args{dir: "x", codeStates: cCodeStates}},
		{"-Cx", args{dir: "x", codeStates: cCodeStates}},
		{"go out a.xml", args{cmd: "go", dir: ".", codeStates: cCodeStates, out: "out", names: one}},
		{"dump out a.xml", args{cmd: "dump", dir: ".", codeStates: cCodeStates, out: "out", names: one}},
		{"js out a.xml b.xml", args{cmd: "js", dir: ".", codeStates: cCodeStates, out: "out", names: []string{"a.xml", "b.xml"}}},
		{"c -- -out -a.xml", args{cmd: "c", dir: ".", codeStates: cCodeStates, out: "-out", names: []string{"-a.xml"}}},
		{"c --code-states=2500 out a.xml", args{cmd: "c", dir: ".", codeStates: 2500, out: "out", names: one}},
		{"c --code-states 0 out a.xml", args{cmd: "c", dir: ".", out: "out", names: one}},
		{"c out a.xml --code-states=max", args{cmd: "c", dir: ".", codeStates: math.MaxInt, out: "out", names: one}},
		{"js out --all", args{cmd: "js", dir: ".", codeStates: cCodeStates, out: "out", names: []string{}, all: true}},
		{"js --all out styles/github", args{cmd: "js", dir: ".", codeStates: cCodeStates, out: "out", names: []string{"styles/github"}, all: true}},
		{"-h", args{dir: ".", codeStates: cCodeStates, help: true}},
		{"dump --help", args{dir: ".", codeStates: cCodeStates, help: true}},
		{"--version", args{dir: ".", codeStates: cCodeStates, version: true}},
	} {
		got, err := parseArgs(strings.Fields(tc.line))
		if err != nil {
			t.Errorf("%q: %v", tc.line, err)
		} else if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: got %+v, want %+v", tc.line, got, tc.want)
		}
	}
}

func TestParseArgsFails(t *testing.T) {
	for _, tc := range []struct{ line, want string }{
		{"-x", "unknown flag: -x"},
		{"-status", "unknown flag: -status"},
		{"-C", "-C needs a value"},
		{"dump", "no directory to write to"},
		{"js out", "no lexer or theme to write into out"},
		{"js --all", "no directory to write to"},
		{"--all", "--all needs a command, eg reglex js --all OUT"},
		{"lex", "unknown command: lex"},
		{"js -C x out a.xml", "-C goes with a lexer on stdin; js finds lexers beside those named"},
		{"c --code-states", "--code-states needs a value"},
		{"c --code-states=-1 out a.xml", `--code-states takes a count of states or max, not "-1"`},
		{"c --code-states=all out a.xml", `--code-states takes a count of states or max, not "all"`},
		{"c --code-states= out a.xml", `--code-states takes a count of states or max, not ""`},
		{"js --code-states=3 out a.xml", "--code-states goes with c alone"},
		{"python --code-states=3 out a.xml", "--code-states goes with c alone"},
		{"ruby out", "no lexer or theme to write into out"},
		{"--code-states=3", "--code-states goes with c alone"},
	} {
		_, err := parseArgs(strings.Fields(tc.line))
		if err == nil || err.Error() != tc.want {
			t.Errorf("%q: got %v, want %s", tc.line, err, tc.want)
		}
	}
}

// TestUsageIsDocopt checks the help with docopt-ng, and that it accepts
// the command lines reglex takes. docopt cannot say that FILE comes on
// stdin, so the check drops "< FILE".
func TestUsageIsDocopt(t *testing.T) {
	uv, err := exec.LookPath("uv")
	if err != nil {
		t.Skip("uv is not installed")
	}
	path := filepath.Join(t.TempDir(), "usage")
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(usage, " < FILE", "")), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(uv, "run", "--quiet", "--script", "testdata/docopt-check.py", path)
	cmd.Stdin = strings.NewReader("\n-C x\ngo out a.xml\njs out a.xml b.xml\ndump out a.xml\nc out a.xml\nc -- -out a.xml\nc --code-states=max out a.xml b.xml\npython out a.xml\nruby --all out\ncompact --all out\njs --all out\nc out --all styles/github\n-h\n--help\n-V\n--version\n")
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee) && ee.ExitCode() == 22:
		t.Errorf("docopt-ng:\n%s", out)
	default:
		t.Skipf("uv could not run docopt-ng: %v\n%s", err, out)
	}
}

func TestIsTerminal(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	file, err := os.Open("main.go")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	for _, f := range []*os.File{null, file, r} {
		if isTerminal(f) {
			t.Errorf("%s is a terminal", f.Name())
		}
	}
	pty, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pty: %v", err)
	}
	defer pty.Close()
	if !isTerminal(pty) {
		t.Error("/dev/ptmx is not a terminal")
	}
}

// TestReadmeHelp checks that the README shows the help as it is.
func TestReadmeHelp(t *testing.T) {
	b, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "```\n"+usage+"```\n") {
		t.Error("README.md does not have the text of reglex -h")
	}
}

// TestVersionNamesChroma checks that reglex -V gives the chroma of go.mod.
func TestVersionNamesChroma(t *testing.T) {
	dir := t.TempDir()
	run(t, ".", "go", "build", "-o", filepath.Join(dir, "reglex"), ".")
	want := "\nchroma=" + strings.TrimSpace(run(t, ".", "go", "list", "-m", "-f", "{{.Version}}", "github.com/alecthomas/chroma/v3")) + "\n"
	if v := run(t, dir, "./reglex", "-V"); !strings.Contains(v, want) {
		t.Errorf("reglex -V gives %q, want %q in it", v, want)
	}
}

// TestHeaders checks that each generated file names reglex's and chroma's
// versions on its first line, in the form by which Go's tools know it.
func TestHeaders(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "reglex")
	run(t, ".", "go", "build", "-ldflags=-X main.described=v9.8.7", "-o", bin, ".")
	chroma := strings.TrimSpace(run(t, ".", "go", "list", "-m", "-f", "{{.Version}}", "github.com/alecthomas/chroma/v3"))
	for target, files := range map[string][]string{
		"go": {"json/lexer.go", "github.css"},
		"c":  {"json.c", "all.c", "tables.c", "github.css"},
		"js": {"json.js", "all.js", "tables.js", "github.css"},
	} {
		run(t, ".", bin, target, filepath.Join(dir, target), "json", "styles/github")
		for _, name := range files {
			b, err := os.ReadFile(filepath.Join(dir, target, name))
			if err != nil {
				t.Error(err)
				continue
			}
			first, _, _ := strings.Cut(string(b), "\n")
			if strings.HasPrefix(first, "/* ") {
				first = "// " + strings.TrimSuffix(strings.TrimPrefix(first, "/* "), " */")
			}
			if !strings.HasPrefix(first, "// Code generated by reglex v9.8.7 from ") || !strings.HasSuffix(first, " of chroma "+chroma+". DO NOT EDIT.") {
				t.Errorf("%s %s begins with %q", target, name, first)
			}
		}
	}
}
