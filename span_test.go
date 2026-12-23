package main

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestSpanScans builds testdata/c/span.c with the C runtime, plain and with
// RX_SIMD, and runs it: the scan rx_span_end picks, with SSSE3 and without,
// and the SSSE3 scan itself end a run where a test of each character does.
func TestSpanScans(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no cc")
	}
	for name, flags := range map[string][]string{
		"plain": nil,
		"simd":  {"-DRX_SIMD"},
	} {
		t.Run(name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "span")
			args := append([]string{"-std=c11", "-O2", "-Icrt"}, flags...)
			out, err := exec.Command(cc, append(args, "testdata/c/span.c", "-o", bin)...).CombinedOutput()
			if err != nil {
				t.Fatalf("cc: %v\n%s", err, out)
			}
			out, err = exec.Command(bin).CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			want := "plain\n"
			if name == "simd" && (runtime.GOARCH == "amd64" || runtime.GOARCH == "386") {
				want = "simd\n"
			}
			if string(out) != want {
				t.Errorf("ran %q, want %q", out, want)
			}
		})
	}
}
