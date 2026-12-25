package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// releaseRepo clones the repository into a new directory, with the files
// that a release is built from as they are here, in a commit that origin has.
func releaseRepo(t *testing.T) string {
	t.Helper()
	if _, err := os.Stat(".git"); err != nil {
		t.Skip("not a git repository")
	}
	dir := filepath.Join(t.TempDir(), "repo")
	run(t, ".", "git", "clone", "--quiet", "--shared", ".", dir)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, "release.sh", ".gitignore", "LICENSE", "licenses/chroma", "licenses/pygments")
	if err := os.MkdirAll(filepath.Join(dir, "licenses"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run(t, dir, "git", append([]string{"add"}, files...)...)
	commitEmpty(t, dir)
	run(t, dir, "git", "update-ref", "refs/remotes/origin/pushed", "HEAD")
	return dir
}

func commitEmpty(t *testing.T, dir string) {
	t.Helper()
	run(t, dir, "git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
		"commit", "--quiet", "--no-verify", "--allow-empty", "-m", "test")
}

func run(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return string(out)
}

// refused checks that release.sh fails with code and says says, and
// writes nothing.
func refused(t *testing.T, dir string, code int, says string, args ...string) {
	t.Helper()
	cmd := exec.Command("./release.sh", args...)
	cmd.Dir = dir
	msg, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != code || !strings.Contains(string(msg), says) {
		t.Errorf("release.sh %v: %v, want E%d with %q\n%s", args, err, code, says, msg)
	}
	if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
		t.Errorf("release.sh %v made release/", args)
	}
}

// TestReleaseRefuses checks the arguments and commits release.sh refuses.
func TestReleaseRefuses(t *testing.T) {
	dir := releaseRepo(t)
	refused(t, dir, 22, "unknown flag: --colour", "--colour")
	refused(t, dir, 22, "plan9/amd64", "plan9/amd64")

	commitEmpty(t, dir)
	refused(t, dir, 1, "origin lacks the commit")
	run(t, dir, "git", "tag", "v0.0.1")
	refused(t, dir, 1, "tagged", "--force")
	run(t, dir, "git", "reset", "--quiet", "--hard", "HEAD~1")

	if err := os.WriteFile(filepath.Join(dir, "README.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	refused(t, dir, 1, "uncommitted changes")
}

// TestRelease unpacks the tarball for this machine and writes C with it,
// without Go.
func TestRelease(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("release.sh needs GNU tar")
	}
	platform := runtime.GOOS + "/" + runtime.GOARCH
	dir := releaseRepo(t)
	// go build would take this file in, were it not for the clone.
	if err := os.WriteFile(filepath.Join(dir, "stray.go"), []byte("package stray\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	version := strings.TrimSpace(run(t, dir, "git", "describe", "--tags", "--always", "--dirty"))
	tarball := "release/reglex-" + version + "-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	if got := run(t, dir, "./release.sh", platform); got != tarball+"\n" {
		t.Fatalf("release.sh wrote %q, want %q", got, tarball)
	}

	at := t.TempDir()
	run(t, at, "tar", "-xzf", filepath.Join(dir, tarball))
	at = filepath.Join(at, "reglex")
	module := func(path string) string {
		return strings.TrimSpace(run(t, ".", "go", "list", "-m", "-f", "{{.Dir}}", path))
	}
	chroma, regexp2 := module("github.com/alecthomas/chroma/v3"), module("github.com/dlclark/regexp2/v2")
	for sub, from := range map[string]string{"lexers": "lexers/embedded", "styles": "styles"} {
		want, _ := filepath.Glob(filepath.Join(chroma, from, "*.xml"))
		got, _ := filepath.Glob(filepath.Join(at, sub, "*.xml"))
		if len(want) == 0 || len(got) != len(want) {
			t.Errorf("%s has %d XML files, chroma %d", sub, len(got), len(want))
		}
		for _, path := range want {
			sameFile(t, filepath.Join(at, sub, filepath.Base(path)), path)
		}
	}
	goroot := strings.TrimSpace(run(t, ".", "go", "env", "GOROOT"))
	for name, from := range map[string]string{
		"LICENSE":                 "LICENSE",
		"licenses/chroma":         filepath.Join(chroma, "COPYING"),
		"licenses/pygments":       "licenses/pygments",
		"licenses/regexp2":        filepath.Join(regexp2, "LICENSE"),
		"licenses/regexp2-attrib": filepath.Join(regexp2, "ATTRIB"),
		"licenses/go":             filepath.Join(goroot, "LICENSE"),
	} {
		sameFile(t, filepath.Join(at, name), from)
	}
	top, err := os.ReadDir(at)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range top {
		names = append(names, e.Name())
	}
	if want := []string{"LICENSE", "lexers", "licenses", "reglex", "styles"}; !slices.Equal(names, want) {
		t.Errorf("the tarball holds %v, want %v", names, want)
	}

	rev := strings.TrimSpace(run(t, dir, "git", "rev-parse", "HEAD"))
	if v := run(t, at, "./reglex", "-V"); !strings.Contains(v, "rev="+rev+"\n") || strings.Contains(v, "dirty") || strings.Contains(v, "pushed") {
		t.Errorf("reglex -V of a pushed, clean commit prints\n%s", v)
	}
	cmd := exec.Command("./reglex", "c", "out", "lexers/html.xml", "styles/github.xml")
	cmd.Dir, cmd.Env = at, []string{"PATH="}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("reglex c: %v\n%s", err, out)
	}
	for _, name := range []string{"html.c", "css.c", "javascript.c", "github.css"} {
		if _, err := os.Stat(filepath.Join(at, "out", name)); err != nil {
			t.Error(err)
		}
	}
	if cc, err := exec.LookPath("cc"); err == nil {
		sources, _ := filepath.Glob(filepath.Join(at, "out", "*.c"))
		run(t, filepath.Join(at, "out"), cc, append([]string{"-c"}, sources...)...)
	}

	commitEmpty(t, dir)
	run(t, dir, "./release.sh", "--force", platform)
	version = strings.TrimSpace(run(t, dir, "git", "describe", "--tags", "--always"))
	at = t.TempDir()
	run(t, at, "tar", "-xzf", filepath.Join(dir, "release/reglex-"+version+"-"+runtime.GOOS+"-"+runtime.GOARCH+".tar.gz"))
	if v := run(t, at, "reglex/reglex", "-V"); !strings.HasSuffix(v, "\npushed=no\n") {
		t.Errorf("reglex -V of a commit origin lacks prints\n%s", v)
	}
}

func sameFile(t *testing.T, got, want string) {
	t.Helper()
	a, err := os.ReadFile(got)
	if err != nil {
		t.Error(err)
		return
	}
	b, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Errorf("%s differs from %s", got, want)
	}
}
