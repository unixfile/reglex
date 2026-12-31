package main

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// reparse gives the lexer read back from l's listing. With REGLEX_PARSED
// set, every check runs on lexers given by it.
func reparse(l *lexer) *lexer {
	var b bytes.Buffer
	if err := writeDump(&b, l); err != nil {
		panic(fmt.Sprintf("%s: %v", l.name, err))
	}
	out, err := readDump(&b)
	if err != nil {
		panic(fmt.Sprintf("%s: %v", l.name, err))
	}
	return out
}

// sameLexer reports the first difference between a lexer and the one read
// from its listing. Classes are the same when they hold the same
// characters.
func sameLexer(a, b *lexer) string {
	if a.name != b.name || a.delegate != b.delegate || a.ensureNL != b.ensureNL {
		return "config"
	}
	if len(a.states) != len(b.states) {
		return "number of states"
	}
	for s, rules := range a.states {
		if len(rules) != len(b.states[s]) {
			return "rules of " + s
		}
		for i, x := range rules {
			y := b.states[s][i]
			where := fmt.Sprintf("%s rule %d", s, i)
			if x.pattern != y.pattern || x.prog.groups != y.prog.groups || x.prog.regs != y.prog.regs || len(x.prog.code) != len(y.prog.code) {
				return where
			}
			if !reflect.DeepEqual(x.moves, y.moves) || !reflect.DeepEqual(x.emit, y.emit) {
				return where + ": moves or emit"
			}
			for pc := range x.prog.code {
				p, q := x.prog.code[pc], y.prog.code[pc]
				if p.op != q.op || p.x != q.x || p.y != q.y || p.back != q.back || p.not != q.not || p.memo != q.memo || p.fold != q.fold {
					return fmt.Sprintf("%s instruction %d", where, pc)
				}
				if p.all != q.all || p.yes != q.yes || !slices.Equal(p.of, q.of) || !reflect.DeepEqual(p.need, q.need) {
					return fmt.Sprintf("%s instruction %d: marks", where, pc)
				}
				if p.op == opChar && (p.ascii != q.ascii || p.runes().key() != q.runes().key()) {
					return fmt.Sprintf("%s instruction %d: class", where, pc)
				}
			}
		}
	}
	return ""
}

// Every listing reads back into the lexer it was written from, and the
// lexer read back writes the same listing.
func TestDump(t *testing.T) {
	pairs, _ := load()
	each(pairs, func(p *pair) {
		if p.mine.saves() {
			return // a listing has no form for these moves
		}
		var first, second bytes.Buffer
		if err := writeDump(&first, p.mine); err != nil {
			t.Errorf("%s: %v", p.file, err)
			return
		}
		back, err := readDump(bytes.NewReader(first.Bytes()))
		if err != nil {
			t.Errorf("%s: %v", p.file, err)
			return
		}
		if d := sameLexer(p.mine, back); d != "" {
			t.Errorf("%s: read back, differs at %s", p.file, d)
		}
		if err := writeDump(&second, back); err != nil {
			t.Errorf("%s: %v", p.file, err)
		}
		if !bytes.Equal(first.Bytes(), second.Bytes()) {
			t.Errorf("%s: the listing read back writes another", p.file)
		}
	})
}

const tiny = "reglex listing 1\nlexer `T`\ndelegate `HTML`\nensure-nl\n\nstate `root`\n" +
	"  rule groups 2 regs 5 " + `"\\G\n"` + "\n" +
	"     0  save r4\n     1  char 'a'\n     2  char `[0-9]`\n     3  char not U+000A\n" +
	"     4  same 1 back fold\n     5  split 6, 7 memo\n     6  char none\n     7  look 8, 9 not\n" +
	"     8  match\n     9  group 0 from r4\n    10  match\n" +
	"    push `root`\n    push\n    pop 1\n    pop 0 check\n" +
	"    emit usingbygroup 1 2 (token Keyword, using `Go` remap (Text Other, Name Keyword), bygroups ())\n" +
	"\nset `[0-9]` '0'-'9' U+0100-U+10FFFF\n"

// The listing of a small lexer, with every form the format has.
func TestDumpForms(t *testing.T) {
	l, err := readDump(strings.NewReader(tiny))
	if err != nil {
		t.Fatal(err)
	}
	ru := l.states["root"][0]
	if l.name != "T" || l.delegate != "HTML" || !l.ensureNL || ru.pattern != "\\G\n" || ru.prog.groups != 2 || ru.prog.regs != 5 {
		t.Errorf("config or rule: %+v %+v", l, ru)
	}
	set := ru.prog.code[2].class
	for r, want := range map[rune]bool{'0': true, '9': true, 'a': false, 0xff: false, 0x100: true, 0x10ffff: true} {
		if set.has(r) != want {
			t.Errorf("set has %U: %v", r, !want)
		}
	}
	if c := ru.prog.code[3].class; !c.other || c.ch != '\n' {
		t.Errorf("not U+000A: %+v", c)
	}
	if !ru.prog.code[5].memo || !ru.prog.code[7].not || !ru.prog.code[4].back || !ru.prog.code[4].fold {
		t.Error("flags")
	}
	want := []move{{state: "root"}, {}, {pop: 1}, {check: true}}
	if !reflect.DeepEqual(ru.moves, want) {
		t.Errorf("moves %+v", ru.moves)
	}
	e := ru.emit
	if e.kind != "usingbygroup" || e.lexer != 1 || e.code != 2 || len(e.kids) != 3 || e.kids[1].name != "Go" || len(e.kids[1].remap) != 2 || e.kids[2].kind != "bygroups" {
		t.Errorf("emit %s", e.dump())
	}
	var b bytes.Buffer
	if err := writeDump(&b, l); err != nil {
		t.Fatal(err)
	}
	if b.String() != tiny {
		t.Errorf("written again:\n%s", b.String())
	}
}

// A listing that breaks the format is refused with the line it breaks.
func TestDumpErrors(t *testing.T) {
	rule := "reglex listing 1\nlexer `T`\nstate `root`\n  rule groups 1 regs 3 `x`\n"
	for _, c := range []struct{ text, err string }{
		{"reglex dump 2\n", "line 1:"},
		{rule + "     0  hop\n", `line 5: "hop" is not an instruction`},
		{rule + "     1  match\n", "line 5: instruction 1 where 0 belongs"},
		{rule + "     0  jmp 7\n", "an operand outside the program"},
		{rule + "     0  save r3\n", "an operand outside the program"},
		{rule + "     0  match fold\n", `"fold" is no flag of match`},
		{rule + "     0  char `[a]`\n", "set `[a]` is not listed"},
		{rule + "     0  char `[a]\n", "a backquote is not closed"},
		{rule + "     0  char U+12\n", "is not a character"},
		{rule + "     0  match\n\nset `[a]` 'a'\n", "set `[a]` is not used"},
		{rule + "     0  char `[a]`\n\nset `[a]` 'b' 'a'\n", "ranges out of order"},
		{rule + "     0  match\n    push `nowhere`\n", "push of an unknown state `nowhere`"},
		{rule + "     0  match\n    emit token Nothing\n", `"Nothing" is not a token type`},
		{rule + "     0  match\n    emit token Text\n    emit token Text\n", "a second emit"},
		{rule + "     0  match\n    emit bygroups (token Text\n", "a word is missing"},
		{rule + "     0  match\n    pop 1 x\n", `"x" is left over`},
		{"reglex listing 1\n  push\n", `line 2: "push" is out of place`},
		{rule, "no instructions"},
	} {
		_, err := readDump(strings.NewReader(c.text))
		if err == nil || !strings.Contains(err.Error(), c.err) {
			t.Errorf("%q: got %v, want %q", c.text, err, c.err)
		}
	}
}

// A split whose outcome depends on the text of a group has no flag in the
// listing, which promises that the position alone decides, and the lexer read
// back knows it again.
func TestDumpMemo(t *testing.T) {
	const listing = "reglex listing 1\nlexer `T`\n\nstate `root`\n" +
		"  rule groups 2 regs 4 `(a)b*\\1`\n" +
		"     0  save r2\n     1  char 'a'\n     2  group 1 from r2\n" +
		"     3  split 4, 6\n     4  char 'b'\n     5  jmp 3\n     6  same 1\n     7  match\n" +
		"    emit token Text\n"
	l, err := readDump(strings.NewReader(listing))
	if err != nil {
		t.Fatal(err)
	}
	if in := l.states["root"][0].prog.code[3]; !in.memo || !slices.Equal(in.of, []int{1}) {
		t.Errorf("split read back: memo %v, of %v", in.memo, in.of)
	}
	var out bytes.Buffer
	if err := writeDump(&out, l); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "memo") {
		t.Errorf("a split that depends on a group has the flag:\n%s", &out)
	}
}
