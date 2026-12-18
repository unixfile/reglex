package main

import (
	"os"
	"sort"
	"testing"
	"time"
)

// TestAutomatonStats prints the size of each lexer's automata, with
// REGLEX_AUTOSTATS set.
func TestAutomatonStats(t *testing.T) {
	if os.Getenv("REGLEX_AUTOSTATS") == "" {
		t.Skip()
	}
	pairs, _ := load()
	type row struct {
		name         string
		states, rows int
		keys, none   int
		took         time.Duration
	}
	var rows []row
	for _, p := range pairs {
		start := time.Now()
		r := row{name: p.file}
		for state, rules := range p.mine.states {
			var progs []*prog
			for _, ru := range rules {
				progs = append(progs, ru.prog)
			}
			d := newAutomaton(progs)
			if d == nil {
				r.none++
				t.Logf("%s %s: none, %d rules", p.file, state, len(rules))
				continue
			}
			r.states++
			if len(d.Win) > 1500 {
				t.Logf("big %s %s: rules %d classes %d rows %d keys %d dense %d", p.file, state, len(rules), d.End, len(d.Win), len(d.Keys), len(d.Dense))
			}
			r.rows += len(d.Win)
			r.keys += len(d.Keys) + len(d.Dense)
		}
		r.took = time.Since(start)
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].took > rows[j].took })
	for _, r := range rows[:min(40, len(rows))] {
		t.Logf("%-20s states %4d rows %6d keys %7d none %d took %v", r.name, r.states, r.rows, r.keys, r.none, r.took)
	}
}
