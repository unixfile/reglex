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
	for _, tc := range []struct {
		line string
		want args
	}{
		{"", args{dir: ".", pkg: "lexers", codeStates: cCodeStates}},
		{"-C x", args{dir: "x", pkg: "lexers", codeStates: cCodeStates}},
		{"-Cx", args{dir: "x", pkg: "lexers", codeStates: cCodeStates}},
		{"gen --package=p -C x", args{cmd: "gen", dir: "x", pkg: "p", codeStates: cCodeStates}},
		{"gen --package p", args{cmd: "gen", dir: ".", pkg: "p", codeStates: cCodeStates}},
		{"-C x gen", args{cmd: "gen", dir: "x", pkg: "lexers", codeStates: cCodeStates}},
		{"dump out", args{cmd: "dump", dir: ".", pkg: "lexers", codeStates: cCodeStates, out: "out"}},
		{"c -C x -- -out", args{cmd: "c", dir: "x", pkg: "lexers", codeStates: cCodeStates, out: "-out"}},
		{"c --code-states=2500 out", args{cmd: "c", dir: ".", pkg: "lexers", codeStates: 2500, out: "out"}},
		{"c --code-states 0 out", args{cmd: "c", dir: ".", pkg: "lexers", out: "out"}},
		{"c --code-states=max out", args{cmd: "c", dir: ".", pkg: "lexers", codeStates: math.MaxInt, out: "out"}},
		{"js -C x --lang=Go out", args{cmd: "js", dir: "x", pkg: "lexers", codeStates: cCodeStates, langs: []string{"Go"}, out: "out"}},
		{"c --lang=Go --lang c# out", args{cmd: "c", dir: ".", pkg: "lexers", codeStates: cCodeStates, langs: []string{"Go", "c#"}, out: "out"}},
		{"-h", args{dir: ".", pkg: "lexers", codeStates: cCodeStates, help: true}},
		{"dump --help", args{dir: ".", pkg: "lexers", codeStates: cCodeStates, help: true}},
		{"--version", args{dir: ".", pkg: "lexers", codeStates: cCodeStates, version: true}},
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
		{"gen --package", "--package needs a value"},
		{"gen --package=", "--package needs a name"},
		{"--package=p", "--package names the Go package, which only gen writes"},
		{"dump", "no directory to write to"},
		{"dump a b", "unknown argument: b"},
		{"gen out", "unknown argument: out"},
		{"lex", "unknown argument: lex"},
		{"c --code-states", "--code-states needs a value"},
		{"c --code-states=-1 out", `--code-states takes a count of states or max, not "-1"`},
		{"c --code-states=all out", `--code-states takes a count of states or max, not "all"`},
		{"c --code-states= out", `--code-states takes a count of states or max, not ""`},
		{"c --lang", "--lang needs a value"},
		{"c --lang= out", "--lang needs a name"},
		{"dump --lang=Go out", "--lang names a lexer for c or js, the only commands that take it"},
		{"js", "no directory to write to"},
		{"js --code-states=3 out", "--code-states caps the C, which only c writes"},
		{"gen --code-states=10", "--code-states caps the C, which only c writes"},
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
	cmd.Stdin = strings.NewReader("\n-C x\ngen\ngen --package=p -C x\ngen --package p\ndump out\nc -C x -- -out\nc --code-states=max out\nc --code-states=10 -C x out\nc --lang=Go out\nc --lang=Go --lang=C -C x out\njs out\njs --lang=Go -C x out\n-h\n--help\n-V\n--version\n")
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
