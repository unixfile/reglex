package main

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/unixfile/reglex/rt"
)

func tokenRule(t *testing.T, pattern, kind string) *rule {
	t.Helper()
	p, err := compile(pattern, kind == "bygroups")
	if err != nil {
		t.Fatal(err)
	}
	ru := &rule{pattern: pattern, prog: p}
	if kind != "" {
		ru.emit = &emitter{kind: kind}
	}
	return ru
}

func TestFollowable(t *testing.T) {
	for _, c := range []struct {
		pattern, kind string
		want          bool
	}{
		{`[a-z]+`, "token", true},
		{`[a-z]+`, "", true},
		{`"[^"]*"`, "token", true},
		{`(?m)a$`, "token", true},
		{`(?=a)\w`, "token", true},
		{`(?<=a)c`, "token", true},
		{`\bif\b`, "token", true},
		{`\d+(?:\.\d+)?`, "token", true},
		{`(a)(b)`, "bygroups", false},
		{`[a-z]+`, "using", true},
		{`(a)\1`, "token", false},
		{`(?>ab|a)b`, "token", false},
		{`a$`, "token", false},
		{`a\Z`, "token", false},
		{`(?<=ab)c`, "token", false},
		{`a(?=bc)`, "token", true},
		{`(a(?=bc)|d(?=\s*e))`, "token", true},
		{`(?>a)(?=bc)`, "token", false},
		{`a(?=bc)b`, "token", false},
		{`(?=bc)b`, "token", false},
		{`a(?!bc)`, "token", false},
		{`a(?<=ba)`, "token", false},
		{`a(?=b(?=cd))`, "token", false},
		{`a(?=(b)\1)`, "token", false},
		{`(a?)*`, "token", false},
	} {
		if got := followable(tokenRule(t, c.pattern, c.kind)); got != c.want {
			t.Errorf("%s %q: followable %v, want %v", c.kind, c.pattern, got, c.want)
		}
	}
}

// runWhole builds the automaton of rules and gives what RunEnd gives at pos.
func runWhole(t *testing.T, rules []*rule, text string, pos int) (int, int, bool) {
	t.Helper()
	d := automatonOf(rules)
	if d == nil || d.Named == nil {
		t.Fatalf("%q: no automaton that follows matches, %v", text, d == nil)
	}
	w, end := d.RunEnd(text, pos)
	return w, end, end >= 0
}

func TestRunEnd(t *testing.T) {
	tok := func(p string) *rule { return tokenRule(t, p, "token") }
	for _, c := range []struct {
		rules []string
		text  string
		pos   int
		w     int
		end   int
		exact bool
	}{
		// The first alternative that matches wins, not the longest.
		{[]string{`a|ab`}, "abc", 0, 0, 1, true},
		{[]string{`ab|a`}, "abc", 0, 0, 2, true},
		// A greedy loop takes all it can, a lazy one the least.
		{[]string{`a+`}, "aaab", 0, 0, 3, true},
		{[]string{`a+?`}, "aaab", 0, 0, 1, true},
		{[]string{`a*b`}, "aaab", 0, 0, 4, true},
		// An earlier rule wins over a longer later one.
		{[]string{`if`, `[a-z]+`}, "ifx", 0, 0, 2, true},
		{[]string{`if\b`, `[a-z]+`}, "ifx", 0, 1, 3, true},
		// A later rule after an earlier one fails partway.
		{[]string{`abc`, `ab`}, "abd", 0, 1, 2, true},
		{[]string{`abc`, `[a-z]`}, "abd", 0, 1, 1, true},
		// No rule.
		{[]string{`a`, `b`}, "c", 0, -1, -1, false},
		// A match of nothing.
		{[]string{`a*`}, "b", 0, 0, 0, true},
		// A match up to the end of the text.
		{[]string{`[a-z]+\z`}, "ab", 0, 0, 2, true},
		{[]string{`[a-z]+\z`, `a`}, "ab\n", 0, 1, 1, true},
		{[]string{`(?m)[a-z]+$`}, "ab\ncd", 0, 0, 2, true},
		// A run of bytes a state loops on, then past ASCII.
		{[]string{`[^<]+`}, "abcdefgh<", 0, 0, 8, true},
		{[]string{`[^<]+`}, "abcé<", 0, 0, 5, true},
		{[]string{`/\*.*?\*/`}, "/* a * b */ c */", 0, 0, 11, true},
		// A look ahead the match ends in, and the rule after it where the
		// look fails, at its first character, later and at the text's end.
		{[]string{`\w+(?=\s*\()`, `\w+`}, "foo  (", 0, 0, 3, true},
		{[]string{`\w+(?=\s*\()`, `\w+`}, "foo+(", 0, 1, 3, true},
		{[]string{`\w+(?=\s*\()`, `\w+`}, "foo  x", 0, 1, 3, true},
		{[]string{`\w+(?=\s*\()`, `\w+`}, "foo  ", 0, 1, 3, true},
		{[]string{`(?m)\d+(?= |$)`}, "12", 0, 0, 2, true},
		{[]string{`(?m)\d+(?= |$)`}, "12x", 0, -1, -1, false},
		{[]string{`(?=ab|c)`, `ax`}, "ab", 0, 0, 0, true},
		{[]string{`(?=ab|c)`, `ax`}, "ax", 0, 1, 2, true},
		{[]string{`a(?=b*)`}, "abb", 0, 0, 1, true},
		// The longest match may have to give back for the look.
		{[]string{`a+(?=ab)`}, "aaab", 0, 0, 2, true},
		// Two ends would wait for their looks at once, so it is named only.
		{[]string{`[a-z]+(?=[a-z]*\()`, `b`}, "abc(", 0, 0, -1, false},
		{[]string{`(?=ab+c|d)`, `a`}, "ax", 0, 0, -1, false},
		// The earlier rule matches for sure where it reads on, so the later
		// one's end never waits.
		{[]string{`(?=ab|c)`, `a`}, "ax", 0, 1, 1, true},
		{[]string{`(?=ab|c)`, `a`}, "ab", 0, 0, 0, true},
		// A rule the automaton does not follow is named and not exact.
		{[]string{`(a)\1`, `a`}, "aa", 0, 0, -1, false},
		{[]string{`(a)\1`, `a`}, "ab", 0, 0, -1, false},
	} {
		var rules []*rule
		for _, p := range c.rules {
			rules = append(rules, tok(p))
		}
		w, end, exact := runWhole(t, rules, c.text, c.pos)
		if w != c.w || exact != c.exact || exact && end != c.end {
			t.Errorf("%q on %q at %d: rule %d end %d exact %v, want rule %d end %d exact %v", c.rules, c.text, c.pos, w, end, exact, c.w, c.end, c.exact)
		}
	}
}

// A look behind at a set past the ones the automaton tracks passes, so
// its rule is named but not followed.
func TestRunEndUntrackedBehind(t *testing.T) {
	var rules []*rule
	letters := "abcdefghijklmnopqrstuvwxyz"
	for _, c := range letters[:maxBehind+1] {
		rules = append(rules, tokenRule(t, fmt.Sprintf(`(?<=%c)z`, c), "token"))
	}
	last := letters[maxBehind]
	for _, text := range []string{"?z", string(last) + "z"} {
		w, _, exact := runWhole(t, rules, text, 1)
		if w != maxBehind || exact {
			t.Errorf("on %q: rule %d exact %v, want rule %d not exact", text, w, exact, maxBehind)
		}
	}
	if w, end, exact := runWhole(t, rules, "az", 1); w != 0 || !exact || end != 2 {
		t.Errorf(`on "az": rule %d end %d exact %v, want rule 0 end 2 exact`, w, end, exact)
	}
}

// Every exact end an automaton gives, at every position of each state,
// against the rule's matcher.
func TestWholeEnds(t *testing.T) {
	pairs, _ := load()
	var mu sync.Mutex
	exacts := 0
	each(pairs, func(p *pair) {
		runes := []rune(lf(strings.Join(p.texts, "\n")))
		text := string(runes[:min(len(runes), 1500)]) + odd
		l := p.lexer()
		if l.Automata == nil {
			l.Automata = l.MakeAutomata()
		}
		m := &rt.M{Text: text}
		n := 0
		var bad []string
		for state, d := range l.Automata {
			if d.Named == nil {
				continue
			}
			rules := p.states()[state]
			for _, pos := range starts(text) {
				w, end := d.RunEnd(text, pos)
				// Run names a rule no later than the one RunEnd settles on.
				if r := d.Run(text, pos); w >= 0 && (r < 0 || r > w) {
					bad = append(bad, fmt.Sprintf("%s at %.30q: RunEnd gives rule %d, Run %d", state, text[pos:], w, r))
				}
				// TestDFACode checks the rules whose end only Code gives.
				if w < 0 || end < 0 || d.Grouped != nil && d.Grouped[w] {
					continue
				}
				n++
				m.Reset(rules[w].Regs, pos)
				if !rules[w].Match(m, pos) || m.Regs[1] != end {
					bad = append(bad, fmt.Sprintf("%s at %.30q: %.100q ends at %d, its matcher %v", state, text[pos:], rules[w].Pattern, end, m.Regs[:2]))
				}
			}
		}
		mu.Lock()
		defer mu.Unlock()
		exacts += n
		for _, b := range bad[:min(3, len(bad))] {
			t.Errorf("%s: %s", p.file, b)
		}
	})
	t.Logf("%d exact ends", exacts)
}
