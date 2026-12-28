//go:build packages

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestPackages builds the Python package of some lexers for this machine and
// the Ruby gem from it, and runs python/test.py and ruby/test.rb on them. It
// takes Python, Ruby with minitest, gcc and lld.
func TestPackages(t *testing.T) {
	dir := t.TempDir()
	run := func(t *testing.T, env string, name string, args ...string) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Env = append(os.Environ(), env)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
	}
	one := func(t *testing.T, pattern string) string {
		t.Helper()
		files, _ := filepath.Glob(filepath.Join(dir, pattern))
		if len(files) != 1 {
			t.Fatalf("%d files %s", len(files), pattern)
		}
		return files[0]
	}
	// Away from the package's source, so that the tests load the built one.
	test := func(t *testing.T, from string) string {
		t.Helper()
		b, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		to := filepath.Join(dir, filepath.Base(from))
		writeFile(t, to, b)
		return to
	}
	reglex := filepath.Join(dir, "reglex")
	run(t, "", "go", "build", "-o", reglex, ".")
	run(t, "", "python3", "python/wheel.py", "linux-amd64", reglex, dir, "json", "python", "html", "ruby")
	t.Run("Python", func(t *testing.T) {
		site := filepath.Join(dir, "site")
		run(t, "", "python3", "-m", "zipfile", "-e", one(t, "*.whl"), site)
		run(t, "PYTHONPATH="+site, "python3", test(t, "python/test.py"))
	})
	t.Run("Ruby", func(t *testing.T) {
		gems := filepath.Join(dir, "gems")
		run(t, "", "ruby", "ruby/gem.rb", one(t, "*.whl"), dir)
		run(t, "", "gem", "install", "--local", "--no-document", "--ignore-dependencies", "--install-dir", gems, one(t, "*.gem"))
		path, err := exec.Command("gem", "env", "gempath").Output()
		if err != nil {
			t.Fatal(err)
		}
		run(t, "GEM_PATH="+gems+":"+string(path[:len(path)-1]), "ruby", test(t, "ruby/test.rb"))
	})
}
