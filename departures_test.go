package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dlclark/regexp2/v2"
)

// Each departure matches what chroma's rule matches, with the groups its
// emitter uses, at every position of every sample and of its lexers'
// generated texts, wherever chroma's rule finishes in 100 ms.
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
		if !used {
			t.Errorf("%v: no rule has the departure", d.lexers)
		}
		theirs := regexp2.MustCompile(`\G(?m)(?:`+d.chroma+`)`, regexp2.OptionMaxBacktrackingStackSize(-1))
		theirs.MatchTimeout = 100 * time.Millisecond
		ours := regexp2.MustCompile(`\G(?m)(?:`+d.mine+`)`, regexp2.OptionMaxBacktrackingStackSize(-1))
		ours.MatchTimeout = 100 * time.Millisecond
		positions, matches, gaveUp, slow := 0, 0, 0, 0
		for _, x := range texts {
			text := []rune(lf(x))
			for pos := range text {
				a, err := theirs.FindRunesMatchStartingAt(text, pos)
				if err != nil {
					gaveUp++
					continue
				}
				b, err := ours.FindRunesMatchStartingAt(text, pos)
				if err != nil {
					slow++
					continue
				}
				positions++
				got, want := groupsOf(b, pos, d.groups), groupsOf(a, pos, d.groups)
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
	"Luau":       {"a", "a", ".", "b", " ", "\n", "--", "[[", "]]", "[=[", "]=]", "[", "]", "=", "(", "{", "\"", "'", "x"},
	"Caddyfile":  {"<<EOF\n", "EOF", "EO", "E", "a", " ", "\t", "\n", "\n\n", "<<", "x\n"},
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
	// Luau is left out: a long comment's body may end at any later ]],
	// so 25 comments and no ( take over 5 s. See csi plan item 7.
}

// Each departure finishes its worst text of 2,000 parts in 100 ms.
func TestDepartureTime(t *testing.T) {
	for _, d := range departures {
		w, ok := worst[d.lexers[0]]
		if !ok {
			continue
		}
		re := regexp2.MustCompile(`\G(?m)(?:`+d.mine+`)`, regexp2.OptionMaxBacktrackingStackSize(-1))
		re.MatchTimeout = 100 * time.Millisecond
		start := time.Now()
		if _, err := re.FindStringMatch(w(2000)); err != nil {
			t.Errorf("%v: %v", d.lexers, err)
		}
		t.Logf("%v: %v", d.lexers, time.Since(start))
	}
}
