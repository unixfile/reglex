//go:build packages

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPackages builds the Python package of some lexers for this machine and
// the Ruby gem from it, and the npm package reglex-wasm, and runs
// python/test.py, ruby/test.rb and wasm/test.mjs on them. It does the same
// with what reglex python and reglex ruby write. It takes Python with pip,
// Ruby with minitest, gcc and lld, and for wasm Node, clang, wasi-libc,
// clang's runtime for wasm32 and Binaryen.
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
		// Tests side by side use the same file, so each has a copy of its own.
		to := filepath.Join(dir, strings.ReplaceAll(t.Name(), "/", "-")+filepath.Ext(from))
		writeFile(t, to, b)
		return to
	}
	reglex := filepath.Join(dir, "reglex")
	run(t, "", "go", "build", "-o", reglex, ".")
	t.Run("Wasm", func(t *testing.T) {
		t.Parallel()
		langs := []string{"json", "html", "markdown", "ruby", "erb", "rpm_spec"}
		js := filepath.Join(dir, "js")
		run(t, "", "python3", append([]string{"wasm/package.py", "--wasm-opt", reglex, filepath.Join(dir, "node_modules/reglex-wasm")}, langs...)...)
		run(t, "", reglex, append([]string{"js", js}, langs...)...)
		run(t, "", "node", test(t, "wasm/test.mjs"), js)
	})
	t.Run("Source", func(t *testing.T) {
		t.Parallel()
		testSources(t, dir, reglex, run, test)
	})
	t.Run("C", func(t *testing.T) {
		t.Parallel()
		testLibraries(t, dir, reglex, run, one, test)
	})
	t.Run("Windows", func(t *testing.T) {
		t.Parallel()
		if _, err := exec.LookPath("x86_64-w64-mingw32-gcc"); err != nil {
			t.Skip("no x86_64-w64-mingw32-gcc")
		}
		var wheels [2]string
		for i, out := range []string{"windows-1", "windows-2"} {
			run(t, "", "python3", "python/wheel.py", "windows-amd64", reglex, filepath.Join(dir, out), "json")
			b, err := os.ReadFile(one(t, out+"/*.whl"))
			if err != nil {
				t.Fatal(err)
			}
			wheels[i] = string(b)
		}
		if wheels[0] != wheels[1] {
			t.Error("two builds of the same source give different wheels")
		}
	})
}

// testSources installs what reglex python and reglex ruby write, as a user
// does, with pip and gem.
func testSources(t *testing.T, dir, reglex string, run func(t *testing.T, env string, name string, args ...string), test func(t *testing.T, name string) string) {
	langs := []string{"json", "python", "html", "ruby"}
	t.Run("Python", func(t *testing.T) {
		src, site := filepath.Join(dir, "python-src"), filepath.Join(dir, "python-site")
		run(t, "", reglex, append([]string{"python", src}, langs...)...)
		run(t, "", "python3", "-m", "pip", "install", "--no-index", "--target", site, src)
		run(t, "PYTHONPATH="+site, "python3", test(t, "python/test.py"))
		// uv add asks for this wheel where the package lies in a project.
		run(t, "PYTHONPATH="+src, "python3", "-c", "import backend; assert backend.build_editable('"+dir+"').endswith('.whl')")
	})
	t.Run("Ruby", func(t *testing.T) {
		src, gems := filepath.Join(dir, "ruby-src"), filepath.Join(dir, "ruby-gems")
		run(t, "", reglex, append([]string{"ruby", src}, langs...)...)
		run(t, "", "gem", "build", "-C", src, "--output", filepath.Join(src, "reglex.gem"), "reglex.gemspec")
		run(t, "", "gem", "install", "--local", "--no-document", "--ignore-dependencies", "--install-dir", gems, filepath.Join(src, "reglex.gem"))
		path, err := exec.Command("gem", "env", "gempath").Output()
		if err != nil {
			t.Fatal(err)
		}
		run(t, "GEM_PATH="+gems+":"+string(path[:len(path)-1]), "ruby", test(t, "ruby/test.rb"))
	})
}

// testLibraries tests the packages that hold the C as a library.
func testLibraries(t *testing.T, dir, reglex string, run func(t *testing.T, env string, name string, args ...string), one, test func(t *testing.T, name string) string) {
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
