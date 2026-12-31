package main

import (
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/unixfile/reglex/rt"
)

// slowTexts are texts that took minutes, by the name of the lexer: a head, a
// part that comes again and again, and a tail. Fuzzing found them.
//
// In all but one a rule fails late at every position, eg one that reads on
// for an end that never comes, and in html the automata read far ahead and
// find nothing.
var slowTexts = []struct{ lexer, head, part, tail string }{
	{"batchfile", "ET)^ /P=&`;0p|FOr  /F <&`&`  /F <&`%s/% &`  /F\" <&", "`^!\ufffd\" <&", "\n"},
	{"c_", "/!ru", `"`, "\n"},
	{"fish", "(tnctiKewkfe", "#-bfe", ""},
	{"genshi_html", "< script W>GU< /ipt ><   ", "(<script ><   ", "/scri"},
	{"html", "<!f><??></S    STyLE4   =3 /   ><      ", "/StYlE > < SCRipt ></ SCRIptH<S(Yle\"A6_  K2r-", "\n"},
	{"janet", "l.(redull.(redu", "`", "g``thrthr"},
	{"jungle", "kl", "\x01", ""},
	{"lilypond", "^whed-----wwhePan\\Pa\n^-sit33ly-dR='''s0page", "--wlef", "\n"},
	{"markless", "v,", strings.Repeat("`", 3400) + "\n", ""},
	{"mason", "<%_></%>H<%%", "!<%def  ></%j%>;", "\n"},
	{"myghty", "<%_></%>H<%%", "!<%def  ></%j%>;", "\n"},
	{"v", "$if $glcr}c\\clan:", "  000000e", "\n"},
	{"v", "", "b/*@\ntrim_str pre7t_", ""},
	{"v_shell", "", "\re\x14wo/*si\xeaa\nrm\nrmdi#\np\xeaa@M\x14wo$", ""},
}

// fuzzNames gives the lexers by the names that the texts of the fuzzing go by:
// that of the lexer in small letters, with _ for all but letters and digits.
func fuzzNames() map[string]*pair {
	byName := map[string]*pair{}
	pairs, _ := load()
	plain := regexp.MustCompile(`[^a-z0-9]`)
	for _, p := range pairs {
		byName[plain.ReplaceAllString(strings.ToLower(p.ref.Config().Name), "_")] = p
	}
	return byName
}

// Each text of testdata/faults/LEXER, where fuzzing once found other tokens in
// one of the targets, has chroma's tokens.
func TestFaultTexts(t *testing.T) {
	byName := fuzzNames()
	files, err := filepath.Glob("testdata/faults/*/*")
	if err != nil || len(files) == 0 {
		t.Fatalf("no texts: %v", err)
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		p := byName[filepath.Base(filepath.Dir(file))]
		if p == nil {
			t.Errorf("%s: no such lexer", file)
			continue
		}
		if v, detail, _ := verdict(p, string(text)); v != "same" {
			t.Errorf("%s: %s: %s", file, v, detail)
		}
	}
}

// A text of 64 KB takes no minutes, whatever is in it, and no match of it
// runs out of steps. At 60 bytes, which chroma answers on a slow machine too, the
// tokens are chroma's.
func TestSlowTexts(t *testing.T) {
	const size, limit = 64 << 10, 5 * time.Second
	byName := fuzzNames()
	for _, x := range slowTexts {
		p := byName[x.lexer]
		if p == nil {
			t.Errorf("no lexer %s", x.lexer)
			continue
		}
		text := func(size int) string {
			return x.head + strings.Repeat(x.part, size/len(x.part)+1) + x.tail
		}
		short := text(60)
		if v, detail, _ := verdict(p, short); v != "same" {
			t.Errorf("%s: %s: %s", x.lexer, v, detail)
		}
		start := time.Now()
		_, run, trouble := mineOf(p.tok(), text(size), 0)
		took := time.Since(start)
		if trouble != "" || len(run.Slow) > 0 || took > limit {
			t.Errorf("%s: %v, %d matches out of steps, %s", x.lexer, took, len(run.Slow), trouble)
		}
		t.Logf("%s: %v", x.lexer, took)
	}
}

// In Markless a literal ends where the backticks that start it come again on the
// line, and in Mason a block ends at its own name. Where that does not come before
// the end of the line, no length of the start is tried. The tokens of texts with
// many such starts, short and long, are chroma's.
func TestStartsComeAgain(t *testing.T) {
	byName := fuzzNames()
	rnd := rand.New(rand.NewSource(216))
	for lexer, parts := range map[string][]string{
		"markless": {"a", " ", "b`", "\n", "\n\n", "é"},
		"mason":    {"<%def x>", "</%def>", "<%method ", "</%method>", ">", "\n", " ", "a"},
	} {
		p := byName[lexer]
		if p == nil {
			t.Errorf("no lexer %s", lexer)
			continue
		}
		for range 100 {
			var b strings.Builder
			for b.Len() < 1500 {
				if lexer == "markless" && rnd.Intn(2) == 0 {
					b.WriteString(strings.Repeat("`", 1+rnd.Intn(200)))
				}
				b.WriteString(parts[rnd.Intn(len(parts))])
			}
			if v, detail, _ := verdict(p, b.String()); v != "same" {
				t.Fatalf("%s: %s: %s\n%q", lexer, v, detail, b.String())
			}
		}
	}
}

// A lexer that reglex v0.3.0 wrote calls Seen at its splits and Leave at the
// end of a run. With this runtime too, its rule tries each split once at each
// position, here of (a|a)*b on a text without b, where every split has two
// ways on that come to the same.
func TestSeen(t *testing.T) {
	m := &rt.M{Text: strings.Repeat("a", 2000)}
	m.Reset(2, 0)
	noted := m.Enter()
	pc, pos, matched := 0, 0, false
run:
	for !matched && !m.Tick() {
		ok := false
		switch pc {
		case 0: // the loop: a round, or on to the b
			if ok = !m.Seen(0, pos); ok {
				m.Push(3, pos)
				pc = 1
			}
		case 1: // the choice of two a
			if ok = !m.Seen(1, pos); ok {
				m.Push(2, pos)
				pc = 2
			}
		case 2:
			if c, n := m.Char(pos); n > 0 && c == 'a' {
				pos, pc, ok = pos+n, 0, true
			}
		case 3:
			c, n := m.Char(pos)
			matched = n > 0 && c == 'b'
		}
		if !ok && !matched {
			if len(m.Stack) == 0 {
				break run
			}
			b := m.Pop()
			pc, pos = b.PC, b.Pos
		}
	}
	m.Leave(noted)
	if matched || m.Slow() {
		t.Errorf("matched %v, out of steps %v", matched, m.Slow())
	}
}
