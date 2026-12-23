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

// rule gives a rule that matches in node: at the first match on a text it
// asks for those at every position.
func (s *jsSide) rule(state string, i int, ru *rule) *rt.Rule {
	var mu sync.Mutex
	var text string
	var limit int
	var all map[int]json.RawMessage
	var bytesAt []int // where in bytes each UTF-16 position is
	return &rt.Rule{Pattern: ru.pattern, Regs: ru.prog.regs, Groups: ru.prog.groups, Match: func(m *rt.M, pos int) bool {
		mu.Lock()
		defer mu.Unlock()
		if all == nil || text != m.Text || limit != m.Limit {
			text, limit = m.Text, m.Limit
			bytesAt = nil
			var at, from []int
			for b, r := range text {
				at, from = append(at, len(bytesAt)), append(from, b)
				bytesAt = append(bytesAt, b)
				if r > 0xffff {
					bytesAt = append(bytesAt, b)
				}
			}
			at, from = append(at, len(bytesAt)), append(from, len(text))
			bytesAt = append(bytesAt, len(text))
			a := jsAsk(s.byName, map[string]any{"op": "rule", "lexer": s.p.mine.name, "state": state, "rule": i, "text": text, "at": at, "steps": limit})
			if a.Trouble != "" {
				panic(a.Stack)
			}
			all = map[int]json.RawMessage{}
			for k, raw := range a.All {
				all[from[k]] = raw
			}
		}
		raw := all[pos]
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
				v = bytesAt[v]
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
