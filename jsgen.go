package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unicode"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// A lexer as JavaScript is a module of data for the runtime in js/: a few
// strings, and one string of numbers, which holds the sets of characters,
// the instructions of the rules, the automata and the states. A string is
// the form a browser parses fastest, and it holds no code, so a page may
// forbid eval.

// jsNumbers writes numbers as js/reglex.js's Numbers reads them.
type jsNumbers struct{ b strings.Builder }

const jsDigits = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// n writes a number from 0 up.
func (w *jsNumbers) n(vs ...int) {
	for _, v := range vs {
		if v < 0 {
			panic(fmt.Sprintf("a negative number, %d", v))
		}
		for v > 31 {
			w.b.WriteByte(jsDigits[v&31|32])
			v >>= 5
		}
		w.b.WriteByte(jsDigits[v])
	}
}

// i writes a number of either sign.
func (w *jsNumbers) i(v int) {
	if v < 0 {
		w.n(-2*v - 1)
	} else {
		w.n(2 * v)
	}
}

func (w *jsNumbers) flag(b bool) { w.n(b2i(b)) }

// ints writes how many numbers there are, and them.
func (w *jsNumbers) ints(vs []int) {
	w.n(len(vs))
	w.n(vs...)
}

// steps writes sorted numbers as the steps from one to the next.
func (w *jsNumbers) steps(vs []rune) {
	w.n(len(vs))
	last := rune(0)
	for _, v := range vs {
		w.n(int(v - last))
		last = v
	}
}

// jsRanges gives s as sorted pairs of first and last, ASCII among them.
func jsRanges(s *runeSet) []rune {
	var out []rune
	add := func(lo, hi rune) {
		if n := len(out); n > 0 && out[n-1] == lo-1 {
			out[n-1] = hi
			return
		}
		out = append(out, lo, hi)
	}
	for c := range rune(128) {
		if s.ascii[c>>6]>>(c&63)&1 != 0 {
			add(c, c)
		}
	}
	for i := 0; i < len(s.ranges); i += 2 {
		add(s.ranges[i], s.ranges[i+1])
	}
	return out
}

// jsgen writes one lexer.
type jsgen struct {
	jsNumbers
	index   map[string]int // the states by name
	strings []string
	sets    []*runeSet
	setOf   map[string]int
}

func (g *jsgen) str(s string) int {
	i := slices.Index(g.strings, s)
	if i < 0 {
		i = len(g.strings)
		g.strings = append(g.strings, s)
	}
	return i
}

func (g *jsgen) set(s *runeSet) int {
	k := s.key()
	i, ok := g.setOf[k]
	if !ok {
		i = len(g.sets)
		g.setOf[k] = i
		g.sets = append(g.sets, s)
	}
	return i
}

var jsKinds = []string{"token", "bygroups", "using", "usingself", "usingbygroup"}

func (g *jsgen) emitter(e *emitter) {
	g.n(slices.Index(jsKinds, e.kind))
	switch e.kind {
	case "token":
		g.i(int(e.typ))
		return
	case "using":
		g.n(g.str(e.name), len(e.remap))
		for _, rm := range e.remap {
			g.i(int(rm[0]))
			g.i(int(rm[1]))
		}
		return
	case "usingself":
		g.n(g.index[e.name])
		return
	case "usingbygroup":
		g.n(e.lexer, e.code)
	}
	g.n(len(e.kids))
	for _, k := range e.kids {
		g.emitter(k)
	}
}

func (g *jsgen) rule(ru *rule) {
	p := ru.prog
	// A rule of one character whose matches in a row give one token.
	one := oneChar(p) != nil && len(ru.moves) == 0 && ru.emit != nil && ru.emit.kind == "token"
	g.n(p.groups, p.regs, b2i(one), len(p.code))
	for i := range p.code {
		in := &p.code[i]
		g.n(int(in.op) | b2i(in.back)<<4 | b2i(in.not)<<5 | b2i(in.fold)<<6 | b2i(in.memo)<<7)
		switch in.op {
		case opChar:
			g.n(g.set(in.class.runes()))
		case opJmp, opSave, opSame, opAt:
			g.n(in.x)
		case opSplit, opCap, opMoved, opLook, opCut:
			g.n(in.x, in.y)
		}
	}
	g.n(len(ru.moves))
	for _, mv := range ru.moves {
		st := -1
		if mv.pop == 0 && !mv.check && mv.state != "" {
			st = g.index[mv.state]
		}
		g.i(st)
		g.n(mv.pop, b2i(mv.check))
	}
	g.flag(ru.emit != nil)
	if ru.emit != nil {
		g.emitter(ru.emit)
	}
}

// runs writes a list of numbers as each number and how often it comes
// again after itself.
func (g *jsgen) runs(vs []int) {
	for i := 0; i < len(vs); {
		k := i + 1
		for k < len(vs) && vs[k] == vs[i] {
			k++
		}
		g.n(vs[i], k-i-1)
		i = k
	}
}

const jsNotes, jsSettled = 8, 16

func (g *jsgen) automaton(d *rt.DFA, groups []*grouping) {
	classes := cClasses(d)
	g.n(classes)
	ints := func(vs []uint16) []int {
		out := make([]int, len(vs))
		for i, v := range vs {
			out[i] = int(v)
		}
		return out
	}
	g.runs(ints(d.ASCII[:]))
	g.steps(d.Ranges)
	g.ints(ints(d.RangeClass))
	g.n(int(d.Other), int(d.End))
	g.ints(ints(d.Start))
	noted := func(s int) bool { return d.Saves != nil && len(d.Saves[s])+len(lateOf(d, s)) > 0 }
	g.n(len(d.Win))
	for s, w := range d.Win {
		f := 0
		if d.Flags != nil {
			f = int(d.Flags[s])
		}
		if noted(s) {
			f |= jsNotes
		}
		if w == -2 {
			g.n(f)
		} else {
			g.n(f|jsSettled, int(w)+1)
		}
	}
	// A row is a template, whose states settle, and the states of its own.
	templates := map[string]int{}
	var written [][]int
	type rowOf struct {
		tmpl int
		keys []int
	}
	rows := make([]rowOf, len(d.Win))
	for s, w := range d.Win {
		if w != -2 {
			continue
		}
		tmpl := make([]int, classes)
		var keys []int
		for c := range classes {
			if to := d.Step(s, uint16(c)); d.Win[to] != -2 {
				tmpl[c] = to + 1
			} else {
				keys = append(keys, c)
			}
		}
		if len(keys) > 8 {
			for _, c := range keys {
				tmpl[c] = d.Step(s, uint16(c)) + 1
			}
			keys = nil
		}
		k := fmt.Sprint(tmpl)
		i, ok := templates[k]
		if !ok {
			i = len(written)
			templates[k] = i
			written = append(written, tmpl)
		}
		rows[s] = rowOf{i, keys}
	}
	g.n(len(written))
	for _, t := range written {
		g.runs(t)
	}
	for s, r := range rows {
		if d.Win[s] != -2 {
			continue
		}
		g.n(r.tmpl, len(r.keys))
		last := 0
		for _, c := range r.keys {
			g.n(c - last)
			g.i(d.Step(s, uint16(c)) - s)
			last = c
		}
	}
	grouped := slices.ContainsFunc(groups, func(g *grouping) bool { return g != nil })
	g.flag(grouped)
	if !grouped {
		return
	}
	var unset []int
	for _, gr := range groups {
		if gr != nil {
			for k := range gr.slots {
				if gr.needs[0]>>k&1 != 0 {
					unset = append(unset, gr.base+k)
				}
			}
		}
	}
	g.ints(unset)
	lists := [][]int{nil}
	listOf := map[string]int{fmt.Sprint([]int(nil)): 0}
	add := func(l []int) int {
		k := fmt.Sprint(l)
		i, ok := listOf[k]
		if !ok {
			i = len(lists)
			listOf[k] = i
			lists = append(lists, l)
		}
		return i
	}
	var notes []int
	for s := range d.Win {
		if noted(s) {
			notes = append(notes, add(d.Saves[s]), add(lateOf(d, s)))
		}
	}
	g.n(len(lists))
	for _, l := range lists {
		g.ints(l)
	}
	g.n(notes...)
	slot := func(gr *grouping, at int) int {
		if at < 0 {
			return at + 2
		}
		return gr.base + at + 2
	}
	g.n(len(groups))
	for _, gr := range groups {
		g.flag(gr != nil)
		if gr == nil {
			continue
		}
		end := 0
		if gr.end >= 0 {
			end = gr.base + gr.end + 1
		}
		g.n(end, len(gr.parts))
		for _, p := range gr.parts {
			g.i(p.typ)
			g.n(p.kid+1, slot(gr, p.from.at))
			g.i(p.from.off)
			g.n(slot(gr, p.to.at))
			g.i(p.to.off)
			g.flag(p.opt)
		}
	}
}

// jsString gives s as a string literal of JavaScript.
func jsString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func jsStrings(list []string) string {
	var out []string
	for _, s := range list {
		out = append(out, jsString(s))
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// writeJS gives the module of l, read from the XML file named file.xml.
// calls are the modules of the lexers it calls by a fixed name, which it
// imports.
func writeJS(l *lexer, file string, calls []string) []byte {
	g := &jsgen{index: map[string]int{}, setOf: map[string]int{}}
	names := slices.Sorted(maps.Keys(l.states))
	for i, s := range names {
		g.index[s] = i
	}
	// A move or a usingself may name a state the file lacks: it gets an
	// index, and lexing into it is trouble, as in the C.
	states := slices.Clone(names)
	need := func(s string) {
		if _, ok := g.index[s]; !ok && s != "" {
			g.index[s] = len(states)
			states = append(states, s)
		}
	}
	need("root")
	ids := map[*rule]int{}
	var order []*rule
	var walk func(e *emitter)
	walk = func(e *emitter) {
		if e.kind == "usingself" {
			need(e.name)
		}
		for _, k := range e.kids {
			walk(k)
		}
	}
	for _, s := range names {
		for _, ru := range l.states[s] {
			if _, ok := ids[ru]; ok {
				continue
			}
			ids[ru] = len(order)
			order = append(order, ru)
			for _, mv := range ru.moves {
				if mv.pop == 0 && !mv.check {
					need(mv.state)
				}
			}
			if ru.emit != nil {
				walk(ru.emit)
			}
		}
	}
	// The sets come first in the string, so the rest is written before them.
	body := &jsgen{index: g.index, setOf: map[string]int{}}
	body.n(len(order))
	for _, ru := range order {
		body.rule(ru)
	}
	// States with the same rules share an automaton.
	autoOf := map[string]int{}
	var autos jsgen
	count := 0
	auto := make([]int, len(states))
	for i, s := range names {
		if len(l.states[s]) == 0 {
			continue
		}
		key := ""
		for _, ru := range l.states[s] {
			key += fmt.Sprint(ids[ru], " ")
		}
		a, ok := autoOf[key]
		if !ok {
			if d, groups := automatonWithGroups(l.states[s], maxStates); d != nil {
				autos.automaton(d, groups)
				count++
				a = count
			}
			autoOf[key] = a
		}
		auto[i] = a
	}
	body.n(count)
	body.b.WriteString(autos.b.String())
	body.n(len(states))
	for i, s := range states {
		rules, ok := l.states[s]
		body.n(body.str(s), b2i(ok))
		if !ok {
			continue
		}
		body.n(len(rules))
		for _, ru := range rules {
			body.n(ids[ru])
		}
		body.n(auto[i])
	}
	var head jsNumbers
	head.flag(l.ensureNL)
	if l.delegate == "" {
		head.n(0)
	} else {
		head.n(body.str(l.delegate) + 1)
	}
	head.n(g.index["root"], len(body.sets))
	for _, s := range body.sets {
		head.steps(jsRanges(s))
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "// Code generated by reglex from chroma's XML file %s.xml. DO NOT EDIT.\nimport { lexer } from \"./reglex.js\";\n", file)
	for _, c := range calls {
		fmt.Fprintf(&out, "import %s;\n", jsString("./"+c+".js"))
	}
	fmt.Fprintf(&out, "export default lexer(%s, %s, %s, %s,\n\"%s%s\");\n", jsString(file), jsString(l.name), jsStrings(l.aliases), jsStrings(body.strings), head.b.String(), body.b.String())
	return out.Bytes()
}

// writeJSTables gives tables.js: what the runtime takes from Go and chroma,
// which are the types of tokens with their names and CSS classes, regexp2's
// \w and Go's lower case.
func writeJSTables() []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by reglex from Go's Unicode tables and chroma's token types. DO NOT EDIT.\nexport const ERROR = %d, OTHER = %d, IGNORE = %d;\n", int(chroma.Error), int(chroma.Other), int(chroma.Ignore))
	var word jsNumbers
	word.steps(jsRanges(wordSet()))
	fmt.Fprintf(&b, "export const WORD = %q;\n", word.b.String())
	type run struct{ lo, hi, delta int }
	var lower []run
	for r := range rune(unicode.MaxRune + 1) {
		d := int(unicode.ToLower(r) - r)
		if d == 0 {
			continue
		}
		if n := len(lower); n > 0 && lower[n-1].hi == int(r)-1 && lower[n-1].delta == d {
			lower[n-1].hi = int(r)
			continue
		}
		lower = append(lower, run{int(r), int(r), d})
	}
	var low jsNumbers
	low.n(len(lower))
	for _, l := range lower {
		low.n(l.lo, l.hi)
		low.i(l.delta)
	}
	fmt.Fprintf(&b, "export const LOWER = %q;\n", low.b.String())
	types := chroma.TokenTypeValues()
	b.WriteString("// The name of each type.\nexport const NAMES = {\n")
	for _, t := range types {
		fmt.Fprintf(&b, "\t%s: %s,\n", jsString(fmt.Sprint(int(t))), jsString(t.String()))
	}
	b.WriteString("};\n// The CSS class chroma's HTML gives each type, for the styles it writes.\nexport const CLASSES = {\n")
	for _, t := range types {
		if c, ok := chroma.StandardTypes[t]; ok {
			fmt.Fprintf(&b, "\t%s: %s,\n", jsString(fmt.Sprint(int(t))), jsString(c))
		}
	}
	b.WriteString("};\n")
	return b.Bytes()
}

//go:embed js/reglex.js
var jsFiles embed.FS

// jsReserved are the names of the files writeJSRuntime writes, which no
// lexer's module may take.
var jsReserved = map[string]bool{"reglex": true, "tables": true, "all": true}

// jsAll writes every XML file in dir as a JavaScript module under out, with
// the runtime and all.js, which imports them all. The rest is as in cAll.
func jsAll(dir, out string, langs ...string) syscall.Errno {
	imp := dirImporter(dir)
	files, code := xmlFiles(dir)
	var index *langIndex
	if code == 0 {
		var err error
		if index, err = indexLangs(files); err != nil {
			report(errnoOf(err), "%v", err)
			return errnoOf(err)
		}
		if len(langs) > 0 {
			files, code = withCalls(files, langs, imp)
		}
	}
	if code == 0 {
		code = makeDir(out)
	}
	if code != 0 {
		return code
	}
	moduleOf := func(file string) string { return cName(strings.TrimSuffix(filepath.Base(file), ".xml")) }
	var admitted []string
	taken := map[string]string{}
	for _, f := range files {
		name := moduleOf(f)
		switch other, ok := taken[name]; {
		case jsReserved[name]:
			report(syscall.EEXIST, "%s: %s.js is a runtime file", filepath.Base(f), name)
			code = syscall.EEXIST
		case ok:
			report(syscall.EEXIST, "%s: %s.js is %s's too", filepath.Base(f), name, other)
			code = syscall.EEXIST
		default:
			taken[name] = filepath.Base(f)
			admitted = append(admitted, f)
		}
	}
	var mu sync.Mutex
	var written []string
	if c := eachFile(admitted, func(file string) (syscall.Errno, error) {
		l, errno, err := readLexerFile(file, imp)
		if err != nil {
			return errno, err
		}
		var calls []string
		for _, n := range l.calls() {
			f := index.called(n)
			if f == "" || f == file {
				continue
			}
			if m := moduleOf(f); taken[m] == filepath.Base(f) && !slices.Contains(calls, m) {
				calls = append(calls, m)
			}
		}
		name := moduleOf(file)
		src := writeJS(l, strings.TrimSuffix(filepath.Base(file), ".xml"), calls)
		if err := os.WriteFile(filepath.Join(out, name+".js"), src, 0o644); err != nil {
			return errnoOf(err), err
		}
		mu.Lock()
		written = append(written, name)
		mu.Unlock()
		return 0, nil
	}); c != 0 {
		code = c
	}
	slices.Sort(written)
	if err := writeJSRuntime(out, written); err != nil {
		report(errnoOf(err), "%v", err)
		return errnoOf(err)
	}
	return code
}

// writeJSRuntime writes what the modules written need besides themselves.
func writeJSRuntime(out string, written []string) error {
	var all bytes.Buffer
	all.WriteString("// Code generated by reglex. DO NOT EDIT.\n")
	for _, m := range written {
		fmt.Fprintf(&all, "import %s;\n", jsString("./"+m+".js"))
	}
	all.WriteString("export * from \"./reglex.js\";\n")
	src, err := fs.ReadFile(jsFiles, "js/reglex.js")
	return errors.Join(err,
		os.WriteFile(filepath.Join(out, "reglex.js"), src, 0o644),
		os.WriteFile(filepath.Join(out, "tables.js"), writeJSTables(), 0o644),
		os.WriteFile(filepath.Join(out, "all.js"), all.Bytes(), 0o644))
}
