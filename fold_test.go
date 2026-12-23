package main

import "testing"

// TestBackreferenceFolds checks a group's text again where case is ignored:
// regexp2 folds it by Unicode's simple folding, not by lower case. The
// first text is one the fuzzer found.
func TestBackreferenceFolds(t *testing.T) {
	pairs, _ := load()
	var jobs []job
	for _, p := range pairs {
		if p.file != "postgresql_sql_dialect" {
			continue
		}
		for _, x := range []string{
			"$lİ$li$li$li$linİ$li$li",
			"$i$ a $İ$ b $i$", "$İ$ a $i$ b $İ$", "$ı$ a $I$ b $ı$",
			"$s$ a $ſ$ b", "$ſ$ a $S$ b", "$k$ a $\u212a$ b", "$σ$ a $ς$ b", "$Σ$ a $ς$ b",
			"$ß$ a $ẞ$ b", "$ǆ$ a $ǅ$ b", "$𐐀$ a $𐐨$ b", "DO $s$ a $ſ$ b",
		} {
			jobs = append(jobs, job{p, sample{"fold", x}})
		}
	}
	compareAll(t, jobs)
}
