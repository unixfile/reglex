package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"

	"github.com/unixfile/reglex/rt"
	"github.com/unixfile/reglex/small"
)

// smallRegistry holds every lexer of chroma's XML files, packed and opened.
var smallRegistry = sync.OnceValue(func() *chroma.LexerRegistry {
	files := builtins("lexers")
	imp := fileImporter(func() ([]string, error) { return files, nil })
	packed := make([]*packedLexer, len(files))
	var wg sync.WaitGroup
	for i, f := range files {
		wg.Go(func() {
			l, _, err := readLexerFile(f, imp)
			if err != nil {
				panic(err)
			}
			b, err := readInput(f)
			if err != nil {
				panic(err)
			}
			conf, err := readConfigOf(b)
			if err != nil {
				panic(err)
			}
			if packed[i], err = packLexer(l, conf); err != nil {
				panic(err)
			}
		})
	}
	wg.Wait()
	return small.Open(string(packLexers(packed)))
})

// TestSmall compares the packed lexers with the ones they are packed from, on
// chroma's samples. With the tag small, every check runs on the packed ones.
func TestSmall(t *testing.T) {
	pairs, samples := load()
	texts := 0
	for _, p := range pairs {
		l, ok := smallRegistry().Get(p.mine.name).(*rt.Lexer)
		if !ok {
			t.Errorf("%s: no packed lexer", p.mine.name)
			continue
		}
		if got, want := l.Config(), p.ref.Config(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: config\n%+v\nwant\n%+v", p.mine.name, got, want)
		}
		analysed := p.ref
		if p.mine.name == "MySQL" {
			analysed = lexers.Get("MySQL") // whose analyser is not in its XML file
		}
		for _, s := range samples {
			if got, want := l.AnalyseText(s.text), analysed.AnalyseText(s.text); got != want {
				t.Errorf("%s: scores %s %v, want %v", p.mine.name, s.file, got, want)
			}
		}
		for _, text := range p.texts {
			texts++
			want := merge(p.vm.Tokens(&rt.Run{}, lf(text), false))
			if got := merge(chromaTokens(l, text, false)); !slices.Equal(got, want) {
				t.Errorf("%s: %d tokens, want %d", p.mine.name, len(got), len(want))
			}
		}
	}
	if texts == 0 {
		t.Error("no samples")
	}
}

// TestSmallPackage writes the package of the packed lexers into a module and
// runs the tests of golexers there, which hold it against chroma's package
// lexers. The module does not take in chroma's XML files.
func TestSmallPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module")
	}
	repo, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if code := writeAll(args{cmd: "small", all: true, out: dir}); code != 0 {
		t.Fatalf("reglex small gives E%d", code)
	}
	copied := map[string]string{"go.sum": "go.sum", "golexers/lexers_test.go": "lexers_test.go"}
	for from, to := range copied {
		b, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, to), b)
	}
	b, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	mod := strings.Replace(string(b), "module github.com/unixfile/reglex", "module example.com/small", 1)
	writeFile(t, filepath.Join(dir, "go.mod"), []byte(mod+"\nrequire github.com/unixfile/reglex v0.0.0\n\nreplace github.com/unixfile/reglex => "+repo+"\n"))
	run := func(arg ...string) string {
		cmd := exec.Command("go", arg...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "REGLEX_SAMPLES="+chromaSamples(t))
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go %s: %v\n%.3000s", strings.Join(arg, " "), err, out)
		}
		return string(out)
	}
	run("test", "-mod=mod", "-count=1", ".")
	if deps := run("list", "-mod=mod", "-deps", "."); strings.Contains(deps, "chroma/v3/lexers") {
		t.Error("the package imports chroma's package lexers")
	}
}

// chromaSamples gives the directory of chroma's samples.
func chromaSamples(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/alecthomas/chroma/v3").Output()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(strings.TrimSpace(string(out)), "lexers", "testdata")
}
