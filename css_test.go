package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
)

func TestWriteCSS(t *testing.T) {
	style, err := chroma.NewXMLStyle(strings.NewReader(themeXML))
	if err != nil {
		t.Fatal(err)
	}
	b, err := writeCSS(style, "t")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	for _, want := range []string{
		".chroma { color: #ffffff; background-color: #000000;",
		"/* Keyword */ .chroma .k { color: #ff0000; font-weight: bold }",
		"/* Keyword */ ::highlight(k) { color: #ff0000 }",
		"/* Comment */ .chroma .c { font-style: italic }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("no %q in\n%s", want, css)
		}
	}
	if strings.Contains(css, "::highlight(c)") {
		t.Errorf("a highlight for a style of italic alone:\n%s", css)
	}
}

// TestThemes writes every theme of chroma's and checks the color of each
// type's highlight against chroma's style.
func TestThemes(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(chromaXML(t), "..", "..", "styles", "*.xml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no themes: %v", err)
	}
	out := t.TempDir()
	if code := cssAll(inputsOf(t, files...).themes, out); code != 0 {
		t.Fatalf("errno %d", code)
	}
	if n := len(names(t, out)); n != len(files) {
		t.Fatalf("%d style sheets of %d themes", n, len(files))
	}
	rule := regexp.MustCompile(`::highlight\((\w+)\) \{(?: color: (#\w+))?`)
	for _, f := range files {
		r, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		style, err := chroma.NewXMLStyle(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(out, baseName(f)+".css"))
		if err != nil {
			t.Fatal(err)
		}
		colors := map[string]string{}
		for _, m := range rule.FindAllStringSubmatch(string(b), -1) {
			colors[m[1]] = m[2]
		}
		base := style.Get(chroma.Background).Colour
		for typ, class := range chroma.StandardTypes {
			if class == "" || typ < 0 && typ != chroma.Error {
				continue
			}
			want := ""
			if c := style.Get(typ).Colour; c.IsSet() && c != base {
				want = c.String()
			}
			if colors[class] != want {
				t.Errorf("%s: %s has color %q, chroma %q", baseName(f), typ, colors[class], want)
			}
		}
	}
}
