package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// lexer is one of chroma's XML files with its rules compiled.
type lexer struct {
	name     string
	ensureNL bool
	states   map[string][]*rule
	// find gives the lexer a call names, as tokens of a nested text.
	find func(name string) callee
}

// callee lexes the text of a group for another lexer.
type callee func(text string, nested bool) []chroma.Token

type rule struct {
	pattern string
	prog    *prog
	moves   []move
	emit    *emitter
	include string
	combine []string
}

// move changes the stack of states: it pushes state, pushes the state the
// rule is in again when state is empty, or drops pop states.
type move struct {
	state string
	pop   int
}

type emitter struct {
	kind  string // token, bygroups, using, usingself or usingbygroup
	typ   chroma.TokenType
	name  string // the lexer of using, the state of usingself
	kids  []*emitter
	lexer int // usingbygroup's groups
	code  int
}

type element struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Text    string     `xml:",chardata"`
	Kids    []element  `xml:",any"`
}

func (e *element) attrs(name string) (out []string) {
	for _, a := range e.Attrs {
		if a.Name.Local == name {
			out = append(out, a.Value)
		}
	}
	return out
}

func (e *element) attr(name string) string {
	if v := e.attrs(name); len(v) > 0 {
		return v[0]
	}
	return ""
}

func (e *element) kid(name string) *element {
	for i := range e.Kids {
		if e.Kids[i].XMLName.Local == name {
			return &e.Kids[i]
		}
	}
	return &element{}
}

func (e *element) flag(name string) bool {
	b, _ := strconv.ParseBool(strings.TrimSpace(e.kid(name).Text))
	return b
}

// readLexer translates one of chroma's XML lexer files.
func readLexer(r io.Reader) (*lexer, error) {
	var root element
	if err := xml.NewDecoder(r).Decode(&root); err != nil {
		return nil, err
	}
	conf := root.kid("config")
	flags := ""
	if !conf.flag("not_multiline") {
		flags += "m"
	}
	if conf.flag("case_insensitive") {
		flags += "i"
	}
	if conf.flag("dot_all") {
		flags += "s"
	}
	if flags != "" {
		flags = "(?" + flags + ")"
	}
	l := &lexer{name: conf.kid("name").Text, ensureNL: conf.flag("ensure_nl")}
	raw := map[string][]*rule{}
	for _, s := range root.kid("rules").Kids {
		state := s.attr("name")
		raw[state] = []*rule{}
		for i := range s.Kids {
			ru, err := readRule(&s.Kids[i])
			if err != nil {
				return nil, fmt.Errorf("%s %d: %w", state, i, err)
			}
			raw[state] = append(raw[state], ru)
		}
	}
	if err := l.expand(raw); err != nil {
		return nil, err
	}
	done := map[*rule]bool{}
	for state, rules := range l.states {
		for i, ru := range rules {
			if done[ru] {
				continue
			}
			done[ru] = true
			ru.pattern = `\G` + flags + "(?:" + ru.pattern + ")"
			p, err := compile(ru.pattern)
			if err != nil {
				return nil, fmt.Errorf("%s %d: %w", state, i, err)
			}
			if e := ru.emit; e != nil && len(e.kids) != p.groups-1 && (e.kind == "bygroups" || e.kind == "usingbygroup") {
				return nil, fmt.Errorf("%s %d: %d groups for %d emitters", state, i, p.groups-1, len(e.kids))
			}
			ru.prog = p
		}
	}
	return l, nil
}

func readRule(e *element) (*rule, error) {
	ru := &rule{pattern: e.attr("pattern")}
	for i := range e.Kids {
		k := &e.Kids[i]
		switch kind := k.XMLName.Local; kind {
		case "include":
			ru.include = k.attr("state")
		case "combined":
			ru.combine = k.attrs("state")
		case "push", "pop", "mutators":
			if err := ru.readMoves(k); err != nil {
				return nil, err
			}
		default:
			em, err := readEmitter(k)
			if err != nil {
				return nil, err
			}
			ru.emit = em
		}
	}
	return ru, nil
}

func (ru *rule) readMoves(e *element) error {
	switch e.XMLName.Local {
	case "push":
		states := e.attrs("state")
		if len(states) == 0 {
			ru.moves = append(ru.moves, move{})
		}
		for _, s := range states {
			if s == "#pop" {
				ru.moves = append(ru.moves, move{pop: 1})
			} else {
				ru.moves = append(ru.moves, move{state: s})
			}
		}
	case "pop":
		// Without a depth chroma pops nothing.
		if e.attr("depth") == "" {
			break
		}
		n, err := strconv.Atoi(e.attr("depth"))
		if err != nil {
			return err
		}
		if n > 0 {
			ru.moves = append(ru.moves, move{pop: n})
		}
	case "mutators":
		for i := range e.Kids {
			if err := ru.readMoves(&e.Kids[i]); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("%s among mutators", e.XMLName.Local)
	}
	return nil
}

func readEmitter(e *element) (*emitter, error) {
	em := &emitter{kind: e.XMLName.Local}
	kids := e.Kids
	var err error
	switch em.kind {
	case "token":
		em.typ, err = chroma.TokenTypeString(e.attr("type"))
		return em, err
	case "using":
		em.name = e.attr("lexer")
		return em, nil
	case "usingself":
		em.name = e.attr("state")
		return em, nil
	case "bygroups":
	case "usingbygroup":
		if em.lexer, err = strconv.Atoi(strings.TrimSpace(e.kid("sublexer_name_group").Text)); err != nil {
			return nil, err
		}
		if em.code, err = strconv.Atoi(strings.TrimSpace(e.kid("code_group").Text)); err != nil {
			return nil, err
		}
		kids = e.kid("emitters").Kids
	default:
		return nil, fmt.Errorf("unknown element %s", em.kind)
	}
	for i := range kids {
		k, err := readEmitter(&kids[i])
		if err != nil {
			return nil, err
		}
		em.kids = append(em.kids, k)
	}
	return em, nil
}

// expand puts the rules of included states in place and makes a state of
// each combination.
func (l *lexer) expand(raw map[string][]*rule) error {
	l.states = map[string][]*rule{}
	var walk func(state string, path []string) ([]*rule, error)
	walk = func(state string, path []string) ([]*rule, error) {
		if out, ok := l.states[state]; ok {
			return out, nil
		}
		rules, ok := raw[state]
		if !ok {
			return nil, fmt.Errorf("no state %q", state)
		}
		if slices.Contains(path, state) {
			return nil, fmt.Errorf("state %q includes itself", state)
		}
		path = append(path, state)
		out := []*rule{}
		for _, ru := range rules {
			switch {
			case ru.include != "":
				in, err := walk(ru.include, path)
				if err != nil {
					return nil, err
				}
				out = append(out, in...)
				continue
			case ru.combine != nil:
				name := "__combined_" + strings.Join(ru.combine, "__")
				ru.moves = []move{{state: name}}
				if _, ok := raw[name]; !ok {
					raw[name] = []*rule{}
					for _, s := range ru.combine {
						raw[name] = append(raw[name], &rule{include: s})
					}
				}
			}
			out = append(out, ru)
		}
		l.states[state] = out
		return out, nil
	}
	for len(l.states) < len(raw) {
		for state := range raw {
			if _, err := walk(state, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// trouble is a lexing that has no tokens to compare.
type trouble string

const maxIdle = 10_000

// slow is a match that ran out of steps.
type slow struct {
	lexer, state, pattern string
	text                  string
	pos                   int
}

// run holds what the nested lexers of one text share.
type run struct {
	slow []slow
	idle slow // the rule an endless loop is in
}

// lex gives the tokens of text as chroma's loop does. It panics with a
// trouble where chroma panics or never ends.
func (l *lexer) lex(r *run, text, first string, nested bool) (out []chroma.Token) {
	added := !nested && l.ensureNL && !strings.HasSuffix(text, "\n")
	if added {
		text += "\n"
	}
	t := []rune(text)
	end := len(t)
	if added {
		end--
	}
	var m machine
	stack := []string{first}
	pos, idle := 0, 0
	for pos < end && len(stack) > 0 {
		state := stack[len(stack)-1]
		rules, ok := l.states[state]
		if !ok {
			panic(trouble("unknown state"))
		}
		var ru *rule
		var regs []int
		for _, ru = range rules {
			regs = m.match(ru.prog, t, pos)
			if m.over() {
				r.slow = append(r.slow, slow{l.name, state, ru.pattern, text, pos})
			}
			if regs != nil {
				break
			}
		}
		if regs == nil {
			if t[pos] == '\n' && state != first {
				stack = []string{first}
				continue
			}
			out = append(out, chroma.Token{Type: chroma.Error, Value: string(t[pos])})
			pos, idle = pos+1, 0
			continue
		}
		if regs[1] == pos {
			if idle++; idle > maxIdle {
				r.idle = slow{l.name, state, ru.pattern, text, pos}
				panic(trouble("endless loop"))
			}
		} else {
			idle = 0
		}
		pos = regs[1]
		for _, mv := range ru.moves {
			switch {
			case mv.pop > len(stack):
				panic(trouble("pop of an empty stack"))
			case mv.pop > 0:
				stack = stack[:len(stack)-mv.pop]
			case mv.state == "":
				stack = append(stack, state)
			default:
				stack = append(stack, mv.state)
			}
		}
		if ru.emit != nil {
			groups := make([]string, ru.prog.groups)
			for i := range groups {
				if regs[2*i] >= 0 {
					groups[i] = string(t[regs[2*i]:regs[2*i+1]])
				}
			}
			out = l.emit(r, out, ru.emit, groups)
		}
	}
	if pos != len(t) && len(stack) == 0 {
		out = append(out, chroma.Token{Type: chroma.Error, Value: string(t[pos:])})
	}
	return out
}

func (l *lexer) emit(r *run, out []chroma.Token, e *emitter, groups []string) []chroma.Token {
	switch e.kind {
	case "token":
		if e.typ == chroma.Ignore {
			return out
		}
		return append(out, chroma.Token{Type: e.typ, Value: groups[0]})
	case "usingself":
		return append(out, l.lex(r, groups[0], e.name, true)...)
	case "using":
		f := l.find(e.name)
		if f == nil {
			panic(trouble("no such lexer"))
		}
		return append(out, f(groups[0], true)...)
	}
	if len(e.kids) != len(groups)-1 {
		return append(out, chroma.Token{Type: chroma.Error, Value: groups[0]})
	}
	var sub callee
	if e.kind == "usingbygroup" {
		sub = l.find(groups[e.lexer])
	}
	for i, k := range e.kids {
		if sub != nil && i == e.code-1 {
			out = append(out, sub(groups[i+1], false)...)
		} else {
			out = l.emit(r, out, k, groups[i+1:i+2])
		}
	}
	return out
}
