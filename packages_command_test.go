package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestPackageCommands checks what reglex python and reglex ruby write, short
// of compiling it, which TestPackages does.
func TestPackageCommands(t *testing.T) {
	own := filepath.Join(t.TempDir(), "github.xml")
	writeFile(t, own, []byte(`<style name="github"><entry type="Background" style="#123456 bg:#abcdef"/></style>`))
	for cmd, want := range map[string][]string{
		"python": {"LICENSE.reglex", "backend.py", "pyproject.toml", "c/html.c", "c/css.c", "c/all.c", "c/rt.c", "c/reglex.h", "c/reglex-glue.c",
			"reglex/__init__.py", "reglex/__init__.pyi", "reglex/__main__.py", "reglex/py.typed", "reglex/version.txt", "reglex/themes/dracula.css"},
		"ruby": {"LICENSE.reglex", "reglex.gemspec", "ext/reglex/extconf.rb", "ext/reglex/html.c", "ext/reglex/css.c", "ext/reglex/reglex-glue.c",
			"lib/reglex.rb", "lib/reglex/themes/dracula.css"},
	} {
		out := t.TempDir()
		if code := writeAll(args{cmd: cmd, out: out, names: []string{"html", own}}); code != 0 {
			t.Errorf("%s: errno %d", cmd, code)
			continue
		}
		for _, name := range want {
			if _, err := os.Stat(filepath.Join(out, name)); err != nil {
				t.Errorf("%s: %v", cmd, err)
			}
		}
		b, err := os.ReadFile(filepath.Join(out, packageForms[cmd].themes, "github.css"))
		if err != nil || !strings.Contains(string(b), "#123456") {
			t.Errorf("%s: the theme named does not replace chroma's: %v", cmd, err)
		}
	}
	if code := writeAll(args{cmd: "python", out: t.TempDir(), names: []string{"styles/github"}}); code != syscall.EINVAL {
		t.Errorf("a package without a lexer: errno %d", code)
	}
}

// TestPythonUsageIsDocopt checks the help of the Python package's command as
// TestUsageIsDocopt does reglex's.
func TestPythonUsageIsDocopt(t *testing.T) {
	uv, err := exec.LookPath("uv")
	if err != nil {
		t.Skip("uv is not installed")
	}
	b, err := packageFiles.ReadFile("python/src/reglex/__main__.py")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "usage")
	writeFile(t, path, []byte(strings.Split(string(b), `"""`)[1]))
	cmd := exec.Command(uv, "run", "--quiet", "--script", "testdata/docopt-check.py", path)
	cmd.Stdin = strings.NewReader("a.py\n--language=py\n--language py --theme=dracula -- a.py\n--fragment --language=py a.py\n--fragment a.py\n-h\n-V\n")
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

func TestPackageVersion(t *testing.T) {
	for _, tc := range []struct{ version, want string }{
		{"v1.2.3", "1.2.3"},
		{"v0.2.0-18-g7472ed5", "0.0.0.dev0+v0.2.0.18.g7472ed5"},
		{"v0.2.1-0.20261228-7472ed5+dirty", "0.0.0.dev0+v0.2.1.0.20261228.7472ed5.dirty"},
		{"(devel)", "0.0.0.dev0+devel"},
	} {
		if got := packageVersion(tc.version, "0.0.0.dev0+"); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.version, got, tc.want)
		}
	}
}
