package main

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"maps"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
	"github.com/unixfile/reglex/rt"
)

// The texts here are made from the automata, so that together they take
// each transition, where TestGenerated's are drawn at random from the
// rules. A text starts in a state of the lexer, not only in root, so that
// the states deep in a language are as near as the first.

// edgeAuto is an automaton of a state with the transitions taken so far.
// A transition is a state that reads on and a class of characters, the end
// of the text among them.
type edgeAuto struct {
	d       *rt.DFA
	classes int     // with the end of the text, the last
	next    [][]int // by state and class; nil for a state that settles
	taken   [][]bool
	aimed   [][]uint8 // the texts made for each transition
	total   int
	done    int
	chars   [][]rune // some characters of each class
	toWin   []int    // the class that leads to a match soonest, or -1
	winDist []int
}

const unreached = 1 << 30

func newEdgeAuto(d *rt.DFA) *edgeAuto {
	a := &edgeAuto{d: d, classes: int(d.End) + 1}
	n := len(d.Win)
	a.next, a.taken, a.aimed = make([][]int, n), make([][]bool, n), make([][]uint8, n)
	for s := range n {
		if d.Win[s] != -2 {
			continue
		}
		a.next[s], a.taken[s], a.aimed[s] = make([]int, a.classes), make([]bool, a.classes), make([]uint8, a.classes)
		for c := range a.classes {
			a.next[s][c] = d.Step(s, uint16(c))
		}
		a.total += a.classes
	}
	a.chars = make([][]rune, a.classes)
	add := func(c uint16, r rune) {
		if r < 0xD800 || r > 0xDFFF {
			a.chars[c] = append(a.chars[c], r)
		}
	}
	// Printable characters first.
	for i := range 128 {
		r := rune((i + ' ') % 128)
		add(d.ASCII[r], r)
	}
	for i, c := range d.RangeClass {
		lo, hi := d.Ranges[2*i], d.Ranges[2*i+1]
		add(c, lo)
		if hi > lo {
			add(c, hi)
		}
		if hi > lo+1 {
			add(c, lo+(hi-lo)/2)
		}
	}
	// The way to a match from each state, backwards from those that settle.
	a.toWin, a.winDist = make([]int, n), make([]int, n)
	for s, w := range d.Win {
		a.toWin[s], a.winDist[s] = -1, unreached
		if w >= 0 {
			a.winDist[s] = 0
		}
	}
	for changed := true; changed; {
		changed = false
		for s := n - 1; s >= 0; s-- {
			for c, to := range a.next[s] {
				if a.winDist[to]+1 < a.winDist[s] && (c == a.classes-1 || len(a.chars[c]) > 0) {
					a.winDist[s], a.toWin[s], changed = a.winDist[to]+1, c, true
				}
			}
		}
	}
	return a
}

func (a *edgeAuto) classOf(r rune) int {
	if r < 128 {
		return int(a.d.ASCII[r])
	}
	c, _ := a.d.ClassSlow(string(r), 0)
	return int(c)
}

// startAt gives the state a begins in at pos.
func (a *edgeAuto) startAt(t string, pos int) int {
	if pos == 0 {
		return int(a.d.Start[len(a.d.Start)-1])
	}
	r, _ := utf8.DecodeLastRuneInString(t[:pos])
	return int(a.d.Start[a.classOf(r)])
}

// walk marks the transitions a takes from pos and gives how many are new.
func (a *edgeAuto) walk(t string, pos int) int {
	fresh := 0
	for s := a.startAt(t, pos); a.next[s] != nil; {
		c, n := a.classes-1, 0
		if pos < len(t) {
			var r rune
			r, n = utf8.DecodeRuneInString(t[pos:])
			c = a.classOf(r)
		}
		if !a.taken[s][c] {
			a.taken[s][c] = true
			a.done++
			fresh++
		}
		if c == a.classes-1 {
			break
		}
		s, pos = a.next[s][c], pos+n
	}
	return fresh
}

// edgeLexer is a language with the automata of its states.
type edgeLexer struct {
	p     *pair
	autos map[string][]*edgeAuto
	names []string
	m     *rt.M
	// progs are the rules' programs, which note the ways their instructions
	// go.
	progs map[*rule]*prog
	// after holds the pairs of rules that matched one after the other,
	// where pairs is set.
	after map[[2]*rule]bool
	pairs bool
}

// newEdgeLexer builds both automata of each state: the one the
// instructions run and the one the generated code follows groups with.
// States with the same rules share theirs, as the generated code does.
func newEdgeLexer(p *pair) *edgeLexer {
	l := &edgeLexer{p: p, autos: map[string][]*edgeAuto{}, m: &rt.M{Limit: 200_000}, progs: map[*rule]*prog{}, after: map[[2]*rule]bool{}}
	shared := map[string][]*edgeAuto{}
	for state, rules := range p.mine.states {
		l.names = append(l.names, state)
		key := ""
		for _, ru := range rules {
			key += fmt.Sprintf("%p,", ru)
			if l.progs[ru] == nil {
				c := *ru.prog
				c.ways = make([][2]bool, len(c.code))
				l.progs[ru] = &c
			}
		}
		as, ok := shared[key]
		if !ok && len(rules) > 0 {
			seen := map[*rt.DFA]bool{nil: true}
			big, _ := automatonWithGroups(rules, maxStates)
			small, _ := automatonWithGroups(rules, cCodeStates)
			for _, d := range []*rt.DFA{big, small, automatonOf(rules)} {
				if seen[d] || slices.ContainsFunc(as, func(a *edgeAuto) bool { return sameDFA(a.d, d) }) {
					continue
				}
				seen[d] = true
				as = append(as, newEdgeAuto(d))
			}
			shared[key] = as
		}
		l.autos[state] = as
	}
	slices.Sort(l.names)
	return l
}

func sameDFA(a, b *rt.DFA) bool {
	return a.End == b.End && slices.Equal(a.Win, b.Win) && slices.Equal(a.Named, b.Named) && slices.Equal(a.Flags, b.Flags) &&
		slices.Equal(a.Start, b.Start) && slices.Equal(a.Dense, b.Dense) && slices.Equal(a.Tmpl, b.Tmpl) && slices.Equal(a.Keys, b.Keys) && slices.Equal(a.Next, b.Next)
}

// trace lexes t from state as chroma's loop does and marks the
// transitions. It gives the number of new ones, the state it ends in, and
// whether the last match ended there with the stack not empty.
func (l *edgeLexer) trace(t, state string) (fresh int, end string) {
	return l.traceDepth(t, state, 0)
}

func (l *edgeLexer) traceDepth(t, first string, depth int) (fresh int, end string) {
	stack := []string{first}
	m := l.m
	if depth > 0 {
		m = &rt.M{Limit: l.m.Limit}
	}
	// Another text starts with nothing noted, as in the loop of rt.
	*m = rt.M{Text: t, Limit: m.Limit, Regs: m.Regs[:0], Stack: m.Stack[:0]}
	last, stuck := -1, 0
	var before *rule
	for pos := 0; pos < len(t) && len(stack) > 0; {
		_, size := utf8.DecodeRuneInString(t[pos:])
		if pos != last {
			last, stuck = pos, 0
		} else if stuck++; stuck >= 20 {
			pos, stuck = pos+size, 0
			continue
		}
		state := stack[len(stack)-1]
		rules := l.p.mine.states[state]
		w := 0
		as := l.autos[state]
		for _, a := range as {
			fresh += a.walk(t, pos)
		}
		if len(as) > 0 {
			if w = as[len(as)-1].d.Run(t, pos); w < 0 {
				w = len(rules)
			}
		}
		var ru *rule
		for ; w < len(rules); w++ {
			c := l.progs[rules[w]]
			m.Reset(c.regs, pos)
			ways := c.newWays
			ok := c.match(m, pos)
			fresh += c.newWays - ways
			if ok {
				ru = rules[w]
				break
			}
		}
		if k := [2]*rule{before, ru}; l.pairs && !l.after[k] {
			l.after[k] = true
			fresh++
		}
		before = ru
		if ru == nil {
			if t[pos] == '\n' && state != first {
				stack = append(stack[:0], first)
				continue
			}
			pos += size
			continue
		}
		if ru.emit != nil && depth < 4 {
			regs := slices.Clone(m.Regs)
			es := []*emitter{ru.emit}
			at := 0
			if ru.emit.readsGroups() {
				es, at = ru.emit.kids, 1
			}
			for i, e := range es {
				from, to := regs[2*(i+at)], regs[2*(i+at)+1]
				if e != nil && e.kind == "usingself" && from >= 0 && from < to {
					f, _ := l.traceDepth(t[from:to], e.name, depth+1)
					fresh += f
				}
			}
			m.Regs = append(m.Regs[:0], regs...)
		}
		to, depthWas := m.Regs[1], len(stack)
		for _, mv := range ru.moves {
			switch {
			case mv.pop > 0:
				stack = stack[:len(stack)-min(mv.pop, len(stack))]
			case mv.check:
			case mv.state == "":
				stack = append(stack, state)
			default:
				stack = append(stack, mv.state)
			}
		}
		if to == pos && len(stack) == depthWas && len(stack) > 0 && stack[len(stack)-1] == state {
			to += size
		}
		pos = to
	}
	if len(stack) == 0 {
		return fresh, ""
	}
	return fresh, stack[len(stack)-1]
}

// ways gives how many ways the instructions of l's rules can go, held or
// failed, and how many a text has gone. An instruction that always holds,
// eg a jump, has one.
func (l *edgeLexer) ways() (total, done int) {
	for _, c := range l.progs {
		done += c.newWays
		for _, pc := range reachWays(c) {
			switch c.code[pc].op {
			case opChar, opMoved, opLook, opCut, opSame, opAt:
				total += 2
			default:
				total++
			}
		}
	}
	return total, done
}

// reachWays lists the instructions of p, with the bodies of looks.
func reachWays(p *prog) []int {
	seen := map[int]bool{}
	todo := []int{0}
	for len(todo) > 0 {
		pc := todo[0]
		todo = todo[1:]
		for _, k := range reachFrom(p, pc) {
			if !seen[k] {
				seen[k] = true
				if p.code[k].op == opLook {
					todo = append(todo, p.code[k].x)
				}
			}
		}
	}
	return slices.Collect(maps.Keys(seen))
}

// makeWays gives texts, drawn at random from the rules of each state, that
// take a rule's instructions a way no text before went. It finds what the
// automata do not follow, eg looks and backreferences.
func (l *edgeLexer) makeWays(rnd *rand.Rand, tries int) []edgeText {
	var out []edgeText
	done := map[*rule]bool{}
	for _, state := range l.names {
		for _, ru := range l.p.mine.states[state] {
			if done[ru] {
				continue
			}
			done[ru] = true
			for range tries {
				t := []rune(generate(ru.prog, rnd))
				switch n := len(t); rnd.IntN(4) {
				case 0:
					if n > 0 {
						t[rnd.IntN(n)] = rune(' ' + rnd.IntN(95))
					}
				case 1:
					t = t[:rnd.IntN(n+1)]
				case 2:
					t = append(t, []rune(generate(ru.prog, rnd))...)
				}
				if fresh, _ := l.trace(string(t), state); fresh > 0 {
					out = append(out, edgeText{state, string(t)})
				}
			}
		}
	}
	return out
}

// count gives the transitions of l's automata and those taken.
func (l *edgeLexer) count() (total, done int) {
	seen := map[*edgeAuto]bool{}
	for _, as := range l.autos {
		for _, a := range as {
			if !seen[a] {
				seen[a] = true
				total, done = total+a.total, done+a.done
			}
		}
	}
	return total, done
}

// edgeText is a text and the state its lexing starts in.
type edgeText struct{ state, text string }

// lead is a text that leaves the lexer in a state, to start an automaton
// with a character before it.
type lead struct {
	edgeText
}

// leads finds, for each state, texts that end in it, by their last
// character.
func (l *edgeLexer) leads(rnd *rand.Rand) map[string]map[rune]lead {
	out := map[string]map[rune]lead{}
	try := func(state, t string) {
		if t == "" || len(t) > 60 {
			return
		}
		_, end := l.trace(t, state)
		if end == "" {
			return
		}
		if out[end] == nil {
			out[end] = map[rune]lead{}
		}
		r, _ := utf8.DecodeLastRuneInString(t)
		if old, ok := out[end][r]; !ok || len(old.text) > len(t) {
			out[end][r] = lead{edgeText{state, t}}
		}
	}
	for _, state := range l.names {
		for r := range rune(128) {
			try(state, string(r))
		}
		for _, r := range rare {
			try(state, string(r))
		}
		for _, ru := range l.p.mine.states[state] {
			for range 12 {
				t := generate(ru.prog, rnd)
				try(state, t)
				try(state, t+string(rune(' '+rnd.IntN(95))))
			}
		}
	}
	return out
}

// edgeAims is how many texts make makes for a transition. A wrong
// transition shows only where what follows tells the state it leads to from
// the right one, so the first text goes on to a match and the next at
// random.
const edgeAims = 2

// make gives edgeAims texts for each transition, as far as it finds any.
// Each round goes other ways to them, with other characters.
func (l *edgeLexer) make(rnd *rand.Rand, rounds int) []edgeText {
	var out []edgeText
	leads := l.leads(rnd)
	for round := range rounds {
		seen := map[*edgeAuto]bool{}
		for _, state := range l.names {
			for _, a := range l.autos[state] {
				if !seen[a] || round > 1 {
					seen[a] = true
					out = l.makeAuto(out, rnd, state, a, leads[state], round)
				}
			}
		}
	}
	return out
}

// makeAuto is make for one automaton of state, once.
func (l *edgeLexer) makeAuto(out []edgeText, rnd *rand.Rand, state string, a *edgeAuto, leads map[rune]lead, round int) []edgeText {
	n := len(a.next)
	pick := func(c int) string {
		cs := a.chars[c]
		if round == 0 {
			return string(cs[0])
		}
		return string(cs[rnd.IntN(len(cs))])
	}
	// The text to each state, by breadth from the starts a lead gives.
	from := make([]*lead, n)
	path := make([]string, n)
	var queue []int
	begin := func(s int, ld lead) {
		if from[s] == nil {
			from[s] = &ld
			queue = append(queue, s)
		}
	}
	bare := int(a.d.Start[len(a.d.Start)-1])
	if round%2 == 0 {
		begin(bare, lead{edgeText{state, ""}})
	}
	var rs []rune
	for r := range leads {
		rs = append(rs, r)
	}
	slices.Sort(rs)
	if round > 0 {
		rnd.Shuffle(len(rs), func(i, j int) { rs[i], rs[j] = rs[j], rs[i] })
	}
	for _, r := range rs {
		begin(int(a.d.Start[a.classOf(r)]), leads[r])
	}
	begin(bare, lead{edgeText{state, ""}})
	order := make([]int, a.classes-1)
	for i := range order {
		order[i] = i
	}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if a.next[s] == nil {
			continue
		}
		if round > 0 {
			rnd.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		}
		for _, c := range order {
			to := a.next[s][c]
			if from[to] == nil && len(a.chars[c]) > 0 {
				from[to], path[to] = from[s], path[s]+pick(c)
				queue = append(queue, to)
			}
		}
	}
	for s := range n {
		if from[s] == nil {
			continue
		}
		for c, aimed := range a.aimed[s] {
			if aimed >= edgeAims || int(aimed) > round || c < a.classes-1 && len(a.chars[c]) == 0 {
				continue
			}
			t := from[s].text + path[s]
			if c < a.classes-1 {
				t += pick(c)
				if at := a.next[s][c]; aimed == 0 {
					for ; a.next[at] != nil && a.toWin[at] >= 0 && a.toWin[at] < a.classes-1; at = a.next[at][a.toWin[at]] {
						t += pick(a.toWin[at])
					}
				} else {
					for range 1 + rnd.IntN(8) {
						if k := rnd.IntN(a.classes - 1); len(a.chars[k]) > 0 {
							t += pick(k)
						}
					}
				}
			}
			if t == "" {
				continue
			}
			if l.trace(t, from[s].state); a.taken[s][c] {
				a.aimed[s][c]++
				out = append(out, edgeText{from[s].state, t})
			}
		}
	}
	return out
}

func edgeRand(p *pair, n uint64) *rand.Rand {
	h := fnv.New64a()
	h.Write([]byte(p.file))
	return rand.New(rand.NewPCG(h.Sum64(), n))
}

var delegateElement = regexp.MustCompile(`<delegate>[^<]*</delegate>`)

// bare gives chroma's lexer for p past any delegate, which can start in
// any state.
func (p *pair) bare() chroma.Lexer {
	if p.mine.delegate == "" {
		return p.ref
	}
	b, err := os.ReadFile(embeddedXML(p.file))
	if err != nil {
		panic(err)
	}
	l := chroma.MustNewXMLLexer(fstest.MapFS{"x.xml": {Data: delegateElement.ReplaceAll(b, nil)}}, "x.xml")
	l.SetRegistry(lexers.GlobalLexerRegistry)
	return l
}

// fromState lexes text from a state, past any delegate.
func fromState(lex func(r *rt.Run) []chroma.Token) (toks []chroma.Token, slow bool, t trouble) {
	var r rt.Run
	defer func() {
		if e := recover(); e != nil {
			tr, ok := e.(rt.Trouble)
			if !ok {
				panic(e)
			}
			t = trouble(tr)
		}
	}()
	toks = merge(lex(&r))
	return toks, len(r.Slow) > 0, ""
}

func chromaFromState(l chroma.Lexer, s edgeText) (toks []chroma.Token, t trouble) {
	defer func() {
		if e := recover(); e != nil {
			t = trouble(fmt.Sprint(e))
		}
	}()
	it, err := l.Tokenise(s.text, func(o *chroma.TokeniseOptions) { o.State, o.Nested, o.EnsureLF = s.state, true, false })
	if err != nil {
		return nil, trouble(err.Error())
	}
	var all []chroma.Token
	for k := range it {
		if k.Type != chroma.Ignore {
			all = append(all, k)
		}
	}
	return merge(all), ""
}

// stateLexer lexes from a state past any delegate, which the C lexers do.
type stateLexer interface {
	Lex(r *rt.Run, text, first string, nested bool) []chroma.Token
}

func (p *pair) stateLexer() stateLexer {
	if p.nat != nil {
		return p.nat.(stateLexer)
	}
	return p.lexer()
}

// edgeVerdict compares a side of p with chroma's lexer ref on s.
func edgeVerdict(side stateLexer, ref chroma.Lexer, s edgeText) (string, string) {
	want, rerr := chromaFromState(ref, s)
	got, slow, t := fromState(func(r *rt.Run) []chroma.Token { return side.Lex(r, s.text, s.state, true) })
	switch {
	case strings.Contains(string(rerr), "match timeout") || slow:
		return "left out", ""
	case t != "" && rerr != "":
		return "both panic", ""
	case t != "" || rerr != "":
		return "differs", fmt.Sprintf("state %s, text %.200q: mine %q, chroma %q", s.state, s.text, t, rerr)
	case !slices.Equal(got, want):
		return "differs", fmt.Sprintf("state %s, text %.200q\n      mine %.300v\n      chroma %.300v", s.state, s.text, got, want)
	}
	return "same", ""
}

// TestEdges compares each language with chroma on texts that take the
// transitions of its automata, from each of its states. It runs with
// REGLEX_EDGES set, since it takes minutes on many threads.
func TestEdges(t *testing.T) {
	if os.Getenv("REGLEX_EDGES") == "" {
		t.Skip("REGLEX_EDGES is not set")
	}
	pairs, _ := load()
	type row struct {
		file         string
		total, done  int
		ways, gone   int
		texts, bytes int
	}
	var mu sync.Mutex
	var rows []row
	counts := map[string]int{}
	each(pairs, func(p *pair) {
		l := newEdgeLexer(p)
		texts := l.make(edgeRand(p, 2), 6)
		texts = append(texts, l.makeWays(edgeRand(p, 3), 200)...)
		r := row{file: p.file, texts: len(texts)}
		r.total, r.done = l.count()
		r.ways, r.gone = l.ways()
		ref, side := p.bare(), p.stateLexer()
		got := map[string]int{}
		var bad []string
		for _, s := range texts {
			r.bytes += len(s.text)
			v, detail := edgeVerdict(side, ref, s)
			got[v]++
			if v == "differs" {
				keepText(t, p.file, s.state+"\n"+s.text)
				bad = append(bad, detail)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		rows = append(rows, r)
		for v, n := range got {
			counts[v] += n
		}
		if len(bad) > 0 {
			t.Errorf("%s differs on %d, eg %s", p.file, len(bad), bad[0])
		}
	})
	var all row
	for _, r := range rows {
		all.total, all.done, all.ways, all.gone = all.total+r.total, all.done+r.done, all.ways+r.ways, all.gone+r.gone
		all.texts, all.bytes = all.texts+r.texts, all.bytes+r.bytes
	}
	slices.SortFunc(rows, func(a, b row) int { return cmp.Compare(b.total-b.done, a.total-a.done) })
	for _, r := range rows[:min(25, len(rows))] {
		t.Logf("%-24s %9d transitions, %9d taken, %7d texts", r.file, r.total, r.done, r.texts)
	}
	t.Logf("%d transitions, %d taken; %d ways of instructions, %d gone; %d texts, %d bytes: %v", all.total, all.done, all.ways, all.gone, all.texts, all.bytes, counts)
	record(t, "transitions", all.total)
	record(t, "taken", all.done)
	record(t, "ways", all.ways)
	record(t, "ways_gone", all.gone)
	record(t, "comparisons", all.texts)
	record(t, "bytes", all.bytes)
	record(t, "differ", counts["differs"])
	record(t, "left_out", counts["left out"])
}
