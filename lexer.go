package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// config is what an XML file says of when its lexer is the one to use: its
// names, and patterns of file names, the second list for where no lexer has
// a match in its first. Of two lexers whose patterns match, the one of the
// higher priority is taken.
type config struct {
	name                      string
	aliases                   []string
	filenames, aliasFilenames []string
	priority                  float32
}

// lexer is one of chroma's XML files with its rules compiled.
type lexer struct {
	config
	delegate string // the lexer that lexes this one's Other tokens
	ensureNL bool
	states   map[string][]*rule
}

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
	saved rt.Saved // what the move does with a kept stack instead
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

// texts gives the text of each kid of a name.
func (e *element) texts(name string) (out []string) {
	for i := range e.Kids {
		if e.Kids[i].XMLName.Local == name {
			out = append(out, e.Kids[i].Text)
		}
	}
	return out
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
	return fileImporter(func() ([]string, error) { return filepath.Glob(filepath.Join(dir, "*.xml")) })
}

// fileImporter finds imported lexers among the files that list gives, which
// it calls at the first import. A later file wins a name.
func fileImporter(list func() ([]string, error)) importer {
	index := sync.OnceValues(func() (map[string]string, error) {
		files, err := list()
		if err != nil {
			return nil, err
		}
		out := map[string]string{}
		for _, f := range files {
			b, err := readInput(f)
			if err != nil {
				return nil, err
			}
			var head struct {
				Name string `xml:"config>name"`
			}
			if xml.Unmarshal(b, &head) == nil {
				out[head.Name] = f
			}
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
		r, err := openInput(f)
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

// readConfig reads the names, patterns and priority of a config element. A
// pattern that filepath.Match refuses is an error, as in chroma.
func readConfig(e *element) (config, error) {
	c := config{name: e.kid("name").Text, aliases: e.texts("alias"), filenames: e.texts("filename"), aliasFilenames: e.texts("alias_filename"), priority: 1}
	for _, glob := range slices.Concat(c.filenames, c.aliasFilenames) {
		if _, err := filepath.Match(glob, ""); err != nil {
			return c, fmt.Errorf("%q is not a pattern of file names", glob)
		}
	}
	if s := strings.TrimSpace(e.kid("priority").Text); s != "" {
		v, err := strconv.ParseFloat(s, 32)
		if err != nil {
			return c, fmt.Errorf("priority %q is not a number", s)
		}
		if v != 0 {
			c.priority = float32(v)
		}
	}
	return c, nil
}

// readLexer translates one of chroma's XML lexer files.
func readLexer(r io.Reader, imp importer) (*lexer, error) {
	l, err := readSaving(r, imp)
	if err == nil && l.saves() {
		return nil, errors.New("save, restore and drop are not among chroma's elements")
	}
	return l, err
}

// saves reports whether a rule keeps the stack of states.
func (l *lexer) saves() bool {
	for _, rules := range l.states {
		for _, ru := range rules {
			if slices.ContainsFunc(ru.moves, func(mv move) bool { return mv.saved != 0 }) {
				return true
			}
		}
	}
	return false
}

// readSaving is readLexer, but a rule may also keep the stack of states with
// save, go back to it with restore and forget it with drop, as the one that
// chroma's lexer for Haxe has in Go. Only the packed lexers know these.
func readSaving(r io.Reader, imp importer) (*lexer, error) {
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
	c, err := readConfig(conf)
	if err != nil {
		return nil, err
	}
	l := &lexer{
		config:   c,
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
			p, err := compile(ru.pattern, ru.emit.readsGroups())
			if err != nil {
				return nil, fmt.Errorf("%s %d: %w", state, i, err)
			}
			if e := ru.emit; e.readsGroups() && len(e.kids) != p.groups-1 {
				return nil, fmt.Errorf("%s %d: %d groups for %d emitters", state, i, p.groups-1, len(e.kids))
			}
			ru.prog = p
		}
	}
	return l, nil
}

func readRule(e *element) (*rule, error) {
	ru := &rule{pattern: e.attr("pattern")}
	if d, ok := departures[ru.pattern]; ok {
		ru.pattern = d.mine
	}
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
		case "push", "pop", "mutators", "save", "restore", "drop":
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
	case "save":
		ru.moves = append(ru.moves, move{saved: rt.SaveStack})
	case "restore":
		ru.moves = append(ru.moves, move{saved: rt.RestoreStack})
	case "drop":
		ru.moves = append(ru.moves, move{saved: rt.DropStack})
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

// runtime gives the lexer to rt, each rule matched by match.
func (l *lexer) runtime(match func(*rule) func(*rt.M, int) bool) *rt.Lexer {
	out := &rt.Lexer{Name: l.name, Delegate: l.delegate, EnsureNL: l.ensureNL, States: map[string][]*rt.Rule{}, MakeAutomata: l.automata}
	done := map[*rule]*rt.Rule{}
	for state, rules := range l.states {
		out.States[state] = []*rt.Rule{}
		for _, ru := range rules {
			r := done[ru]
			if r == nil {
				r = &rt.Rule{Pattern: ru.pattern, Match: match(ru), Regs: ru.prog.regs, Groups: ru.prog.groups, Emit: ru.emit.runtime()}
				if f := first(ru.prog, 0); f != nil {
					r.First = &rt.Set{ASCII: f.ascii, Ranges: f.ranges}
				}
				if o := oneChar(ru.prog); o != nil {
					r.One = &rt.Set{ASCII: o.ascii, Ranges: o.ranges}
				}
				for _, mv := range ru.moves {
					r.Moves = append(r.Moves, rt.Move{State: mv.state, Pop: mv.pop, Check: mv.check, Saved: mv.saved})
				}
				done[ru] = r
			}
			out.States[state] = append(out.States[state], r)
		}
	}
	return out
}

// readsGroups reports whether e reads groups past group 0: a group each,
// as bygroups and usingbygroup do. The other kinds read group 0 alone.
func (e *emitter) readsGroups() bool {
	return e != nil && (e.kind == "bygroups" || e.kind == "usingbygroup")
}

func (e *emitter) runtime() *rt.Emitter {
	if e == nil {
		return nil
	}
	out := &rt.Emitter{Kind: e.kind, Type: e.typ, Name: e.name, Lexer: e.lexer, Code: e.code, Remap: e.remap}
	for _, k := range e.kids {
		out.Kids = append(out.Kids, k.runtime())
	}
	return out
}

// vm matches a rule with its instructions.
func vm(ru *rule) func(*rt.M, int) bool { return ru.prog.match }

// automata builds the automaton of each state that has one.
func (l *lexer) automata() map[string]*rt.DFA {
	out := map[string]*rt.DFA{}
	for state, rules := range l.states {
		if d := automatonOf(rules); d != nil {
			out[state] = d
		}
	}
	return out
}
