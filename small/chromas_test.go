package small

import (
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// chromasFiles are the lexers that chroma writes in Go and small takes over
// as they are, but for how they register and find another lexer.
var chromasFiles = map[string]*strings.Replacer{
	"haxe.go": strings.NewReplacer(
		"var _ = Register(MustNewLexer(", "// Haxe gives chroma's lexer for Haxe.\nfunc Haxe() Lexer {\n\treturn MustNewLexer(",
		"\n\thaxeRules,\n))\n", "\n\thaxeRules,\n)\n}\n"),
	"http.go": strings.NewReplacer(
		"var _ = Register(httpBodyContentTypeLexer(", "// HTTP gives chroma's lexer for HTTP.\nfunc HTTP() Lexer {\n\treturn httpBodyContentTypeLexer(",
		"\n\thttpRules,\n)))\n", "\n\thttpRules,\n))\n}\n",
		"&httpBodyContentTyper{lexer}", "&httpBodyContentTyper{Lexer: lexer}",
		"type httpBodyContentTyper struct{ Lexer }", `type httpBodyContentTyper struct {
	Lexer
	registry *LexerRegistry
}

func (d *httpBodyContentTyper) SetRegistry(registry *LexerRegistry) Lexer {
	d.registry = registry
	d.Lexer.SetRegistry(registry)
	return d
}`,
		"lexer := MatchMimeType(", "lexer := d.registry.MatchMimeType(",
		"lexer = MatchMimeType(", "lexer = d.registry.MatchMimeType("),
	"plan9rc.go": strings.NewReplacer(
		"var _ = Register(&plan9RCLexer{", "// Plan9RC gives chroma's lexer for the shell rc of Plan 9.\nfunc Plan9RC() Lexer {\n\treturn &plan9RCLexer{",
		"\n})\n\ntype plan9RCLexer", "\n}\n}\n\ntype plan9RCLexer"),
	"raku.go": strings.NewReplacer(
		"var _ = Register(MustNewLexer(", "// Raku gives chroma's lexer for Raku. It needs chroma's regular expressions,\n// since it makes some from the text.\nfunc Raku() Lexer {\n\treturn MustNewLexer(",
		"\n\trakuRules,\n))\n", "\n\trakuRules,\n)\n}\n",
		"sublexer := Get(lang)", "sublexer := state.Registry.Get(lang)"),
}

// TestChromasFiles compares the files here with those of the chroma that
// go.mod names. With REGLEX_UPDATE set it writes them.
func TestChromasFiles(t *testing.T) {
	dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/alecthomas/chroma/v3").Output()
	if err != nil {
		t.Fatal(err)
	}
	for name, edit := range chromasFiles {
		b, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "lexers", name))
		if err != nil {
			t.Fatal(err)
		}
		want, err := format.Source([]byte(edit.Replace(strings.Replace(string(b), "package lexers\n",
			"// From chroma's package lexers, edited by TestChromasFiles. DO NOT EDIT.\n\npackage small\n", 1))))
		if err != nil {
			t.Fatal(err)
		}
		if os.Getenv("REGLEX_UPDATE") != "" {
			if err := os.WriteFile(name, want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if got, err := os.ReadFile(name); err != nil || string(got) != string(want) {
			t.Errorf("%s is not chroma's any more (%v): run REGLEX_UPDATE=1 go test -run TestChromasFiles ./small", name, err)
		}
	}
}
