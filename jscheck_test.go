//go:build node

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// With the tag node, every check runs on the lexers written as JavaScript,
// which node runs from the directory REGLEX_JS names, or else from jslexers.
func init() { cSideOf = useJS }

func jsDir() string {
	if d := os.Getenv("REGLEX_JS"); d != "" {
		return d
	}
	return "jslexers"
}

// jsNodes are the node processes, each for one lexing at a time.
var jsNodes = sync.OnceValue(func() chan *jsNode {
	n := runtime.GOMAXPROCS(0)
	c := make(chan *jsNode, n)
	for range n {
		c <- startNode()
	}
	return c
})

type jsNode struct {
	in  *bufio.Writer
	out *bufio.Reader
}

func startNode() *jsNode {
	cmd := exec.Command("node", "testdata/js/serve.mjs", jsDir())
	cmd.Stderr = os.Stderr
	in, err1 := cmd.StdinPipe()
	out, err2 := cmd.StdoutPipe()
	if err1 != nil || err2 != nil {
		panic("no pipe to node")
	}
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	return &jsNode{bufio.NewWriterSize(in, 1<<16), bufio.NewReaderSize(out, 1<<16)}
}

type jsToken [2]any

type jsAnswer struct {
	Find, Host *string
	Text       string
	Nested     bool
	Tokens     []json.RawMessage
	Slow       []struct {
		Lexer       string
		State, Rule int
	}
	Trouble, Stack string
	All            []json.RawMessage
	MS             float64
	N              int
}

func (n *jsNode) send(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	n.in.Write(append(b, '\n'))
	if err := n.in.Flush(); err != nil {
		panic(fmt.Sprintf("node: %v", err))
	}
}

func (n *jsNode) read() jsAnswer {
	line, err := n.out.ReadBytes('\n')
	if err != nil {
		panic(fmt.Sprintf("node: %v", err))
	}
	var a jsAnswer
	if err := json.Unmarshal(line, &a); err != nil {
		panic(fmt.Sprintf("node gives %.200q: %v", line, err))
	}
	return a
}

// jsAsk sends a request to a node, answers its calls, and gives its answer.
func jsAsk(byName map[string]*pair, q map[string]any) jsAnswer {
	nodes := jsNodes()
	n := <-nodes
	defer func() { nodes <- n }()
	n.send(q)
	for {
		a := n.read()
		switch {
		case a.Find != nil:
			p, l := resolve(byName, *a.Find)
			r := map[string]any{"host": l != nil}
			if p != nil {
				r["lexer"] = p.mine.name
			}
			n.send(r)
		case a.Host != nil:
			_, l := resolve(byName, *a.Host)
			r := map[string]any{}
			func() {
				defer func() {
					if e := recover(); e != nil {
						r["panic"] = fmt.Sprint(e)
					}
				}()
				var toks []jsToken
				for _, t := range chromaTokens(l, a.Text, a.Nested) {
					toks = append(toks, jsToken{int(t.Type), t.Value})
				}
				r["tokens"] = toks
			}()
			n.send(r)
		default:
			return a
		}
	}
}

// jsSide is a JavaScript lexer as the checks run it.
type jsSide struct {
	p      *pair
	byName map[string]*pair
}

func useJS(p *pair, byName map[string]*pair) {
	s := &jsSide{p, byName}
	p.nat, p.natStates = s, map[string][]*rt.Rule{}
	for state, rules := range p.mine.states {
		p.natStates[state] = []*rt.Rule{}
		for i, ru := range rules {
			p.natStates[state] = append(p.natStates[state], s.rule(state, i, ru))
		}
	}
}

func (s *jsSide) Tokens(r *rt.Run, text string, nested bool) []chroma.Token {
	return s.ask(r, map[string]any{"text": text, "nested": nested})
}

func (s *jsSide) Lex(r *rt.Run, text, first string, nested bool) []chroma.Token {
	return s.ask(r, map[string]any{"text": text, "nested": nested, "state": first})
}

func (s *jsSide) ask(r *rt.Run, q map[string]any) []chroma.Token {
	q["lexer"] = s.p.mine.name
	if r.Limit > 0 {
		q["steps"] = min(r.Limit, math.MaxInt32*1000)
	}
	a := jsAsk(s.byName, q)
	for _, w := range a.Slow {
		r.Slow = append(r.Slow, rt.Slow{Lexer: w.Lexer, State: fmt.Sprint(w.State), Pattern: fmt.Sprint("rule ", w.Rule)})
	}
	if a.Trouble != "" {
		switch a.Trouble {
		case "no such lexer", "unknown state", "pop of an empty stack", "calls too deep":
		default:
			if !strings.HasPrefix(a.Trouble, "host: ") {
				fmt.Fprintf(os.Stderr, "%s: %s\n", s.p.file, a.Stack)
			}
		}
		panic(rt.Trouble(a.Trouble))
	}
	out := make([]chroma.Token, 0, len(a.Tokens))
	for _, raw := range a.Tokens {
		var typ int
		var value string
		if err := json.Unmarshal(raw, &[]any{&typ, &value}); err != nil {
			panic(err)
		}
		out = append(out, chroma.Token{Type: chroma.TokenType(typ), Value: value})
	}
	return out
}

// jsRun holds what a rule matches on a text: at the first position asked
// for, and once another is, at all.
type jsRun struct {
	rule  *rule
	text  string
	limit int
	sync.Mutex
	all   map[int]json.RawMessage
	bytes []int // where in bytes each UTF-16 position is
}

// jsRuns are the last runs asked for. Checks take one rule through a text at
// a time on each thread, so a few for each thread are enough.
var jsRuns struct {
	sync.Mutex
	list []*jsRun
	next int
}

// jsRunOf gives the run of ru on text, a new one if none is kept.
func jsRunOf(ru *rule, text string, limit int) *jsRun {
	jsRuns.Lock()
	defer jsRuns.Unlock()
	for _, r := range jsRuns.list {
		if r.rule == ru && r.limit == limit && r.text == text {
			return r
		}
	}
	r := &jsRun{rule: ru, text: text, limit: limit}
	if len(jsRuns.list) < 4*runtime.GOMAXPROCS(0) {
		jsRuns.list = append(jsRuns.list, r)
	} else {
		jsRuns.list[jsRuns.next] = r
		jsRuns.next = (jsRuns.next + 1) % len(jsRuns.list)
	}
	return r
}

// at gives the match of rule i of state at pos. It asks node for that one
// alone the first time, so that a test can time it, and then for all.
func (r *jsRun) at(s *jsSide, state string, i, pos int) json.RawMessage {
	r.Lock()
	defer r.Unlock()
	if raw, ok := r.all[pos]; ok {
		return raw
	}
	one := r.all == nil
	var at, from, bytes []int
	for b, c := range r.text {
		at, from = append(at, len(bytes)), append(from, b)
		bytes = append(bytes, b)
		if c > 0xffff {
			bytes = append(bytes, b)
		}
	}
	at, from = append(at, len(bytes)), append(from, len(r.text))
	bytes = append(bytes, len(r.text))
	// Set once, since a match that has its answer reads it without the lock.
	if one {
		r.bytes = bytes
	}
	if k, ok := slices.BinarySearch(from, pos); one && ok {
		at, from = at[k:k+1], from[k:k+1]
	}
	a := jsAsk(s.byName, map[string]any{"op": "rule", "lexer": s.p.mine.name, "state": state, "rule": i, "text": r.text, "at": at, "steps": r.limit})
	if a.Trouble != "" {
		panic(a.Stack)
	}
	r.all = map[int]json.RawMessage{}
	for k, raw := range a.All {
		r.all[from[k]] = raw
	}
	return r.all[pos]
}

// rule gives a rule that matches in node.
func (s *jsSide) rule(state string, i int, ru *rule) *rt.Rule {
	return &rt.Rule{Pattern: ru.pattern, Regs: ru.prog.regs, Groups: ru.prog.groups, Match: func(m *rt.M, pos int) bool {
		r := jsRunOf(ru, m.Text, m.Limit)
		raw := r.at(s, state, i, pos)
		if string(raw) == `"slow"` {
			m.SetSlow()
			return false
		}
		var regs []int
		if err := json.Unmarshal(raw, &regs); err != nil {
			panic(err)
		}
		if regs == nil {
			return false
		}
		for k, v := range regs {
			if v >= 0 {
				v = r.bytes[v]
			}
			m.Regs[k] = v
		}
		return true
	}}
}

// TestJSSpans checks the spans of each sample against its tokens, with
// each of the three line ends and with a character of two UTF-16 units
// before it.
func TestJSSpans(t *testing.T) {
	pairs, _ := load()
	byName := map[string]*pair{}
	for _, p := range pairs {
		byName[p.mine.name] = p
	}
	each(pairs, func(p *pair) {
		for i, x := range append(slices.Clone(p.texts), "", "x", "a\nb") {
			x = strings.TrimSuffix(lf(x), "\n")
			for _, end := range []string{"\n", "\r\n", "\r"} {
				for _, before := range []string{"", "😀"} {
					text := before + strings.ReplaceAll(x, "\n", end)
					a := jsAsk(byName, map[string]any{"op": "spans", "lexer": p.mine.name, "text": text})
					if a.Trouble != "" && a.Trouble != "no such lexer" {
						t.Errorf("%s sample %d with %q: %s", p.file, i, end, a.Trouble)
					}
				}
			}
		}
	})
}

// TestJSTime prints how long chroma, the Go VM and the JavaScript take for
// about 1 MB of each language of testdata/bench, with REGLEX_JSTIME set.
func TestJSTime(t *testing.T) {
	if os.Getenv("REGLEX_JSTIME") == "" {
		t.Skip()
	}
	pairs, _ := load()
	byName := map[string]*pair{}
	for _, p := range pairs {
		byName[p.mine.name] = p
	}
	files, _ := filepath.Glob("testdata/bench/*")
	for _, f := range files {
		l := corpusLexer(corpusSource{}, filepath.Base(f))
		b, err := os.ReadFile(f)
		if l == nil || err != nil || !utf8.Valid(b) {
			continue
		}
		p := byName[l.Config().Name]
		if p == nil {
			continue
		}
		text := strings.Repeat(string(b), 1_000_000/len(b)+1)
		a := jsAsk(byName, map[string]any{"op": "time", "lexer": p.mine.name, "text": text, "rounds": 7})
		if a.Trouble != "" {
			t.Errorf("%s: %s", p.file, a.Stack)
			continue
		}
		t.Logf("%-14s %7.1f ms  %6.1f MB/s  %d tokens", p.file, a.MS, float64(len(text))/a.MS/1000, a.N)
	}
}
