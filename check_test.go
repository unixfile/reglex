package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
	"github.com/dlclark/regexp2/v2"
	"github.com/unixfile/reglex/rt"
)

// pair is a language, translated and as chroma has it.
type pair struct {
	file string
	mine *lexer
	vm   *rt.Lexer // run by the instructions
	gen  *rt.Lexer // generated, when the build has the generated lexers
	nat  tokenizer // written as C, when the build has the C lexers
	// natStates are the C lexer's rules, matching through C.
	natStates map[string][]*rt.Rule
	ref       chroma.Lexer
	texts     []string // its samples
	inGo      bool     // one of inGo
}

// generated gives the generated lexer of a name. It is set when the
// build has the generated lexers, and then every check runs on them.
var generated func(file string) *rt.Lexer

// selfContained says that generated lexers find those they call themselves,
// where the build has them so.
var selfContained bool

// inGo are the XML files of lexers that chroma writes in Go, for a build whose
// generated lexers have them.
var inGo []string

// lexer is the side of p the checks compare with chroma, of those Go runs.
func (p *pair) lexer() *rt.Lexer {
	if generated != nil {
		return p.gen
	}
	return p.vm
}

// tokenizer lexes a text as rt.Lexer's Tokens does.
type tokenizer interface {
	Tokens(r *rt.Run, text string, nested bool) []chroma.Token
}

// cSideOf sets the C side of p, when the build has the C lexers, and then
// every check runs on it.
var cSideOf func(p *pair, byName map[string]*pair)

// cTimer gives a function that lexes text with p's C lexer without handing
// the tokens to Go, and a function that frees the text, when the build has
// the C lexers.
var cTimer func(p *pair, byName map[string]*pair, text string) (run func() int, free func())

// tok is the side of p the checks compare with chroma.
func (p *pair) tok() tokenizer {
	if p.nat != nil {
		return p.nat
	}
	return p.lexer()
}

// states are the rules of the side of p the checks compare with chroma.
func (p *pair) states() map[string][]*rt.Rule {
	if p.natStates != nil {
		return p.natStates
	}
	return p.lexer().States
}

// fromXML are the pairs whose lexers chroma has as XML, as every build has.
func fromXML() []*pair {
	pairs, _ := load()
	return slices.DeleteFunc(slices.Clone(pairs), func(p *pair) bool { return p.inGo })
}

type sample struct{ file, text string }

// embeddedXML gives the path of chroma's XML file of a language, once load
// has run.
var embeddedXML func(file string) string

// load reads chroma's lexers and samples: all of them, or those of the
// names in REGLEX_LANGS, with commas between them, and those they call by a
// fixed name. A call to one left out goes to chroma's.
var load = sync.OnceValues(func() ([]*pair, []sample) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/alecthomas/chroma/v3").Output()
	if err != nil {
		panic(err)
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), "lexers")
	embeddedXML = func(file string) string { return filepath.Join(dir, "embedded", file+".xml") }
	files, _ := filepath.Glob(filepath.Join(dir, "embedded", "*.xml"))
	files = append(files, inGo...)
	imp := dirImporter(filepath.Join(dir, "embedded"))
	if v := os.Getenv("REGLEX_LANGS"); v != "" {
		x, err := indexLangs(files)
		if err != nil {
			panic(err)
		}
		var named []string
		for _, n := range strings.Split(v, ",") {
			f := x.called(n)
			if f == "" {
				panic("REGLEX_LANGS: no lexer " + n)
			}
			if !slices.Contains(named, f) {
				named = append(named, f)
			}
		}
		files = withCalls(named, x, imp)
		slices.Sort(files)
	}
	var pairs []*pair
	byName := map[string]*pair{}
	for _, f := range files {
		r, err := os.Open(f)
		if err != nil {
			panic(err)
		}
		read, fromGo := readLexer, slices.Contains(inGo, f)
		if fromGo {
			read = readSaving
		}
		mine, err := read(r, imp)
		r.Close()
		if err != nil {
			fmt.Printf("%s: not translated: %v\n", filepath.Base(f), err)
			continue
		}
		if os.Getenv("REGLEX_PARSED") != "" {
			mine = reparse(mine)
		}
		ref := lexers.Get(mine.name)
		if !fromGo {
			ref = chroma.MustNewXMLLexer(os.DirFS(dir), "embedded/"+filepath.Base(f))
			ref.SetRegistry(lexers.GlobalLexerRegistry)
		}
		p := &pair{file: strings.TrimSuffix(filepath.Base(f), ".xml"), mine: mine, vm: mine.runtime(vm), ref: ref, inGo: fromGo}
		if generated != nil {
			if p.gen = generated(mine.name); p.gen == nil {
				panic("no generated lexer for " + p.file)
			}
		}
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
	for _, p := range pairs {
		if cSideOf != nil {
			cSideOf(p, byName)
		}
		p.vm.Find = finder(byName, func(q *pair) *rt.Lexer { return q.vm })
		p.vm.FindLexer = lexerFinder(byName, func(q *pair) *rt.Lexer { return q.vm })
		if p.gen != nil && !selfContained {
			p.gen.Find = finder(byName, func(q *pair) *rt.Lexer { return q.gen })
			p.gen.FindLexer = lexerFinder(byName, func(q *pair) *rt.Lexer { return q.gen })
		}
	}
	return pairs, samples
})

// finder gives a lexer's calls to the side of each pair that side gives,
// where chroma's registry gives a lexer read from an XML file, else to
// chroma's.
func finder(byName map[string]*pair, side func(*pair) *rt.Lexer) func(string) rt.Callee {
	return func(name string) rt.Callee {
		q, l := resolve(byName, name)
		switch {
		case q != nil:
			return func(r *rt.Run, text string, nested bool) []chroma.Token {
				if !nested {
					text = lf(text)
				}
				return side(q).Tokens(r, text, nested)
			}
		case l != nil:
			return func(_ *rt.Run, text string, nested bool) []chroma.Token {
				return chromaTokens(l, text, nested)
			}
		}
		return nil
	}
}

// lexerFinder is finder for the calls that end in a lexer of reglex's.
func lexerFinder(byName map[string]*pair, side func(*pair) *rt.Lexer) func(string) *rt.Lexer {
	return func(name string) *rt.Lexer {
		if q, _ := resolve(byName, name); q != nil {
			return side(q)
		}
		return nil
	}
}

// resolve gives the pair of the lexer chroma's registry gives for name,
// when it is read from an XML file, else chroma's lexer, or neither. A
// lexer chroma writes in Go has a type of its lexers package, eg Plan 9
// rc, which also has an XML file.
func resolve(byName map[string]*pair, name string) (*pair, chroma.Lexer) {
	l := lexers.GlobalLexerRegistry.Get(name)
	if l == nil {
		return nil, nil
	}
	core := reflect.TypeFor[chroma.RegexLexer]().PkgPath()
	if q := byName[l.Config().Name]; q != nil && reflect.TypeOf(l).Elem().PkgPath() == core {
		return q, nil
	}
	return nil, l
}

// chromaTokens lexes text with chroma's lexer l, as a call does.
func chromaTokens(l chroma.Lexer, text string, nested bool) []chroma.Token {
	var o []chroma.TokeniseOption
	if nested {
		o = append(o, func(o *chroma.TokeniseOptions) {
			o.State, o.Nested, o.EnsureLF = "root", true, false
		})
	}
	it, err := l.Tokenise(text, o...)
	if err != nil {
		panic(err)
	}
	var out []chroma.Token
	for t := range it {
		if t.Type != chroma.Ignore {
			out = append(out, t)
		}
	}
	return out
}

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

// trouble is a lexing that has no tokens to compare.
type trouble string

func mineOf(l tokenizer, text string, limit int) (toks []chroma.Token, r rt.Run, t trouble) {
	r.Limit = limit
	defer func() {
		if e := recover(); e != nil {
			var ok bool
			tr, ok := e.(rt.Trouble)
			if !ok {
				panic(e)
			}
			t = trouble(tr)
		}
	}()
	toks = merge(l.Tokens(&r, lf(text), false))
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
		it, err := l.Tokenise(text)
		if err != nil {
			r.t = trouble(err.Error())
			return
		}
		r.toks = merge(slices.Collect(it))
	}()
	select {
	case r := <-c:
		return r.toks, r.t
	case <-time.After(150 * time.Second):
		return nil, "endless or over 150 s"
	}
}

// verdict compares both lexers on text: same, differs, both panic, or
// left out. A text is left out where chroma gives up after its 2 s per
// match: as slow if a match of mine ran out of steps too, else as
// "chroma gives up". Where only mine runs out, it runs again without a
// bound, and verdict gives those matches too.
func verdict(p *pair, text string) (string, string, []rt.Slow) {
	mine, r, t := mineOf(p.tok(), text, 0)
	ref, rerr := refOf(p.ref, text)
	if strings.Contains(string(rerr), "match timeout") {
		if len(r.Slow) > 0 {
			return "slow", "", r.Slow
		}
		return "chroma gives up", "", nil
	}
	if len(r.Slow) > 0 {
		mine, _, t = mineOf(p.tok(), text, math.MaxInt)
	}
	if t != "" || rerr != "" {
		if t != "" && rerr != "" {
			return "both panic", "", r.Slow
		}
		return "differs", fmt.Sprintf("mine %q, chroma %q", t, rerr), r.Slow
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
			return "differs", fmt.Sprintf("mine%s\n      chroma%s", tail(mine), tail(ref)), r.Slow
		}
	}
	return "same", "", r.Slow
}

func each[T any](items []T, f func(T)) {
	var wg sync.WaitGroup
	c := make(chan T)
	for range runtime.GOMAXPROCS(0) {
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
	bytes, again := 0, 0
	bad := map[string][]string{}
	var leftOut []string
	slowRules := map[string]int{}
	each(jobs, func(j job) {
		v, detail, sl := verdict(j.p, j.s.text)
		mu.Lock()
		defer mu.Unlock()
		counts[v]++
		bytes += len(j.s.text)
		if len(sl) > 0 && v != "slow" {
			again++
		}
		switch v {
		case "same":
		case "differs":
			name := j.s.file
			if kept := keepText(t, j.p.file, j.s.text); kept != "" {
				name += ", kept as " + kept
			}
			bad[j.p.file] = append(bad[j.p.file], name+"\n      "+detail)
		default:
			leftOut = append(leftOut, fmt.Sprintf("%s on %s: %s", j.p.file, j.s.file, v))
		}
		for _, s := range sl {
			slowRules[fmt.Sprintf("%s, state %s, on %s: %s", s.Lexer, s.State, j.s.file, s.Pattern)]++
		}
	})
	t.Logf("%d comparisons, %d bytes: %v", len(jobs), bytes, counts)
	record(t, "comparisons", len(jobs))
	record(t, "bytes", bytes)
	record(t, "differ", counts["differs"])
	record(t, "left_out", len(leftOut))
	record(t, "lexed_again_without_a_bound", again)
	slices.Sort(leftOut)
	for i, s := range leftOut {
		record(t, fmt.Sprintf("left_out.%d", i), s)
	}
	for f, b := range bad {
		slices.Sort(b)
		t.Errorf("%s differs on %d, eg %s", f, len(b), b[0])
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
							mineOf(p.tok(), x, 0)
						} else {
							refOf(p.ref, x)
						}
					}
				}
			}
		})
	}
}

// TestLongLiterals compares a literal of 4 MB with chroma's, with the bound
// on steps that a caller gets. The other checks lex again without a bound
// where only a match of mine runs out of steps, so they do not see it. A
// literal is left out when chroma gives up on it three times by its clock,
// as it may under load.
func TestLongLiterals(t *testing.T) {
	pairs, _ := load()
	text := strings.Repeat("local data 0123456789 abcdef, the text of a long literal\n", 70_000)
	leftOut := 0
	for _, c := range []struct{ file, before, after string }{
		{"bash", "cat <<EOF\n", "EOF\nls\n"},
		{"c++", "auto s = R\"x(\n", ")x\";\nint y;\n"},
	} {
		for _, p := range pairs {
			if p.file != c.file {
				continue
			}
			mine, r, trouble := mineOf(p.tok(), c.before+text+c.after, 0)
			if len(r.Slow) > 0 || trouble != "" {
				t.Errorf("%s: %d matches ran out of steps, trouble %.300q", c.file, len(r.Slow), trouble)
			}
			ref, rerr := refOf(p.ref, c.before+text+c.after)
			for i := 1; i < 3 && strings.Contains(string(rerr), "match timeout"); i++ {
				ref, rerr = refOf(p.ref, c.before+text+c.after)
			}
			if strings.Contains(string(rerr), "match timeout") {
				t.Logf("%s is left out: chroma gives up", c.file)
				leftOut++
				continue
			}
			if rerr != "" {
				t.Errorf("%s: chroma's trouble %.300q", c.file, rerr)
			}
			if !slices.Equal(mine, ref) {
				t.Errorf("%s: %d tokens, chroma %d", c.file, len(mine), len(ref))
			}
		}
	}
	record(t, "left_out", leftOut)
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
	record(t, "languages", len(pairs))
	record(t, "languages_without_a_sample", len(none))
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
	record(t, "rules", len(seen))
	record(t, "instructions", total)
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

// Every rule at every position, with the groups it captures: far more of
// each regular expression than a lexing reaches.
func TestRules(t *testing.T) {
	pairs, _ := load()
	var mu sync.Mutex
	matches, rules, slowMine, slowRef := 0, 0, 0, 0
	bad := map[string]string{}
	each(pairs, func(p *pair) {
		runes := []rune(lf(strings.Join(p.texts, "\n")))
		runes = append(runes[:min(len(runes), 1500):min(len(runes), 1500)], []rune(odd)...)
		text := string(runes)
		seen := map[string]bool{}
		m := &rt.M{Text: text}
		for state, rs := range p.mine.states {
			for i, ru := range rs {
				match := p.states()[state][i]
				if seen[ru.pattern] {
					continue
				}
				seen[ru.pattern] = true
				// Compiled as chroma does, with no bound on its stack.
				re := regexp2.MustCompile(ru.pattern, regexp2.OptionMaxBacktrackingStackSize(-1))
				re.MatchTimeout = 250 * time.Millisecond
				kept := captured(ru.prog)
				sm, sr, problem := 0, 0, ""
				for i, pos := range starts(text) {
					m.Reset(match.Regs, pos)
					var regs []int
					if match.Match(m, pos) {
						regs = m.Regs[:2*match.Groups]
					}
					if m.Slow() {
						sm++
						break
					}
					got := "none"
					if regs != nil {
						got = ""
						for i := 0; i < len(regs); i += 2 {
							if !kept[i/2] {
								continue
							}
							if regs[i] >= 0 {
								got += fmt.Sprintf("%q ", text[regs[i]:regs[i+1]])
							} else {
								got += `"" `
							}
						}
					}
					want := "none"
					mt, err := re.FindRunesMatchStartingAt(runes, i)
					if err != nil {
						sr++
						break
					}
					if mt != nil && mt.RuneIndex == i {
						want = ""
						for i, g := range mt.Groups() {
							if kept[i] {
								want += fmt.Sprintf("%q ", g.String())
							}
						}
					}
					if got != want && problem == "" {
						problem = fmt.Sprintf("%s: %.200s\n    at %.40q: got %.200s, want %.200s", state, ru.pattern, text[pos:], got, want)
					}
				}
				mu.Lock()
				rules++
				matches += len(runes)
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
	record(t, "rules", rules)
	record(t, "comparisons", matches)
	record(t, "differ", len(bad))
	record(t, "rules_out_of_steps", slowMine)
	record(t, "rules_out_of_time_in_chroma", slowRef)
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

// captured gives, for each group of p, whether p captures it.
func captured(p *prog) []bool {
	out := make([]bool, p.groups)
	out[0] = true
	for _, in := range p.code {
		if in.op == opCap {
			out[in.x] = true
		}
	}
	return out
}

// starts gives the byte offset of each character of text, in order.
func starts(text string) []int {
	out := make([]int, 0, len(text))
	for pos := range text {
		out = append(out, pos)
	}
	return out
}
