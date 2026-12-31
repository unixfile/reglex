package main

import (
	"bytes"
	"cmp"
	"fmt"
	"go/format"
	"go/token"
	"maps"
	"math/bits"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// runeSet is a set of characters: a bitmap of ASCII and sorted pairs of
// first and last for the rest.
type runeSet struct {
	ascii  [2]uint64
	ranges []rune
}

func (s *runeSet) key() string { return fmt.Sprint(s.ascii, s.ranges) }

func (s *runeSet) empty() bool { return s.ascii == [2]uint64{} && len(s.ranges) == 0 }

func (s *runeSet) union(o *runeSet) *runeSet {
	out := &runeSet{ascii: [2]uint64{s.ascii[0] | o.ascii[0], s.ascii[1] | o.ascii[1]}}
	pairs := append(slices.Clone(s.ranges), o.ranges...)
	type span struct{ lo, hi rune }
	var spans []span
	for i := 0; i < len(pairs); i += 2 {
		spans = append(spans, span{pairs[i], pairs[i+1]})
	}
	slices.SortFunc(spans, func(a, b span) int { return int(a.lo - b.lo) })
	for _, sp := range spans {
		if n := len(out.ranges); n > 0 && sp.lo <= out.ranges[n-1]+1 {
			out.ranges[n-1] = max(out.ranges[n-1], sp.hi)
			continue
		}
		out.ranges = append(out.ranges, sp.lo, sp.hi)
	}
	return out
}

// chars lists the characters of an ASCII-only set, or nil past four.
func (s *runeSet) chars() []rune {
	if len(s.ranges) > 0 {
		return nil
	}
	var out []rune
	for r := range rune(128) {
		if s.ascii[r>>6]&(1<<(r&63)) != 0 {
			if out = append(out, r); len(out) > 4 {
				return nil
			}
		}
	}
	return out
}

// classSets caches the exact set of each class, found by testing every
// character, since regexp2's sets mix ranges with Unicode categories.
var classSets sync.Map

func (c *class) runes() *runeSet {
	if c.named != nil {
		return c.named.runes
	}
	k := fmt.Sprintf("%d %v %v", c.ch, c.other, c.set)
	if s, ok := classSets.Load(k); ok {
		return s.(*runeSet)
	}
	s := &runeSet{ascii: c.ascii}
	switch {
	case c.set == nil && !c.other && c.ch >= 128:
		s.ranges = []rune{c.ch, c.ch}
	case c.set == nil && !c.other:
	case c.set == nil:
		if c.ch < 128 {
			s.ranges = []rune{128, unicode.MaxRune}
		} else {
			s.ranges = []rune{128, c.ch - 1, c.ch + 1, unicode.MaxRune}
		}
	default:
		in := false
		for r := rune(128); r <= unicode.MaxRune; r++ {
			if has := c.set.CharIn(r); has != in {
				if has {
					s.ranges = append(s.ranges, r)
				} else {
					s.ranges = append(s.ranges, r-1)
				}
				in = has
			}
		}
		if in {
			s.ranges = append(s.ranges, unicode.MaxRune)
		}
	}
	classSets.Store(k, s)
	return s
}

// generator writes one lexer as Go.
type generator struct {
	parts  map[int]*wordPart // the word lists of the rule being written
	prefix string
	out    bytes.Buffer
	sets   map[string]string
	spans  [][2]uint64 // the sets of ASCII bytes that scans take, eight to a table
	pairs  []*pairs    // the pairs of bytes that runs go on over
	needs  map[rt.Need]string
	defs   bytes.Buffer
	funcs  bytes.Buffer
}

// writeConf writes what chroma's registry finds l by.
func writeConf(w *bytes.Buffer, l *lexer) {
	fmt.Fprintf(w, "\tConf: &chroma.Config{\n\t\tName: %q,\n", l.name)
	for _, f := range []struct {
		name  string
		texts []string
	}{{"Aliases", l.aliases}, {"Filenames", l.filenames}, {"AliasFilenames", l.aliasFilenames}} {
		if len(f.texts) > 0 {
			fmt.Fprintf(w, "\t\t%s: %#v,\n", f.name, f.texts)
		}
	}
	if l.priority != 1 {
		fmt.Fprintf(w, "\t\tPriority: %v,\n", l.priority)
	}
	if l.ensureNL {
		w.WriteString("\t\tEnsureNL: true,\n")
	}
	if l.delegate != "" {
		fmt.Fprintf(w, "\t\tDelegate: %q,\n", l.delegate)
	}
	w.WriteString("\t},\n")
}

// goPackage names the Go package in the directory dir. It is dir's own name,
// except where Go could not import that: go gives golexer.
func goPackage(dir string) string {
	if !token.IsIdentifier(dir) || dir == "main" || dir == "_" {
		return strings.TrimLeft(dir, "0123456789_") + "lexer"
	}
	return dir
}

// writeGo gives the Go source of l for package pkg.
func writeGo(l *lexer, pkg string) ([]byte, error) {
	g := &generator{sets: map[string]string{}}
	w := &g.out
	fmt.Fprintf(w, "// %s\n\n", header("the XML file for "+l.name))
	fmt.Fprintf(w, "package %s\n\nimport (\n\t\"github.com/alecthomas/chroma/v3\"\n\t\"github.com/unixfile/reglex/rt\"\n)\n\n", pkg)
	names := slices.Sorted(func(yield func(string) bool) {
		for s := range l.states {
			if !yield(s) {
				return
			}
		}
	})
	ids := map[*rule]int{}
	var order []*rule
	for _, s := range names {
		for _, ru := range l.states[s] {
			if _, ok := ids[ru]; !ok {
				ids[ru] = len(order)
				order = append(order, ru)
			}
		}
	}
	fmt.Fprintf(w, "// Lexer is the lexer for %s.\n", l.name)
	fmt.Fprintf(w, "var Lexer = rt.Register(%q, &rt.Lexer{\n\tName: %q,\n\tDelegate: %q,\n\tEnsureNL: %v,\n\tStates: map[string][]*rt.Rule{\n", l.name, l.name, l.delegate, l.ensureNL)
	for _, s := range names {
		fmt.Fprintf(w, "\t\t%q: {", s)
		for i, ru := range l.states[s] {
			if i > 0 {
				w.WriteString(", ")
			}
			fmt.Fprintf(w, "%s_r%d", g.prefix, ids[ru])
		}
		w.WriteString("},\n")
	}
	w.WriteString("\t},\n")
	writeConf(w, l)
	// States with the same rules share an automaton.
	autos := map[string]string{}
	var autoNames []string
	w.WriteString("\tAutomata: map[string]*rt.DFA{\n")
	for _, s := range names {
		var key strings.Builder
		for _, ru := range l.states[s] {
			fmt.Fprintf(&key, "%d,", ids[ru])
		}
		name, ok := autos[key.String()]
		if !ok {
			d, groups := automatonWithGroups(l.states[s], codeStates)
			if d == nil {
				autos[key.String()] = ""
				continue
			}
			name = fmt.Sprintf("%s_a%d", g.prefix, len(autoNames))
			autos[key.String()] = name
			autoNames = append(autoNames, name)
			g.writeDFA(&g.defs, name, d, cStays(l.states[s], groups, func(ru *rule) string { return fmt.Sprintf("%s_r%d", g.prefix, ids[ru]) }))
		}
		if name != "" {
			fmt.Fprintf(w, "\t\t%q: %s,\n", s, name)
		}
	}
	w.WriteString("\t},\n")
	w.WriteString("})\n\n")
	for i, ru := range order {
		fmt.Fprintf(w, "var %s_r%d = &rt.Rule{\n\tPattern: %q,\n\tMatch: %s_m%d,\n\tRegs: %d,\n\tGroups: %d,\n", g.prefix, i, ru.pattern, g.prefix, i, ru.prog.regs, ru.prog.groups)
		if len(ru.moves) > 0 {
			w.WriteString("\tMoves: []rt.Move{")
			for _, mv := range ru.moves {
				fmt.Fprintf(w, "{State: %q, Pop: %d, Check: %v}, ", mv.state, mv.pop, mv.check)
			}
			w.WriteString("},\n")
		}
		if f := first(ru.prog, 0); f != nil {
			fmt.Fprintf(w, "\tFirst: %s,\n", g.set(f))
		}
		if o := oneChar(ru.prog); o != nil {
			fmt.Fprintf(w, "\tOne: %s,\n", g.set(o))
		}
		if ru.emit != nil {
			w.WriteString("\tEmit: ")
			writeEmitter(w, ru.emit)
			w.WriteString(",\n")
		}
		if groupsAsGo(ru) {
			fmt.Fprintf(w, "\tTokens: %s_e%d,\n", g.prefix, i)
			g.groupTokens(fmt.Sprintf("%s_e%d", g.prefix, i), ru.emit)
		}
		w.WriteString("}\n\n")
		if err := g.rule(fmt.Sprintf("%s_m%d", g.prefix, i), ru.prog); err != nil {
			return nil, fmt.Errorf("%s: %w", ru.pattern, err)
		}
	}
	g.writePairs(w)
	g.writeSpans(w)
	w.Write(g.defs.Bytes())
	w.Write(g.funcs.Bytes())
	src, err := format.Source(w.Bytes())
	if err != nil {
		return w.Bytes(), err
	}
	return src, nil
}

func writeEmitter(w *bytes.Buffer, e *emitter) {
	fmt.Fprintf(w, "&rt.Emitter{Kind: %q", e.kind)
	if e.kind == "token" {
		fmt.Fprintf(w, ", Type: chroma.%s", e.typ)
	}
	if e.name != "" {
		fmt.Fprintf(w, ", Name: %q", e.name)
	}
	if e.kind == "usingbygroup" {
		fmt.Fprintf(w, ", Lexer: %d, Code: %d", e.lexer, e.code)
	}
	if len(e.remap) > 0 {
		w.WriteString(", Remap: [][2]chroma.TokenType{")
		for _, rm := range e.remap {
			fmt.Fprintf(w, "{chroma.%s, chroma.%s}, ", rm[0], rm[1])
		}
		w.WriteString("}")
	}
	if len(e.kids) > 0 {
		w.WriteString(", Kids: []*rt.Emitter{")
		for _, k := range e.kids {
			writeEmitter(w, k)
			w.WriteString(", ")
		}
		w.WriteString("}")
	}
	w.WriteString("}")
}

// groupsAsGo says whether ru is a bygroups rule whose tokens are written
// as Go: one emitter for each group, none of them bygroups itself.
func groupsAsGo(ru *rule) bool {
	e := ru.emit
	if e == nil || e.kind != "bygroups" || len(e.kids) != ru.prog.groups-1 {
		return false
	}
	for _, k := range e.kids {
		if k.kind != "token" && k.kind != "using" && k.kind != "usingself" {
			return false
		}
	}
	return true
}

// groupTokens writes the function name, which appends the tokens of e's
// groups from the registers and skips empty ones. A group for another
// lexer goes to rt as before.
func (g *generator) groupTokens(name string, e *emitter) {
	w := &g.funcs
	fmt.Fprintf(w, "func %s(l *rt.Lexer, r *rt.Run, e *rt.Emitter, out []rt.Span, t string, regs []int) []rt.Span {\n", name)
	for i, k := range e.kids {
		switch {
		case k.kind != "token":
			fmt.Fprintf(w, "out = l.EmitGroup(r, out, e.Kids[%d], t, regs, %d)\n", i, i+1)
		case k.typ != chroma.Ignore:
			fmt.Fprintf(w, "if a, b := regs[%d], regs[%d]; a >= 0 && b > a {\nout = append(out, rt.Span{Type: int32(chroma.%s), Start: int32(a), End: int32(b)})\n}\n", 2*(i+1), 2*(i+1)+1, k.typ)
		}
	}
	w.WriteString("return out\n}\n\n")
}

// test gives the Go test of c in s, and writes a variable that holds s where
// the test needs one.
func (g *generator) test(s *runeSet, c string) string {
	if s.empty() {
		return "false"
	}
	if cs := s.chars(); cs != nil {
		var parts []string
		for _, r := range cs {
			parts = append(parts, fmt.Sprintf("%s == %q", c, r))
		}
		return "(" + strings.Join(parts, " || ") + ")"
	}
	name, ok := g.sets[s.key()]
	if !ok {
		name = fmt.Sprintf("%s_s%d", g.prefix, len(g.sets))
		g.sets[s.key()] = name
		fmt.Fprintf(&g.defs, "var %s = &rt.Set{ASCII: [2]uint64{%#x, %#x}", name, s.ascii[0], s.ascii[1])
		if len(s.ranges) > 0 {
			g.defs.WriteString(", Ranges: []rune{")
			for i, r := range s.ranges {
				if i > 0 {
					g.defs.WriteString(", ")
				}
				fmt.Fprintf(&g.defs, "%#x", r)
			}
			g.defs.WriteString("}")
		}
		g.defs.WriteString("}\n")
	}
	return fmt.Sprintf("(uint32(%[2]s) < 128 && %[1]s.ASCII[%[2]s>>6&1]>>(%[2]s&63)&1 != 0 || %[2]s >= 128 && %[1]s.HasWide(%[2]s))", name, c)
}

// byteTest gives the Go test of byte b, the first byte of a character,
// in s, a set without characters past ASCII.
func (g *generator) byteTest(s *runeSet, b string) string {
	if s.empty() {
		return "false"
	}
	if s.chars() != nil {
		return g.test(s, b)
	}
	return g.set(s) + ".HasByte(" + b + ")"
}

// firstCap bounds the instructions first looks through.
const firstCap = 256

// first gives the set that the next character must be in for p to match
// from pc, or nil when none is known: some way on matches nothing, or
// looks back, before it takes a character.
func first(p *prog, pc int) *runeSet {
	out := &runeSet{}
	seen, after := map[int]bool{}, map[int]int{}
	var walk func(pc int) bool
	walk = func(pc int) bool {
		if seen[pc] {
			return true
		}
		if seen[pc] = true; len(seen) > firstCap {
			return false
		}
		in := &p.code[pc]
		switch in.op {
		case opChar:
			if in.back {
				return false
			}
			out = out.union(in.class.runes())
			return true
		case opSplit:
			return walk(in.x) && walk(in.y)
		case opJmp:
			return walk(in.x)
		case opSave, opCap, opAt:
			return walk(pc + 1)
		case opMoved:
			return walk(pc+1) && walk(in.y)
		case opLook:
			return walk(in.y)
		case opCut:
			// The cut's code ends in its match, from where the rule goes on.
			after[in.y-1] = in.y
			return walk(in.x)
		case opMatch:
			if y, ok := after[pc]; ok {
				return walk(y)
			}
		}
		// The rule's match and same may take nothing or several characters.
		return false
	}
	if !walk(pc) {
		return nil
	}
	return out
}

// maxInline is the most instructions a rule is written as code with. Go's
// compiler needs about 13 GB for a function of 34,514, so a larger rule
// is written as its instructions, which rt runs.
const maxInline = 2000

var opNames = []string{"OpChar", "OpSplit", "OpJmp", "OpMatch", "OpSave", "OpCap", "OpMoved", "OpLook", "OpCut", "OpSame", "OpAt"}

// set names a variable that holds s, as test does.
func (g *generator) set(s *runeSet) string {
	g.test(s, "c")
	if name, ok := g.sets[s.key()]; ok {
		return name
	}
	// test writes no variable for a set of a few ASCII characters.
	name := fmt.Sprintf("s%d", len(g.sets))
	g.sets[s.key()] = name
	fmt.Fprintf(&g.defs, "var %s = &rt.Set{ASCII: [2]uint64{%#x, %#x}}\n", name, s.ascii[0], s.ascii[1])
	return name
}

// need gives the name of the variable that holds n.
func (g *generator) need(n *rt.Need) string {
	name, ok := g.needs[*n]
	if !ok {
		name = fmt.Sprintf("%s_need%d", g.prefix, len(g.needs))
		if g.needs == nil {
			g.needs = map[rt.Need]string{}
		}
		g.needs[*n] = name
		from := ""
		if n.From > 0 {
			from = fmt.Sprintf(", From: %d", n.From)
		}
		if n.Stop != [2]uint64{} {
			from += fmt.Sprintf(", Stop: [2]uint64{%#x, %#x}", n.Stop[0], n.Stop[1])
		}
		fmt.Fprintf(&g.defs, "var %s = &rt.Need{Group: %d, Pre: %q, Post: %q%s}\n", name, n.Group, n.Pre, n.Post, from)
	}
	return name
}

// span gives the test that byte b is one of the ASCII characters of bitmap
// a: a bit in one of the file's tables.
func (g *generator) span(a [2]uint64, b string) string {
	k := slices.Index(g.spans, a)
	if k < 0 {
		k = len(g.spans)
		g.spans = append(g.spans, a)
	}
	return fmt.Sprintf("%s_spans%d[%s]&%d != 0", g.prefix, k/8, b, 1<<(k%8))
}

// writeSpans writes the tables of the sets that span was given. The bytes
// from 128 up are in none, so a scan needs no test for them.
func (g *generator) writeSpans(w *bytes.Buffer) {
	for k := 0; k < len(g.spans); k += 8 {
		fmt.Fprintf(w, "var %s_spans%d = [256]uint8{", g.prefix, k/8)
		for c := range 128 {
			if c%32 == 0 {
				w.WriteString("\n\t")
			}
			x := 0
			for i, a := range g.spans[k:min(k+8, len(g.spans))] {
				x |= int(a[c>>6]>>(c&63)&1) << i
			}
			fmt.Fprintf(w, "%d, ", x)
		}
		w.WriteString("\n}\n\n")
	}
}

// pairs tells where a run of one-character matches goes on over a byte
// that an earlier rule can start with, by the byte after it: the two have
// a bit in common, the first in x and the second in y. The byte before
// them must be in after.
type pairs struct {
	x, y  [128]uint8
	after [2]uint64
}

// pairsOf gives the pairs over which a run of rule i, whose stay is st,
// goes on in the state of d, or nil when none begins with a space.
func pairsOf(d *rt.DFA, i int, st cStay) *pairs {
	if !st.run || d.Flags == nil {
		return nil
	}
	has := func(a [2]uint64, b int) bool { return a[b>>6]>>(b&63)&1 != 0 }
	// The start state after most bytes of the run stands for them all.
	count := map[uint16]int{}
	start, most := uint16(0), 0
	for b := range 128 {
		if s := d.Start[d.ASCII[b]]; has(st.ascii, b) {
			if count[s]++; count[s] > most {
				start, most = s, count[s]
			}
		}
	}
	if d.Win[start] != -2 {
		return nil
	}
	p := &pairs{}
	for b := range 128 {
		if d.Start[d.ASCII[b]] == start {
			p.after[b>>6] |= 1 << (b & 63)
		}
	}
	// ys has, for each set of second bytes, the first bytes it is for.
	ys := map[[2]uint64][]int{}
	for x := range 128 {
		if has(st.ascii, x) {
			continue
		}
		s := d.Step(int(start), d.ASCII[x])
		if d.Win[s] != -2 {
			continue
		}
		var y [2]uint64
		for b := range 128 {
			n := d.Step(s, d.ASCII[b])
			if int(d.Win[n]) == i && d.Flags[n]&(rt.Accept|rt.Exact) != 0 {
				y[b>>6] |= 1 << (b & 63)
			}
		}
		if y != [2]uint64{} {
			ys[y] = append(ys[y], x)
		}
	}
	if len(ys) == 0 {
		return nil
	}
	// Eight sets have a bit each; those of the most pairs go first.
	sets := slices.SortedFunc(maps.Keys(ys), func(a, b [2]uint64) int {
		n := func(y [2]uint64) int { return len(ys[y]) * (bits.OnesCount64(y[0]) + bits.OnesCount64(y[1])) }
		return cmp.Or(n(b)-n(a), ys[a][0]-ys[b][0])
	})
	for k, y := range sets[:min(len(sets), 8)] {
		for _, x := range ys[y] {
			p.x[x] |= 1 << k
		}
		for b := range 128 {
			if has(y, b) {
				p.y[b] |= 1 << k
			}
		}
	}
	// Only spaces are so frequent that the look at a pair pays for itself.
	if p.x[' '] == 0 {
		return nil
	}
	return p
}

// pair gives the expression that is not 0 where p has the bytes at end.
func (g *generator) pair(p *pairs) string {
	k := slices.IndexFunc(g.pairs, func(q *pairs) bool { return q.x == p.x && q.y == p.y })
	if k < 0 {
		k = len(g.pairs)
		g.pairs = append(g.pairs, p)
	}
	return fmt.Sprintf("%s_pairs%d[0][t[end]]&%s_pairs%d[1][t[end+1]]", g.prefix, k, g.prefix, k)
}

// writePairs writes the tables that pair was given.
func (g *generator) writePairs(w *bytes.Buffer) {
	for k, p := range g.pairs {
		fmt.Fprintf(w, "var %s_pairs%d = [2][256]uint8{", g.prefix, k)
		for _, t := range [][128]uint8{p.x, p.y} {
			w.WriteString("{")
			for c, v := range t {
				if c%32 == 0 {
					w.WriteString("\n\t")
				}
				fmt.Fprintf(w, "%d, ", v)
			}
			w.WriteString("\n}, ")
		}
		w.WriteString("}\n\n")
	}
}

// table writes p as the instructions rt runs.
func (g *generator) table(name string, p *prog) {
	var b bytes.Buffer
	w := &b
	defer func() { g.defs.Write(b.Bytes()) }()
	fmt.Fprintf(w, "var %s_prog = &rt.Prog{Code: []rt.Inst{\n", name)
	for _, in := range p.code {
		fmt.Fprintf(w, "{Op: rt.%s", opNames[in.op])
		if in.x != 0 {
			fmt.Fprintf(w, ", X: %d", in.x)
		}
		if in.y != 0 {
			fmt.Fprintf(w, ", Y: %d", in.y)
		}
		if in.back {
			w.WriteString(", Back: true")
		}
		if in.not {
			w.WriteString(", Not: true")
		}
		if in.fold {
			w.WriteString(", Fold: true")
		}
		if in.memo {
			w.WriteString(", Memo: true")
		}
		if in.yes {
			w.WriteString(", Yes: true")
		}
		if in.all {
			w.WriteString(", All: true")
		}
		if len(in.of) > 0 {
			fmt.Fprintf(w, ", Of: %#v", in.of)
		}
		if in.need != nil {
			fmt.Fprintf(w, ", Need: %s", g.need(in.need))
		}
		if in.op == opChar {
			set := g.set(in.class.runes())
			fmt.Fprintf(w, ", Set: %s", set)
		}
		w.WriteString("},\n")
	}
	w.WriteString("}}\n\n")
}

// rule writes the matcher of p as the function name and one function for
// each body of a look or cut.
func (g *generator) rule(name string, p *prog) error {
	// Word lists become tries only in a rule too large to write as code;
	// as code, a short list's splits test the next character and run
	// faster than a walk of a trie.
	g.parts = nil
	if len(p.code) > maxInline {
		g.parts = wordParts(p)
	}
	size := len(p.code)
	for _, w := range g.parts {
		size -= len(w.inside)
	}
	if size > maxInline {
		g.parts = nil
		w := &g.funcs
		fmt.Fprintf(w, "func %s(m *rt.M, pos int) bool {\n", name)
		if f := first(p, 0); f != nil {
			fmt.Fprintf(w, "if c := m.Next(pos); !%s {\nreturn false\n}\n", g.test(f, "c"))
		}
		fmt.Fprintf(w, "return %s_prog.Match(m, pos)\n}\n\n", name)
		g.table(name, p)
		return nil
	}
	entries := []int{0}
	done := map[int]bool{0: true}
	for i := 0; i < len(entries); i++ {
		for _, pc := range reach(p, entries[i], g.parts) {
			if in := &p.code[pc]; (in.op == opLook || in.op == opCut && !simpleCut(p, pc)) && !done[in.x] {
				done[in.x] = true
				entries = append(entries, in.x)
			}
		}
	}
	w := &g.funcs
	fmt.Fprintf(w, "func %s(m *rt.M, pos int) bool {\n", name)
	if f := first(p, 0); f != nil {
		fmt.Fprintf(w, "if c := m.Next(pos); !%s {\nreturn false\n}\n", g.test(f, "c"))
	}
	fmt.Fprintf(w, "_, ok := %s_%d(m, pos)\nreturn ok\n}\n\n", name, 0)
	for _, e := range entries {
		g.entry(name, p, e)
	}
	return nil
}

// reach lists the instructions a run from pc can come to, in order, not
// counting the bodies of looks and cuts.
func reach(p *prog, pc int, parts map[int]*wordPart) []int {
	seen := map[int]bool{}
	stack := []int{pc}
	for len(stack) > 0 {
		pc := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[pc] {
			continue
		}
		seen[pc] = true
		if w := parts[pc]; w != nil {
			stack = append(stack, w.exit)
			continue
		}
		in := &p.code[pc]
		switch in.op {
		case opSplit:
			stack = append(stack, in.x, in.y)
		case opJmp:
			stack = append(stack, in.x)
		case opMatch:
		case opMoved:
			stack = append(stack, pc+1, in.y)
		case opLook, opCut:
			stack = append(stack, in.y)
		default:
			stack = append(stack, pc+1)
		}
	}
	return slices.Sorted(func(yield func(int) bool) {
		for pc := range seen {
			if !yield(pc) {
				return
			}
		}
	})
}

// entry writes the run of p from e, as the VM's run does it.
func (g *generator) entry(name string, p *prog, e int) {
	pcs := reach(p, e, g.parts)
	next := map[int]int{}
	for i, pc := range pcs {
		next[pc] = -1
		if i+1 < len(pcs) {
			next[pc] = pcs[i+1]
		}
	}
	var body bytes.Buffer
	free := freeStart(p)
	labels := map[int]bool{}
	pushed := []int{}
	// A run whose splits take note says when it ends.
	leave, keep := "", ""
	for _, pc := range pcs {
		if in := &p.code[pc]; in.op == opSplit && in.memo {
			leave, keep = "m.Leave(noted)\n", "m.Keep(noted)\n"
		}
	}
	usesC, usesTo, usesFound, usesEnds, usesHolds := false, false, false, false, false
	jump := func(from, to int) {
		if next[from] != to {
			labels[to] = true
			fmt.Fprintf(&body, "goto L%d\n", to)
		}
	}
	push := func(pc int) {
		if !slices.Contains(pushed, pc) {
			pushed = append(pushed, pc)
			labels[pc] = true
		}
		fmt.Fprintf(&body, "m.Push(%d, pos)\n", pc)
	}
	// Instructions that anything but the one before can come to.
	targets := map[int]bool{}
	for _, pc := range pcs {
		if w := g.parts[pc]; w != nil {
			targets[w.exit] = true
			continue
		}
		switch in := &p.code[pc]; in.op {
		case opSplit:
			targets[in.x], targets[in.y] = true, true
		case opJmp:
			targets[in.x] = true
		case opMoved, opLook, opCut:
			targets[in.y] = true
		}
	}
	forward := func(pc int) bool {
		in := &p.code[pc]
		return in.op == opChar && !in.back
	}
	// A set without characters past ASCII is tested on one byte.
	asciiOnly := func(pc int) bool { return len(p.code[pc].class.runes().ranges) == 0 }
	literal := func(pc int) bool {
		in := &p.code[pc]
		return forward(pc) && in.set == nil && in.named == nil && !in.other && in.ch >= 0
	}
	for i := 0; i < len(pcs); i++ {
		pc := pcs[i]
		fmt.Fprintf(&body, "L%d:\n", pc)
		in := &p.code[pc]
		// A run of characters is one test.
		if w := g.parts[pc]; w != nil {
			usesEnds = true
			wname := fmt.Sprintf("%s_w%d", name, pc)
			g.writeWords(wname, w)
			if !slices.Contains(pushed, w.exit) {
				pushed = append(pushed, w.exit)
			}
			labels[w.exit] = true
			g.wordsCode(&body, wname, w)
			continue
		}
		// A greedy loop of one set that need not give back takes all it
		// can.
		if possessive(p, pc) && i+1 < len(pcs) && pcs[i+1] == pc+1 {
			usesC = true
			g.charTest(&body, p, pc)
			fmt.Fprintf(&body, "L%d:\n", pc+1)
			g.takeAll(&body, p, pc)
			i++
			jump(pc+1, pc+2)
			continue
		}
		// A run of literal characters, or of sets without characters past
		// ASCII, is one test.
		if n := 1; forward(pc) {
			kind := func(pc int) int {
				switch {
				case literal(pc):
					return 1
				case asciiOnly(pc):
					return 2
				}
				return 0
			}
			k0 := kind(pc)
			for k0 != 0 && i+n < len(pcs) && pcs[i+n] == pc+n && forward(pc+n) && !targets[pc+n] && kind(pc+n) == k0 {
				n++
			}
			if n > 1 {
				var tests []string
				var chars []rune
				for k := range n {
					chars = append(chars, p.code[pc+k].ch)
					tests = append(tests, g.byteTest(p.code[pc+k].class.runes(), fmt.Sprintf("t[pos+%d]", k)))
				}
				if k0 == 1 {
					fmt.Fprintf(&body, "if !m.Lit(pos, %q) {\ngoto fail\n}\n", string(chars))
					fmt.Fprintf(&body, "pos += %d\n", len(string(chars)))
				} else {
					fmt.Fprintf(&body, "if pos+%d > len(t) || !(%s) {\ngoto fail\n}\n", n, strings.Join(tests, " && "))
					fmt.Fprintf(&body, "pos += %d\n", n)
				}
				i += n - 1
				jump(pcs[i], pcs[i]+1)
				continue
			}
		}
		switch in.op {
		case opChar:
			s := in.class.runes()
			switch {
			case len(s.ranges) == 0 && in.back:
				fmt.Fprintf(&body, "if pos == 0 || !%s {\ngoto fail\n}\npos--\n", g.byteTest(s, "t[pos-1]"))
			case len(s.ranges) == 0:
				fmt.Fprintf(&body, "if pos >= len(t) || !%s {\ngoto fail\n}\npos++\n", g.byteTest(s, "t[pos]"))
			case in.back:
				usesC = true
				fmt.Fprintf(&body, "if c, n = m.Before(pos); n == 0 || !%s {\ngoto fail\n}\npos -= n\n", g.test(s, "c"))
			default:
				// An ASCII character is read inline.
				usesC = true
				fmt.Fprintf(&body, "if pos < len(t) && t[pos] < 128 {\nc, n = rune(t[pos]), 1\n} else {\nc, n = m.CharWide(pos)\n}\nif n == 0 || !%s {\ngoto fail\n}\npos += n\n", g.test(s, "c"))
			}
			jump(pc, pc+1)
		case opSplit:
			if b, ok := loopStop(p, pc); ok {
				if in.memo {
					fmt.Fprintf(&body, "pos = m.SkipLoop(%d, pos, %q)\n", pc, b)
				} else {
					fmt.Fprintf(&body, "pos = m.Skip(pos, %q)\n", b)
				}
			}
			if in.memo {
				need, of := "nil", ""
				if in.need != nil {
					need = g.need(in.need)
				}
				for _, g := range in.of {
					of += fmt.Sprintf(", %d", g)
				}
				been := fmt.Sprintf("m.Been(%d, pos, %d, %s%s)", pc, len(p.code), need, of)
				if in.yes {
					usesHolds = true
					been = fmt.Sprintf("switch %s {\ncase rt.Fails:\ngoto fail\ncase rt.Holds:\ngoto holds\n}\n", been)
				} else {
					been = fmt.Sprintf("if %s == rt.Fails {\ngoto fail\n}\n", been)
				}
				fmt.Fprintf(&body, "if m.Step() {\nif m.Spent() {\ngoto out\n}\n%s}\n", been)
			} else {
				body.WriteString("if m.Step() && m.Spent() {\ngoto out\n}\n")
			}
			fx, fy := first(p, in.x), first(p, in.y)
			if fx != nil || fy != nil {
				usesC = true
				body.WriteString("c = m.Next(pos)\n")
			}
			switch {
			case fx != nil && fy != nil:
				fmt.Fprintf(&body, "if %s {\nif %s {\n", g.test(fx, "c"), g.test(fy, "c"))
				push(in.y)
				body.WriteString("}\n")
				labels[in.x] = true
				fmt.Fprintf(&body, "goto L%d\n}\nif %s {\n", in.x, g.test(fy, "c"))
				labels[in.y] = true
				fmt.Fprintf(&body, "goto L%d\n}\ngoto fail\n", in.y)
			case fx != nil:
				labels[in.y] = true
				fmt.Fprintf(&body, "if !%s {\ngoto L%d\n}\n", g.test(fx, "c"), in.y)
				push(in.y)
				jump(pc, in.x)
			case fy != nil:
				fmt.Fprintf(&body, "if %s {\n", g.test(fy, "c"))
				push(in.y)
				body.WriteString("}\n")
				jump(pc, in.x)
			default:
				push(in.y)
				jump(pc, in.x)
			}
		case opJmp:
			labels[in.x] = true
			fmt.Fprintf(&body, "goto L%d\n", in.x)
		case opMatch:
			if in.yes && leave != "" {
				body.WriteString("goto holds\n")
				usesHolds = true
				break
			}
			body.WriteString("m.Stack = m.Stack[:base]\n" + leave + "return pos, true\n")
		case opSave:
			fmt.Fprintf(&body, "m.Set(%d, pos)\n", in.x)
			jump(pc, pc+1)
		case opCap:
			fmt.Fprintf(&body, "m.Group(%d, %d, pos)\n", in.x, in.y)
			jump(pc, pc+1)
		case opMoved:
			labels[in.y] = true
			fmt.Fprintf(&body, "if pos != m.Regs[%d] {\ngoto L%d\n}\n", in.x, in.y)
			jump(pc, pc+1)
		case opLook:
			usesFound = true
			fmt.Fprintf(&body, "before = m.Mark()\n_, found = %s_%d(m, pos)\nif m.Slow() {\ngoto out\n}\n", name, in.x)
			if in.not {
				body.WriteString("if found {\nm.Undo(before)\ngoto fail\n}\n")
			} else {
				body.WriteString("if !found {\ngoto fail\n}\n")
			}
			jump(pc, in.y)
		case opCut:
			if simpleCut(p, pc) {
				usesC = true
				g.inlineCut(&body, p, pc)
				jump(pc, in.y)
				break
			}
			usesTo, usesFound = true, true
			fmt.Fprintf(&body, "to, found = %s_%d(m, pos)\nif m.Slow() {\ngoto out\n}\nif !found {\ngoto fail\n}\npos = to\n", name, in.x)
			jump(pc, in.y)
		case opSame:
			usesFound = true
			fmt.Fprintf(&body, "if pos, found = m.Same(%d, %v, %v, pos); !found {\ngoto fail\n}\n", in.x, in.back, in.fold)
			jump(pc, pc+1)
		case opAt:
			if in.x == atRuleStart && e == 0 && free[pc] {
				// Nothing is taken yet, so the position is the rule's start.
				jump(pc, pc+1)
				break
			}
			fmt.Fprintf(&body, "if !m.At(%d, pos) {\ngoto fail\n}\n", in.x)
			jump(pc, pc+1)
		}
	}
	w := &g.funcs
	fmt.Fprintf(w, "func %s_%d(m *rt.M, pos int) (int, bool) {\n", name, e)
	w.WriteString("t := m.Text\nbase, mark := len(m.Stack), m.Mark()\n_, _, _ = t, base, mark\n")
	if leave != "" {
		w.WriteString("noted := m.Enter()\n")
	}
	if usesC {
		w.WriteString("var c rune\nvar n, from, stop int\n_, _, _, _ = c, n, from, stop\n")
	}
	if usesTo {
		w.WriteString("var to int\n")
	}
	if usesEnds {
		w.WriteString("var ends []int\n")
	}
	if usesFound {
		w.WriteString("var found bool\nvar before int\n_ = before\n")
	}
	// The labels of instructions nothing jumps to are dropped, since Go
	// refuses an unused label.
	for _, line := range strings.SplitAfter(body.String(), "\n") {
		var pc int
		if n, _ := fmt.Sscanf(line, "L%d:\n", &pc); n == 1 && strings.HasSuffix(line, ":\n") && !labels[pc] {
			continue
		}
		w.WriteString(line)
	}
	if usesHolds {
		w.WriteString("holds:\nm.Stack = m.Stack[:base]\nm.Hold(noted)\nreturn pos, true\n")
	}
	if strings.Contains(body.String(), "goto fail") {
		w.WriteString("fail:\n")
	}
	// A match that is out of steps ends at out.
	out := ""
	if len(pushed) > 0 || strings.Contains(body.String(), "goto out") {
		out = "out:\nm.Stack = m.Stack[:base]\nm.Undo(mark)\n" + leave + "return 0, false\n"
	}
	if len(pushed) == 0 {
		w.WriteString("m.Undo(mark)\n" + keep + "return 0, false\n" + out + "}\n\n")
		return
	}
	w.WriteString("if len(m.Stack) == base {\nm.Undo(mark)\n" + keep + "return 0, false\n}\nif m.Step() && m.Spent() {\ngoto out\n}\n{\nb := m.Pop()\npos = b.Pos\nswitch b.PC {\n")
	slices.Sort(pushed)
	for _, pc := range pushed {
		fmt.Fprintf(w, "case %d:\ngoto L%d\n", pc, pc)
	}
	w.WriteString("}\npanic(\"reglex: no such branch\")\n}\n" + out + "}\n\n")
}

// writeDFA writes d as the variable name.
func (g *generator) writeDFA(w *bytes.Buffer, name string, d *rt.DFA, stays []cStay) {
	nums := func(field string, n int, at func(i int) int64) {
		if n == 0 {
			return
		}
		fmt.Fprintf(w, "\t%s: ", field)
		switch field {
		case "ASCII":
			w.WriteString("[128]uint16{")
		case "Ranges":
			w.WriteString("[]rune{")
		case "Win", "Named":
			w.WriteString("[]int16{")
		case "Flags":
			w.WriteString("[]uint8{")
		case "Off":
			w.WriteString("[]uint32{")
		case "Tmpl":
			w.WriteString("[]int32{")
		default:
			w.WriteString("[]uint16{")
		}
		for i := range n {
			if i%32 == 0 {
				w.WriteString("\n")
			}
			fmt.Fprintf(w, "%d,", at(i))
		}
		w.WriteString("\n},\n")
	}
	fmt.Fprintf(w, "var %s = &rt.DFA{\n\tEnd: %d,\n\tOther: %d,\n", name, d.End, d.Other)
	nums("ASCII", 128, func(i int) int64 { return int64(d.ASCII[i]) })
	nums("Ranges", len(d.Ranges), func(i int) int64 { return int64(d.Ranges[i]) })
	nums("RangeClass", len(d.RangeClass), func(i int) int64 { return int64(d.RangeClass[i]) })
	nums("Start", len(d.Start), func(i int) int64 { return int64(d.Start[i]) })
	nums("Win", len(d.Win), func(i int) int64 { return int64(d.Win[i]) })
	nums("Named", len(d.Named), func(i int) int64 { return int64(d.Named[i]) })
	nums("Flags", len(d.Flags), func(i int) int64 { return int64(d.Flags[i]) })
	nums("Off", len(d.Off), func(i int) int64 { return int64(d.Off[i]) })
	nums("Keys", len(d.Keys), func(i int) int64 { return int64(d.Keys[i]) })
	nums("Next", len(d.Next), func(i int) int64 { return int64(d.Next[i]) })
	nums("Tmpl", len(d.Tmpl), func(i int) int64 { return int64(d.Tmpl[i]) })
	nums("Dense", len(d.Dense), func(i int) int64 { return int64(d.Dense[i]) })
	if len(d.Win) <= codeStates {
		fmt.Fprintf(w, "\tCode: %s_run,\n", name)
		if slices.ContainsFunc(stays, func(st cStay) bool { return st.group != nil }) {
			w.WriteString("\tGrouped: []bool{")
			for _, st := range stays {
				fmt.Fprintf(w, "%t, ", st.group != nil)
			}
			w.WriteString("},\n")
		}
	}
	w.WriteString("}\n\n")
	if len(d.Win) <= codeStates {
		g.writeDFACode(w, name+"_run", d, stays)
	}
}

// codeStates is the most states an automaton has to be written as Go
// code; a larger one runs from its tables alone. Purpose: code for every
// state of the largest automata would add more to the build than it
// saves.
const codeStates = 6000

// startsOf gives the start states of d, the one of most classes first,
// and for each the classes of the character before the position it is for,
// where the class of the end stands for no character.
func startsOf(d *rt.DFA) (order []int, of map[int][]string) {
	of = map[int][]string{}
	for c, s := range d.Start {
		if of[int(s)] == nil {
			order = append(order, int(s))
		}
		of[int(s)] = append(of[int(s)], fmt.Sprint(c))
	}
	slices.SortStableFunc(order, func(a, b int) int { return len(of[b]) - len(of[a]) })
	return order, of
}

// classTests writes the tests that Go's compiler makes of a switch over the
// class c, each with a goto to the label of the state in next, and none for
// the state def. It gives "" where the compiler makes a jump table. The
// compiler copies what a switch is over into a variable of its own, which it
// then follows through the whole function, so thousands of them make it slow.
func classTests(next []int, def int, label func(int) string) string {
	type run struct{ lo, hi, to int }
	var runs []run
	for c, x := range next {
		if x == def {
			continue
		}
		if k := len(runs) - 1; k >= 0 && runs[k].hi == c-1 && runs[k].to == x {
			runs[k].hi = c
		} else {
			runs = append(runs, run{c, c, x})
		}
	}
	if n := len(runs); n >= 8 && runs[n-1].hi-runs[0].lo+1 <= 4*n {
		return ""
	}
	var b strings.Builder
	var search func(runs []run)
	search = func(runs []run) {
		if len(runs) >= 4 {
			half := len(runs) / 2
			fmt.Fprintf(&b, "if c <= %d {\n", runs[half-1].hi)
			search(runs[:half])
			b.WriteString("} else {\n")
			search(runs[half:])
			b.WriteString("}\n")
			return
		}
		for i, r := range runs {
			if i > 0 {
				b.WriteString(" else ")
			}
			test := fmt.Sprintf("%d <= c && c <= %d", r.lo, r.hi)
			if r.lo == r.hi {
				test = fmt.Sprintf("c == %d", r.lo)
			} else if r.lo == 0 {
				test = fmt.Sprintf("c <= %d", r.hi)
			}
			fmt.Fprintf(&b, "if %s {\ngoto %s\n}", test, label(r.to))
		}
		b.WriteString("\n")
	}
	search(runs)
	return b.String()
}

// writeDFACode writes d as the function name, a label for each state
// that reads on, which gives what d.RunEnd gives.
func (g *generator) writeDFACode(w *bytes.Buffer, name string, d *rt.DFA, stays []cStay) {
	classes := int(d.End) + 1
	flag := func(s int, f uint8) bool { return d.Flags != nil && d.Flags[s]&f != 0 }
	settled := func(s int) bool { return d.Win[s] != -2 }
	stay := func(s int) bool {
		return d.Named != nil && d.Win[s] >= 0 && (stays[d.Win[s]].ok || stays[d.Win[s]].group != nil)
	}
	// saves writes the slots set on the way into state s.
	saves := func(s int, at string) string {
		out := ""
		if d.Saves != nil {
			for _, k := range d.Saves[s] {
				out += fmt.Sprintf("e%d = %s\n", k, at)
			}
		}
		return out
	}
	order, of := startsOf(d)
	start := order[0]
	starts := map[int]bool{}
	for _, s := range order {
		starts[s] = true
	}
	next := func(s int) []int {
		out := make([]int, classes)
		for c := range classes {
			out[c] = d.Step(s, uint16(c))
		}
		return out
	}
	// loopOf gives the ASCII bytes that keep the automaton in s.
	loopOf := func(s int, next []int) (loop [2]uint64) {
		for b := range 128 {
			if next[d.ASCII[b]] == s {
				loop[b>>6] |= 1 << (b & 63)
			}
		}
		return loop
	}
	// Where all begin in one state that reads on, a match that ends before
	// the character just read goes on there with that character's class.
	reuse := len(order) == 1 && !settled(start) && loopOf(start, next(start)) == [2]uint64{}
	used := map[string]bool{}
	take := func(s int, kept bool) string {
		l := fmt.Sprintf("w%d", d.Win[s])
		if st := stays[d.Win[s]]; kept && reuse && st.ok && st.ascii == [2]uint64{} {
			l += "c"
		}
		used[l] = true
		return l
	}
	// ownEnd names the slot of the end of the match s settles on, where the
	// rule has one and the automaton follows it. A rule with a look behind
	// that the automaton does not track is only named.
	ownEnd := func(s int) string {
		if d.Named != nil && d.Win[s] >= 0 && flag(s, rt.Exact) {
			if g := stays[d.Win[s]].group; g != nil && g.end >= 0 {
				return edge{g.end, 0}.code(g.base)
			}
		}
		return ""
	}
	// Where a match may end long before the character read last, or none is
	// known to end, the code goes to one of ends, which has the sink note what
	// was read far ahead.
	ends, endNames := map[string]string{}, []string{}
	far := func(label, code string) string {
		if _, ok := ends[label]; !ok {
			ends[label] = code
			endNames = append(endNames, label)
		}
		return "goto " + label + "\n"
	}
	// settle writes what the settled state s, come to from state from, or
	// from no state at -1, gives.
	settle := func(from, s int) string {
		win := d.Win[s]
		if own := ownEnd(s); own != "" {
			late := ""
			if flag(s, rt.Past) && d.Late != nil {
				for _, k := range d.Late[s] {
					late += fmt.Sprintf("e%d = pos + n\n", k)
				}
			}
			return late + fmt.Sprintf("end = %s\n", own) + far(fmt.Sprintf("x%d", win), fmt.Sprintf("if end > at {\ngoto %s\n}\nreturn %d, end, at\n", take(s, false), win))
		}
		switch {
		case flag(s, rt.Past):
			if stay(s) {
				late := ""
				if d.Late != nil {
					for _, k := range d.Late[s] {
						late += fmt.Sprintf("e%d = pos + n\n", k)
					}
				}
				return late + fmt.Sprintf("end = pos + n\ngoto %s\n", take(s, false))
			}
			return fmt.Sprintf("return %d, pos + n, at\n", win)
		case flag(s, rt.Accept) && from >= 0:
			if !stay(s) {
				return fmt.Sprintf("return %d, pos, at\n", win)
			}
			if !starts[from] {
				return fmt.Sprintf("end = pos\ngoto %s\n", take(s, true))
			}
			return fmt.Sprintf("end = pos\nif end > at {\ngoto %s\n}\nreturn %d, end, at\n", take(s, true), win)
		case flag(s, rt.Exact):
			if stay(s) {
				return far(fmt.Sprintf("x%d", win), fmt.Sprintf("if end > at {\ngoto %s\n}\nreturn %d, end, at\n", take(s, false), win))
			}
			return far(fmt.Sprintf("x%d", win), fmt.Sprintf("return %d, end, at\n", win))
		}
		if from < 0 {
			return fmt.Sprintf("return %d, -1, at\n", win)
		}
		return "end = -1\n" + far(strings.Replace(fmt.Sprintf("n%d", win), "-", "_", 1), fmt.Sprintf("return %d, -1, at\n", win))
	}
	// to writes the move from state from to state s, past a character of
	// length n at pos.
	to := func(from, s int) string {
		switch {
		case settled(s):
			return saves(s, "pos") + settle(from, s)
		case flag(s, rt.Accept):
			return saves(s, "pos") + fmt.Sprintf("end = pos\npos += n\ngoto s%d\n", s)
		}
		return saves(s, "pos") + fmt.Sprintf("pos += n\ngoto s%d\n", s)
	}
	var body bytes.Buffer
	b := &body
	// begin writes the move to the start state s, before any character.
	begin := func(s int) {
		if settled(s) {
			b.WriteString(settle(-1, s))
		} else {
			fmt.Fprintf(b, "goto s%d\n", s)
		}
	}
	reset, slots := "at, end = pos, -1\n", ""
	for _, st := range stays {
		if g := st.group; g != nil {
			for k := range g.slots {
				slots += fmt.Sprintf("var e%d int\n_ = e%d\n", g.base+k, g.base+k)
				if g.needs[0]>>k&1 != 0 {
					reset += fmt.Sprintf("e%d = -1\n", g.base+k)
				}
			}
		}
	}
	b.WriteString(reset)
	if len(order) > 1 {
		fmt.Fprintf(b, "c = %d\nif pos > 0 {\nif b := t[pos-1]; b < 0x80 {\nc = d.ASCII[b]\n} else {\nc = d.ClassBefore(t, pos)\n}\n}\nswitch c {\n", d.End)
		for _, s := range order[1:] {
			fmt.Fprintf(b, "case %s:\n", strings.Join(of[s], ", "))
			begin(s)
		}
		b.WriteString("}\n")
	}
	begin(start)
	againAt := -1
	for s := range d.Win {
		if settled(s) {
			continue
		}
		fmt.Fprintf(b, "s%d:\n", s)
		next := next(s)
		// A run of ASCII bytes that keep the automaton in s.
		if loop := loopOf(s, next); loop != [2]uint64{} {
			after := saves(s, "pos - 1")
			if flag(s, rt.Accept) {
				after += "end = pos - 1\n"
			}
			if after != "" {
				b.WriteString("if from := pos; true {\n")
			}
			fmt.Fprintf(b, "for pos < len(t) && %s {\npos++\n}\n", g.span(loop, "t[pos]"))
			if after != "" {
				b.WriteString("if pos > from {\n" + after + "}\n}\n")
			}
		}
		b.WriteString("if pos < len(t) && t[pos] < 0x80 {\nc, n = d.ASCII[t[pos]], 1\n} else {\nc, n = d.ClassSlow(t, pos)\n}\n")
		if reuse && s == start {
			againAt = b.Len()
		}
		// The most common next state is the default.
		count := map[int]int{}
		var order []int
		for _, x := range next {
			if count[x] == 0 {
				order = append(order, x)
			}
			count[x]++
		}
		def := order[0]
		for _, x := range order {
			if count[x] > count[def] {
				def = x
			}
		}
		if len(order) == 1 {
			b.WriteString(to(s, def))
			continue
		}
		if tests := classTests(next, def, func(x int) string { return fmt.Sprintf("b%d_%d", s, x) }); tests != "" {
			fmt.Fprintf(b, "%sgoto o%d\n", tests, s)
			for _, x := range order {
				if x != def {
					fmt.Fprintf(b, "b%d_%d:\n%s", s, x, to(s, x))
				}
			}
			fmt.Fprintf(b, "o%d:\n%s", s, to(s, def))
			continue
		}
		b.WriteString("switch c {\n")
		for _, x := range order {
			if x == def {
				continue
			}
			b.WriteString("case ")
			sep := ""
			for c, y := range next {
				if y == x {
					fmt.Fprintf(b, "%s%d", sep, c)
					sep = ", "
				}
			}
			b.WriteString(":\n")
			b.WriteString(to(s, x))
		}
		b.WriteString("}\n")
		b.WriteString(to(s, def))
	}
	for _, l := range endNames {
		fmt.Fprintf(b, "%s:\nif pos-at > rt.FarAhead && pos-end > rt.FarAhead {\ng.Waste(pos - max(end, at))\n}\n%s", l, ends[l])
	}
	// A match of rule i whose step is only a token goes on here with the
	// next one: wIc where c is the class of the character at end.
	more, again, runs := false, false, false
	for i, st := range stays {
		for _, kept := range []string{"", "c"} {
			l := fmt.Sprintf("w%d%s", i, kept)
			if !used[l] {
				continue
			}
			fmt.Fprintf(b, "%s:\n", l)
			if st.ascii != [2]uint64{} {
				scan := fmt.Sprintf("for end < g.End && %s {\nend++\n}\n", g.span(st.ascii, "t[end]"))
				if p := pairsOf(d, i, st); p != nil {
					fmt.Fprintf(b, "for {\n%sif end+1 >= g.End || %s == 0 {\nbreak\n}\n", scan, g.pair(p))
					if p.after != ([2]uint64{^uint64(0), ^uint64(0)}) {
						fmt.Fprintf(b, "if !(%s) {\nbreak\n}\n", g.span(p.after, "t[end-1]"))
					}
					b.WriteString("end++\n}\n")
				} else {
					b.WriteString(scan)
				}
			}
			if st.token && st.run {
				runs = true
				fmt.Fprintf(b, "if run == %d && at == last {\ng.Out[len(g.Out)-1].End = int32(end)\n} else {\ng.Out = append(g.Out, rt.Span{Type: %d, Start: int32(at), End: int32(end)})\n}\nrun, last = %d, end\n", i, st.typ, i)
			} else if st.token {
				fmt.Fprintf(b, "g.Out = append(g.Out, rt.Span{Type: %d, Start: int32(at), End: int32(end)})\n", st.typ)
			}
			if st.run {
				// The run goes on past the bounds, as in the loop.
				fmt.Fprintf(b, "if end >= g.Limit || len(g.Out) >= g.Batch {\npos = g.More(%d, t, end)\n", i)
				if st.token {
					b.WriteString("g.Out[len(g.Out)-1].End = int32(pos)\n")
				}
				b.WriteString("return -1, -1, pos\n}\n")
			}
			if st.group != nil {
				g := st.group
				for _, pt := range g.parts {
					from, to, taken := pt.from.code(g.base), pt.to.code(g.base), pt.taken(g.base)
					put := fmt.Sprintf("g.Out = append(g.Out, rt.Span{Type: %d, Start: int32(%s), End: int32(%s)})\n", pt.typ, from, to)
					other := ""
					if pt.kid >= 0 {
						put = fmt.Sprintf("g.Emit(%s.Emit.Kids[%d], t, %s, %s)\n", st.name, pt.kid, from, to)
						other = fmt.Sprintf(" else {\ng.Emit(%s.Emit.Kids[%d], t, at, at)\n}", st.name, pt.kid)
					}
					if taken == "" || pt.kid >= 0 && !pt.opt {
						b.WriteString(put)
						continue
					}
					fmt.Fprintf(b, "if %s {\n%s}%s\n", taken, put, other)
				}
				if !st.ok {
					fmt.Fprintf(b, "return %d, end, at\n", i)
					continue
				}
			}
			if kept == "" {
				more = true
				b.WriteString("goto more\n")
			} else {
				again = true
				b.WriteString("goto morec\n")
			}
		}
	}
	if more {
		b.WriteString("more:\npos = end\nif pos < g.Limit && len(g.Out) < g.Batch {\ngoto begin\n}\nreturn -1, -1, pos\n")
	}
	if again {
		b.WriteString("morec:\nif pos < g.Limit && len(g.Out) < g.Batch {\n" + reset + "goto again\n}\nreturn -1, -1, pos\n")
	}
	fmt.Fprintf(w, "func %s(d *rt.DFA, t string, pos int, g *rt.Sink) (int, int, int) {\nvar at, end, n int\nvar c uint16\n_, _, _, _ = at, end, c, n\n%s", name, slots)
	if runs {
		// The run rule whose token was the last one given, and where it ended.
		w.WriteString("run, last := -1, -1\n")
	}
	if more {
		w.WriteString("begin:\n")
	}
	if again {
		w.Write(body.Bytes()[:againAt])
		w.WriteString("again:\n")
		w.Write(body.Bytes()[againAt:])
	} else {
		w.Write(body.Bytes())
	}
	w.WriteString("}\n\n")
}
