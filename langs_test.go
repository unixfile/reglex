package main

import (
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
)

// TestLangNames checks that the index of XML files and the C's table of names give
// the lexer chroma's registry gives for every name and alias, and for them
// in upper case, but those chroma gives a lexer written in Go.
func TestLangNames(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(chromaXML(t), "*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	x, err := indexLangs(files)
	if err != nil {
		t.Fatal(err)
	}
	pairs := fromXML()
	var written []cEntry
	ident := map[string]string{}
	for _, p := range pairs {
		written = append(written, cEntry{cIdent(p.file), p.file, p.mine.config})
		ident[p.mine.name] = cIdent(p.file)
	}
	table := map[string]string{}
	_, rows, _ := strings.Cut(string(writeCRegistry(written)), "rx_names[] = {\n")
	rows, _, _ = strings.Cut(rows, "\n};")
	for _, line := range strings.Split(rows, "\n") {
		if name, id, ok := strings.Cut(line, "\", &"); ok && strings.HasPrefix(name, "\t{\"") {
			name, err := strconv.Unquote(name[2:] + `"`)
			if err != nil {
				t.Fatal(err)
			}
			table[name] = strings.TrimSuffix(id, "},")
		}
	}
	core := reflect.TypeFor[chroma.RegexLexer]().PkgPath()
	n := 0
	names := slices.Sorted(maps.Keys(table))
	for _, name := range names {
		for i, name := range []string{name, strings.ToUpper(name)} {
			l := lexers.GlobalLexerRegistry.Get(name)
			if l == nil && i == 1 {
				continue // µ in upper case is another letter's
			}
			if l == nil {
				t.Errorf("chroma has no %q", name)
				continue
			}
			if reflect.TypeOf(l).Elem().PkgPath() != core {
				continue
			}
			n++
			want := ident[l.Config().Name]
			got, ok := table[name]
			if !ok {
				got = table[strings.ToLower(name)]
			}
			if got != want {
				t.Errorf("%q: the C gives %s, chroma %s", name, got, want)
			}
			if f := strings.TrimSuffix(filepath.Base(x.called(name)), ".xml"); cIdent(f) != want {
				t.Errorf("%q: the index gives %s, chroma %s", name, cIdent(f), want)
			}
		}
	}
	t.Logf("%d names", n)
	if n < 1000 {
		t.Errorf("only %d names compared", n)
	}
}
