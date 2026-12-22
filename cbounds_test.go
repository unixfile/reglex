package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestCBounds builds testdata/c/bounds.c with the C of a few lexers, plain
// and under the address and undefined-behaviour sanitizers, and runs it: a
// text that calls lexers inside each other too deep, one too long, an empty
// one and numbers that are no code points give tokens or trouble, not a
// fault.
func TestCBounds(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no cc")
	}
	dir := xmlDir(t, map[string]string{"rpm_spec.xml": "rpm_spec.xml", "abnf.xml": "abnf.xml", "json.xml": "json.xml"})
	for name, flags := range map[string][]string{
		"plain":     {"-O1"},
		"sanitized": {"-O1", "-fsanitize=address,undefined", "-fno-sanitize-recover=all"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// Sanitizers take minutes to build automata written as code.
			states := cCodeStates
			if name == "sanitized" {
				states = 0
			}
			out := filepath.Join(t.TempDir(), "c")
			if code := cAll(dir, out, states); code != 0 {
				t.Fatalf("errno %d", code)
			}
			src, err := filepath.Glob(filepath.Join(out, "*.c"))
			if err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(t.TempDir(), "bounds")
			args := append([]string{"-std=c11", "-w", "-I" + out, "testdata/c/bounds.c", "-o", bin}, flags...)
			if b, err := exec.Command(cc, append(args, src...)...).CombinedOutput(); err != nil {
				if name == "sanitized" {
					t.Skipf("cc does not build with sanitizers: %v", err)
				}
				t.Fatalf("cc: %v\n%s", err, b)
			}
			if b, err := exec.Command(bin).CombinedOutput(); err != nil {
				t.Errorf("%v\n%.4000s", err, b)
			}
		})
	}
}
