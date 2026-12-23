package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestSpanScan builds testdata/c/span.c with the C runtime and runs it:
// rx_span_end ends a run where a test of each character does.
func TestSpanScan(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no cc")
	}
	bin := filepath.Join(t.TempDir(), "span")
	out, err := exec.Command(cc, "-std=c11", "-O2", "-Icrt", "testdata/c/span.c", "-o", bin).CombinedOutput()
	if err != nil {
		t.Fatalf("cc: %v\n%s", err, out)
	}
	if out, err = exec.Command(bin).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
