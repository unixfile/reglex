package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestChromaLicense checks the copy of chroma's license against the module.
func TestChromaLicense(t *testing.T) {
	dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/alecthomas/chroma/v3").Output()
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "COPYING"))
	if err != nil {
		t.Fatal(err)
	}
	if chromaLicense != string(want) {
		t.Error("licenses/chroma is not chroma's COPYING: copy it from the module")
	}
}

// TestNotice checks that every command writes the licenses beside its
// files, and that it leaves a LICENSE there alone.
func TestNotice(t *testing.T) {
	lexer := filepath.Join(chromaXML(t), "abnf.xml")
	theme := filepath.Join(chromaXML(t), "..", "..", "styles", "github.xml")
	for _, tc := range []struct {
		cmd   string
		files []string
	}{
		{"c", []string{lexer}},
		{"js", []string{lexer}},
		{"dump", []string{lexer}},
		{"go", []string{lexer}},
		{"go", []string{theme}},
	} {
		out := t.TempDir()
		own := filepath.Join(out, "LICENSE")
		if err := os.WriteFile(own, []byte("mine"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := writeAll(args{cmd: tc.cmd, out: out, names: tc.files, codeStates: cCodeStates}); code != 0 {
			t.Fatalf("%s: errno %d", tc.cmd, code)
		}
		if b, _ := os.ReadFile(own); string(b) != "mine" {
			t.Errorf("%s changed LICENSE", tc.cmd)
		}
		b, err := os.ReadFile(filepath.Join(out, noticeFile))
		if err != nil {
			t.Errorf("%s %v: %v", tc.cmd, tc.files, err)
		} else if !strings.Contains(string(b), licenseText) || !strings.Contains(string(b), chromaLicense) || !strings.Contains(string(b), pygmentsLicense) {
			t.Errorf("%s: the notice lacks a license", tc.cmd)
		}
	}
	out := t.TempDir()
	if err := os.Mkdir(filepath.Join(out, noticeFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if code := writeAll(args{cmd: "js", out: out, names: []string{lexer}}); code == 0 {
		t.Error("a notice that cannot be written gives errno 0")
	}
}
