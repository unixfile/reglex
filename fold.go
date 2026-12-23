package main

import "unicode"

// foldRun is a run of characters that the same step takes to their fold.
type foldRun struct{ lo, hi, delta int }

// foldRuns gives the characters that are not their own fold. A fold is the
// least of the characters that are one but for case, by Unicode's simple
// folding, so two characters match without case where their folds are one.
// regexp2 compares a group's text so. Lower case will not do: it makes İ the
// same as i, and ſ another character than s.
func foldRuns() []foldRun {
	var runs []foldRun
	for r := range rune(unicode.MaxRune + 1) {
		// SimpleFold goes up through them, and from the greatest to the least.
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			least = min(least, f)
		}
		d := int(least - r)
		if d == 0 {
			continue
		}
		if n := len(runs); n > 0 && runs[n-1].hi == int(r)-1 && runs[n-1].delta == d {
			runs[n-1].hi = int(r)
			continue
		}
		runs = append(runs, foldRun{int(r), int(r), d})
	}
	return runs
}
