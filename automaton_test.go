package main

import (
	"strings"
	"sync"
	"testing"

	"github.com/unixfile/reglex/rt"
)

// Every automaton at every position of a text: no rule before the one it
// names matches, and when it names none, no rule does.
func TestAutomata(t *testing.T) {
	pairs, _ := load()
	var mu sync.Mutex
	checked, named, failed := 0, 0, 0
	each(pairs, func(p *pair) {
		runes := []rune(lf(strings.Join(p.texts, "\n")))
		text := string(runes[:min(len(runes), 1500)]) + odd
		m := &rt.M{Text: text}
		l := p.lexer()
		if l.Automata == nil {
			l.Automata = l.MakeAutomata()
		}
		c, n, f := 0, 0, 0
		var bad []string
		for state, d := range l.Automata {
			rules := l.States[state]
			for _, pos := range starts(text) {
				w := d.Run(text, pos)
				upto := len(rules)
				if w >= 0 {
					upto, n = w, n+1
					m.Reset(rules[w].Regs, pos)
					if !rules[w].Match(m, pos) {
						f++
					}
				}
				for i := range upto {
					m.Reset(rules[i].Regs, pos)
					if rules[i].Match(m, pos) {
						bad = append(bad, state+": "+rules[i].Pattern+" at "+text[pos:min(len(text), pos+30)])
						break
					}
				}
				c++
			}
		}
		mu.Lock()
		defer mu.Unlock()
		checked, named, failed = checked+c, named+n, failed+f
		for _, b := range bad[:min(3, len(bad))] {
			t.Errorf("%s: the automaton passes over %.200q", p.file, b)
		}
	})
	t.Logf("%d positions, a rule named at %d, of which %d fail", checked, named, failed)
}
