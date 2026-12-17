package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestDumpEndless writes one text per endless rule to HUEVIEW_ENDLESS.
func TestDumpEndless(t *testing.T) {
	dir := os.Getenv("HUEVIEW_ENDLESS")
	if dir == "" {
		t.Skip()
	}
	pairs, samples := load()
	done := map[string]bool{}
	for _, p := range pairs {
		switch p.file {
		case "jungle", "jsonata", "standard_ml", "squidconf":
		default:
			continue
		}
		texts := []string{}
		for _, s := range samples {
			texts = append(texts, s.text)
		}
		for _, j := range generatedJobs([]*pair{p}) {
			texts = append(texts, j.s.text)
		}
		for _, x := range texts {
			_, r, tr := mineOf(p.mine, x)
			if tr != "endless loop" {
				continue
			}
			key := r.idle.lexer + " " + r.idle.state + " " + r.idle.pattern
			if done[key] {
				continue
			}
			done[key] = true
			// Cut the text short at the loop, so the case is small.
			cut := x
			for n := 40; n < len(x); n *= 2 {
				if _, _, tr := mineOf(p.mine, x[:n]); tr == "endless loop" && strings.ToValidUTF8(x[:n], "") == x[:n] {
					cut = x[:n]
					break
				}
			}
			f := fmt.Sprintf("%s/%s.%d", dir, r.idle.lexer, len(done))
			os.WriteFile(f, []byte(cut), 0o644)
			t.Logf("%s: state %s, %d bytes: %q", r.idle.lexer, r.idle.state, len(cut), cut)
		}
	}
}
