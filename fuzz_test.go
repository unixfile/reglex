package main

import (
	"bufio"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// fuzzMax is the longest text TestFuzz makes, in characters: chroma's time
// goes up faster than the length.
const fuzzMax = 1200

// fuzzLang is a language under TestFuzz: its texts so far and what they
// reach.
type fuzzLang struct {
	mu    sync.Mutex
	l     *edgeLexer
	ref   chroma.Lexer
	texts []edgeText
	kept  *os.File
}

// sides are the lexers of p the build has: the instructions, the generated
// Go and the C.
func (p *pair) sides() map[string]stateLexer {
	out := map[string]stateLexer{"instructions": p.vm}
	if p.gen != nil {
		out["Go"] = p.gen
	}
	if p.nat != nil {
		out["C"] = p.nat.(stateLexer)
	}
	return out
}

// TestFuzz makes texts from others by small changes, keeps those that
// reach what none before did, and compares each side of the build with
// chroma on every one: transitions of the automata, ways of the
// instructions, and pairs of rules one after the other. It runs for
// REGLEX_FUZZ_TIME, eg 8h. In the directory REGLEX_FUZZ_DIR it keeps the
// texts, a file for each language, and goes on from those there.
func TestFuzz(t *testing.T) {
	v := os.Getenv("REGLEX_FUZZ_TIME")
	if v == "" {
		t.Skip("REGLEX_FUZZ_TIME gives no time")
	}
	limit, err := time.ParseDuration(v)
	if err != nil {
		t.Fatal(err)
	}
	dir := os.Getenv("REGLEX_FUZZ_DIR")
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if dir == "" {
		dir = t.TempDir()
	}
	pairs, _ := load()
	gen := map[*pair][]string{}
	for _, j := range generatedJobs(pairs) {
		gen[j.p] = append(gen[j.p], j.s.text)
	}
	langs := make([]*fuzzLang, len(pairs))
	at := map[*pair]int{}
	for i, p := range pairs {
		at[p] = i
	}
	started := time.Now()
	each(pairs, func(p *pair) {
		f := &fuzzLang{l: newEdgeLexer(p), ref: p.bare()}
		f.l.pairs = true
		langs[at[p]] = f
		add := func(s edgeText) {
			if fresh, _ := f.l.trace(s.text, s.state); fresh > 0 {
				f.texts = append(f.texts, s)
			}
		}
		name := filepath.Join(dir, p.file)
		if r, err := os.Open(name); err == nil {
			for sc := bufio.NewScanner(r); sc.Scan(); {
				state, text, ok := strings.Cut(sc.Text(), "\t")
				a, err1 := strconv.Unquote(state)
				b, err2 := strconv.Unquote(text)
				// A line cut short by a kill is left out.
				if ok && err1 == nil && err2 == nil && p.mine.states[a] != nil {
					add(edgeText{a, b})
				}
			}
			r.Close()
		}
		for _, x := range append(slices.Clone(p.texts), gen[p]...) {
			rs := []rune(lf(x))
			for len(rs) > 0 {
				n := min(len(rs), 400)
				for n < len(rs) && n < 600 && rs[n-1] != '\n' {
					n++
				}
				add(edgeText{"root", string(rs[:n])})
				rs = rs[n:]
			}
		}
		if len(f.texts) == 0 {
			f.texts = []edgeText{{"root", "a"}}
		}
		w, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			panic(err)
		}
		f.kept = w
	})
	var compared, bytes, kept, leftOut, differ atomic.Int64
	state := func() string {
		total, done, ways, gone, pairs := 0, 0, 0, 0, 0
		for _, f := range langs {
			f.mu.Lock()
			a, b := f.l.count()
			c, d := f.l.ways()
			total, done, ways, gone, pairs = total+a, done+b, ways+c, gone+d, pairs+len(f.l.after)
			f.mu.Unlock()
		}
		return fmt.Sprintf("%s: %d texts, %d bytes compared, %d kept, %d left out, %d differ; %d of %d transitions, %d of %d ways, %d pairs of rules",
			time.Since(started).Round(time.Second), compared.Load(), bytes.Load(), kept.Load(), leftOut.Load(), differ.Load(), done, total, gone, ways, pairs)
	}
	fmt.Println(state())
	stop := time.Now().Add(limit)
	var wg sync.WaitGroup
	for w := range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			rnd := rand.New(rand.NewPCG(uint64(started.UnixNano()), uint64(w)))
			for time.Now().Before(stop) {
				f := langs[rnd.IntN(len(langs))]
				if !f.mu.TryLock() {
					continue
				}
				var batch []edgeText
				for range 64 {
					s := f.mutate(rnd)
					if s.text == "" {
						continue
					}
					if fresh, _ := f.l.trace(s.text, s.state); fresh > 0 {
						f.texts = append(f.texts, s)
						fmt.Fprintf(f.kept, "%s\t%s\n", strconv.Quote(s.state), strconv.Quote(s.text))
						kept.Add(1)
					}
					batch = append(batch, s)
				}
				f.mu.Unlock()
				p := f.l.p
				for _, s := range batch {
					compared.Add(1)
					bytes.Add(int64(len(s.text)))
					for side, detail := range f.compare(s) {
						if detail == "" {
							leftOut.Add(1)
							continue
						}
						if differ.Add(1) <= 500 {
							name := keepText(t, p.file, s.state+"\n"+s.text)
							fmt.Printf("DIFFERS %s %s %s: %s\n", p.file, side, name, detail)
						}
						t.Fail()
					}
				}
			}
		})
	}
	done := make(chan bool)
	go func() {
		wg.Wait()
		close(done)
	}()
	for running := true; running; {
		select {
		case <-done:
			running = false
		case <-time.After(10 * time.Minute):
		}
		fmt.Println(state())
	}
	record(t, "seconds", int(limit.Seconds()))
	record(t, "comparisons", compared.Load())
	record(t, "bytes", bytes.Load())
	record(t, "left_out", leftOut.Load())
	record(t, "differ", differ.Load())
}

// compare gives what each side of f's language that differs from chroma on
// s gives, and "" for one that was left out.
func (f *fuzzLang) compare(s edgeText) map[string]string {
	out := map[string]string{}
	want, rerr := chromaFromState(f.ref, s)
	for name, side := range f.l.p.sides() {
		got, slow, t := fromState(func(r *rt.Run) []chroma.Token { return side.Lex(r, s.text, s.state, true) })
		switch {
		case strings.Contains(string(rerr), "match timeout") || slow:
			out[name] = ""
		case t != "" && rerr != "":
		case t != "" || rerr != "":
			out[name] = fmt.Sprintf("state %s, text %.300q: mine %q, chroma %q", s.state, s.text, t, rerr)
		case !slices.Equal(got, want):
			out[name] = fmt.Sprintf("state %s, text %.300q\n  mine %.300v\n  chroma %.300v", s.state, s.text, got, want)
		}
	}
	return out
}

// mutate gives a text made from one or two of f's.
func (f *fuzzLang) mutate(rnd *rand.Rand) edgeText {
	pick := func() edgeText {
		n := len(f.texts)
		if rnd.IntN(2) == 0 {
			return f.texts[n-1-rnd.IntN(min(n, 200))]
		}
		return f.texts[rnd.IntN(n)]
	}
	s := pick()
	t := []rune(s.text)
	char := func() rune {
		as := f.l.autos[f.l.names[rnd.IntN(len(f.l.names))]]
		if len(as) > 0 && rnd.IntN(3) > 0 {
			a := as[rnd.IntN(len(as))]
			if cs := a.chars[rnd.IntN(len(a.chars))]; len(cs) > 0 {
				return cs[rnd.IntN(len(cs))]
			}
		}
		if rnd.IntN(4) == 0 {
			return '\n'
		}
		return rune(' ' + rnd.IntN(95))
	}
	insert := func(add []rune) {
		at := rnd.IntN(len(t) + 1)
		t = slices.Concat(t[:at], add, t[at:])
	}
	for range 1 + rnd.IntN(4) {
		n := len(t)
		switch rnd.IntN(9) {
		case 0:
			if n > 0 {
				t = slices.Clone(t)
				t[rnd.IntN(n)] = char()
			}
		case 1:
			insert([]rune{char()})
		case 2:
			if n > 0 {
				at := rnd.IntN(n)
				t = slices.Delete(slices.Clone(t), at, min(n, at+1+rnd.IntN(8)))
			}
		case 3: // a part again, so that runs and nesting grow
			if n > 0 {
				at := rnd.IntN(n)
				part := t[at:min(n, at+1+rnd.IntN(12))]
				insert(slices.Repeat(part, 1+rnd.IntN(6)))
			}
		case 4: // a part of another text
			o := []rune(pick().text)
			if len(o) > 0 {
				at := rnd.IntN(len(o))
				insert(o[at:min(len(o), at+1+rnd.IntN(60))])
			}
		case 5:
			t = t[:rnd.IntN(n+1)]
		case 6:
			t = t[rnd.IntN(n+1):]
		default: // a text of a rule
			rules := f.l.p.mine.states[f.l.names[rnd.IntN(len(f.l.names))]]
			if len(rules) > 0 {
				insert([]rune(generate(rules[rnd.IntN(len(rules))].prog, rnd)))
			}
		}
	}
	if len(t) > fuzzMax {
		at := rnd.IntN(len(t) - fuzzMax)
		t = t[at : at+fuzzMax]
	}
	if rnd.IntN(10) == 0 {
		s.state = f.l.names[rnd.IntN(len(f.l.names))]
	}
	return edgeText{s.state, string(t)}
}
