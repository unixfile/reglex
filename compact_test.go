package main

import (
	"math/rand/v2"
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

	"github.com/unixfile/reglex/compact"
	"github.com/unixfile/reglex/rt"
)

// compactRegistry holds every lexer that reglex packs, opened. The package that
// reglex compact writes has chroma's own for Raku and Plan 9 rc too.
var compactRegistry = sync.OnceValue(func() *chroma.LexerRegistry {
	files := slices.Concat(builtins("lexers"), compactInputs())
	imp := fileImporter(func() ([]string, error) { return builtins("lexers"), nil })
	packed := make([]*packedLexer, len(files))
	var wg sync.WaitGroup
	for i, f := range files {
		wg.Go(func() {
			var err error
			if packed[i], err = packFile(f, imp); err != nil {
				panic(err)
			}
		})
	}
	wg.Wait()
	return compact.Open(string(packLexers(packed)))
})

// unpacked gives the tokens of text from the lexer p was packed from, or from
// chroma for HTTP, whose rules alone do not lex the body.
func unpacked(p *pair, text string) []chroma.Token {
	if p.mine.name == "HTTP" {
		return merge(chromaTokens(p.ref, text, false))
	}
	return merge(p.vm.Tokens(&rt.Run{}, lf(text), false))
}

// noEmpty is c with nil for each empty list, which chroma's Go has at places.
func noEmpty(c chroma.Config) *chroma.Config {
	for _, list := range []*[]string{&c.Aliases, &c.Filenames, &c.AliasFilenames, &c.MimeTypes} {
		if len(*list) == 0 {
			*list = nil
		}
	}
	return &c
}

// TestCompact compares the packed lexers with the ones they are packed from, on
// chroma's samples. With the tag compact, every check runs on the packed ones.
func TestCompact(t *testing.T) {
	pairs, samples := load()
	texts := 0
	for _, p := range pairs {
		l, ok := compactRegistry().Get(p.mine.name).(*rt.Lexer)
		if !ok {
			t.Errorf("%s: no packed lexer", p.mine.name)
			continue
		}
		if got, want := l.Config(), noEmpty(*p.ref.Config()); !reflect.DeepEqual(got, want) {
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
			want := unpacked(p, text)
			if got := merge(chromaTokens(l, text, false)); !slices.Equal(got, want) {
				t.Errorf("%s: %d tokens, want %d", p.mine.name, len(got), len(want))
			}
		}
	}
	if texts == 0 {
		t.Error("no samples")
	}
}

// TestCompactPackage writes the package of the packed lexers into a module and
// runs the tests of golexers there, which hold it against chroma's package
// lexers. The module does not take in chroma's XML files.
func TestCompactPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module")
	}
	repo, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if code := writeAll(args{cmd: "compact", all: true, out: dir}); code != 0 {
		t.Fatalf("reglex compact gives E%d", code)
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
	mod := strings.Replace(string(b), "module github.com/unixfile/reglex", "module example.com/compact", 1)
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

// TestCompactHaxe compares the packed lexer for Haxe with chroma's on texts full
// of the preprocessor's branches, whose rules chroma has in Go.
func TestCompactHaxe(t *testing.T) {
	pieces := []string{
		"#if", "#elseif", "#else", "#end", "#error", " flash", " (js && !debug)", " \"x\"", "\n", "\n", " ", "{", "}", "(", ")", "[", "]",
		"class A", " extends B<Int>", "function f", "var x", ":Int", " = ", "1.5", "'a ${b", "}c'", "\"s", "\"", "if", "else", "switch", "case 1:",
		"// c", "/* d */", "~/r/g", "@:meta", "->", ";", ",", "import a.b", "typedef T", "enum E", "é",
	}
	mine, want := compactRegistry().Get("Haxe"), lexers.Get("Haxe")
	rnd := rand.New(rand.NewPCG(1, 2))
	kept := 0
	for range 20_000 {
		var b strings.Builder
		for range 1 + rnd.IntN(60) {
			b.WriteString(pieces[rnd.IntN(len(pieces))])
			if rnd.IntN(3) == 0 {
				b.WriteByte(' ')
			}
		}
		text := b.String()
		if strings.Contains(text, "#if") && strings.Contains(text, "#else") {
			kept++
		}
		if got, want := merge(chromaTokens(mine, text, false)), merge(chromaTokens(want, text, false)); !slices.Equal(got, want) {
			t.Fatalf("%q:\n%v\nwant\n%v", text, got, want)
		}
	}
	t.Logf("%d of the texts go back to a kept stack", kept)
}

// TestCompactHTTP compares the packed lexer for HTTP with chroma's on messages
// with bodies of many types.
func TestCompactHTTP(t *testing.T) {
	bodies := []string{"{\"a\": [1, null]}\n", "<p class=\"a\">b</p>\n<script>let x = 1</script>", "a: b\n- c", "\r\nx\r\n", "body { color: red }", "", "\xff\x00é"}
	headers := []string{
		"Content-Type: application/json", "content-TYPE:text/html; charset=utf-8", "Content-Type: application/problem+json",
		"Content-Type: image/svg+xml", "Content-Type: a+css", "Content-Type: text/css", "Content-Type: nothing/known", "Content-Type: ;x", "Content-Type:  ",
		"Content-Type: text/html\r\nContent-Type: application/json", "Content-Type: application/json\n\tcontinued", "Host: a", "Content-Type\nX: text/css", "Content-Type: text/http",
	}
	mine, want := compactRegistry().Get("HTTP"), lexers.Get("HTTP")
	for _, start := range []string{"GET /a HTTP/1.1\n", "HTTP/2 200 OK\r\n", "HTTP/1.1 404\n", "no message\n"} {
		for _, h := range headers {
			for _, body := range bodies {
				for _, end := range []string{"\n\n", "\r\n\r\n"} {
					text := start + h + end + body
					if got, want := merge(chromaTokens(mine, text, false)), merge(chromaTokens(want, text, false)); !slices.Equal(got, want) {
						t.Errorf("%q:\n%v\nwant\n%v", text, got, want)
					}
				}
			}
		}
	}
}
