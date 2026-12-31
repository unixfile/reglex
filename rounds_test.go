package main

import (
	"fmt"
	"html"
	"math/rand"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/unixfile/reglex/rt"
)

// A loop whose round may take nothing notes where the round began, and
// settledRounds says where that decides nothing, so that the splits in the loop
// remember where they failed. If it said so of one split too many, a rule would
// miss matches. So rules of loops in loops made at random match and capture the
// same as without a memory.
// REGLEX_ROUNDS is how many.
func TestSettledRounds(t *testing.T) {
	rules := 400
	if s := os.Getenv("REGLEX_ROUNDS"); s != "" {
		rules, _ = strconv.Atoi(s)
	}
	seed := time.Now().UnixNano()
	rnd := rand.New(rand.NewSource(seed))
	pick := func(s ...string) string { return s[rnd.Intn(len(s))] }
	var part func(depth int) string
	part = func(depth int) string {
		if depth == 0 || rnd.Intn(4) == 0 {
			return pick("a", "b", "c", ".", "[ab]", "[^a]", `\b`, "", "a?", "b*", "b*?", `(?=a)`, `(?!b)`, `(?<=b)`)
		}
		switch rnd.Intn(5) {
		case 0:
			return part(depth-1) + part(depth-1)
		case 1:
			return "(?:" + part(depth-1) + "|" + part(depth-1) + ")"
		case 2:
			return "(?:" + part(depth-1) + "|" + part(depth-1) + "|" + part(depth-1) + ")" + pick("*", "*?", "+", "+?", "?")
		case 3:
			return "(?" + pick(":", ":", ">", "=", "!") + part(depth-1) + part(depth-1) + ")"
		default:
			return "(?:" + part(depth-1) + part(depth-1) + ")" + pick("*", "*", "*?", "+", "{2,}", "{0,3}")
		}
	}
	// reader gives the lexer of x without automata, which would leave the rule
	// nothing to match, and notes where each match ends and what it captures.
	reader := func(x string, remember bool, got *[]int) (*rt.Lexer, bool) {
		l, err := readLexer(strings.NewReader(x), nil)
		if err != nil {
			t.Fatalf("%s: %v", x, err)
		}
		memo := false
		p := l.states["root"][0].prog
		for i := range p.code {
			in := &p.code[i]
			if in.op == opSplit && in.memo && len(in.of) == 0 {
				memo = true
			}
			if !remember {
				in.memo, in.of, in.need, in.all, in.yes = false, nil, nil, false, false
			}
		}
		r := l.runtime(func(ru *rule) func(*rt.M, int) bool {
			return func(m *rt.M, pos int) bool {
				ok := ru.prog.match(m, pos)
				*got = append(*got, pos)
				if ok {
					*got = append(*got, m.Regs[:2*ru.prog.groups]...)
				}
				return ok
			}
		})
		r.MakeAutomata = nil
		return r, memo
	}
	memo, compared, slow := 0, 0, 0
	for range rules {
		pattern := pick("a", "b", "", ".") + part(4) + pick("c", "cc", "ac", "b", `\bc`)
		x := fmt.Sprintf(`<lexer><config><name>Rounds</name></config><rules><state name="root"><rule pattern="%s"><token type="Keyword"/></rule><rule pattern=".|\n"><token type="Text"/></rule></state></rules></lexer>`, html.EscapeString(pattern))
		var got, want []int
		mine, remembers := reader(x, true, &got)
		plain, _ := reader(x, false, &want)
		if !remembers {
			continue
		}
		memo++
		for range 4 {
			var b strings.Builder
			for n := 20 + rnd.Intn(100); b.Len() < n; {
				b.WriteString(strings.Repeat(pick("a", "b", "ab", "aab", " ", "\n", "ac"), 1+rnd.Intn(8)))
				if rnd.Intn(12) == 0 {
					b.WriteString("c")
				}
			}
			got, want = got[:0], want[:0]
			ref := rt.Run{Limit: 20_000}
			plain.Tokens(&ref, b.String(), false)
			if len(ref.Slow) > 0 {
				slow++
				continue
			}
			mine.Tokens(&rt.Run{}, b.String(), false)
			compared++
			if !slices.Equal(got, want) {
				t.Fatalf("seed %d: %s on %q\nremembering %v\nwithout     %v", seed, pattern, b.String(), got, want)
			}
		}
	}
	t.Logf("%d of %d rules remember; %d texts compared, %d took too many steps without", memo, rules, compared, slow)
	if compared < rules/2 {
		t.Errorf("only %d texts compared", compared)
	}
}
