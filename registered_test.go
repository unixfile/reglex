package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
)

// alone is a call of a lexer without a registry.
type alone struct {
	Lexer, Text string
	// Plain has the parts of Text that a lexer not imported leaves plain,
	// and Type their type. Without it the tokens are chroma's.
	Plain string
	Type  chroma.TokenType
}

// TestGoWithoutRegistry runs a program that imports generated lexers and
// sets neither a registry nor FindLexer. The calls find the lexers
// imported, by a name or an alias, and the text for any other is plain.
func TestGoWithoutRegistry(t *testing.T) {
	load() // sets embeddedXML
	t.Run("imported", func(t *testing.T) {
		t.Parallel()
		checkAlone(t, []string{"go", "go_template", "html", "javascript", "css", "bash", "bash_session", "markdown", "docker"}, []alone{
			{Lexer: "Go", Text: "package main\nvar x = `hi`\n"},
			{Lexer: "Go", Text: "package main\nvar x = `hi {{ .Name }}`\n"},
			{Lexer: "HTML", Text: "<script>let x=1;</script>\n"},
			{Lexer: "HTML", Text: "<style>a { color: red }</style>\n"},
			// Bash Session calls bash, an alias of Bash.
			{Lexer: "Bash Session", Text: "$ echo \"hi\" && ls\nhi\n"},
			// A name from the text: two aliases, and one no lexer has.
			{Lexer: "markdown", Text: "```js\nlet x = 1\n```\n\n```golang\nvar x int\n```\n"},
			{Lexer: "markdown", Text: "```nosuch\nlet x = 1\n```\n"},
			// Docker calls JSON, which is not imported.
			{Lexer: "Docker", Text: "CMD [\"a\", \"b\"]\n", Plain: "[\"a\", \"b\"]", Type: chroma.Text},
		})
	})
	// Without its callees, a raw string of Go stays a string, and a
	// delegate's text is plain.
	t.Run("missing", func(t *testing.T) {
		t.Parallel()
		checkAlone(t, []string{"go", "erb"}, []alone{
			{Lexer: "Go", Text: "var x = `hi`\n", Plain: "hi", Type: chroma.LiteralString},
			{Lexer: "ERB", Text: "<p>a</p>\n", Plain: "<p>a</p>\n", Type: chroma.Text},
		})
	})
}

// checkAlone checks the calls in a program that imports the lexers named.
func checkAlone(t *testing.T, names []string, calls []alone) {
	t.Helper()
	for i, got := range runAlone(t, names, calls) {
		c := calls[i]
		if c.Plain == "" {
			if want := merge(chromaTokens(lexers.Get(c.Lexer), c.Text, false)); !slices.Equal(merge(got), want) {
				t.Errorf("%s on %q:\n%v\nwant\n%v", c.Lexer, c.Text, got, want)
			}
			continue
		}
		text := ""
		for _, tok := range got {
			text += tok.Value
		}
		if text != c.Text || !slices.Contains(got, chroma.Token{Type: c.Type, Value: c.Plain}) {
			t.Errorf("%s on %q: %v, want %q as %v", c.Lexer, c.Text, got, c.Plain, c.Type)
		}
	}
}

// TestGeneratedConfig checks that a generated lexer has chroma's names and
// file names, by which a call finds it.
func TestGeneratedConfig(t *testing.T) {
	if generated == nil {
		t.Skip("no generated lexers without the tag gen")
	}
	pairs, _ := load()
	for _, p := range pairs {
		got, want := p.gen.Config(), p.ref.Config()
		if got.Name != want.Name || !slices.Equal(got.Aliases, want.Aliases) || !slices.Equal(got.Filenames, want.Filenames) ||
			!slices.Equal(got.AliasFilenames, want.AliasFilenames) || cmp.Or(got.Priority, 1) != cmp.Or(want.Priority, 1) ||
			got.EnsureNL != want.EnsureNL {
			t.Errorf("%s: config\n%+v\nwant\n%+v", p.file, got, want)
		}
	}
}

// runAlone writes the lexers named, without those they call, and gives the
// tokens of each call in a program that imports them.
func runAlone(t *testing.T, names []string, calls []alone) [][]chroma.Token {
	t.Helper()
	repo, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	imports := ""
	var wg sync.WaitGroup
	errs := make([]error, len(names))
	for i, name := range names {
		imports += fmt.Sprintf("\t_ \"example.com/alone/%s\"\n", name)
		wg.Go(func() { errs[i] = writeAlone(filepath.Join(dir, name), embeddedXML(name)) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	in, err := json.Marshal(calls)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "go.mod" {
			b = append(slices.Replace(b, 0, len("module github.com/unixfile/reglex"), []byte("module example.com/alone")...),
				"\nrequire github.com/unixfile/reglex v0.0.0\n\nreplace github.com/unixfile/reglex => "+repo+"\n"...)
		}
		writeFile(t, filepath.Join(dir, name), b)
	}
	writeFile(t, filepath.Join(dir, "main.go"), []byte(fmt.Sprintf(`package main

import (
	"encoding/json"
	"os"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"

%s)

func main() {
	var calls []struct{ Lexer, Text string }
	if err := json.Unmarshal([]byte(%q), &calls); err != nil {
		panic(err)
	}
	var out [][]chroma.Token
	for _, c := range calls {
		src, spans, err := rt.Registered(c.Lexer).Spans(c.Text)
		if err != nil {
			panic(err)
		}
		toks := []chroma.Token{}
		for _, s := range spans {
			toks = append(toks, chroma.Token{Type: chroma.TokenType(s.Type), Value: src[s.Start:s.End]})
		}
		out = append(out, toks)
	}
	json.NewEncoder(os.Stdout).Encode(out)
}
`, imports, in)))
	// The lexers build several times faster without optimization.
	cmd := exec.Command("go", "run", "-mod=mod", "-gcflags=example.com/alone/...=-N -l", ".")
	cmd.Dir = dir
	b, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("go run: %v\n%.3000s", err, ee.Stderr)
		}
		t.Fatal(err)
	}
	var out [][]chroma.Token
	if err := json.Unmarshal(b, &out); err != nil || len(out) != len(calls) {
		t.Fatalf("%d results, %v", len(out), err)
	}
	return out
}

// writeAlone writes the lexer of the XML file as a package in dir.
func writeAlone(dir, file string) error {
	r, err := os.Open(file)
	if err != nil {
		return err
	}
	defer r.Close()
	l, err := readLexer(r, dirImporter(filepath.Dir(file)))
	if err != nil {
		return err
	}
	src, err := writeGo(l, "lexer")
	if err != nil {
		return err
	}
	return errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, "lexer.go"), src, 0o644))
}
