//go:build compact

package main

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/unixfile/reglex/rt"
)

// With the tag compact, every check runs on the packed lexers.
func init() {
	selfContained, inGo = true, []string{"compact/haxe.xml", "compact/http.xml"}
	notSummed = []string{"haxe", "http"}
	generated = func(name string) *rt.Lexer {
		l := compactRegistry().Get(name).(*rt.Lexer)
		l.Spans("") // the checks of rules read States, which the first use fills
		return l
	}
}

// setLazyStates sets the limit of states until the test ends. Automata that
// texts have used before keep theirs.
func setLazyStates(t *testing.T, n int) {
	before := rt.LazyStates
	t.Cleanup(func() { rt.LazyStates = before })
	rt.LazyStates = n
}

// TestCompactTogether lexes from many goroutines at once, with automata that
// fill up, and compares with the tokens that one goroutine gives.
func TestCompactTogether(t *testing.T) {
	setLazyStates(t, 60)
	pairs, _ := load()
	var wg sync.WaitGroup
	for _, p := range pairs {
		for _, text := range p.texts {
			want := unpacked(p, text)
			for range 6 {
				wg.Go(func() {
					if got := merge(p.gen.Tokens(&rt.Run{}, lf(text), false)); !slices.Equal(got, want) {
						t.Errorf("%s: tokens differ", p.file)
					}
				})
			}
		}
	}
	wg.Wait()
}

// TestCompactCrowded lexes with one lexer from 64 goroutines and automata that
// have room for one state. They must raise the limit until each goroutine
// gets on. Goroutines that all raised it for the same generation made it
// overflow to 0 once, and then none got on. It takes some 48 threads to
// happen.
func TestCompactCrowded(t *testing.T) {
	const limit = 200 * time.Second
	setLazyStates(t, 1)
	pairs, _ := load()
	for _, p := range pairs {
		if len(p.texts) == 0 {
			continue
		}
		done := make(chan bool)
		go func() {
			var wg sync.WaitGroup
			for i := range 64 {
				wg.Go(func() { p.gen.Tokens(&rt.Run{}, lf(p.texts[i%len(p.texts)]), false) })
			}
			wg.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(limit):
			t.Fatalf("%s: still running after %v", p.file, limit)
		}
	}
}
