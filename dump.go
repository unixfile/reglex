package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v3"
)

// The listing of a lexer's instructions, in the format of doc/dump.md.

const dumpHead = "reglex listing 1"

// namedSet is a set read from a listing: its name there and its characters.
type namedSet struct {
	name  string
	runes *runeSet
}

// quote writes s in backquotes where Go allows, else as a JSON string.
func quote(s string) string {
	if strconv.CanBackquote(s) {
		return "`" + s + "`"
	}
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

// char writes a character as 'c' when it is printable ASCII other than
// quote and backslash, else as U+XXXX.
func char(r rune) string {
	if r > ' ' && r < 127 && r != '\'' && r != '\\' || r == ' ' {
		return "'" + string(r) + "'"
	}
	return fmt.Sprintf("U+%04X", r)
}

func (c *class) setName() string {
	if c.named != nil {
		return c.named.name
	}
	return c.set.String()
}

func (c *class) dump() string {
	switch {
	case c.set != nil || c.named != nil:
		return quote(c.setName())
	case c.ch < 0:
		return "none"
	case c.other:
		return "not " + char(c.ch)
	}
	return char(c.ch)
}

func (in *inst) dump() string {
	var s string
	switch in.op {
	case opChar:
		s = "char " + in.class.dump()
	case opSplit:
		s = fmt.Sprintf("split %d, %d", in.x, in.y)
	case opJmp:
		s = fmt.Sprintf("jmp %d", in.x)
	case opMatch:
		s = "match"
	case opSave:
		s = fmt.Sprintf("save r%d", in.x)
	case opCap:
		s = fmt.Sprintf("group %d from r%d", in.x, in.y)
	case opMoved:
		s = fmt.Sprintf("moved r%d, %d", in.x, in.y)
	case opLook:
		s = fmt.Sprintf("look %d, %d", in.x, in.y)
	case opCut:
		s = fmt.Sprintf("cut %d, %d", in.x, in.y)
	case opSame:
		s = fmt.Sprintf("same %d", in.x)
	case opAt:
		s = "at " + atNames[in.x]
	}
	for _, f := range []struct {
		on   bool
		name string
	}{{in.back, "back"}, {in.fold, "fold"}, {in.not, "not"}, {in.memo && len(in.of) == 0, "memo"}} {
		if f.on {
			s += " " + f.name
		}
	}
	return s
}

func (e *emitter) dump() string {
	kids := func() string {
		var parts []string
		for _, k := range e.kids {
			parts = append(parts, k.dump())
		}
		return "(" + strings.Join(parts, ", ") + ")"
	}
	switch e.kind {
	case "token":
		return "token " + e.typ.String()
	case "usingself":
		return "usingself " + quote(e.name)
	case "using":
		s := "using " + quote(e.name)
		if len(e.remap) > 0 {
			var parts []string
			for _, rm := range e.remap {
				parts = append(parts, rm[0].String()+" "+rm[1].String())
			}
			s += " remap (" + strings.Join(parts, ", ") + ")"
		}
		return s
	case "usingbygroup":
		return fmt.Sprintf("usingbygroup %d %d %s", e.lexer, e.code, kids())
	}
	return "bygroups " + kids()
}

// items writes s as characters and ranges of characters.
func (s *runeSet) items() []string {
	var pairs []rune
	add := func(lo, hi rune) {
		if n := len(pairs); n > 0 && pairs[n-1]+1 == lo {
			pairs[n-1] = hi
			return
		}
		pairs = append(pairs, lo, hi)
	}
	for r := range rune(128) {
		if s.ascii[r>>6]&(1<<(r&63)) != 0 {
			add(r, r)
		}
	}
	for i := 0; i < len(s.ranges); i += 2 {
		add(s.ranges[i], s.ranges[i+1])
	}
	var out []string
	for i := 0; i < len(pairs); i += 2 {
		if pairs[i] == pairs[i+1] {
			out = append(out, char(pairs[i]))
		} else {
			out = append(out, char(pairs[i])+"-"+char(pairs[i+1]))
		}
	}
	return out
}

// writeDump writes l's listing: its states in name order, each rule in
// full under every state it is in, then the sets in name order.
func writeDump(w io.Writer, l *lexer) error {
	b := bufio.NewWriter(w)
	fmt.Fprintf(b, "%s\nlexer %s\n", dumpHead, quote(l.name))
	if l.delegate != "" {
		fmt.Fprintf(b, "delegate %s\n", quote(l.delegate))
	}
	if l.ensureNL {
		b.WriteString("ensure-nl\n")
	}
	sets := map[string]*runeSet{}
	for _, s := range slices.Sorted(maps.Keys(l.states)) {
		fmt.Fprintf(b, "\nstate %s\n", quote(s))
		for _, ru := range l.states[s] {
			fmt.Fprintf(b, "  rule groups %d regs %d %s\n", ru.prog.groups, ru.prog.regs, quote(ru.pattern))
			for i := range ru.prog.code {
				in := &ru.prog.code[i]
				fmt.Fprintf(b, "%6d  %s\n", i, in.dump())
				if in.op == opChar && (in.set != nil || in.named != nil) {
					name := in.setName()
					if old, ok := sets[name]; !ok {
						sets[name] = in.runes()
					} else if old.key() != in.runes().key() {
						return fmt.Errorf("two sets named %s", quote(name))
					}
				}
			}
			for _, mv := range ru.moves {
				switch {
				case mv.pop > 0 || mv.check:
					fmt.Fprintf(b, "    pop %d", mv.pop)
					if mv.check {
						b.WriteString(" check")
					}
					b.WriteByte('\n')
				case mv.state == "":
					b.WriteString("    push\n")
				default:
					fmt.Fprintf(b, "    push %s\n", quote(mv.state))
				}
			}
			if ru.emit != nil {
				fmt.Fprintf(b, "    emit %s\n", ru.emit.dump())
			}
		}
	}
	if len(sets) > 0 {
		b.WriteByte('\n')
	}
	for _, name := range slices.Sorted(maps.Keys(sets)) {
		fmt.Fprintf(b, "set %s %s\n", quote(name), strings.Join(sets[name].items(), " "))
	}
	return b.Flush()
}

// scanner reads the words of one line of a listing.
type scanner struct {
	s   string
	err error
}

func (sc *scanner) fail(format string, a ...any) {
	if sc.err == nil {
		sc.err = fmt.Errorf(format, a...)
	}
}

func (sc *scanner) space() {
	sc.s = strings.TrimLeft(sc.s, " \t")
}

func (sc *scanner) done() bool {
	sc.space()
	return sc.s == ""
}

// peek gives the next word without taking it.
func (sc *scanner) peek() string {
	sc.space()
	i := strings.IndexAny(sc.s, " \t,()")
	if i == 0 {
		return sc.s[:1]
	}
	if i < 0 {
		return sc.s
	}
	return sc.s[:i]
}

func (sc *scanner) word() string {
	w := sc.peek()
	if w == "" {
		sc.fail("a word is missing")
	}
	sc.s = sc.s[len(w):]
	return w
}

func (sc *scanner) expect(w string) {
	if got := sc.word(); got != w {
		sc.fail("%q where %q belongs", got, w)
	}
}

func (sc *scanner) number() int {
	w := sc.word()
	n, err := strconv.Atoi(w)
	if err != nil {
		sc.fail("%q is not a number", w)
	}
	return n
}

// reg reads a register, rN.
func (sc *scanner) reg() int {
	w := sc.word()
	n, err := strconv.Atoi(strings.TrimPrefix(w, "r"))
	if err != nil || !strings.HasPrefix(w, "r") {
		sc.fail("%q is not a register", w)
	}
	return n
}

func (sc *scanner) str() string {
	sc.space()
	switch {
	case strings.HasPrefix(sc.s, "`"):
		end := strings.IndexByte(sc.s[1:], '`')
		if end < 0 {
			sc.fail("a backquote is not closed")
			return ""
		}
		out := sc.s[1 : end+1]
		sc.s = sc.s[end+2:]
		return out
	case strings.HasPrefix(sc.s, `"`):
		d := json.NewDecoder(strings.NewReader(sc.s))
		var out string
		if err := d.Decode(&out); err != nil {
			sc.fail("a JSON string: %v", err)
			return ""
		}
		sc.s = sc.s[d.InputOffset():]
		return out
	}
	sc.fail("%q is not a string", sc.peek())
	return ""
}

// char reads 'c' or U+XXXX.
func (sc *scanner) char() rune {
	sc.space()
	if strings.HasPrefix(sc.s, "'") {
		r, n := utf8.DecodeRuneInString(sc.s[1:])
		if n == 0 || !strings.HasPrefix(sc.s[1+n:], "'") {
			sc.fail("a quoted character is not closed")
			return 0
		}
		sc.s = sc.s[2+n:]
		return r
	}
	if strings.HasPrefix(sc.s, "U+") {
		end := 2
		for end < len(sc.s) && strings.IndexByte("0123456789ABCDEF", sc.s[end]) >= 0 {
			end++
		}
		r, err := strconv.ParseUint(sc.s[2:end], 16, 32)
		if err != nil || end-2 < 4 || r > unicode.MaxRune {
			sc.fail("%q is not a character", sc.s[:end])
		}
		sc.s = sc.s[end:]
		return rune(r)
	}
	sc.fail("%q is not a character", sc.peek())
	return 0
}

func (sc *scanner) tokenType() chroma.TokenType {
	w := sc.word()
	t, err := chroma.TokenTypeString(w)
	if err != nil {
		sc.fail("%q is not a token type", w)
	}
	return t
}

func (sc *scanner) emitter() *emitter {
	e := &emitter{kind: sc.word()}
	list := func(item func()) {
		sc.expect("(")
		if sc.peek() == ")" {
			sc.word()
			return
		}
		for sc.err == nil {
			item()
			if sc.word() == ")" {
				return
			}
		}
	}
	kids := func() { e.kids = append(e.kids, sc.emitter()) }
	switch e.kind {
	case "token":
		e.typ = sc.tokenType()
	case "usingself":
		e.name = sc.str()
	case "using":
		e.name = sc.str()
		if sc.peek() == "remap" {
			sc.word()
			list(func() { e.remap = append(e.remap, [2]chroma.TokenType{sc.tokenType(), sc.tokenType()}) })
		}
	case "bygroups":
		list(kids)
	case "usingbygroup":
		e.lexer, e.code = sc.number(), sc.number()
		list(kids)
	default:
		sc.fail("%q is not an emitter", e.kind)
	}
	return e
}

var dumpOps = map[string]op{
	"char": opChar, "split": opSplit, "jmp": opJmp, "match": opMatch, "save": opSave, "group": opCap,
	"moved": opMoved, "look": opLook, "cut": opCut, "same": opSame, "at": opAt,
}

// inst reads an instruction past its number. A set's class is filled in
// once the sets at the end of the listing are read.
func (sc *scanner) inst(sets map[string]*namedSet) inst {
	w := sc.word()
	in := inst{op: dumpOps[w]}
	if _, ok := dumpOps[w]; !ok {
		sc.fail("%q is not an instruction", w)
	}
	pair := func() (int, int) {
		x := sc.number()
		sc.expect(",")
		return x, sc.number()
	}
	switch in.op {
	case opChar:
		sc.space()
		switch {
		case strings.HasPrefix(sc.s, "`") || strings.HasPrefix(sc.s, `"`):
			name := sc.str()
			if sets[name] == nil {
				sets[name] = &namedSet{name: name}
			}
			in.class = class{named: sets[name]}
		case sc.peek() == "none":
			sc.word()
			in.class = newClass(-1, false, nil)
		case sc.peek() == "not":
			sc.word()
			in.class = newClass(sc.char(), true, nil)
		default:
			in.class = newClass(sc.char(), false, nil)
		}
	case opSplit, opLook, opCut:
		in.x, in.y = pair()
	case opJmp, opSame:
		in.x = sc.number()
	case opSave:
		in.x = sc.reg()
	case opCap:
		in.x = sc.number()
		sc.expect("from")
		in.y = sc.reg()
	case opMoved:
		in.x = sc.reg()
		sc.expect(",")
		in.y = sc.number()
	case opAt:
		in.x = slices.Index(atNames, sc.word())
		if in.x < 0 {
			sc.fail("an unknown place")
		}
	}
	for !sc.done() && sc.err == nil {
		switch f := sc.word(); {
		case f == "back" && (in.op == opChar || in.op == opSame):
			in.back = true
		case f == "fold" && in.op == opSame:
			in.fold = true
		case f == "not" && in.op == opLook:
			in.not = true
		case f == "memo" && in.op == opSplit:
			in.memo = true
		default:
			sc.fail("%q is no flag of %s", f, w)
		}
	}
	return in
}

// items reads characters and ranges of characters into a set.
func (sc *scanner) items() *runeSet {
	s := &runeSet{}
	var pairs []rune
	for !sc.done() && sc.err == nil {
		lo := sc.char()
		hi := lo
		if strings.HasPrefix(sc.s, "-") {
			sc.s = sc.s[1:]
			hi = sc.char()
		}
		if hi < lo || len(pairs) > 0 && lo <= pairs[len(pairs)-1] {
			sc.fail("ranges out of order")
		}
		pairs = append(pairs, lo, hi)
	}
	for i := 0; i < len(pairs); i += 2 {
		lo, hi := pairs[i], pairs[i+1]
		for r := lo; r <= min(hi, 127); r++ {
			s.ascii[r>>6] |= 1 << (r & 63)
		}
		if hi >= 128 {
			s.ranges = append(s.ranges, max(lo, 128), hi)
		}
	}
	return s
}

// readDump reads a listing back into the lexer it was written from.
func readDump(r io.Reader) (*lexer, error) {
	l := &lexer{states: map[string][]*rule{}}
	sets := map[string]*namedSet{}
	cur, inSets := "", false // the state being read; past the states
	var ru *rule
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 1<<30)
	n := 0
	for lines.Scan() {
		n++
		sc := &scanner{s: lines.Text()}
		if n == 1 {
			if sc.s != dumpHead {
				return nil, fmt.Errorf("line 1: %q where %q belongs", sc.s, dumpHead)
			}
			continue
		}
		if sc.done() {
			continue
		}
		w := sc.peek()
		head := cur == "" && !inSets
		inRule := ru != nil && !inSets
		switch {
		case w == "lexer" && head:
			sc.word()
			l.name = sc.str()
		case w == "delegate" && head:
			sc.word()
			l.delegate = sc.str()
		case w == "ensure-nl" && head:
			sc.word()
			l.ensureNL = true
		case w == "state" && !inSets:
			sc.word()
			if cur = sc.str(); l.states[cur] != nil {
				sc.fail("state %s twice", quote(cur))
			}
			l.states[cur], ru = []*rule{}, nil
		case w == "rule" && cur != "" && !inSets:
			sc.word()
			ru = &rule{prog: &prog{}}
			sc.expect("groups")
			ru.prog.groups = sc.number()
			sc.expect("regs")
			ru.prog.regs = sc.number()
			ru.pattern = sc.str()
			l.states[cur] = append(l.states[cur], ru)
		case w == "push" && inRule:
			sc.word()
			mv := move{}
			if !sc.done() {
				mv.state = sc.str()
			}
			ru.moves = append(ru.moves, mv)
		case w == "pop" && inRule:
			sc.word()
			mv := move{pop: sc.number()}
			if sc.peek() == "check" {
				sc.word()
				mv.check = true
			}
			ru.moves = append(ru.moves, mv)
		case w == "emit" && inRule:
			sc.word()
			if ru.emit != nil {
				sc.fail("a second emit")
			}
			ru.emit = sc.emitter()
		case w == "set":
			sc.word()
			inSets = true
			name := sc.str()
			s := sets[name]
			switch {
			case s == nil:
				sc.fail("set %s is not used", quote(name))
			case s.runes != nil:
				sc.fail("set %s twice", quote(name))
			default:
				s.runes = sc.items()
			}
		case inRule && w[0] >= '0' && w[0] <= '9':
			if i := sc.number(); i != len(ru.prog.code) {
				sc.fail("instruction %d where %d belongs", i, len(ru.prog.code))
			}
			ru.prog.code = append(ru.prog.code, sc.inst(sets))
		default:
			sc.fail("%q is out of place", w)
		}
		if sc.err == nil && !sc.done() {
			sc.fail("%q is left over", sc.s)
		}
		if sc.err != nil {
			return nil, fmt.Errorf("line %d: %w", n, sc.err)
		}
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}
	for name, s := range sets {
		if s.runes == nil {
			return nil, fmt.Errorf("set %s is not listed", quote(name))
		}
	}
	for state, rules := range l.states {
		for i, ru := range rules {
			if len(ru.prog.code) == 0 {
				return nil, fmt.Errorf("%s rule %d: no instructions", quote(state), i)
			}
			for pc := range ru.prog.code {
				in := &ru.prog.code[pc]
				if in.named != nil {
					in.ascii = in.named.runes.ascii
				}
				if err := in.check(ru.prog); err != nil {
					return nil, fmt.Errorf("%s rule %d instruction %d: %w", quote(state), i, pc, err)
				}
			}
			// The listing has only one of the marks.
			ru.prog.markMemo()
			for _, mv := range ru.moves {
				if _, ok := l.states[mv.state]; mv.state != "" && !ok {
					return nil, fmt.Errorf("%s rule %d: push of an unknown state %s", quote(state), i, quote(mv.state))
				}
			}
		}
	}
	return l, nil
}

// check refuses an operand outside the program, so a listing that reads
// cannot make the VM index past its code or registers.
func (in *inst) check(p *prog) error {
	pc := func(x int) bool { return x >= 0 && x < len(p.code) }
	reg := func(x int) bool { return x >= 0 && x < p.regs }
	group := func(x int) bool { return x >= 0 && x < p.groups }
	ok := true
	switch in.op {
	case opSplit, opLook, opCut:
		ok = pc(in.x) && pc(in.y)
	case opJmp:
		ok = pc(in.x)
	case opSave:
		ok = reg(in.x)
	case opCap:
		ok = group(in.x) && reg(in.y)
	case opMoved:
		ok = reg(in.x) && pc(in.y)
	case opSame:
		ok = group(in.x)
	}
	if !ok {
		return fmt.Errorf("an operand outside the program")
	}
	return nil
}
