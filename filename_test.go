package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
)

// entriesOf gives the entries of XML files with these configs, by file name.
func entriesOf(configs map[string]config) (out []cEntry) {
	for file, c := range configs {
		out = append(out, cEntry{cIdent(file), file, c})
	}
	slices.SortFunc(out, func(a, b cEntry) int { return strings.Compare(a.file+".xml", b.file+".xml") })
	return out
}

// chromaMatch gives the name of the lexer that chroma's registry takes for
// each file name, or "", when it holds lexers of the entries alone.
func chromaMatch(t *testing.T, entries []cEntry, files []string) []string {
	t.Helper()
	r := chroma.NewLexerRegistry()
	for _, e := range entries {
		l, err := chroma.NewLexer(&chroma.Config{Name: e.name, Filenames: e.filenames, AliasFilenames: e.aliasFilenames, Priority: e.priority},
			func() chroma.Rules { return chroma.Rules{"root": {}} })
		if err != nil {
			t.Fatal(err)
		}
		r.Register(l)
	}
	var out []string
	for _, f := range files {
		name := ""
		if l := r.Match(f); l != nil {
			name = l.Config().Name
		}
		out = append(out, name)
	}
	return out
}

// cMatch gives what rx_match_filename does, with lexers that hold their name
// alone.
func cMatch(t *testing.T, entries []cEntry, files []string) []string {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no cc")
	}
	dir := t.TempDir()
	if err := writeCRuntime(dir, entries); err != nil {
		t.Fatal(err)
	}
	var main strings.Builder
	main.WriteString("#include \"reglex.h\"\n#include <stdio.h>\n#include <string.h>\n\n")
	for _, e := range entries {
		fmt.Fprintf(&main, "const rx_lexer %s = {.name = %s};\n", e.ident, cString(e.name))
	}
	main.WriteString(`
int main(void) {
	static char line[4096];
	while (fgets(line, sizeof line, stdin)) {
		line[strcspn(line, "\n")] = 0;
		const rx_lexer *l = rx_match_filename(line);
		puts(l ? l->name : "");
	}
}
`)
	if err := os.WriteFile(filepath.Join(dir, "main.c"), []byte(main.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "main")
	args := []string{"-std=c11", "-Wall", "-Wextra", "-Werror", "-Wno-missing-field-initializers", "-g", "-fsanitize=address,undefined", "-fno-sanitize-recover", "-o", bin}
	for _, f := range []string{"main.c", "all.c", "rt.c", "tables.c"} {
		args = append(args, filepath.Join(dir, f))
	}
	if b, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		t.Fatalf("cc: %v\n%s", err, b)
	}
	cmd := exec.Command(bin)
	cmd.Stdin = strings.NewReader(strings.Join(files, "\n") + "\n")
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// jsMatch gives what matchFilename does, with lexers that hold no rules,
// loaded in the reverse order.
func jsMatch(t *testing.T, entries []cEntry, files []string) []string {
	t.Helper()
	dir := t.TempDir()
	if err := writeJSRuntime(dir, nil); err != nil {
		t.Fatal(err)
	}
	var s strings.Builder
	s.WriteString("import { lexer, matchFilename } from \"./reglex.js\";\n")
	for _, e := range slices.Backward(entries) {
		fmt.Fprintf(&s, "lexer(%s, [], \"\");\n", jsConfig(e.file, e.config))
	}
	fmt.Fprintf(&s, "for (const f of %s) console.log(matchFilename(f)?.name ?? \"\");\n", jsStrings(files))
	return strings.Split(strings.TrimSuffix(node(t, dir, s.String()), "\n"), "\n")
}

// sameMatch checks the C and the JavaScript against chroma, and gives how
// many files have a lexer.
func sameMatch(t *testing.T, entries []cEntry, files []string) (found int) {
	t.Helper()
	want := chromaMatch(t, entries, files)
	for _, w := range want {
		if w != "" {
			found++
		}
	}
	for side, match := range map[string]func(*testing.T, []cEntry, []string) []string{"C": cMatch, "JavaScript": jsMatch} {
		t.Run(side, func(t *testing.T) {
			got := match(t, entries, files)
			if len(got) != len(want) {
				t.Fatalf("%d answers for %d files", len(got), len(want))
			}
			bad := 0
			for i, f := range files {
				if got[i] != want[i] {
					if bad++; bad <= 10 {
						t.Errorf("%q: %q, chroma %q", f, got[i], want[i])
					}
				}
			}
			if bad > 10 {
				t.Errorf("%d differ", bad)
			}
		})
	}
	return found
}

// TestMatchFilename compares the lexer the C and the JavaScript give for a
// file name with chroma's, on names made from every pattern of chroma's XML
// files. The registry of those files is checked against chroma's own, which
// has lexers written in Go besides.
func TestMatchFilename(t *testing.T) {
	pairs, _ := load()
	configs := map[string]config{}
	for _, p := range pairs {
		configs[p.file] = p.mine.config
	}
	entries := entriesOf(configs)
	class := regexp.MustCompile(`\[(.)[^]]*(.)\]`)
	seen := map[string]bool{}
	var files []string
	add := func(f string) {
		if !seen[f] {
			seen[f] = true
			files = append(files, f)
		}
	}
	for _, e := range entries {
		for _, g := range slices.Concat(e.filenames, e.aliasFilenames) {
			for _, star := range []string{"", "a", "x.y", "é"} {
				for _, c := range []string{"$1", "$2", "~", ""} {
					f := class.ReplaceAllString(strings.ReplaceAll(g, "*", star), c)
					add(f)
					add("dir.go/" + f)
					add(f + "/")
					add(strings.ToUpper(f))
					add(f + "x")
				}
			}
			for _, s := range []string{"~", ".bak", ".old", ".orig", ".dpkg-dist", ".dpkg-old", ".ucf-dist", ".ucf-new", ".ucf-old", ".rpmnew", ".rpmorig", ".rpmsave", ".in", ".bak~", ".gz"} {
				add(strings.ReplaceAll(g, "*", "a") + s)
			}
		}
	}
	for _, f := range []string{"", "/", "//", ".", "..", "~", ".in", "a", "README"} {
		add(f)
	}
	found := sameMatch(t, entries, files)
	t.Logf("%d file names, %d with a lexer", len(files), found)
	record(t, "comparisons", len(files))
	record(t, "with_a_lexer", found)
	if found < 5000 {
		t.Errorf("only %d of %d file names have a lexer", found, len(files))
	}
	core := reflect.TypeFor[chroma.RegexLexer]().PkgPath()
	for i, want := range chromaMatch(t, entries, files) {
		got := ""
		if l := lexers.Match(files[i]); l != nil {
			if reflect.TypeOf(l).Elem().PkgPath() != core && configs["plan9rc"].name != l.Config().Name {
				continue
			}
			if got = l.Config().Name; slices.Contains([]string{"Haxe", "HTTP", "Raku"}, got) {
				continue
			}
		}
		if got != want {
			t.Errorf("%q: chroma's registry gives %q, one of its XML files %q", files[i], got, want)
		}
	}
}

// TestMatchPatterns does the same with patterns that chroma has none of.
func TestMatchPatterns(t *testing.T) {
	entries := entriesOf(map[string]config{
		"a":     {name: "one", filenames: []string{"*.one", "same"}, priority: 1},
		"a#":    {name: "sharp", filenames: []string{"same", "*.tie"}, priority: 1},
		"b":     {name: "alias", aliasFilenames: []string{"*.one", "*.alias", "x*"}, priority: 9},
		"c":     {name: "low", filenames: []string{"*.low", "x*y*z", "?"}, priority: 0.05},
		"d":     {name: "lower", filenames: []string{"*.low", "*a*b*a", "[^a-c]?[d-f]"}, priority: 0.04999},
		"e":     {name: "tie", filenames: []string{"*.tie", "*.low"}, priority: -1},
		"f":     {name: "class", filenames: []string{"[é-ü]1", "[\\]x]2", "[\\-a]3", "[^é]4", "[a-cx-z]5", "**6", "[z-a]7"}, priority: 1},
		"g":     {name: "escape", filenames: []string{"\\*.e", "\\[x\\]", "a\\?", "\\\\e", "\"q\"", "*.🔥🔥"}, priority: 1},
		"empty": {name: "none", priority: 5},
	})
	files := []string{
		"a.one", "same", "a.tie", "a.alias", "xx", "a.low", "a.low~", "xyz", "x1y2z", "x1y2z3", "xzy", "q", "é", "🔥", "", "aba", "abab", "xaxbxa", "aab",
		"zzd", "azd", "zée", "ééf", "zd", "é1", "ü1", "a1", "]2", "x2", "\\2", "-3", "a3", "b3", "a4", "é4", "4", "b5", "y5", "m5", "6", "ab6", "a7", "z7",
		"*.e", "a.e", "[x]", "x", "a?", "ab", "\\e", "e", "\"q\"", "a.🔥🔥", "a.🔥", ".🔥🔥", "dir/a.one", "a.one/", "/a.one", "a.one//", "/", "x/", "a.one.bak", "same.in", "~", "a.one.orig.bak",
	}
	if found := sameMatch(t, entries, files); found < 35 {
		t.Errorf("only %d of %d file names have a lexer", found, len(files))
	}
	// Bytes that are no UTF-8, which a JavaScript string cannot hold.
	raw := []string{"\xff", "\xff4", "a\xc3", "\xc34", "\xed\xa0\x804", "\xc0\x804", "\xf0\x9f", "a.\xf0\x9f\x94\xa5\xf0\x9f\x94"}
	want := chromaMatch(t, entries, raw)
	for i, got := range cMatch(t, entries, raw) {
		if got != want[i] {
			t.Errorf("%q: the C gives %q, chroma %q", raw[i], got, want[i])
		}
	}
	// A registry without a pattern, and one without a lexer.
	for _, e := range [][]cEntry{entriesOf(map[string]config{"empty": {name: "none"}}), nil} {
		sameMatch(t, e, []string{"a.go", ""})
	}
}

// TestReadConfig checks what the XML says of a lexer's names and patterns.
func TestReadConfig(t *testing.T) {
	read := func(conf string) (config, error) {
		l, err := readLexer(strings.NewReader("<lexer><config><name>T</name>"+conf+"</config><rules><state name=\"root\"></state></rules></lexer>"), nil)
		if err != nil {
			return config{}, err
		}
		return l.config, nil
	}
	got, err := read("<alias>t</alias><filename>*.t</filename><filename>*.a&amp;b</filename><alias_filename>*.u</alias_filename><priority> 0.1 </priority>")
	if want := (config{"T", []string{"t"}, []string{"*.t", "*.a&b"}, []string{"*.u"}, 0.1}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v, want %+v", got, err, want)
	}
	for conf, want := range map[string]float32{"": 1, "<priority>0</priority>": 1, "<priority>-1</priority>": -1} {
		if got, err := read(conf); err != nil || got.priority != want {
			t.Errorf("%q: priority %v, %v, want %v", conf, got.priority, err, want)
		}
	}
	for conf, want := range map[string]string{"<filename>[a</filename>": "not a pattern", "<alias_filename>a\\</alias_filename>": "not a pattern", "<priority>high</priority>": "not a number"} {
		if _, err := read(conf); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", conf, err, want)
		}
	}
}
