//go:build python

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestPython builds the Python package of some lexers for this machine and
// runs python/test.py on it. It takes Python, gcc and lld.
func TestPython(t *testing.T) {
	dir := t.TempDir()
	run := func(env []string, name string, args ...string) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Env = append(os.Environ(), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
	}
	reglex, site, test := filepath.Join(dir, "reglex"), filepath.Join(dir, "site"), filepath.Join(dir, "test.py")
	run(nil, "go", "build", "-o", reglex, ".")
	run(nil, "python3", "python/wheel.py", "linux-amd64", reglex, dir, "json", "python", "html")
	wheels, _ := filepath.Glob(filepath.Join(dir, "*.whl"))
	if len(wheels) != 1 {
		t.Fatalf("%d wheels", len(wheels))
	}
	run(nil, "python3", "-m", "zipfile", "-e", wheels[0], site)
	b, err := os.ReadFile("python/test.py")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, test, b)
	run([]string{"PYTHONPATH=" + site}, "python3", test)
}
