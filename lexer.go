package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v3"
)

// lexer is one of chroma's XML files with its rules compiled.
type lexer struct {
	name     string
	delegate string // the lexer that lexes this one's Other tokens
	ensureNL bool
	states   map[string][]*rule
	// find gives the lexer a call names, as tokens of a nested text.
	find func(name string) callee
}

// callee lexes the text of a group for another lexer.
type callee func(r *run, text string, nested bool) []chroma.Token

type rule struct {
	pattern string
	words   *words
	prog    *prog
	moves   []move
	emit    *emitter
	include string
	combine []string
}

// words is a rule's word list, with what must hold before and after one.
type words struct {
	prefix, suffix string
	list           []string
}

// move changes the stack of states: it pushes state, pushes the state the
// rule is in again when state is empty, or drops pop states, as many as
// there are. A move from a pop element panics on an empty stack.
type move struct {
	state string
	pop   int
	check bool
}

type emitter struct {
	kind  string // token, bygroups, using, usingself or usingbygroup
	typ   chroma.TokenType
	name  string // the lexer of using, the state of usingself
	kids  []*emitter
	lexer int // usingbygroup's groups
	code  int
	remap [][2]chroma.TokenType // using's token types to change, from and to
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

// pattern matches as chroma's trie does: the longest word whose prefix
// and suffix hold. Where case is ignored, chroma compares the lower case
// of each character with the lower case of the word's, which differs from
// regexp2's rule for some characters, eg İ; each such character becomes
// the class of every character whose lower case it is.
func (w *words) pattern(fold bool) string {
	if !fold {
		return chroma.Words(w.prefix, w.suffix, w.list...)
	}
	list := make([][]rune, len(w.list))
	for i, s := range w.list {
		list[i] = []rune(s)
		for j, r := range list[i] {
			list[i][j] = unicode.ToLower(r)
		}
	}
	return w.prefix + "((?-i:" + alternation(list) + "))" + w.suffix
}

// uppers gives, for each lower case character, the other characters whose
// lower case it is.
var uppers = sync.OnceValue(func() map[rune][]rune {
	out := map[rune][]rune{}
	for r := range rune(unicode.MaxRune + 1) {
		if l := unicode.ToLower(r); l != r {
			out[l] = append(out[l], r)
		}
	}
	return out
})

// lowerClass is a class of the characters whose lower case is r.
func lowerClass(r rune) string {
	var b strings.Builder
	b.WriteByte('[')
	for _, u := range append([]rune{r}, uppers()[r]...) {
		if u == r && unicode.ToLower(r) != r {
			continue
		}
		if u < utf8.RuneSelf && u != '_' && !unicode.IsLetter(u) && !unicode.IsDigit(u) {
			b.WriteByte('\\')
		}
		b.WriteRune(u)
	}
	b.WriteByte(']')
	return b.String()
}

// alternation factors words by their first character, as chroma does, so
// that the longest word is tried first.
func alternation(list [][]rune) string {
	end := false
	kids := map[rune][][]rune{}
	for _, w := range list {
		if len(w) == 0 {
			end = true
			continue
		}
		kids[w[0]] = append(kids[w[0]], w[1:])
	}
	var alts []string
	for _, r := range slices.Sorted(maps.Keys(kids)) {
		alts = append(alts, lowerClass(r)+alternation(kids[r]))
	}
	switch {
	case len(alts) == 0:
		return ""
	case len(alts) == 1 && !end:
		return alts[0]
	}
	out := "(?:" + strings.Join(alts, "|") + ")"
	if end {
		out += "?"
	}
	return out
}

// importer gives the states of the lexer named, before includes are put in
// place, as an import in an XML file takes them.
type importer func(name string) (map[string][]*rule, error)

// dirImporter finds imported lexers among the XML files in dir.
func dirImporter(dir string) importer {
	index := sync.OnceValues(func() (map[string]string, error) {
		files, err := filepath.Glob(filepath.Join(dir, "*.xml"))
		if err != nil {
			return nil, err
		}
		out := map[string]string{}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			var head struct {
				Name string `xml:"config>name"`
			}
			if err := xml.Unmarshal(b, &head); err != nil {
				return nil, fmt.Errorf("%s: %w", f, err)
			}
			out[head.Name] = f
		}
		return out, nil
	})
	var imp importer
	imp = func(name string) (map[string][]*rule, error) {
		files, err := index()
		if err != nil {
			return nil, err
		}
		f, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("no lexer %q to import", name)
		}
		r, err := os.Open(f)
		if err != nil {
			return nil, err
		}
		defer r.Close()
		_, raw, err := readStates(r, imp)
		return raw, err
	}
	return imp
}

// readStates reads an XML file's config and its states, on top of the
// states it imports, later imports and its own replacing earlier ones.
func readStates(r io.Reader, imp importer) (*element, map[string][]*rule, error) {
	var root element
	if err := xml.NewDecoder(r).Decode(&root); err != nil {
		return nil, nil, err
	}
	raw := map[string][]*rule{}
	own := map[string][]*rule{}
	for _, s := range root.kid("rules").Kids {
		switch s.XMLName.Local {
		case "import":
			in, err := imp(s.attr("lexer"))
			if err != nil {
				return nil, nil, err
			}
			for state, rules := range in {
				raw[state] = rules
			}
			continue
		case "state":
		default:
			return nil, nil, fmt.Errorf("%s among states", s.XMLName.Local)
		}
		state := s.attr("name")
		own[state] = []*rule{}
		for i := range s.Kids {
			ru, err := readRule(&s.Kids[i])
			if err != nil {
				return nil, nil, fmt.Errorf("%s %d: %w", state, i, err)
			}
			own[state] = append(own[state], ru)
		}
	}
	for state, rules := range own {
		raw[state] = rules
	}
	return root.kid("config"), raw, nil
}

// readLexer translates one of chroma's XML lexer files.
func readLexer(r io.Reader, imp importer) (*lexer, error) {
	conf, raw, err := readStates(r, imp)
	if err != nil {
		return nil, err
	}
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
	l := &lexer{
		name:     conf.kid("name").Text,
		delegate: strings.TrimSpace(conf.kid("delegate").Text),
		ensureNL: conf.flag("ensure_nl"),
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
			for _, mv := range ru.moves {
				if _, ok := l.states[mv.state]; mv.state != "" && !ok {
					return nil, fmt.Errorf("%s %d: push of an unknown state %q", state, i, mv.state)
				}
			}
			if ru.words != nil {
				ru.pattern = ru.words.pattern(conf.flag("case_insensitive"))
			}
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
	list, prefix, suffix := e.attrs("words"), e.attrs("prefix"), e.attrs("suffix")
	switch {
	case len(list) > 0 && len(e.attrs("pattern")) > 0:
		return nil, fmt.Errorf("both pattern and words")
	case len(list) == 0 && len(prefix)+len(suffix) > 0:
		return nil, fmt.Errorf("prefix or suffix without words")
	case len(list) > 0:
		ru.words = &words{e.attr("prefix"), e.attr("suffix"), strings.Fields(list[0])}
		if len(ru.words.list) == 0 {
			return nil, fmt.Errorf("no words")
		}
	}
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
		// Without a depth chroma pops nothing, but still checks the stack.
		n := 0
		if d := e.attr("depth"); d != "" {
			var err error
			if n, err = strconv.Atoi(d); err != nil {
				return err
			}
		}
		ru.moves = append(ru.moves, move{pop: n, check: true})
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
		for _, k := range e.Kids {
			if k.XMLName.Local != "remap" {
				return nil, fmt.Errorf("%s in using", k.XMLName.Local)
			}
			from, err := chroma.TokenTypeString(k.attr("from"))
			if err != nil {
				return nil, err
			}
			to, err := chroma.TokenTypeString(k.attr("to"))
			if err != nil {
				return nil, err
			}
			em.remap = append(em.remap, [2]chroma.TokenType{from, to})
		}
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

// maxStuck is how often chroma's loop stays at one position before it
// gives the character there as an error and moves on.
const maxStuck = 1000

// slow is a match that ran out of steps.
type slow struct {
	lexer, state, pattern string
	text                  string
	pos                   int
}

// run holds what the nested lexers of one text share.
type run struct {
	slow  []slow
	limit int // steps a match may take, maxSteps when 0
}

// tokens lexes text from the root state, as chroma's registry gives the
// lexer: through the delegate when the file names one.
func (l *lexer) tokens(r *run, text string, nested bool) []chroma.Token {
	if l.delegate == "" {
		return l.lex(r, text, "root", nested)
	}
	root := l.find(l.delegate)
	if root == nil {
		panic(trouble("no such lexer"))
	}
	lang := coalesce(l.lex(r, text, "root", nested))
	var b strings.Builder
	mixed := false
	for _, t := range lang {
		if t.Type == chroma.Other {
			b.WriteString(t.Value)
		} else {
			mixed = true
		}
	}
	if !mixed {
		return root(r, text, nested)
	}
	// Each Other token takes its types from the root lexer's tokens of
	// the Other text, cut to its length in bytes.
	rest := coalesce(root(r, b.String(), nested))
	var out []chroma.Token
	var cur, pending chroma.Token
	for _, t := range lang {
		if t.Type != chroma.Other {
			if pending.Value != "" {
				out = append(out, pending)
				pending = chroma.Token{}
			}
			out = append(out, t)
			continue
		}
		for left := len(t.Value); left > 0; {
			if cur.Value == "" {
				if len(rest) == 0 {
					break
				}
				cur, rest = rest[0], rest[1:]
				continue
			}
			n := min(left, len(cur.Value))
			if pending.Value == "" {
				pending = chroma.Token{Type: cur.Type, Value: cur.Value[:n]}
			} else {
				pending.Value += cur.Value[:n]
			}
			cur.Value = cur.Value[n:]
			left -= n
			if cur.Value == "" {
				out = append(out, pending)
				pending = chroma.Token{}
			}
		}
	}
	if pending.Value != "" {
		out = append(out, pending)
	}
	return out
}

// coalesce joins tokens of one type that follow each other, as chroma
// does before it delegates.
func coalesce(toks []chroma.Token) []chroma.Token {
	var out []chroma.Token
	for _, t := range toks {
		switch n := len(out); {
		case t.Value == "":
		case n > 0 && out[n-1].Type == t.Type && len(out[n-1].Value) < 8192:
			out[n-1].Value += t.Value
		default:
			out = append(out, t)
		}
	}
	return out
}

// lex gives the tokens of text as chroma's loop does. It panics with a
// trouble where chroma panics.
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
	m := machine{limit: r.limit}
	stack := []string{first}
	pos, last, stuck := 0, -1, 0
	for pos < end && len(stack) > 0 {
		if pos != last {
			last, stuck = pos, 0
		} else if stuck++; stuck >= maxStuck {
			out = append(out, chroma.Token{Type: chroma.Error, Value: string(t[pos])})
			pos, stuck = pos+1, 0
			continue
		}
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
			pos++
			continue
		}
		pos = regs[1]
		depth := len(stack)
		for _, mv := range ru.moves {
			switch {
			case mv.check && len(stack) == 0:
				panic(trouble("pop of an empty stack"))
			case mv.pop > 0:
				stack = stack[:len(stack)-min(mv.pop, len(stack))]
			case mv.check:
			case mv.state == "":
				stack = append(stack, state)
			default:
				stack = append(stack, mv.state)
			}
		}
		// A match of nothing that leaves the state as it was would never
		// move on, so chroma takes one character as an error.
		if regs[1] == regs[0] && len(stack) == depth && stack[len(stack)-1] == state {
			out = append(out, chroma.Token{Type: chroma.Error, Value: string(t[pos])})
			pos++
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
	if pos < end && len(stack) == 0 {
		out = append(out, chroma.Token{Type: chroma.Error, Value: string(t[pos:end])})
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
		for _, t := range f(r, groups[0], true) {
			for _, rm := range e.remap {
				if t.Type == rm[0] {
					t.Type = rm[1]
					break
				}
			}
			if t.Type != chroma.Ignore {
				out = append(out, t)
			}
		}
		return out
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
			out = append(out, sub(r, groups[i+1], false)...)
		} else {
			out = l.emit(r, out, k, groups[i+1:i+2])
		}
	}
	return out
}
