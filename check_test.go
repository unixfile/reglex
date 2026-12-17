package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/dlclark/regexp2/v2"
)

// pair is a language, translated and as chroma has it.
type pair struct {
	file  string
	mine  *lexer
	ref   *chroma.RegexLexer
	texts []string // its samples
}

type sample struct{ file, text string }

var load = sync.OnceValues(func() ([]*pair, []sample) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/alecthomas/chroma/v2").Output()
	if err != nil {
		panic(err)
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), "lexers")
	files, _ := filepath.Glob(filepath.Join(dir, "embedded", "*.xml"))
	var pairs []*pair
	byName := map[string]*pair{}
	for _, f := range files {
		r, err := os.Open(f)
		if err != nil {
			panic(err)
		}
		mine, err := readLexer(r)
		r.Close()
		if err != nil {
			fmt.Printf("%s: not translated: %v\n", filepath.Base(f), err)
			continue
		}
		ref := chroma.MustNewXMLLexer(os.DirFS(dir), "embedded/"+filepath.Base(f))
		ref.SetRegistry(lexers.GlobalLexerRegistry)
		p := &pair{file: strings.TrimSuffix(filepath.Base(f), ".xml"), mine: mine, ref: ref}
		pairs = append(pairs, p)
		byName[mine.name] = p
	}
	var samples []sample
	filepath.WalkDir(filepath.Join(dir, "testdata"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".actual" {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(filepath.Join(dir, "testdata"), path)
		samples = append(samples, sample{rel, string(b)})
		name, _, _ := strings.Cut(rel, "/")
		if name == rel || name == "analysis" {
			name, _, _ = strings.Cut(filepath.Base(rel), ".")
		}
		if l := lexers.Get(name); l != nil {
			if p := byName[l.Config().Name]; p != nil {
				p.texts = append(p.texts, string(b))
			}
		}
		return nil
	})
	// A call goes to the translated lexer where chroma's registry gives
	// one read from an XML file, else to chroma's.
	for _, p := range pairs {
		p.mine.find = func(name string) callee {
			l := lexers.GlobalLexerRegistry.Get(name)
			if l == nil {
				return nil
			}
			if _, plain := l.(*chroma.RegexLexer); plain {
				if q := byName[l.Config().Name]; q != nil {
					return func(text string, nested bool) []chroma.Token {
						if !nested {
							text = lf(text)
						}
						return q.mine.lex(&run{}, text, "root", nested)
					}
				}
			}
			return func(text string, nested bool) []chroma.Token {
				var o *chroma.TokeniseOptions
				if nested {
					o = &chroma.TokeniseOptions{State: "root", Nested: true}
				}
				it, err := l.Tokenise(o, text)
				if err != nil {
					panic(err)
				}
				return it.Tokens()
			}
		}
	}
	return pairs, samples
})

func lf(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func merge(toks []chroma.Token) []chroma.Token {
	var out []chroma.Token
	var b strings.Builder
	for i, t := range toks {
		b.WriteString(t.Value)
		j := i + 1
		for j < len(toks) && toks[j].Value == "" {
			j++
		}
		if b.Len() == 0 || j < len(toks) && toks[j].Type == t.Type {
			if t.Value != "" || b.Len() == 0 {
				continue
			}
		}
		if t.Value == "" {
			continue
		}
		out = append(out, chroma.Token{Type: t.Type, Value: b.String()})
		b.Reset()
	}
	return out
}

func mineOf(l *lexer, text string) (toks []chroma.Token, r run, t trouble) {
	defer func() {
		if e := recover(); e != nil {
			var ok bool
			if t, ok = e.(trouble); !ok {
				panic(e)
			}
		}
	}()
	toks = merge(l.lex(&r, lf(text), "root", false))
	return
}

func refOf(l chroma.Lexer, text string) (toks []chroma.Token, t trouble) {
	type result struct {
		toks []chroma.Token
		t    trouble
	}
	c := make(chan result, 1)
	go func() {
		var r result
		defer func() {
			if e := recover(); e != nil {
				r.t = trouble(fmt.Sprint(e))
			}
			c <- r
		}()
		it, err := l.Tokenise(nil, text)
		if err != nil {
			r.t = trouble(err.Error())
			return
		}
		r.toks = merge(it.Tokens())
	}()
	select {
	case r := <-c:
		return r.toks, r.t
	case <-time.After(150 * time.Second):
		return nil, "endless or over 150 s"
	}
}

// endless reports whether chroma's lexer stops making progress: it gives
// 20,000 empty tokens in a row, or none in 2 s.
func endless(l chroma.Lexer, text string) bool {
	it, err := l.Tokenise(nil, text)
	if err != nil {
		return false
	}
	c := make(chan bool, 1)
	go func() {
		ended := false
		defer func() {
			recover()
			c <- !ended
		}()
		empty := 0
		for tok := it(); empty < 20_000; tok = it() {
			if tok == chroma.EOF {
				ended = true
				return
			}
			if empty++; tok.Value != "" {
				empty = 0
			}
		}
	}()
	select {
	case r := <-c:
		return r
	case <-time.After(2 * time.Second):
		return true
	}
}

var asked sync.Map

// verdict compares both lexers on text: same, differs, slow, or the
// trouble both or mine ran into.
func verdict(p *pair, text string) (string, string, []slow) {
	mine, r, t := mineOf(p.mine, text)
	if len(r.slow) > 0 {
		return "slow", "", r.slow
	}
	if t == "endless loop" {
		// chroma is asked three times per rule, since a loop without
		// tokens cannot be stopped.
		where := fmt.Sprintf("%s, state %s: %.150s", r.idle.lexer, r.idle.state, r.idle.pattern)
		n, _ := asked.LoadOrStore(where, new(atomic.Int32))
		if n.(*atomic.Int32).Add(1) <= 3 && !endless(p.ref, text) {
			return "differs", "mine is endless, chroma is not", nil
		}
		return "endless", where, nil
	}
	ref, rt := refOf(p.ref, text)
	if t != "" || rt != "" {
		if t != "" && rt != "" {
			return "both panic", "", nil
		}
		return "differs", fmt.Sprintf("mine %q, chroma %q", t, rt), nil
	}
	for i := range max(len(mine), len(ref)) {
		if i >= len(mine) || i >= len(ref) || mine[i] != ref[i] {
			tail := func(ts []chroma.Token) string {
				s := ""
				for _, t := range ts[max(0, min(i-1, len(ts))):min(i+2, len(ts))] {
					s += fmt.Sprintf(" %s %.60q", t.Type, t.Value)
				}
				return s
			}
			return "differs", fmt.Sprintf("mine%s\n      chroma%s", tail(mine), tail(ref)), nil
		}
	}
	return "same", "", nil
}

func each[T any](items []T, f func(T)) {
	var wg sync.WaitGroup
	c := make(chan T)
	for range runtime.NumCPU() {
		wg.Go(func() {
			for it := range c {
				f(it)
			}
		})
	}
	for _, it := range items {
		c <- it
	}
	close(c)
	wg.Wait()
}

type job struct {
	p *pair
	s sample
}

func compareAll(t *testing.T, jobs []job) {
	var mu sync.Mutex
	counts := map[string]int{}
	bytes := 0
	bad := map[string][]string{}
	slowRules := map[string]int{}
	loops := map[string]int{}
	each(jobs, func(j job) {
		v, detail, sl := verdict(j.p, j.s.text)
		mu.Lock()
		defer mu.Unlock()
		counts[v]++
		bytes += len(j.s.text)
		if v == "differs" {
			bad[j.p.file] = append(bad[j.p.file], j.s.file+"\n      "+detail)
		}
		if v == "endless" {
			loops[detail]++
		}
		for _, s := range sl {
			slowRules[fmt.Sprintf("%s, state %s, on %s: %s", s.lexer, s.state, j.s.file, s.pattern)]++
		}
	})
	t.Logf("%d comparisons, %d bytes: %v", len(jobs), bytes, counts)
	for f, b := range bad {
		slices.Sort(b)
		t.Errorf("%s differs on %d, eg %s", f, len(b), b[0])
	}
	for s, n := range loops {
		t.Logf("endless %d times: %s", n, s)
	}
	for s, n := range slowRules {
		t.Logf("slow %d times: %.300s", n, s)
	}
}

// The time of every language on its own samples, one at a time.
func BenchmarkSamples(b *testing.B) {
	pairs, _ := load()
	for _, side := range []string{"mine", "chroma"} {
		b.Run(side, func(b *testing.B) {
			for b.Loop() {
				for _, p := range pairs {
					for _, x := range p.texts {
						if side == "mine" {
							mineOf(p.mine, x)
						} else {
							refOf(p.ref, x)
						}
					}
				}
			}
		})
	}
}

// Every language on its own samples.
func TestSamples(t *testing.T) {
	pairs, _ := load()
	var jobs []job
	none := []string{}
	for _, p := range pairs {
		for i, x := range p.texts {
			jobs = append(jobs, job{p, sample{fmt.Sprintf("sample %d", i), x}})
		}
		if p.texts == nil {
			none = append(none, p.file)
		}
	}
	t.Logf("%d languages translated, %d without a sample: %v", len(pairs), len(none), none)
	kinds := map[op]int{}
	total := 0
	seen := map[*rule]bool{}
	for _, p := range pairs {
		for _, rules := range p.mine.states {
			for _, ru := range rules {
				if !seen[ru] {
					seen[ru] = true
					total += len(ru.prog.code)
					for _, in := range ru.prog.code {
						kinds[in.op]++
					}
				}
			}
		}
	}
	t.Logf("%d rules, %d instructions: char %d, split %d, jmp %d, match %d, save %d, group %d, moved %d, look %d, cut %d, same %d, at %d", len(seen), total,
		kinds[opChar], kinds[opSplit], kinds[opJmp], kinds[opMatch], kinds[opSave], kinds[opCap], kinds[opMoved], kinds[opLook], kinds[opCut], kinds[opSame], kinds[opAt])
	compareAll(t, jobs)
}

// Every language on every language's samples, mostly broken code to it.
func TestCross(t *testing.T) {
	pairs, samples := load()
	var jobs []job
	for _, p := range pairs {
		for _, s := range samples {
			jobs = append(jobs, job{p, s})
		}
	}
	compareAll(t, jobs)
}

const odd = "a\n\n  \t_x9 'q\\'' \"d\\\"\\n\" /* c */ // l\n# h\n<a b=\"c\">&amp;</a> é\u200dß\u0130\u0131 0x1F 1.5e-3 $x ${y} @z {{ }} [1] (a,b) ;:=+-*/%!?<>|~^`\n<<EOF\nt\nEOF\n"

// Every rule at every position, with its groups: far more of each regular
// expression than a lexing reaches.
func TestRules(t *testing.T) {
	pairs, _ := load()
	var mu sync.Mutex
	matches, rules, slowMine, slowRef := 0, 0, 0, 0
	bad := map[string]string{}
	each(pairs, func(p *pair) {
		text := []rune(lf(strings.Join(p.texts, "\n")))
		text = append(text[:min(len(text), 1500):min(len(text), 1500)], []rune(odd)...)
		seen := map[string]bool{}
		var m machine
		for state, rs := range p.mine.states {
			for _, ru := range rs {
				if seen[ru.pattern] {
					continue
				}
				seen[ru.pattern] = true
				re := regexp2.MustCompile(ru.pattern)
				re.MatchTimeout = 250 * time.Millisecond
				sm, sr, problem := 0, 0, ""
				for pos := range text {
					regs := m.match(ru.prog, text, pos)
					if m.over() {
						sm++
						break
					}
					got := "none"
					if regs != nil {
						got = ""
						for i := 0; i < len(regs); i += 2 {
							if regs[i] >= 0 {
								got += fmt.Sprintf("%q ", string(text[regs[i]:regs[i+1]]))
							} else {
								got += `"" `
							}
						}
					}
					want := "none"
					mt, err := re.FindRunesMatchStartingAt(text, pos)
					if err != nil {
						sr++
						break
					}
					if mt != nil && mt.RuneIndex == pos {
						want = ""
						for _, g := range mt.Groups() {
							want += fmt.Sprintf("%q ", g.String())
						}
					}
					if got != want && problem == "" {
						problem = fmt.Sprintf("%s: %.200s\n    at %.40q: got %.200s, want %.200s", state, ru.pattern, string(text[pos:]), got, want)
					}
				}
				mu.Lock()
				rules++
				matches += len(text)
				slowMine += sm
				slowRef += sr
				if problem != "" {
					bad[p.file+" "+problem] = ""
				}
				mu.Unlock()
			}
		}
	})
	t.Logf("%d rules at %d positions; %d rules ran out of steps, %d out of regexp2's 250 ms", rules, matches, slowMine, slowRef)
	n := 0
	for b := range bad {
		if n++; n > 25 {
			break
		}
		t.Error(b)
	}
	if len(bad) > 0 {
		t.Errorf("%d rules differ", len(bad))
	}
}
