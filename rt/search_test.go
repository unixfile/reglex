package rt

import "testing"

func TestSearch(t *testing.T) {
	b := &Set{ASCII: [2]uint64{0, 1 << ('b' - 64)}}
	matches := func(first *Set, code ...Inst) *Search {
		return &Search{Prog: &Prog{Code: append(code, Inst{Op: OpMatch})}, Regs: 2, First: first}
	}
	one := matches(b, Inst{Op: OpChar, Set: b})
	atStart := matches(nil, Inst{Op: OpSave}, Inst{Op: OpAt, X: TextStart}, Inst{Op: OpChar, Set: b})
	atEnd := matches(nil, Inst{Op: OpAt, X: TextEnd})
	for _, c := range []struct {
		s    *Search
		text string
		want bool
	}{
		{one, "éab", true}, {one, "a", false}, {one, "", false},
		{atStart, "ba", true}, {atStart, "ab", false}, {atStart, "", false},
		{atEnd, "", true}, {atEnd, "é", true},
	} {
		if got := c.s.In(c.text); got != c.want {
			t.Errorf("%q: %v, want %v", c.text, got, c.want)
		}
	}
}
