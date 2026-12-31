package main

import (
	"embed"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

// packageFiles are the parts of the Python package and the Ruby gem that
// are the same whatever the lexers.
//
//go:embed python/glue.c python/backend.py python/src/reglex/__init__.py
//go:embed python/src/reglex/__init__.pyi python/src/reglex/__main__.py python/src/reglex/py.typed
//go:embed ruby/extconf.rb ruby/lib/reglex.rb
var packageFiles embed.FS

// packageForm is how a package for a script language lies in its directory.
type packageForm struct {
	c, themes string            // the directories of the C and the themes
	files     map[string]string // of packageFiles, by their names in the package
	manifest  string            // the name of the file that text gives
	origin    string            // that of the file that says where it comes from, if any
	text      func(version string) string
}

var packageForms = map[string]packageForm{
	"python": {
		c: "c", themes: "reglex/themes",
		files: map[string]string{
			"c/reglex-glue.c":     "python/glue.c",
			"backend.py":          "python/backend.py",
			"reglex/__init__.py":  "python/src/reglex/__init__.py",
			"reglex/__init__.pyi": "python/src/reglex/__init__.pyi",
			"reglex/__main__.py":  "python/src/reglex/__main__.py",
			"reglex/py.typed":     "python/src/reglex/py.typed",
		},
		manifest: "pyproject.toml", text: pyproject, origin: "reglex/version.txt",
	},
	"ruby": {
		c: "ext/reglex", themes: "lib/reglex/themes",
		files: map[string]string{
			// No lexer's C has a dash in its name.
			"ext/reglex/reglex-glue.c": "python/glue.c",
			"ext/reglex/extconf.rb":    "ruby/extconf.rb",
			"lib/reglex.rb":            "ruby/lib/reglex.rb",
		},
		manifest: "reglex.gemspec", text: gemspec,
	},
}

// packageAll writes the lexers of in as the source of a package under out,
// which uv, pip or gem compiles. The C has its automata as tables, since a
// package is judged by its size. All of chroma's themes go along; one of
// in takes the place of the one of its name.
func packageAll(form packageForm, in *inputs, out string) syscall.Errno {
	cDir, themeDir := filepath.Join(out, form.c), filepath.Join(out, form.themes)
	for _, dir := range []string{cDir, themeDir} {
		if code := makeDir(dir); code != 0 {
			return code
		}
	}
	code := cAll(in, cDir, 0)
	if c := cssAll(withThemes(in.themes), themeDir); c != 0 {
		code = c
	}
	version := built().version
	files := map[string][]byte{form.manifest: []byte(form.text(version))}
	if form.origin != "" {
		files[form.origin] = []byte(versionText())
	}
	for to, from := range form.files {
		b, err := packageFiles.ReadFile(from)
		if err != nil {
			panic(err) // the build put it there
		}
		files[to] = b
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(out, name), b, 0o644); err != nil {
			report(errnoOf(err), "%v", err)
			code = errnoOf(err)
		}
	}
	return code
}

// withThemes gives the themes named and those of chroma's whose names they
// leave free.
func withThemes(named []string) []string {
	taken := map[string]bool{}
	for _, f := range named {
		taken[baseName(f)] = true
	}
	for _, f := range builtins("styles") {
		if !taken[strings.TrimSuffix(path.Base(f), ".xml")] {
			named = append(named, f)
		}
	}
	return named
}

var (
	taggedVersion = regexp.MustCompile(`^v(\d+\.\d+\.\d+)$`)
	notAlnum      = regexp.MustCompile(`[^a-z0-9]+`)
)

// packageVersion gives reglex's version in the form of a script language:
// v1.2.3 is 1.2.3, and a commit without a tag is dev and its description.
func packageVersion(version, dev string) string {
	if m := taggedVersion.FindStringSubmatch(version); m != nil {
		return m[1]
	}
	return dev + strings.Trim(notAlnum.ReplaceAllString(strings.ToLower(version), "."), ".")
}

// packageSummary describes a package and names chroma's version, which
// python/backend.py reads from it.
func packageSummary() string {
	return "Syntax highlighting with the lexers of chroma " + built().chroma + ", compiled to C"
}

func pyproject(version string) string {
	return fmt.Sprintf(`# %s
[build-system]
requires = []
build-backend = "backend"
backend-path = ["."]

[project]
name = "reglex"
version = "%s"
description = "%s"
requires-python = ">=3.9"

[project.scripts]
reglex = "reglex.__main__:main"
`, runtimeHeader("pyproject.toml"), packageVersion(version, "0.0.0.dev0+"), packageSummary())
}

// gemspec has 0.0.1.dev0 where Python has 0.0.0.dev0, which Ruby holds to
// be below 0 and never loads.
func gemspec(version string) string {
	return fmt.Sprintf(`# frozen_string_literal: true
# %s

Gem::Specification.new do |s|
  s.name = "reglex"
  s.version = "%s"
  s.summary = "%s"
  s.author = "unixfile"
  s.homepage = "https://reglex.frans.sh"
  s.metadata = { "source_code_uri" => "https://github.com/unixfile/reglex" }
  s.licenses = ["MIT", "BSD-2-Clause"]
  s.required_ruby_version = ">= 3.0"
  s.files = Dir["lib/**/*", "ext/**/*.{c,h,rb}", "LICENSE.reglex", base: __dir__].select { |f| File.file?(File.join(__dir__, f)) }.sort
  s.extensions = ["ext/reglex/extconf.rb"]
  s.add_dependency "fiddle", "~> 1.0"
end
`, runtimeHeader("reglex.gemspec"), packageVersion(version, "0.0.1.dev0."), packageSummary())
}
