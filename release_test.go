package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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
	var files []string
	for _, pattern := range []string{"*.go", "rt/*.go", "compact/*.*", "chroma/*/*.xml", "npm/*"} {
		found, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	files = append(files, "js/reglex.js", "crt/reglex.h", "crt/rt.c", "release.sh", ".gitignore", "LICENSE", "licenses/chroma", "licenses/pygments")
	for _, sub := range []string{"licenses", "chroma/lexers", "chroma/styles", "npm", "js", "crt", "rt", "compact"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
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
	if got, want := run(t, dir, "./release.sh", platform), tarball+"\nrelease/SHA256SUMS\n"; got != want {
		t.Fatalf("release.sh wrote %q, want %q", got, want)
	}

	at := t.TempDir()
	run(t, at, "tar", "-xzf", filepath.Join(dir, tarball))
	at = filepath.Join(at, "reglex")
	module := func(path string) string {
		return strings.TrimSpace(run(t, ".", "go", "list", "-m", "-f", "{{.Dir}}", path))
	}
	chroma, regexp2 := module("github.com/alecthomas/chroma/v3"), module("github.com/dlclark/regexp2/v2")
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
	if want := []string{"LICENSE", "VERSION", "licenses", "reglex"}; !slices.Equal(names, want) {
		t.Errorf("the tarball holds %v, want %v", names, want)
	}

	v := run(t, at, "./reglex", "-V")
	if want := releaseVersion(t, dir, version); v != want {
		t.Errorf("reglex -V of a pushed, clean commit prints\n%s\nwant\n%s", v, want)
	}
	if b, err := os.ReadFile(filepath.Join(at, "VERSION")); err != nil || string(b) != v {
		t.Errorf("VERSION, %v, is not what reglex -V prints:\n%s", err, b)
	}
	cmd := exec.Command("./reglex", "c", "out", "html", "styles/github")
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

// releaseVersion is what VERSION and reglex -V say of the commit of dir, one
// that origin has.
func releaseVersion(t *testing.T, dir, version string) string {
	t.Helper()
	chroma := strings.TrimSpace(run(t, ".", "go", "list", "-m", "-f", "{{.Version}}", "github.com/alecthomas/chroma/v3"))
	return "url=https://github.com/unixfile/reglex\nrev=" + strings.TrimSpace(run(t, dir, "git", "rev-parse", "HEAD")) +
		"\nversion=" + version + "\nchroma=" + chroma + "\n"
}

// fewLexers leaves the repository in dir with JSON, HTML and those HTML
// calls, so that all its lexers are written fast, in a commit that origin has.
func fewLexers(t *testing.T, dir string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "chroma/lexers/*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	rm := []string{"rm", "--quiet", "--"}
	for _, f := range files {
		if !slices.Contains([]string{"css.xml", "html.xml", "javascript.xml", "json.xml"}, filepath.Base(f)) {
			rm = append(rm, f)
		}
	}
	run(t, dir, "git", rm...)
	commitEmpty(t, dir)
	run(t, dir, "git", "update-ref", "refs/remotes/origin/pushed", "HEAD")
}

// heredoc gives the text that the shell example of a doc writes to name.
func heredoc(t *testing.T, doc, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), "cat >"+name+" <<'EOF'\n")
	text, _, end := strings.Cut(rest, "\nEOF\n")
	if !ok || !end {
		t.Fatalf("%s writes no %s", doc, name)
	}
	return []byte(text + "\n")
}

// TestReleaseGo writes the module reglex-go of a few lexers, and leaves the
// sums of the other files alone.
func TestReleaseGo(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	dir := releaseRepo(t)
	fewLexers(t, dir)
	if got, want := run(t, dir, "./release.sh", "go"), "release/reglex-go\n"; got != want {
		t.Fatalf("release.sh wrote %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "release/SHA256SUMS")); err == nil {
		t.Error("release.sh go wrote SHA256SUMS")
	}
	at := filepath.Join(dir, "release/reglex-go")
	version := strings.TrimSpace(run(t, dir, "git", "describe", "--tags", "--always"))
	if b, err := os.ReadFile(filepath.Join(at, "VERSION")); err != nil || string(b) != releaseVersion(t, dir, version) {
		t.Errorf("VERSION, %v, is\n%s", err, b)
	}
	for _, name := range []string{"LICENSE", "README.md", "doc.go", "json/lexer.go", "html/calls.go"} {
		if _, err := os.Stat(filepath.Join(at, name)); err != nil {
			t.Error(err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(at, "go.mod")); err != nil || !strings.Contains(string(b), "reglex => "+dir) {
		t.Errorf("go.mod of a commit without a tag does not point at the directory: %v\n%s", err, b)
	}
}

// TestReleaseCompact writes the module reglex-compact and runs its own test.
func TestReleaseCompact(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	dir := releaseRepo(t)
	if got, want := run(t, dir, "./release.sh", "compact"), "release/reglex-compact\n"; got != want {
		t.Fatalf("release.sh wrote %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "release/SHA256SUMS")); err == nil {
		t.Error("release.sh compact wrote SHA256SUMS")
	}
	at := filepath.Join(dir, "release/reglex-compact")
	version := strings.TrimSpace(run(t, dir, "git", "describe", "--tags", "--always"))
	if b, err := os.ReadFile(filepath.Join(at, "VERSION")); err != nil || string(b) != releaseVersion(t, dir, version) {
		t.Errorf("VERSION, %v, is\n%s", err, b)
	}
	readme, err := os.ReadFile(filepath.Join(at, "README.md"))
	if err != nil || strings.Contains(string(readme), "CHROMA") {
		t.Errorf("README.md, %v, does not name chroma's version", err)
	}
	sums, err := os.ReadFile("go.sum")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(at, "go.sum"), sums)
	// go mod tidy, which the release runs, would need the network here.
	run(t, at, "go", "test", "-mod=mod", "./...")
}

// TestReleaseLexers unpacks the archives of the lexers as C and as
// JavaScript and runs the docs' example with each.
func TestReleaseLexers(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("release.sh needs GNU tar")
	}
	dir := releaseRepo(t)
	fewLexers(t, dir)
	version := strings.TrimSpace(run(t, dir, "git", "describe", "--tags", "--always", "--dirty"))
	run(t, dir, "./release.sh", "js", "c")
	run(t, filepath.Join(dir, "release"), "sha256sum", "--check", "--strict", "SHA256SUMS")
	sums, err := os.ReadFile(filepath.Join(dir, "release/SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(sums), "\n"); n != 2 {
		t.Errorf("SHA256SUMS holds %d files, want 2:\n%s", n, sums)
	}

	// Another run writes the same bytes.
	run(t, dir, "./release.sh", "c", "js")
	if again, _ := os.ReadFile(filepath.Join(dir, "release/SHA256SUMS")); !bytes.Equal(again, sums) {
		t.Errorf("a second run wrote other files:\n%s\nthan the first:\n%s", again, sums)
	}

	for _, target := range []string{"c", "js"} {
		at := t.TempDir()
		suffix := map[string]string{"c": "xz", "js": "gz"}[target]
		run(t, at, "tar", "-xf", filepath.Join(dir, "release/reglex-"+version+"-"+target+".tar."+suffix))
		// The examples have the lexers in out.
		out := filepath.Join(at, "out")
		if err := os.Rename(filepath.Join(at, "reglex-"+target), out); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(filepath.Join(out, "VERSION")); err != nil || string(b) != releaseVersion(t, dir, version) {
			t.Errorf("%s: VERSION, %v, holds\n%s", target, err, b)
		}
		notice, err := os.ReadFile(filepath.Join(out, noticeFile))
		if err != nil || !strings.Contains(string(notice), chromaLicense) || !strings.Contains(string(notice), pygmentsLicense) {
			t.Errorf("%s: %s, %v, lacks a license", target, noticeFile, err)
		}
		sources, _ := filepath.Glob(filepath.Join(out, "*.[chj]*"))
		for _, name := range sources {
			b, err := os.ReadFile(name)
			if first, _, _ := strings.Cut(string(b), "\n"); err != nil || !strings.Contains(first, " reglex "+version) {
				t.Errorf("%s, %v, does not name %s first: %s", filepath.Base(name), err, version, first)
			}
		}
		tables := map[string]string{"c": "\nconst char rx_version[] = %q;\n", "js": "\nexport const VERSION = %q;\n"}[target]
		if b, err := os.ReadFile(filepath.Join(out, "tables."+target)); err != nil || !strings.Contains(string(b), fmt.Sprintf(tables, version)) {
			t.Errorf("tables.%s, %v, does not hold %s", target, err, version)
		}
		var got string
		switch target {
		case "c":
			cc, err := exec.LookPath("cc")
			if err != nil {
				t.Log("no C compiler, so the C is not run")
				continue
			}
			writeFile(t, filepath.Join(at, "main.c"), heredoc(t, "doc/c.md", "main.c"))
			sources, _ := filepath.Glob(filepath.Join(out, "*.c"))
			run(t, at, cc, append([]string{"-std=c99", "-Iout", "main.c"}, sources...)...)
			cmd := exec.Command("./a.out")
			cmd.Dir, cmd.Stdin = at, strings.NewReader(`{"a": 1}`+"\n")
			b, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("the example in C: %v\n%s", err, b)
			}
			got = string(b)
		case "js":
			node, err := exec.LookPath("node")
			if err != nil {
				t.Log("no node, so the JavaScript is not run")
				continue
			}
			writeFile(t, filepath.Join(at, "main.mjs"), heredoc(t, "README.md", "main.mjs"))
			got = run(t, at, node, "main.mjs")
		}
		// The C prints positions, the JavaScript texts.
		if want := map[string]string{"c": "2014 1 to 4\n", "js": `"a"`}[target]; got == "" || !strings.Contains(got, want) {
			t.Errorf("%s: the example prints\n%s", target, got)
		}
	}
}

// TestReleaseNpm installs the npm package as npm does, by unpacking it, and
// runs the example of its README.
func TestReleaseNpm(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("release.sh needs GNU tar")
	}
	dir := releaseRepo(t)
	fewLexers(t, dir)
	run(t, dir, "git", "tag", "v9.8.7")
	refused(t, dir, 1, "not with the tag v9.8.7", "npm")
	run(t, dir, "git", "tag", "-d", "v9.8.7")
	of := strings.TrimSpace(run(t, dir, "go", "list", "-m", "-f", "{{.Version}}", "github.com/alecthomas/chroma/v3"))
	tag := func(changelog string) {
		t.Helper()
		writeFile(t, filepath.Join(dir, "CHANGELOG.md"), []byte(changelog))
		run(t, dir, "git", "add", "CHANGELOG.md")
		commitEmpty(t, dir)
		run(t, dir, "git", "update-ref", "refs/remotes/origin/pushed", "HEAD")
		run(t, dir, "git", "tag", "v9.8.7")
	}
	// The older versions name chroma's, and the one of the tag does not.
	tag("# Changelog\n\n## v9.8.7\n\n- One\n\n## v9.8.6\n\nOf chroma " + of + ".\n\n## v9.8.5\n\nOf chroma " + of + ".\n")
	refused(t, dir, 1, "does not say that v9.8.7 is of chroma "+of, "npm")
	run(t, dir, "git", "tag", "-d", "v9.8.7")
	tag("# Changelog\n\n## v9.8.7\n\nOf chroma " + of + ".\n\n- One\n\n## v9.8.6\n")
	run(t, dir, "./release.sh", "npm")
	tgz := filepath.Join(dir, "release/reglex-v9.8.7-npm.tgz")
	run(t, filepath.Join(dir, "release"), "sha256sum", "--check", "--strict", "SHA256SUMS")

	at := t.TempDir()
	run(t, at, "mkdir", "node_modules")
	run(t, at, "tar", "-xzf", tgz, "-C", "node_modules")
	pkg := filepath.Join(at, "node_modules/reglex")
	if err := os.Rename(filepath.Join(at, "node_modules/package"), pkg); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"LICENSE", "LICENSE.reglex", "README.md", "VERSION", "all.js", "json.js", "lexer.d.ts", "page.d.ts", "page.js", "reglex.d.ts", "reglex.js", "tables.js"} {
		if _, err := os.Stat(filepath.Join(pkg, name)); err != nil {
			t.Error(err)
		}
	}
	var meta struct{ Version, Chroma string }
	b, err := os.ReadFile(filepath.Join(pkg, "package.json"))
	if err := errors.Join(err, json.Unmarshal(b, &meta)); err != nil || meta.Version != "9.8.7" || meta.Chroma != of {
		t.Errorf("package.json, %v, has version %q and chroma %q", err, meta.Version, meta.Chroma)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node, so the package is not run")
	}
	readme, err := os.ReadFile("npm/README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(readme), "```js\n")
	example, _, ok := strings.Cut(rest, "```")
	if !ok {
		t.Fatal("npm/README.md has no example")
	}
	writeFile(t, filepath.Join(at, "main.mjs"), []byte(example))
	if got := run(t, at, node, "main.mjs"); !strings.Contains(got, `NameTag "\"a\""`) {
		t.Errorf("the README's example prints\n%s", got)
	}
	writeFile(t, filepath.Join(at, "all.mjs"), []byte(`import { find, matchFilename, VERSION } from "reglex/all";
import html from "reglex/html";
console.log(find("html") === html, matchFilename("a.json").name, VERSION);
for (const m of ["tables", "reglex"]) await import("reglex/" + m).then(() => console.log(m), () => {});
`))
	if got := run(t, at, node, "all.mjs"); got != "true JSON v9.8.7\n" {
		t.Errorf("reglex/all gives %q", got)
	}
}

func writeFile(t *testing.T, name string, b []byte) {
	t.Helper()
	if err := os.WriteFile(name, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestReleaseTooLarge checks that release.sh keeps no file that is too large
// to serve.
func TestReleaseTooLarge(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("release.sh needs GNU tar")
	}
	dir := releaseRepo(t)
	fewLexers(t, dir)
	name := filepath.Join(dir, "release.sh")
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	small := strings.Replace(string(b), "\nmax_bytes=26214400\n", "\nmax_bytes=1000\n", 1)
	if small == string(b) {
		t.Fatal("release.sh does not set max_bytes")
	}
	writeFile(t, name, []byte(small))
	run(t, dir, "git", "add", "release.sh")
	commitEmpty(t, dir)
	run(t, dir, "git", "update-ref", "refs/remotes/origin/pushed", "HEAD")

	cmd := exec.Command("./release.sh", "js")
	cmd.Dir = dir
	msg, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 27 || !strings.Contains(string(msg), "over the 1000") {
		t.Errorf("release.sh js: %v, want E27\n%s", err, msg)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "release/*")); len(left) > 0 {
		t.Errorf("release.sh left %v", left)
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

// TestDeployRefuses checks what deploy.sh refuses before it builds a page.
func TestDeployRefuses(t *testing.T) {
	if _, err := exec.LookPath("npx"); err != nil {
		t.Skip("npx is not installed")
	}
	dir := releaseRepo(t)
	script, err := os.ReadFile("deploy.sh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "deploy.sh"), script, 0o755); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "git", "add", "deploy.sh")
	commitEmpty(t, dir)
	run(t, dir, "git", "update-ref", "refs/remotes/origin/pushed", "HEAD")
	for _, tag := range strings.Fields(run(t, dir, "git", "tag")) {
		run(t, dir, "git", "tag", "--delete", tag)
	}
	refuse := func(code int, says string, args ...string) {
		t.Helper()
		cmd := exec.Command("./deploy.sh", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CLOUDFLARE_API_TOKEN=")
		msg, err := cmd.CombinedOutput()
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != code || !strings.Contains(string(msg), says) {
			t.Errorf("deploy.sh %v: %v, want E%d with %q\n%s", args, err, code, says, msg)
		}
	}
	version := func(text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, "release/site"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "release/site/VERSION"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	refuse(22, "unknown argument: --colour", "--colour")
	refuse(2, "no version is tagged")
	run(t, dir, "git", "tag", "v0.0.1")
	refuse(2, "no release/site")
	version("version=v0.0.0\n")
	refuse(2, "release/ holds v0.0.0, not v0.0.1")
	version("version=v0.0.1\npushed=no\n")
	refuse(1, "before its commit was pushed")
	version("version=v0.0.1\n")
	refuse(2, "CLOUDFLARE_API_TOKEN is not set")
	commitEmpty(t, dir)
	refuse(1, "origin lacks the commit")
	if err := os.WriteFile(filepath.Join(dir, "deploy.sh"), append(script, '\n'), 0o755); err != nil {
		t.Fatal(err)
	}
	refuse(1, "uncommitted changes")
}
