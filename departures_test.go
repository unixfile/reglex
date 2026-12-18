package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dlclark/regexp2/v2"
	"github.com/unixfile/reglex/rt"
)

// Each departure, run as its lexer runs it, matches what chroma's rule
// matches, with the groups its emitter uses, at every position of every
// sample and of its lexers' generated texts, wherever chroma's rule
// finishes in 100 ms.
func TestDepartures(t *testing.T) {
	pairs, samples := load()
	for _, d := range departures {
		used := false
		var texts []string
		for _, s := range samples {
			texts = append(texts, s.text)
		}
		for _, p := range pairs {
			if !slices.Contains(d.lexers, p.mine.name) {
				continue
			}
			for _, rs := range p.mine.states {
				for _, ru := range rs {
					used = used || strings.Contains(ru.pattern, d.mine)
				}
			}
			for _, j := range generatedJobs([]*pair{p}) {
				texts = append(texts, j.s.text)
			}
		}
		// Short texts of the rule's own pieces reach its corners, which
		// samples seldom do.
		rnd := rand.New(rand.NewPCG(uint64(len(d.chroma)), 2))
		ps := pieces[d.lexers[0]]
		for range 3000 {
			var b strings.Builder
			b.WriteString(ps[0])
			for range rnd.IntN(30) {
				b.WriteString(ps[1+rnd.IntN(len(ps)-1)])
			}
			texts = append(texts, b.String())
		}
		ours := ruleOf(pairs, d)
		if !used || ours == nil {
			t.Errorf("%v: no rule has the departure", d.lexers)
			continue
		}
		theirs := regexp2.MustCompile(`\G(?m)(?:`+d.chroma+`)`, regexp2.OptionMaxBacktrackingStackSize(-1))
		theirs.MatchTimeout = 100 * time.Millisecond
		positions, matches, gaveUp, slow := 0, 0, 0, 0
		for _, x := range texts {
			runes := []rune(lf(x))
			text := string(runes)
			m := &rt.M{Text: text}
			for i, pos := range starts(text) {
				a, err := theirs.FindRunesMatchStartingAt(runes, i)
				if err != nil {
					gaveUp++
					continue
				}
				m.Reset(ours.Regs, pos)
				ok := ours.Match(m, pos)
				if m.Slow() {
					slow++
					continue
				}
				positions++
				got, want := "", groupsOf(a, i, d.groups)
				if ok {
					got = regsOf(m, d.groups)
				}
				if got != "" {
					matches++
				}
				if got != want {
					t.Errorf("%v at %.40q: got %s, want %s", d.lexers, string(text[pos:]), got, want)
					break
				}
			}
		}
		t.Logf("%v: %d positions, %d matches, chroma's rule gave up at %d, mine at %d", d.lexers, positions, matches, gaveUp, slow)
		if slow > 0 {
			t.Errorf("%v: the departure gave up at %d positions", d.lexers, slow)
		}
	}
}

// pieces gives each departure's texts their parts; a text starts with
// the first.
var pieces = map[string][]string{
	"Devicetree": {"a", "a", "b-c", " ", "\n", "\t", ",", "/*", "*/", "*", "/", "x", "=", ";", "_9"},
	"Luau":       {"a", "a", ".", "b", " ", "\n", "--", "[[", "]]", "[=[", "]=]", "[===[", "]===]", "[====[", "]====]", "[", "]", "=", "(", "{", "\"", "'", "x"},
	"Caddyfile":  {"<<EOF\n", "EOF", "EO", "E", "a", " ", "\t", "\n", "\n\n", "<<", "x\n"},
}

// regsOf gives the first n groups m holds, as groupsOf does.
func regsOf(m *rt.M, n int) string {
	s := ""
	for g := range n {
		from, to := m.Regs[2*g], m.Regs[2*g+1]
		if from < 0 {
			from, to = 0, 0
		}
		s += fmt.Sprintf("%q ", m.Text[from:to])
	}
	return s
}

// ruleOf gives the rule of d's first lexer that holds the departure, as
// the lexer runs it.
func ruleOf(pairs []*pair, d departure) *rt.Rule {
	for _, p := range pairs {
		if p.mine.name != d.lexers[0] {
			continue
		}
		for _, rs := range p.states() {
			for _, r := range rs {
				if strings.Contains(r.Pattern, d.mine) {
					return r
				}
			}
		}
	}
	return nil
}

func groupsOf(m *regexp2.Match, pos, n int) string {
	if m == nil || m.RuneIndex != pos {
		return ""
	}
	s := ""
	for _, g := range m.Groups()[:n] {
		s += fmt.Sprintf("%q ", g.String())
	}
	return s
}

// worst gives each departure a text of n parts that takes chroma's rule
// exponential time, and the bound the departure must finish it in.
var worst = map[string]func(n int) string{
	"Devicetree": func(n int) string { return "a" + strings.Repeat(" , b /* c */ ", n) + "x" },
	"Caddyfile":  func(n int) string { return "<<EOF\n" + strings.Repeat("a  \n \n", n) + "x" },
	"Luau":       func(n int) string { return "a " + strings.Repeat("--[[x]] ", n) + ";" },
}

// Each departure finishes its worst text of 2,000 parts in 100 ms, run as
// its lexer runs it: by the instructions, or with the tag gen by the
// generated Go.
func TestDepartureTime(t *testing.T) {
	pairs, _ := load()
	for _, d := range departures {
		w, ok := worst[d.lexers[0]]
		if !ok {
			t.Errorf("%v: no worst text", d.lexers)
			continue
		}
		ru := ruleOf(pairs, d)
		if ru == nil {
			t.Errorf("%v: no rule has the departure", d.lexers)
			continue
		}
		m := &rt.M{Text: w(2000)}
		m.Reset(ru.Regs, 0)
		start := time.Now()
		ru.Match(m, 0)
		took := time.Since(start)
		if m.Slow() || took > 100*time.Millisecond {
			t.Errorf("%v: %v, out of steps: %v", d.lexers, took, m.Slow())
		}
		t.Logf("%v: %v", d.lexers, took)
	}
}
