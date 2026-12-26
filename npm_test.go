package main

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestNpmNames checks that npm/package.json exports each language whose
// module has an underscore in its name, eg c__, under chroma's aliases too,
// eg cpp. A module's own name wins over an alias, and where two languages
// have an alias it is the one that find gives.
func TestNpmNames(t *testing.T) {
	files, err := filepath.Glob("chroma/lexers/*.xml")
	if err != nil || len(files) == 0 {
		t.Fatalf("%d lexers, %v", len(files), err)
	}
	modules, owner, own := map[string]bool{}, map[string]string{}, map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var l struct {
			Name    string   `xml:"config>name"`
			Aliases []string `xml:"config>alias"`
		}
		if err := xml.Unmarshal(b, &l); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		m := cName(baseName(f))
		modules[m] = true
		own[strings.ToLower(l.Name)] = m
		for _, a := range l.Aliases {
			owner[a] = m
		}
	}
	plain := regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	want := map[string]string{}
	for a, m := range owner {
		if o, ok := own[a]; ok {
			m = o
		}
		if strings.Contains(m, "_") && plain.MatchString(a) && !modules[a] && !jsReserved[a] {
			want["./"+a] = "./" + m + ".js"
		}
	}

	var pkg struct{ Exports map[string]json.RawMessage }
	b, err := os.ReadFile("npm/package.json")
	if err == nil {
		err = json.Unmarshal(b, &pkg)
	}
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for k, raw := range pkg.Exports {
		var e struct{ Types, Default string }
		if json.Unmarshal(raw, &e) == nil && e.Types == "./lexer.d.ts" && k != "./*" {
			got[k] = e.Default
		}
	}
	var lines []string
	for a := range want {
		lines = append(lines, a)
	}
	slices.Sort(lines)
	wrong := len(got) != len(want)
	for i, a := range lines {
		wrong = wrong || got[a] != want[a]
		lines[i] = "    " + jsString(a) + `: { "types": "./lexer.d.ts", "default": ` + jsString(want[a]) + " },"
	}
	if wrong {
		t.Errorf("npm/package.json exports other names than these %d:\n%s", len(lines), strings.Join(lines, "\n"))
	}
}
