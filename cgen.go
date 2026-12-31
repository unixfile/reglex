package main

import (
	"bytes"
	"cmp"
	"embed"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// cgen writes one lexer as C, for the runtime in crt/.
type cgen struct {
	sets  map[string]string
	nums  map[string]string // the tables of numbers written, by type and content
	deps  map[string]string // the rx_deps written, by content
	defs  bytes.Buffer
	decls bytes.Buffer
	funcs bytes.Buffer
	parts map[int]*wordPart // the word lists of the rule being written
	spans [][2]uint64       // the sets of ASCII characters that scans take, eight to a table
}

// cName makes a C name of an XML file's, eg c_ of c#.
func cName(file string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			return r
		}
		return '_'
	}, strings.ToLower(file))
}

// cIdent is the C name of a lexer's file, eg rx_lexer_c_ for c#.
func cIdent(file string) string { return "rx_lexer_" + cName(file) }

// cString writes s as a C string literal, with every byte past ASCII as
// an octal escape.
func cString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20 || c >= 0x7f:
			fmt.Fprintf(&b, "\\%03o", c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// writeC gives the C source of l, which defines the lexer as ident, with
// automata of at most codeStates states as code.
func writeC(l *lexer, ident string, codeStates int) ([]byte, error) {
	g := &cgen{sets: map[string]string{}, nums: map[string]string{}}
	names := slices.Sorted(func(yield func(string) bool) {
		for s := range l.states {
			if !yield(s) {
				return
			}
		}
	})
	// A move or a usingself may name a state the file lacks, and the loop
	// starts at root: each gets an index, and lexing into it is trouble.
	index := map[string]int{}
	for _, s := range names {
		index[s] = len(index)
	}
	var unknown []string
	need := func(s string) {
		if _, ok := index[s]; !ok && s != "" && !slices.Contains(unknown, s) {
			unknown = append(unknown, s)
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
	slices.Sort(unknown)
	for _, s := range unknown {
		index[s] = len(index)
	}

	var tables bytes.Buffer
	w := &tables
	for i, ru := range order {
		name := fmt.Sprintf("m%d", i)
		if err := g.rule(name, ru.prog); err != nil {
			return nil, fmt.Errorf("%s: %w", ru.pattern, err)
		}
		mv := "NULL"
		if len(ru.moves) > 0 {
			mv = fmt.Sprintf("r%d_mv", i)
			fmt.Fprintf(w, "static const rx_move %s[] = {", mv)
			for _, m := range ru.moves {
				st := -1
				if m.pop == 0 && !m.check && m.state != "" {
					st = index[m.state]
				}
				fmt.Fprintf(w, "{%d, %d, %d}, ", st, m.pop, b2i(m.check))
			}
			w.WriteString("};\n")
		}
		em := "NULL"
		if ru.emit != nil {
			em = "&" + g.emitter(w, fmt.Sprintf("e%d", i), ru.emit, index)
		}
		tokens := "NULL"
		if groupsAsGo(ru) {
			tokens = fmt.Sprintf("t%d", i)
			g.groupTokens(tokens, ru.emit)
		}
		fmt.Fprintf(w, "static const rx_rule r%d = {%s, %d, %d, %s, %d, %s, %s, %s};\n", i, name, ru.prog.regs, ru.prog.groups, mv, len(ru.moves), em, cEmits(ru), tokens)
	}
	lists := &cLists{at: map[string]int{}}
	for k, s := range names {
		rules := l.states[s]
		if len(rules) == 0 {
			continue
		}
		fmt.Fprintf(w, "static const rx_rule *const st%d[] = {", k)
		for _, ru := range rules {
			fmt.Fprintf(w, "&r%d, ", ids[ru])
		}
		w.WriteString("};\n")
		at, runs := dispatchOf(rules)
		fmt.Fprintf(w, "static const uint32_t st%d_at[] = {", k)
		for _, list := range at {
			fmt.Fprintf(w, "%d, ", lists.add(list))
		}
		w.WriteString("};\n")
		if runs != nil {
			for i, ru := range runs {
				if ru != nil {
					fmt.Fprintf(w, "static const rx_onerun st%d_run%d = {%s, %d, &%s};\n", k, i, g.span(ru.ascii), b2i(ru.other), g.set(ru.one))
				}
			}
			fmt.Fprintf(w, "static const rx_onerun *const st%d_runs[] = {", k)
			for i, ru := range runs {
				if ru != nil {
					fmt.Fprintf(w, "&st%d_run%d, ", k, i)
				} else {
					w.WriteString("NULL, ")
				}
			}
			w.WriteString("};\n")
		}
	}
	w.WriteString("static const int32_t lists[] = {")
	for i, v := range lists.flat {
		if i%32 == 0 {
			w.WriteString("\n\t")
		}
		fmt.Fprintf(w, "%d, ", v)
	}
	if len(lists.flat) == 0 {
		w.WriteString("0")
	}
	w.WriteString("\n};\n")
	// States with the same rules share an automaton, as in gen.go.
	autos := map[string]string{}
	dfaOf := map[string]string{}
	groupsOf := map[string][]*grouping{}
	followOf := map[string]string{} // the function that follows an automaton's matches, where it does
	for k, s := range names {
		var key strings.Builder
		for _, ru := range l.states[s] {
			fmt.Fprintf(&key, "%d,", ids[ru])
		}
		name, ok := autos[key.String()]
		if !ok {
			if d, groups := cAutomaton(l.states[s], codeStates); d != nil {
				name = fmt.Sprintf("a%d", len(autos))
				groupsOf[name] = groups
				g.writeCDFA(w, name, d, codeStates, cStays(l.states[s], groups, func(ru *rule) string { return fmt.Sprintf("r%d", ids[ru]) }))
				if d.Named != nil {
					followOf[name] = "rx_dfa_run_end"
					if len(d.Win) <= codeStates {
						followOf[name] = name + "_run"
					} else if slotsOf(groups) >= 0 {
						followOf[name] = "rx_dfa_run_groups"
					}
				}
			}
			autos[key.String()] = name
		}
		dfaOf[s] = name
		if followOf[name] != "" {
			_, runs := dispatchOf(l.states[s])
			fmt.Fprintf(w, "static const rx_step st%d_steps[] = {", k)
			for i, ru := range l.states[s] {
				w.WriteString(cStep(ru, runs != nil && runs[i] != nil, groupsOf[name][i] != nil, k, index) + ", ")
			}
			w.WriteString("};\n")
		}
	}
	w.WriteString("static const rx_state states[] = {\n")
	for k, s := range names {
		if len(l.states[s]) == 0 {
			fmt.Fprintf(w, "\t{%s, NULL, 0, NULL, NULL, NULL, NULL, NULL, NULL},\n", cString(s))
			continue
		}
		_, runs := dispatchOf(l.states[s])
		rs := "NULL"
		if runs != nil {
			rs = fmt.Sprintf("st%d_runs", k)
		}
		dfa := "NULL"
		if dfaOf[s] != "" {
			dfa = "&" + dfaOf[s]
		}
		steps, follow := "NULL", "NULL"
		if f := followOf[dfaOf[s]]; f != "" {
			steps, follow = fmt.Sprintf("st%d_steps", k), f
		}
		fmt.Fprintf(w, "\t{%s, st%d, %d, lists, st%d_at, %s, %s, %s, %s},\n", cString(s), k, len(l.states[s]), k, rs, dfa, steps, follow)
	}
	for _, s := range unknown {
		fmt.Fprintf(w, "\t{%s, NULL, -1, NULL, NULL, NULL, NULL, NULL, NULL},\n", cString(s))
	}
	w.WriteString("};\n\n")
	delegate := "NULL"
	if l.delegate != "" {
		delegate = cString(l.delegate)
	}
	fmt.Fprintf(w, "const rx_lexer %s = {%s, %s, %d, states, %d, %d};\n", ident, cString(l.name), delegate, b2i(l.ensureNL), len(index), index["root"])

	var out bytes.Buffer
	fmt.Fprintf(&out, "/* %s */\n\n#include \"reglex.h\"\n\n", header("the XML file for "+strings.ReplaceAll(l.name, "*/", "* /")))
	g.writeSpans(&out)
	out.Write(g.defs.Bytes())
	out.WriteString("\n")
	out.Write(g.decls.Bytes())
	out.WriteString("\n")
	out.Write(g.funcs.Bytes())
	out.Write(tables.Bytes())
	return out.Bytes(), nil
}

// cStep gives ru's rx_step in state self, as rt's makeSteps decides it.
// Where the automaton gives the tokens of ru's groups, the step gives none.
func cStep(ru *rule, run, grouped bool, self int, index map[string]int) string {
	emits, typ := cEmits(ru), 0
	if grouped {
		emits = "RX_EMIT_NONE"
	}
	if emits == "RX_EMIT_TOKEN" {
		typ = int(ru.emit.typ)
	}
	kind, state := "RX_STEP_OTHER", 0
	if emits != "RX_EMIT_OTHER" {
		// The stack is never empty before a rule's first move, so check
		// asks nothing of it.
		switch {
		case len(ru.moves) == 0:
			kind = "RX_STEP_STAY"
		case len(ru.moves) > 1 || ru.moves[0].pop > 1:
		case ru.moves[0].pop == 1:
			kind = "RX_STEP_POP"
		case ru.moves[0].check:
			kind = "RX_STEP_STAY"
		case ru.moves[0].state == "":
			kind, state = "RX_STEP_PUSH", self
		default:
			kind, state = "RX_STEP_PUSH", index[ru.moves[0].state]
		}
	}
	return fmt.Sprintf("{%s, %d, %d, %d, %d, %d}", kind, b2i(emits == "RX_EMIT_TOKEN"), b2i(run), b2i(emits == "RX_EMIT_WHOLE"), typ, state)
}

// cEmits gives how ru gives its tokens, as the C runtime's RX_EMIT_ names
// it and rt's loop decides it.
func cEmits(ru *rule) string {
	switch e := ru.emit; {
	case e == nil, e.kind == "token" && e.typ == chroma.Ignore:
		return "RX_EMIT_NONE"
	case e.kind == "token":
		return "RX_EMIT_TOKEN"
	case e.kind == "using", e.kind == "usingself":
		return "RX_EMIT_WHOLE"
	}
	return "RX_EMIT_OTHER"
}

// cLists holds a lexer's lists of rules, each its length and then its
// indexes, sharing equal lists.
type cLists struct {
	flat []int
	at   map[string]int
}

// add gives where list starts in flat.
func (c *cLists) add(list []int) int {
	key := fmt.Sprint(list)
	if at, ok := c.at[key]; ok {
		return at
	}
	at := len(c.flat)
	c.at[key] = at
	c.flat = append(c.flat, len(list))
	c.flat = append(c.flat, list...)
	return at
}

// cOneRun is a rule's run as the C runtime's rx_onerun holds it.
type cOneRun struct {
	ascii [2]uint64
	other bool
	one   *runeSet
}

// dispatchOf gives, for each ASCII character and then for any character
// past ASCII, the rules of a state that can match before it, in order, as
// rt's cstate.lists does; and the run of each rule that takes one
// character, as cstate.makeRuns does, or nil when no rule has one.
func dispatchOf(rules []*rule) (at [129][]int, runs []*cOneRun) {
	firsts := make([]*runeSet, len(rules))
	for i, ru := range rules {
		firsts[i] = first(ru.prog, 0)
	}
	for c := range 129 {
		list := []int{}
		for i, f := range firsts {
			switch {
			case f == nil, c < 128 && f.ascii[c>>6]>>(c&63)&1 != 0, c == 128 && len(f.ranges) > 0:
				list = append(list, i)
			}
		}
		at[c] = list
	}
	for i, ru := range rules {
		one := oneChar(ru.prog)
		if one == nil || len(ru.moves) > 0 {
			continue
		}
		// Another lexer may give a run of characters other tokens than each
		// by itself.
		if emits := cEmits(ru); emits == "RX_EMIT_OTHER" || emits == "RX_EMIT_WHOLE" {
			continue
		}
		r := &cOneRun{one: one}
		for c := range 128 {
			if l := at[c]; one.ascii[c>>6]>>(c&63)&1 != 0 && l[0] == i {
				r.ascii[c>>6] |= 1 << (c & 63)
			}
		}
		r.other = len(one.ranges) > 0 && at[128][0] == i
		if r.ascii == [2]uint64{} && !r.other {
			continue
		}
		if runs == nil {
			runs = make([]*cOneRun, len(rules))
		}
		runs[i] = r
	}
	return at, runs
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

var emitKinds = map[string]string{"token": "RX_TOKEN", "bygroups": "RX_BYGROUPS", "using": "RX_USING", "usingself": "RX_USINGSELF", "usingbygroup": "RX_USINGBYGROUP"}

// emitter writes e as a static rx_emitter named name, its kids first.
func (g *cgen) emitter(w *bytes.Buffer, name string, e *emitter, index map[string]int) string {
	kids := "NULL"
	if len(e.kids) > 0 {
		var refs []string
		for i, k := range e.kids {
			refs = append(refs, "&"+g.emitter(w, fmt.Sprintf("%s_%d", name, i), k, index))
		}
		kids = name + "_k"
		fmt.Fprintf(w, "static const rx_emitter *const %s[] = {%s};\n", kids, strings.Join(refs, ", "))
	}
	remap := "NULL"
	if len(e.remap) > 0 {
		remap = name + "_rm"
		fmt.Fprintf(w, "static const int32_t %s[] = {", remap)
		for _, rm := range e.remap {
			fmt.Fprintf(w, "%d, %d, ", int(rm[0]), int(rm[1]))
		}
		w.WriteString("};\n")
	}
	lexer, state := "NULL", 0
	switch e.kind {
	case "using":
		lexer = cString(e.name)
	case "usingself":
		state = index[e.name]
	}
	fmt.Fprintf(w, "static const rx_emitter %s = {%s, %d, %s, %d, %s, %d, %d, %d, %s, %d};\n",
		name, emitKinds[e.kind], int(e.typ), lexer, state, kids, len(e.kids), e.lexer, e.code, remap, len(e.remap))
	return name
}

// table writes a static table of the numbers in body and gives its name, or
// the name of the one that holds the same already. A table of a set and one
// of an automaton never share, since their numbers are written differently.
func (g *cgen) table(w *bytes.Buffer, typ, name, body string) string {
	key := typ + body
	if old, ok := g.nums[key]; ok {
		return old
	}
	g.nums[key] = name
	fmt.Fprintf(w, "static const %s %s[] = {%s};\n", typ, name, body)
	return name
}

// set names a static rx_set that holds s.
func (g *cgen) set(s *runeSet) string {
	if name, ok := g.sets[s.key()]; ok {
		return name
	}
	name := fmt.Sprintf("s%d", len(g.sets))
	g.sets[s.key()] = name
	ranges := "NULL"
	if len(s.ranges) > 0 {
		var b strings.Builder
		for i, r := range s.ranges {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "%#x", r)
		}
		ranges = g.table(&g.defs, "int32_t", name+"_r", b.String())
	}
	fmt.Fprintf(&g.defs, "static const rx_set %s = {{%#xULL, %#xULL}, %s, %d};\n", name, s.ascii[0], s.ascii[1], ranges, len(s.ranges))
	return name
}

// test gives the C test of c in s.
func (g *cgen) test(s *runeSet, c string) string {
	if s.empty() {
		return "0"
	}
	if cs := s.chars(); cs != nil {
		var parts []string
		for _, r := range cs {
			parts = append(parts, fmt.Sprintf("%s == %d", c, r))
		}
		return "(" + strings.Join(parts, " || ") + ")"
	}
	return "rx_has(&" + g.set(s) + ", " + c + ")"
}

// cond is test as the whole condition of an if, without its own
// parentheses, which Clang warns of around one ==.
func (g *cgen) cond(s *runeSet, c string) string {
	t := g.test(s, c)
	if strings.HasPrefix(t, "(") {
		return t[1 : len(t)-1]
	}
	return t
}

var cOpNames = []string{"RX_CHAR", "RX_SPLIT", "RX_JMP", "RX_MATCH", "RX_SAVE", "RX_CAP", "RX_MOVED", "RX_LOOK", "RX_CUT", "RX_SAME", "RX_AT"}

// rule writes the matcher of p as the function name and one function for
// each body of a look or cut, or as instructions past maxInline.
func (g *cgen) rule(name string, p *prog) error {
	w := &g.funcs
	start := func() {
		fmt.Fprintf(w, "static int %s(rx_m *m, int32_t pos) {\n", name)
		if f := first(p, 0); f != nil {
			fmt.Fprintf(w, "\tint32_t c = rx_next(m, pos);\n\tif (!%s)\n\t\treturn 0;\n", g.test(f, "c"))
		}
	}
	// As in gen.go, word lists become tries only in a rule too large to
	// write as code.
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
		var b bytes.Buffer
		fmt.Fprintf(&b, "static const rx_inst %s_prog[] = {\n", name)
		for pc := range p.code {
			in := &p.code[pc]
			set := "NULL"
			if in.op == opChar {
				set = "&" + g.set(in.class.runes())
			}
			fmt.Fprintf(&b, "\t{%s, %d, %d, %d, %d, %d, %d, %d, %d, %s, %s},\n", cOpNames[in.op], b2i(in.back), b2i(in.not), b2i(in.fold), b2i(in.memo), b2i(in.all), b2i(in.yes), in.x, in.y, set, g.dep(in))
		}
		b.WriteString("};\n")
		g.defs.Write(b.Bytes())
		start()
		fmt.Fprintf(w, "\treturn rx_prog_match(%s_prog, %d, m, pos);\n}\n\n", name, len(p.code))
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
	for _, e := range entries {
		fmt.Fprintf(&g.decls, "static int32_t %s_%d(rx_m *m, int32_t pos);\n", name, e)
	}
	start()
	fmt.Fprintf(w, "\treturn %s_0(m, pos) >= 0;\n}\n\n", name)
	for _, e := range entries {
		g.entry(name, p, e)
	}
	return nil
}

// dep gives a pointer to the variable that holds what the split in depends on,
// or NULL.
func (g *cgen) dep(in *inst) string {
	if len(in.of) == 0 {
		return "NULL"
	}
	key := fmt.Sprint(in.of)
	if in.need != nil {
		key += fmt.Sprintf(" %d %q %q %d %x", in.need.Group, in.need.Pre, in.need.Post, in.need.From, in.need.Stop)
	}
	name, ok := g.deps[key]
	if !ok {
		name = fmt.Sprintf("dep%d", len(g.deps))
		if g.deps == nil {
			g.deps = map[string]string{}
		}
		g.deps[key] = name
		need := "NULL"
		if n := in.need; n != nil {
			text := func(field, s string) string {
				if s == "" {
					return "NULL, 0"
				}
				var chars []string
				for _, r := range s {
					chars = append(chars, fmt.Sprint(r))
				}
				fmt.Fprintf(&g.defs, "static const int32_t %s_%s[] = {%s};\n", name, field, strings.Join(chars, ", "))
				return fmt.Sprintf("%s_%s, %d", name, field, len(chars))
			}
			pre, post := text("pre", n.Pre), text("post", n.Post)
			fmt.Fprintf(&g.defs, "static const rx_need %s_need = {%d, %s, %s, %d, {%#xu, %#xu}};\n", name, n.Group, pre, post, n.From, n.Stop[0], n.Stop[1])
			need = "&" + name + "_need"
		}
		var of []string
		for _, n := range in.of {
			of = append(of, fmt.Sprint(n))
		}
		fmt.Fprintf(&g.defs, "static const int32_t %s_of[] = {%s};\nstatic const rx_dep %s = {%s_of, %d, %s};\n", name, strings.Join(of, ", "), name, name, len(in.of), need)
	}
	return "&" + name
}

// entry writes the run of p from e as gen.go's entry does in Go: a label
// for each instruction a run comes to, goto for a jump, and a switch on
// the instruction of a branch it goes back to.
func (g *cgen) entry(name string, p *prog, e int) {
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
	usesScope, yes := false, false
	jump := func(from, to int) {
		if next[from] != to {
			labels[to] = true
			fmt.Fprintf(&body, "\tgoto L%d;\n", to)
		}
	}
	push := func(pc int) {
		if !slices.Contains(pushed, pc) {
			pushed = append(pushed, pc)
			labels[pc] = true
		}
		fmt.Fprintf(&body, "\trx_push(m, %d, pos);\n", pc)
	}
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
	for i := 0; i < len(pcs); i++ {
		pc := pcs[i]
		fmt.Fprintf(&body, "L%d:;\n", pc)
		in := &p.code[pc]
		// A word list is a walk of its trie: the run goes on at the first
		// end and leaves the others to try if that fails.
		if w := g.parts[pc]; w != nil {
			wname := fmt.Sprintf("%s_w%d", name, pc)
			g.writeWords(wname, w)
			if !slices.Contains(pushed, w.exit) {
				pushed = append(pushed, w.exit)
			}
			labels[w.exit] = true
			fmt.Fprintf(&body, "\tif ((to = rx_words_ends(m, &%s, pos)) == 0)\n\t\tgoto fail;\n\tfor (int32_t k = to - 1; k > 0; k--)\n\t\trx_push(m, %d, m->ends[k]);\n\tpos = m->ends[0];\n\tgoto L%d;\n", wname, w.exit, w.exit)
			continue
		}
		// A greedy loop of one set that need not give back takes all it
		// can.
		if possessive(p, pc) && i+1 < len(pcs) && pcs[i+1] == pc+1 {
			g.charTest(&body, p, pc)
			fmt.Fprintf(&body, "L%d:;\n", pc+1)
			g.takeAll(&body, p, pc)
			i++
			jump(pc+1, pc+2)
			continue
		}
		// A run of characters is one test.
		if n := 1; forward(pc) {
			for i+n < len(pcs) && pcs[i+n] == pc+n && forward(pc+n) && !targets[pc+n] {
				n++
			}
			if n > 1 {
				var tests []string
				for k := range n {
					tests = append(tests, g.test(p.code[pc+k].class.runes(), fmt.Sprintf("t[pos + %d]", k)))
				}
				fmt.Fprintf(&body, "\tif (pos + %d > tn || !(%s))\n\t\tgoto fail;\n\tpos += %d;\n", n, strings.Join(tests, " && "), n)
				i += n - 1
				jump(pcs[i], pcs[i]+1)
				continue
			}
		}
		switch in.op {
		case opChar:
			s := in.class.runes()
			if in.back {
				fmt.Fprintf(&body, "\tif (pos == 0 || !%s)\n\t\tgoto fail;\n\tpos--;\n", g.test(s, "t[pos - 1]"))
			} else {
				fmt.Fprintf(&body, "\tif (pos >= tn || !%s)\n\t\tgoto fail;\n\tpos++;\n", g.test(s, "t[pos]"))
			}
			jump(pc, pc+1)
		case opSplit:
			if in.memo {
				usesScope = true
				fmt.Fprintf(&body, "\tif (rx_late(m)) {\n\t\tif (rx_spent(m))\n\t\t\treturn -1;\n\t\tint was = rx_been(m, %d, pos, %d, %s);\n\t\tif (was == RX_FAILS)\n\t\t\tgoto fail;\n", pc, len(p.code), g.dep(in))
				if in.yes {
					yes = true
					body.WriteString("\t\tif (was == RX_HOLDS) {\n\t\t\tm->nstack = base;\n\t\t\treturn pos;\n\t\t}\n")
				}
				body.WriteString("\t}\n")
			} else {
				body.WriteString("\tif (rx_late(m) && rx_spent(m))\n\t\treturn -1;\n")
			}
			fx, fy := first(p, in.x), first(p, in.y)
			if fx != nil || fy != nil {
				body.WriteString("\tc = rx_next(m, pos);\n")
			}
			switch {
			case fx != nil && fy != nil:
				fmt.Fprintf(&body, "\tif (%s) {\n\tif (%s) {\n", g.cond(fx, "c"), g.cond(fy, "c"))
				push(in.y)
				body.WriteString("\t}\n")
				labels[in.x] = true
				fmt.Fprintf(&body, "\tgoto L%d;\n\t}\n\tif (%s)\n\t\tgoto L%d;\n\tgoto fail;\n", in.x, g.cond(fy, "c"), in.y)
				labels[in.y] = true
			case fx != nil:
				labels[in.y] = true
				fmt.Fprintf(&body, "\tif (!%s)\n\t\tgoto L%d;\n", g.test(fx, "c"), in.y)
				push(in.y)
				jump(pc, in.x)
			case fy != nil:
				fmt.Fprintf(&body, "\tif (%s) {\n", g.cond(fy, "c"))
				push(in.y)
				body.WriteString("\t}\n")
				jump(pc, in.x)
			default:
				push(in.y)
				jump(pc, in.x)
			}
		case opJmp:
			labels[in.x] = true
			fmt.Fprintf(&body, "\tgoto L%d;\n", in.x)
		case opMatch:
			body.WriteString("\tm->nstack = base;\n\treturn pos;\n")
		case opSave:
			fmt.Fprintf(&body, "\trx_set_reg(m, %d, pos);\n", in.x)
			jump(pc, pc+1)
		case opCap:
			fmt.Fprintf(&body, "\trx_group(m, %d, %d, pos);\n", in.x, in.y)
			jump(pc, pc+1)
		case opMoved:
			labels[in.y] = true
			fmt.Fprintf(&body, "\tif (pos != m->regs[%d])\n\t\tgoto L%d;\n", in.x, in.y)
			jump(pc, pc+1)
		case opLook:
			fmt.Fprintf(&body, "\tbefore = rx_mark(m);\n\tfound = %s_%d(m, pos) >= 0;\n\tif (m->slow)\n\t\treturn -1;\n", name, in.x)
			if in.not {
				body.WriteString("\tif (found) {\n\t\trx_undo(m, before);\n\t\tgoto fail;\n\t}\n")
			} else {
				body.WriteString("\tif (!found)\n\t\tgoto fail;\n")
			}
			jump(pc, in.y)
		case opCut:
			if simpleCut(p, pc) {
				g.inlineCut(&body, p, pc)
				jump(pc, in.y)
				break
			}
			fmt.Fprintf(&body, "\tto = %s_%d(m, pos);\n\tif (m->slow)\n\t\treturn -1;\n\tif (to < 0)\n\t\tgoto fail;\n\tpos = to;\n", name, in.x)
			jump(pc, in.y)
		case opSame:
			fmt.Fprintf(&body, "\tif ((to = rx_same(m, %d, %d, %d, pos)) < 0)\n\t\tgoto fail;\n\tpos = to;\n", in.x, b2i(in.back), b2i(in.fold))
			jump(pc, pc+1)
		case opAt:
			if in.x == atRuleStart && e == 0 && free[pc] {
				// Nothing is taken yet, so the position is the rule's start.
				jump(pc, pc+1)
				break
			}
			fmt.Fprintf(&body, "\tif (!rx_at(m, %d, pos))\n\t\tgoto fail;\n", in.x)
			jump(pc, pc+1)
		}
	}
	w := &g.funcs
	fn := fmt.Sprintf("%s_%d", name, e)
	if usesScope {
		// Every way out ends the run for what rx_been noted in it.
		fmt.Fprintf(w, "static int32_t %s_run(rx_m *m, int32_t pos);\n\n", fn)
		matched := "rx_leave"
		if yes {
			matched = "rx_hold"
		}
		fmt.Fprintf(w, "static int32_t %s(rx_m *m, int32_t pos) {\n\tint32_t noted = rx_enter(m);\n\tint32_t r = %s_run(m, pos);\n\tif (r >= 0)\n\t\t%s(m, noted);\n\telse\n\t\trx_keep(m, noted);\n\treturn r;\n}\n\n", fn, fn, matched)
		fn += "_run"
	}
	fmt.Fprintf(w, "static int32_t %s(rx_m *m, int32_t pos) {\n", fn)
	w.WriteString("\tconst int32_t *t = m->text;\n\tint32_t tn = m->n, base = m->nstack, mark = rx_mark(m);\n\tint32_t c = 0, to = 0, before = 0, from = 0, stop = 0;\n\tint found = 0;\n\t(void)from, (void)stop, (void)t, (void)tn, (void)base, (void)mark, (void)c, (void)to, (void)before, (void)found;\n")
	// The labels of instructions nothing jumps to are dropped.
	for _, line := range strings.SplitAfter(body.String(), "\n") {
		var pc int
		if n, _ := fmt.Sscanf(line, "L%d:;\n", &pc); n == 1 && strings.HasSuffix(line, ":;\n") && !labels[pc] {
			continue
		}
		w.WriteString(line)
	}
	if strings.Contains(body.String(), "goto fail;") {
		w.WriteString("fail:\n")
	}
	if len(pushed) == 0 {
		w.WriteString("\trx_undo(m, mark);\n\treturn -1;\n}\n\n")
		return
	}
	w.WriteString("\tif (m->nstack == base || (rx_late(m) && rx_spent(m))) {\n\t\tm->nstack = base;\n\t\trx_undo(m, mark);\n\t\treturn -1;\n\t}\n\t{\n\t\trx_branch b = rx_pop(m);\n\t\tpos = b.pos;\n\t\tswitch (b.pc) {\n")
	slices.Sort(pushed)
	for _, pc := range pushed {
		fmt.Fprintf(w, "\t\tcase %d:\n\t\t\tgoto L%d;\n", pc, pc)
	}
	w.WriteString("\t\t}\n\t}\n\tabort();\n}\n\n")
}

// writeWords writes the trie of w's words as the static rx_words name, as
// words.go's writeWords does in Go.
func (g *cgen) writeWords(name string, w *wordPart) {
	type node struct {
		kids map[string]int
		keys []string
		sets []*runeSet
		term int
	}
	nodes := []*node{{kids: map[string]int{}, term: -1}}
	for i, word := range w.words {
		at := 0
		for _, s := range word {
			k := s.key()
			next, ok := nodes[at].kids[k]
			if !ok {
				next = len(nodes)
				nodes = append(nodes, &node{kids: map[string]int{}, term: -1})
				nodes[at].kids[k] = next
				nodes[at].keys = append(nodes[at].keys, k)
				nodes[at].sets = append(nodes[at].sets, s)
			}
			at = next
		}
		if nodes[at].term < 0 {
			nodes[at].term = i
		}
	}
	setIndex := map[string]int{}
	var sets []string
	var off, edgeSet, edgeTo, term []int
	for _, n := range nodes {
		off = append(off, len(edgeSet))
		term = append(term, n.term)
		for i, k := range n.keys {
			si, ok := setIndex[k]
			if !ok {
				si = len(sets)
				setIndex[k] = si
				sets = append(sets, "&"+g.set(n.sets[i]))
			}
			edgeSet = append(edgeSet, si)
			edgeTo = append(edgeTo, n.kids[k])
		}
	}
	off = append(off, len(edgeSet))
	d := &g.defs
	ints := func(field string, xs []int) {
		fmt.Fprintf(d, "static const int32_t %s_%s[] = {", name, field)
		for i, x := range xs {
			if i%32 == 0 {
				d.WriteString("\n\t")
			}
			fmt.Fprintf(d, "%d, ", x)
		}
		if len(xs) == 0 {
			d.WriteString("0")
		}
		d.WriteString("\n};\n")
	}
	ints("off", off)
	ints("eset", edgeSet)
	ints("eto", edgeTo)
	ints("term", term)
	fmt.Fprintf(d, "static const rx_set *const %s_sets[] = {", name)
	for i, s := range sets {
		if i%16 == 0 {
			d.WriteString("\n\t")
		}
		fmt.Fprintf(d, "%s, ", s)
	}
	if len(sets) == 0 {
		d.WriteString("NULL")
	}
	d.WriteString("\n};\n")
	fmt.Fprintf(d, "static const rx_words %s = {%s_off, %s_eset, %s_eto, %s_term, %s_sets};\n", name, name, name, name, name, name)
}

// writeCDFA writes d as the static rx_dfa name, with the loops rt's
// findLoops finds at run time.
func (g *cgen) writeCDFA(w *bytes.Buffer, name string, d *rt.DFA, codeStates int, stays []cStay) {
	nums := func(field, typ string, n int, at func(i int) int64) string {
		if n == 0 {
			return "NULL"
		}
		var b strings.Builder
		for i := range n {
			if i%32 == 0 {
				b.WriteString("\n\t")
			}
			fmt.Fprintf(&b, "%d, ", at(i))
		}
		return g.table(w, typ, name+"_"+field, b.String()+"\n")
	}
	// The ASCII characters after which each state that reads on stays.
	loop := make([]int, len(d.Win))
	var loops [][2]uint64
	for s := range d.Win {
		loop[s] = -1
		if d.Win[s] != -2 {
			continue
		}
		var l [2]uint64
		for c := range 128 {
			if d.Step(s, d.ASCII[c]) == s {
				l[c>>6] |= 1 << (c & 63)
			}
		}
		if l != [2]uint64{} {
			loop[s] = len(loops)
			loops = append(loops, l)
		}
	}
	ranges := nums("ranges", "int32_t", len(d.Ranges), func(i int) int64 { return int64(d.Ranges[i]) })
	rclass := nums("rclass", "uint16_t", len(d.RangeClass), func(i int) int64 { return int64(d.RangeClass[i]) })
	start := nums("start", "uint16_t", len(d.Start), func(i int) int64 { return int64(d.Start[i]) })
	win := nums("win", "int16_t", len(d.Win), func(i int) int64 { return int64(d.Win[i]) })
	named := nums("named", "int16_t", len(d.Named), func(i int) int64 { return int64(d.Named[i]) })
	flagsOf := func(i int) uint32 {
		f := uint32(0)
		if d.Flags != nil {
			f = uint32(d.Flags[i])
		}
		if d.Saves != nil && len(d.Saves[i])+len(lateOf(d, i)) > 0 {
			f |= 8 // RX_NOTES
		}
		if d.Win[i] != -2 {
			f |= 16 // RX_SETTLED
		}
		if loop[i] >= 0 {
			f |= 32 // RX_LOOPS
		}
		if d.Named != nil && d.Named[i] != -2 || d.Named == nil && d.Win[i] != -2 {
			f |= 64 // RX_NAMED
		}
		if w := d.Win[i]; w >= 0 && int(w) < len(stays) && stays[w].group != nil {
			f |= 128 // RX_GIVES
		}
		return f
	}
	flags := nums("flags", "uint8_t", len(d.Win), func(i int) int64 { return int64(flagsOf(i)) })
	off, keys, next, tmpl, dense, rows, rowed := "NULL", "NULL", "NULL", "NULL", "NULL", "NULL", "NULL"
	classes := cClasses(d)
	var cells, first []uint32
	if codeStates > 0 && len(d.Win) > codeStates {
		cells, first = cRows(d, classes, loop, flagsOf)
	}
	if cells != nil {
		rows = nums("rows", "uint32_t", len(cells), func(i int) int64 { return int64(cells[i]) })
		rowed = nums("rowed", "uint32_t", len(first), func(i int) int64 { return int64(first[i]) })
	} else {
		off = nums("off", "uint32_t", len(d.Off), func(i int) int64 { return int64(d.Off[i]) })
		keys = nums("keys", "uint16_t", len(d.Keys), func(i int) int64 { return int64(d.Keys[i]) })
		next = nums("next", "uint16_t", len(d.Next), func(i int) int64 { return int64(d.Next[i]) })
		tmpl = nums("tmpl", "int32_t", len(d.Tmpl), func(i int) int64 { return int64(d.Tmpl[i]) })
		dense = nums("dense", "uint16_t", len(d.Dense), func(i int) int64 { return int64(d.Dense[i]) })
	}
	loopName := nums("loop", "int32_t", len(loop), func(i int) int64 { return int64(loop[i]) })
	loopsName := "NULL"
	if len(loops) > 0 {
		loopsName = name + "_loops"
		fmt.Fprintf(w, "static const rx_span %s[] = {", loopsName)
		for _, l := range loops {
			fmt.Fprintf(w, "\n\t%s,", g.span(l))
		}
		w.WriteString("\n};\n")
	}
	code, notes, noted, give := "NULL", "NULL", "NULL", "NULL"
	grouped := slices.ContainsFunc(stays, func(st cStay) bool { return st.group != nil })
	if len(d.Win) <= codeStates {
		code = name + "_run"
		g.writeCDFACode(w, code, d, stays)
	} else if grouped {
		give = name + "_give"
		writeCGive(w, give, stays)
		at, lists := cNotes(d, stays)
		notes = nums("notes", "uint16_t", len(at), func(i int) int64 { return int64(at[i]) })
		noted = nums("noted", "uint8_t", len(lists), func(i int) int64 { return int64(lists[i]) })
	}
	blocks := "NULL"
	if len(d.Ranges) >= 64 {
		blocks = nums("blocks", "uint16_t", 513, func(i int) int64 {
			n := 0
			for k := 0; k < len(d.Ranges) && int(d.Ranges[k]) < i<<7; k += 2 {
				n++
			}
			return int64(n)
		})
	}
	fmt.Fprintf(w, "static const rx_dfa %s = {{", name)
	for c := range 128 {
		fmt.Fprintf(w, "%d, ", d.ASCII[c])
	}
	fmt.Fprintf(w, "}, %s, %s, %d, %d, %d, %s, %d, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %d};\n",
		ranges, rclass, len(d.Ranges), d.Other, d.End, start, len(d.Start), win, named, flags, off, keys, next, tmpl, dense, loopName, loopsName, code, notes, noted, give, blocks, rows, rowed, classes)
}

// cClasses gives how many classes of characters d has.
func cClasses(d *rt.DFA) int {
	n := max(int(d.Other), int(d.End))
	for _, c := range d.RangeClass {
		n = max(n, int(c))
	}
	for _, c := range d.ASCII {
		n = max(n, int(c))
	}
	return n + 1
}

// cRows gives the rows of d as reglex.h describes them, and the cells of its
// starts. They are nil where a row would start past what a cell holds.
func cRows(d *rt.DFA, classes int, loop []int, flags func(int) uint32) (cells, first []uint32) {
	const most = 1 << 24
	to := make([]uint32, len(d.Win))
	at := 0
	for s := range d.Win {
		if d.Win[s] != -2 {
			to[s] = uint32(s)<<8 | flags(s)
			continue
		}
		if at >= most {
			return nil, nil
		}
		to[s] = uint32(at)<<8 | flags(s)
		at += classes + 2
	}
	for s := range d.Win {
		if d.Win[s] != -2 {
			continue
		}
		for c := range classes {
			cells = append(cells, to[d.Step(s, uint16(c))])
		}
		cells = append(cells, uint32(s), uint32(max(loop[s], 0)))
	}
	for _, s := range d.Start {
		first = append(first, to[s])
	}
	return cells, first
}

// maxSlots is how many slots an automaton in tables may have, RX_MAX_SLOTS
// in reglex.h.
const maxSlots = 128

// cAutomaton is automatonWithGroups for the C, which writes an automaton of
// at most codeStates states as code and a larger one as rows. Both follow
// groups. Where the one within codeStates follows fewer rules, a larger one
// that follows them saves more in matchers than code saves over rows.
func cAutomaton(rules []*rule, codeStates int) (*rt.DFA, []*grouping) {
	d, groups := automatonWithGroups(rules, codeStates)
	if d == nil {
		return d, groups
	}
	if len(d.Win) <= codeStates && followed(d) == len(rules) {
		return d, groups
	}
	large, lg := automatonWithGroups(rules, maxStates)
	if large != nil && slotsOf(lg) <= maxSlots && (len(d.Win) > codeStates || followed(large) > followed(d)) {
		return large, lg
	}
	return d, groups
}

// followed gives how many rules d follows to the end of their match.
func followed(d *rt.DFA) int {
	rules := map[int16]bool{}
	for s, w := range d.Win {
		if w >= 0 && d.Flags != nil && d.Flags[s]&rt.Exact != 0 {
			rules[w] = true
		}
	}
	return len(rules)
}

// slotsOf gives how many slots groups need, or -1 where there are none.
func slotsOf(groups []*grouping) int {
	n := -1
	for _, g := range groups {
		if g != nil {
			n = max(n, g.base+g.slots)
		}
	}
	return n
}

func lateOf(d *rt.DFA, s int) []int {
	if d.Late == nil {
		return nil
	}
	return d.Late[s]
}

// cNotes gives the lists of slots that rx_dfa_run_groups sets, and where
// each state's is among them.
func cNotes(d *rt.DFA, stays []cStay) (at []int, lists []int) {
	add := func(slots []int) {
		lists = append(append(lists, len(slots)), slots...)
	}
	var unset []int
	for _, st := range stays {
		if g := st.group; g != nil {
			for k := range g.slots {
				if g.needs[0]>>k&1 != 0 {
					unset = append(unset, g.base+k)
				}
			}
		}
	}
	add(unset)
	at = make([]int, len(d.Win))
	known := map[string]int{}
	for s := range d.Win {
		if d.Saves == nil || len(d.Saves[s])+len(lateOf(d, s)) == 0 {
			continue
		}
		key := fmt.Sprint(d.Saves[s], lateOf(d, s))
		if _, ok := known[key]; !ok {
			known[key] = len(lists)
			add(d.Saves[s])
			add(lateOf(d, s))
		}
		at[s] = known[key]
	}
	return at, lists
}

// writeCGive writes the rx_givefn name of an automaton in tables or rows.
func writeCGive(w *bytes.Buffer, name string, stays []cStay) {
	fmt.Fprintf(w, "static int32_t %s(const rx_sink *g, int32_t w, int32_t at, int32_t end, const int32_t *e) {\n\t(void)e;\n\tswitch (w) {\n", name)
	for i, st := range stays {
		g := st.group
		if g == nil {
			continue
		}
		fmt.Fprintf(w, "\tcase %d: {\n", i)
		for k := range g.slots {
			fmt.Fprintf(w, "\tint32_t e%d = e[%d];\n\t(void)e%d;\n", g.base+k, g.base+k, g.base+k)
		}
		if g.end >= 0 {
			fmt.Fprintf(w, "\tend = %s;\n", edge{g.end, 0}.code(g.base))
		}
		w.WriteString("\tif (end <= at)\n\t\tbreak;\n")
		writeCParts(w, st)
		w.WriteString("\tbreak;\n\t}\n")
	}
	w.WriteString("\t}\n\treturn end;\n}\n\n")
}

// writeCParts writes the tokens of the groups of st's rule, for a match
// from at to end whose slots are variables.
func writeCParts(w *bytes.Buffer, st cStay) {
	g := st.group
	for _, pt := range g.parts {
		from, to, taken := pt.from.code(g.base), pt.to.code(g.base), pt.taken(g.base)
		put := fmt.Sprintf("rx_put(g, %d, %s, %s);", pt.typ, from, to)
		if pt.kid >= 0 {
			put = fmt.Sprintf("rx_call(g, %s.emit->kids[%d], %s, %s);", st.name, pt.kid, from, to)
		}
		if taken == "" || pt.kid >= 0 && !pt.opt {
			fmt.Fprintf(w, "\t%s\n", put)
			continue
		}
		fmt.Fprintf(w, "\tif (%s)\n\t\t%s\n", taken, put)
		if pt.kid >= 0 {
			fmt.Fprintf(w, "\telse\n\t\trx_call(g, %s.emit->kids[%d], at, at);\n", st.name, pt.kid)
		}
	}
}

// cCodeStates is the default of --code-states, the most states an
// automaton has to be written as C code; a larger one runs from its rows.
// It is smaller than Go's codeStates, since gcc takes far longer than Go's
// compiler on a large function of labels and switches.
const cCodeStates = 1250

// writeCDFACode writes d as the static function name, a label for each
// state that reads on, which gives what rx_dfa_run_end gives, as gen.go's
// writeDFACode does in Go.
func (g *cgen) writeCDFACode(w *bytes.Buffer, name string, d *rt.DFA, stays []cStay) {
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
				out += fmt.Sprintf("\te%d = %s;\n", k, at)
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
	// loopOf gives the ASCII characters that keep the automaton in s.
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
		return "\tgoto " + label + ";\n"
	}
	// settle writes what the settled state s, come to from state from, or
	// from no state at -1, gives.
	settle := func(from, s int) string {
		win := d.Win[s]
		if own := ownEnd(s); own != "" {
			late := ""
			if flag(s, rt.Past) && d.Late != nil {
				for _, k := range d.Late[s] {
					late += fmt.Sprintf("\te%d = pos + 1;\n", k)
				}
			}
			return late + fmt.Sprintf("\tend = %s;\n", own) + far(fmt.Sprintf("x%d", win), fmt.Sprintf("\tif (end > at)\n\t\tgoto %s;\n\treturn rx_hit_of(%d, end, at);\n", take(s, false), win))
		}
		switch {
		case flag(s, rt.Past):
			if stay(s) {
				late := ""
				if d.Late != nil {
					for _, k := range d.Late[s] {
						late += fmt.Sprintf("\te%d = pos + 1;\n", k)
					}
				}
				return late + fmt.Sprintf("\tend = pos + 1;\n\tgoto %s;\n", take(s, false))
			}
			return fmt.Sprintf("\treturn rx_hit_of(%d, pos + 1, at);\n", win)
		case flag(s, rt.Accept) && from >= 0:
			if !stay(s) {
				return fmt.Sprintf("\treturn rx_hit_of(%d, pos, at);\n", win)
			}
			if !starts[from] {
				return fmt.Sprintf("\tend = pos;\n\tgoto %s;\n", take(s, true))
			}
			return fmt.Sprintf("\tend = pos;\n\tif (end > at)\n\t\tgoto %s;\n\treturn rx_hit_of(%d, end, at);\n", take(s, true), win)
		case flag(s, rt.Exact):
			if stay(s) {
				return far(fmt.Sprintf("x%d", win), fmt.Sprintf("\tif (end > at)\n\t\tgoto %s;\n\treturn rx_hit_of(%d, end, at);\n", take(s, false), win))
			}
			return far(fmt.Sprintf("x%d", win), fmt.Sprintf("\treturn rx_hit_of(%d, end, at);\n", win))
		}
		if from < 0 {
			return fmt.Sprintf("\treturn rx_hit_of(%d, -1, at);\n", win)
		}
		return "\tend = -1;\n" + far(strings.Replace(fmt.Sprintf("n%d", win), "-", "_", 1), fmt.Sprintf("\treturn rx_hit_of(%d, -1, at);\n", win))
	}
	// to writes the move from state from to state s, past the character at
	// pos.
	to := func(from, s int) string {
		switch {
		case settled(s):
			return saves(s, "pos") + settle(from, s)
		case flag(s, rt.Accept):
			return saves(s, "pos") + fmt.Sprintf("\tend = pos;\n\tpos += pos < n;\n\tgoto s%d;\n", s)
		}
		return saves(s, "pos") + fmt.Sprintf("\tpos += pos < n;\n\tgoto s%d;\n", s)
	}
	var body bytes.Buffer
	b := &body
	reset, slots := "\tat = pos, end = -1;\n", ""
	for _, st := range stays {
		if g := st.group; g != nil {
			for k := range g.slots {
				slots += fmt.Sprintf("\tint64_t e%d = 0;\n\t(void)e%d;\n", g.base+k, g.base+k)
				if g.needs[0]>>k&1 != 0 {
					reset += fmt.Sprintf("\te%d = -1;\n", g.base+k)
				}
			}
		}
	}
	b.WriteString(reset)
	// begin writes the move to the start state s, before any character.
	begin := func(s int) {
		if settled(s) {
			b.WriteString(settle(-1, s))
		} else {
			fmt.Fprintf(b, "\tgoto s%d;\n", s)
		}
	}
	if len(order) > 1 {
		b.WriteString("\tc = pos > 0 ? rx_dfa_class(d, t[pos - 1]) : d->end;\n\tswitch (c) {\n")
		for _, s := range order[1:] {
			for _, c := range of[s] {
				fmt.Fprintf(b, "\tcase %s:\n", c)
			}
			begin(s)
		}
		b.WriteString("\t}\n")
	}
	begin(start)
	againAt := -1
	for s := range d.Win {
		if settled(s) {
			continue
		}
		fmt.Fprintf(b, "s%d:\n", s)
		next := next(s)
		if loop := loopOf(s, next); loop != [2]uint64{} {
			if flag(s, rt.Accept) || saves(s, "") != "" {
				b.WriteString("\tfrom = pos;\n")
			}
			fmt.Fprintf(b, "\t{\n\t\tstatic const rx_span sp = %s;\n\t\tpos = rx_span_end(&sp, t, pos, n);\n\t}\n", g.span(loop))
			if flag(s, rt.Accept) {
				b.WriteString("\tif (pos > from)\n\t\tend = pos - 1;\n")
			}
			if l := saves(s, "pos - 1"); l != "" {
				b.WriteString("\tif (pos > from) {\n" + l + "\t}\n")
			}
		}
		b.WriteString("\tc = RX_LIKELY(pos < n) ? rx_dfa_class(d, t[pos]) : d->end;\n")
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
		b.WriteString("\tswitch (c) {\n")
		for _, x := range order {
			if x == def {
				continue
			}
			for c, y := range next {
				if y == x {
					fmt.Fprintf(b, "\tcase %d:\n", c)
				}
			}
			b.WriteString("\t{\n" + to(s, x) + "\t}\n")
		}
		b.WriteString("\t}\n")
		b.WriteString(to(s, def))
	}
	for _, l := range endNames {
		fmt.Fprintf(b, "%s:\n\trx_far(g, at, end, pos);\n%s", l, ends[l])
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
				fmt.Fprintf(b, "\t{\n\t\tstatic const rx_span sp = %s;\n\t\tend = rx_span_end(&sp, t, end, g->end);\n\t}\n", g.span(st.ascii))
			}
			switch {
			case st.token && st.run:
				runs = true
				fmt.Fprintf(b, "\tif (run == %d && at == last)\n\t\trx_extend(g, end);\n\telse\n\t\trx_put(g, %d, at, end);\n\trun = %d, last = end;\n", i, st.typ, i)
			case st.token:
				fmt.Fprintf(b, "\trx_put(g, %d, at, end);\n", st.typ)
			}
			if st.group != nil {
				writeCParts(b, st)
				if slices.ContainsFunc(st.group.parts, func(pt part) bool { return pt.kid >= 0 }) {
					b.WriteString("\tif (g->r->trouble)\n\t\treturn rx_hit_of(-1, -1, end);\n")
				}
				if !st.ok {
					fmt.Fprintf(b, "\treturn rx_hit_of(%d, end, at);\n", i)
					continue
				}
			}
			if kept == "" {
				more = true
				b.WriteString("\tgoto more;\n")
			} else {
				again = true
				b.WriteString("\tgoto morec;\n")
			}
		}
	}
	if more {
		b.WriteString("more:\n\tpos = end;\n\tif (pos < g->more)\n\t\tgoto begin;\n\treturn rx_hit_of(-1, -1, pos);\n")
	}
	if again {
		b.WriteString("morec:\n\tif (pos < g->more) {\n" + reset + "\t\tgoto again;\n\t}\n\treturn rx_hit_of(-1, -1, pos);\n")
	}
	fmt.Fprintf(w, "static rx_hit %s(const rx_dfa *d, const int32_t *t, int64_t n, int64_t pos, const rx_sink *g) {\n\tuint16_t c;\n\tint64_t from, end, at;\n\t(void)c, (void)from, (void)end, (void)g;\n%s", name, slots)
	if runs {
		// The run rule whose token was the last one given, and its end.
		w.WriteString("\tint64_t run = -1, last = -1;\n")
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

// cStay is what a rule's match gives where that is a token or none and no
// move of the stack, so that an automaton as code can go on by itself.
type cStay struct {
	ok, token bool
	typ       int
	// run is set for a rule that takes one character, whose matches in a
	// row give one token, as rt's makeRuns decides it; ascii holds the
	// ASCII characters it takes that no earlier rule starts with.
	run   bool
	ascii [2]uint64
	group *grouping // of a rule whose tokens the code gives, whether or not ok
	name  string    // the rule's variable
}

// cStays gives the cStay of each of a state's rules, whose variables name
// gives.
func cStays(rules []*rule, groups []*grouping, name func(ru *rule) string) []cStay {
	_, runs := dispatchOf(rules)
	out := make([]cStay, len(rules))
	for i, ru := range rules {
		emits := cEmits(ru)
		if g := groups[i]; g != nil {
			out[i].group, out[i].name = g, name(ru)
			out[i].ok = len(ru.moves) == 0 || ru.moves[0].pop == 0 && ru.moves[0].check
			continue
		}
		if emits == "RX_EMIT_OTHER" || emits == "RX_EMIT_WHOLE" {
			continue
		}
		if len(ru.moves) > 0 && (len(ru.moves) > 1 || ru.moves[0].pop > 0 || !ru.moves[0].check) {
			continue
		}
		st := &out[i]
		st.ok = true
		if emits == "RX_EMIT_TOKEN" {
			st.token, st.typ = true, int(ru.emit.typ)
		}
		st.run = len(ru.moves) == 0 && oneChar(ru.prog) != nil
		if runs != nil && runs[i] != nil {
			st.ascii = runs[i].ascii
		}
	}
	return out
}

// groupTokens writes the function name, which adds the tokens of e's
// groups from the registers and skips empty ones, as gen.go's does in Go.
// A group for another lexer goes to the runtime's emit.
func (g *cgen) groupTokens(name string, e *emitter) {
	w := &g.funcs
	fmt.Fprintf(w, "static void %s(rx_run *r, const rx_lexer *l, const rx_emitter *e, const int32_t *regs, int32_t buf, int32_t base, rx_toks *out) {\n\tint32_t a, b;\n\t(void)r, (void)l, (void)e, (void)a, (void)b;\n", name)
	for i, k := range e.kids {
		a, b := 2*(i+1), 2*(i+1)+1
		switch {
		case k.kind != "token":
			fmt.Fprintf(w, "\ta = regs[%d], b = regs[%d];\n\tif (a < 0)\n\t\ta = b = 0;\n\trx_emit_group(r, l, e->kids[%d], buf, base + a, base + b, out);\n", a, b, i)
		case k.typ != chroma.Ignore:
			fmt.Fprintf(w, "\ta = regs[%d], b = regs[%d];\n\tif (a >= 0 && b > a)\n\t\trx_tok(out, %d, buf, base + a, base + b);\n", a, b, int(k.typ))
		}
	}
	w.WriteString("}\n\n")
}

// charTest writes the test of the forward char at pc, which goes to fail
// when it does not hold and moves past the character when it does.
func (g *cgen) charTest(w *bytes.Buffer, p *prog, pc int) {
	fmt.Fprintf(w, "\tif (pos >= tn || !%s)\n\t\tgoto fail;\n\tpos++;\n", g.test(p.code[pc].class.runes(), "t[pos]"))
}

// takeAll writes a loop that takes every character of the char at pc's
// set that follows: the ASCII ones with rx_span_end, then any past ASCII
// one at a time.
func (g *cgen) takeAll(w *bytes.Buffer, p *prog, pc int) {
	stop := "tn"
	if !p.matches(pc + 2) {
		// As in gen.go, a long run is noted.
		stop = "stop"
		fmt.Fprintf(w, "\tfrom = pos, stop = tn;\n\tif (m->took)\n\t\tpos = rx_taken(m, %d, pos, &stop);\n", pc+1)
		defer fmt.Fprintf(w, "\tif (pos - from > RX_FAR_AHEAD || m->took)\n\t\tpos = rx_take(m, %d, from, pos);\n", pc+1)
	}
	s := p.code[pc].class.runes()
	if len(s.ranges) == 0 {
		fmt.Fprintf(w, "\t{\n\t\tstatic const rx_span sp = %s;\n\t\tpos = rx_span_end(&sp, t, pos, %s);\n\t}\n", g.span(s.ascii), stop)
		return
	}
	fmt.Fprintf(w, "\tfor (;;) {\n\t\tstatic const rx_span sp = %[1]s;\n\t\tpos = rx_span_end(&sp, t, pos, %[3]s);\n\t\tif (pos < %[3]s && (uint32_t)t[pos] >= 128 && rx_has(&%[2]s, t[pos])) {\n\t\t\tpos++;\n\t\t\tcontinue;\n\t\t}\n\t\tbreak;\n\t}\n", g.span(s.ascii), g.set(s), stop)
}

// span gives the initializer of an rx_span of the ASCII characters of
// bitmap a: a bit in one of the file's tables.
func (g *cgen) span(a [2]uint64) string {
	k := slices.Index(g.spans, a)
	if k < 0 {
		k = len(g.spans)
		g.spans = append(g.spans, a)
	}
	return fmt.Sprintf("{spans%d, %d}", k/8, 1<<(k%8))
}

// writeSpans writes the tables of the sets that span was given.
func (g *cgen) writeSpans(w *bytes.Buffer) {
	for k := 0; k < len(g.spans); k += 8 {
		fmt.Fprintf(w, "static const uint8_t spans%d[128] = {", k/8)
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
		w.WriteString("\n};\n")
	}
}

// inlineCut writes the body of the simple cut at pc, as possessive.go's does.
func (g *cgen) inlineCut(w *bytes.Buffer, p *prog, pc int) {
	in := &p.code[pc]
	for at := in.x; at < in.y-1; {
		c := &p.code[at]
		switch {
		case possessive(p, at):
			g.charTest(w, p, at)
			g.takeAll(w, p, at)
			at += 2
		case c.op == opJmp:
			g.takeAll(w, p, at+1)
			at += 3
		default:
			g.charTest(w, p, at)
			at++
		}
	}
}

// writeCTables gives the C of the tables the runtime takes from Go and
// chroma: three token types, regexp2's \w and the case folds.
func writeCTables() []byte {
	var b bytes.Buffer
	b.WriteString("/* " + header("Go's Unicode tables and the token types") + " */\n\n#include \"reglex.h\"\n\n")
	fmt.Fprintf(&b, "const char rx_version[] = %q;\n", built().version)
	fmt.Fprintf(&b, "const int32_t rx_type_error = %d, rx_type_other = %d, rx_type_ignore = %d;\n\n", int(chroma.Error), int(chroma.Other), int(chroma.Ignore))
	b.WriteString("const struct rx_class rx_classes[] = {\n")
	for _, t := range slices.Sorted(maps.Keys(chroma.StandardTypes)) {
		fmt.Fprintf(&b, "\t{%d, %s},\n", int(t), cString(chroma.StandardTypes[t]))
	}
	fmt.Fprintf(&b, "};\nconst int32_t rx_nclasses = %d;\n\n", len(chroma.StandardTypes))
	var word []rune
	in := false
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if has := rt.IsWordChar(r); has != in {
			if has {
				word = append(word, r)
			} else {
				word = append(word, r-1)
			}
			in = has
		}
	}
	if in {
		word = append(word, unicode.MaxRune)
	}
	b.WriteString("const int32_t rx_word_ranges[] = {")
	for i, r := range word {
		if i%12 == 0 {
			b.WriteString("\n\t")
		}
		fmt.Fprintf(&b, "%#x, ", r)
	}
	fmt.Fprintf(&b, "\n};\nconst int32_t rx_nword_ranges = %d;\n\n", len(word))
	folds := foldRuns()
	b.WriteString("const int32_t rx_folds[] = {")
	for i, l := range folds {
		if i%4 == 0 {
			b.WriteString("\n\t")
		}
		fmt.Fprintf(&b, "%#x, %#x, %d, ", l.lo, l.hi, l.delta)
	}
	fmt.Fprintf(&b, "\n};\nconst int32_t rx_nfolds = %d;\n", len(folds))
	return b.Bytes()
}

// cEntry is a lexer written as C: its C identifier, its XML file's name
// and when it is the one to use.
type cEntry struct {
	ident, file string
	config
}

// cGlobs gives the patterns of file names of the lexers written, the best
// first: those of filenames before those of aliasFilenames, then the higher
// priority, and then the XML file that comes first, the order in which
// chroma registers them.
func cGlobs(written []cEntry) (globs []string, idents []string) {
	written = slices.SortedStableFunc(slices.Values(written), func(a, b cEntry) int {
		return cmp.Or(cmp.Compare(b.priority, a.priority), strings.Compare(a.file+".xml", b.file+".xml"))
	})
	for _, of := range []func(config) []string{
		func(c config) []string { return c.filenames },
		func(c config) []string { return c.aliasFilenames },
	} {
		for _, e := range written {
			for _, g := range of(e.config) {
				globs, idents = append(globs, g), append(idents, e.ident)
			}
		}
	}
	return globs, idents
}

// writeCRegistry gives the C of rx_lexers, the lexers written in the order
// of their identifiers, and of rx_names, the names and aliases that
// rx_find_lexer searches, as they are and in lower case, sorted by bytes.
// Where two lexers have a name, the registry of chroma, which this
// follows, puts a lexer's name before another's alias, and the last file
// before the others. rx_globs holds the patterns that rx_match_filename
// searches, in the order of cGlobs.
func writeCRegistry(written []cEntry) []byte {
	written = slices.SortedFunc(slices.Values(written), func(a, b cEntry) int { return strings.Compare(a.file, b.file) })
	names := map[string]string{}
	for _, e := range written {
		for _, a := range e.aliases {
			names[a], names[strings.ToLower(a)] = e.ident, e.ident
		}
	}
	for _, e := range written {
		names[e.name], names[strings.ToLower(e.name)] = e.ident, e.ident
	}
	var idents []string
	for _, e := range written {
		idents = append(idents, e.ident)
	}
	slices.Sort(idents)
	var b bytes.Buffer
	b.WriteString("/* " + header("the XML files") + " */\n\n#include \"reglex.h\"\n\n")
	for _, id := range idents {
		fmt.Fprintf(&b, "extern const rx_lexer %s;\n", id)
	}
	b.WriteString("\nconst rx_lexer *const rx_lexers[] = {\n")
	for _, id := range idents {
		fmt.Fprintf(&b, "\t&%s,\n", id)
	}
	fmt.Fprintf(&b, "};\nconst int32_t rx_nlexers = %d;\n\nconst rx_name rx_names[] = {\n", len(idents))
	for _, n := range slices.Sorted(maps.Keys(names)) {
		fmt.Fprintf(&b, "\t{%s, &%s},\n", cString(n), names[n])
	}
	fmt.Fprintf(&b, "};\nconst int32_t rx_nnames = %d;\n\nconst rx_name rx_globs[] = {\n", len(names))
	globs, of := cGlobs(written)
	for i, g := range globs {
		fmt.Fprintf(&b, "\t{%s, &%s},\n", cString(g), of[i])
	}
	// ISO C has no empty array.
	fmt.Fprintf(&b, "\t{0, 0},\n};\nconst int32_t rx_nglobs = %d;\n", len(globs))
	return b.Bytes()
}

//go:embed crt/reglex.h crt/rt.c
var crtFiles embed.FS

// cReserved are the C names of the files writeCRuntime writes, which no
// lexer's C may take.
var cReserved = map[string]bool{"tables": true, "all": true, "rt": true}

// writeCLexer writes l, read from the XML file named file.xml, as
// out/NAME.c, NAME its C name, with automata of at most codeStates states
// as code, and gives its entry in the registry.
func writeCLexer(out, file string, l *lexer, codeStates int) (cEntry, error) {
	id := cIdent(file)
	src, err := writeC(l, id, codeStates)
	if err != nil {
		return cEntry{}, err
	}
	return cEntry{id, file, l.config}, os.WriteFile(filepath.Join(out, cName(file)+".c"), src, 0o644)
}

// writeCRuntime writes into out what the lexers written need besides
// their own C: the runtime, its tables and the registry, so out builds
// with a C compiler alone.
func writeCRuntime(out string, written []cEntry) error {
	files := map[string][]byte{"tables.c": writeCTables(), "all.c": writeCRegistry(written)}
	for _, name := range []string{"reglex.h", "rt.c"} {
		b, err := crtFiles.ReadFile("crt/" + name)
		if err != nil {
			return err
		}
		files[name] = append([]byte("/* "+runtimeHeader(name)+" */\n"), b...)
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := os.WriteFile(filepath.Join(out, name), files[name], 0o644); err != nil {
			return err
		}
	}
	return nil
}
