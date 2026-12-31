package rt

// lazyRules is the instructions of a state's rules in one list, reduced to
// what an automaton needs of them. It does not change once it is made.
type lazyRules struct {
	code    []lazyInst
	entries []int32 // where each rule starts
	follow  []bool  // the rules followed to the end of their matches
	looks   []bool  // the rules that end in a look of more than one character
	inLook  []bool  // the instructions that such a look runs
	sets    []*Set
	behind  []int32  // the sets that looks at the character before test
	bits    []traits // by set, its bit where it is among behind, else 0
}

// lazyInst is an instruction. x and y are places in the list, but x of OpAt
// is the place in the text.
type lazyInst struct {
	op        Op
	not, back bool
	x, y      int32
	set       int32
	rule      int32
}

const (
	opEnds = OpAt + 1 + iota // the match ends here if the text matches from x on
	opSet                    // go on at y if set holds the character ahead, or behind with back
)

// traits are what a state may ask of the character before it.
type traits uint64

const (
	noChar traits = 1 << iota // the text starts here
	isNewline
	isWord
	inBehind // in the first set of behind; the next bits are the others'
)

// maxBehind is how many sets behind may hold, a bit of traits each.
const maxBehind = 60

func (l *lazyRules) traitsOf(r rune) traits {
	if r < 0 {
		return noChar
	}
	t := traits(0)
	if r == '\n' {
		t |= isNewline
	}
	if IsWordChar(r) {
		t |= isWord
	}
	for i, s := range l.behind {
		if l.sets[s].Has(r) {
			t |= inBehind << i
		}
	}
	return t
}

// newLazyRules reduces the instructions of a state's rules. It keeps follow
// and clears it for a rule that cannot be followed after all.
func newLazyRules(progs []*Prog, follow []bool) *lazyRules {
	n := 0
	for _, p := range progs {
		n += len(p.Code)
	}
	l := &lazyRules{code: make([]lazyInst, 0, n), inLook: make([]bool, n), follow: follow}
	setOf := map[*Set]int32{}
	add := func(s *Set) int32 {
		i, ok := setOf[s]
		if !ok {
			i = int32(len(l.sets))
			setOf[s] = i
			l.sets = append(l.sets, s)
			l.bits = append(l.bits, 0)
		}
		return i
	}
	for i, p := range progs {
		l.addRule(int32(i), p, add)
	}
	return l
}

// addRule appends the instructions of rule i. add gives the number of a set.
func (l *lazyRules) addRule(i int32, p *Prog, add func(*Set) int32) {
	base := int32(len(l.code))
	l.entries = append(l.entries, base)
	looks := false
	for pc := range p.Code {
		in := &p.Code[pc]
		f := lazyInst{op: in.Op, not: in.Not, back: in.Back, x: base + int32(in.X), y: base + int32(in.Y), rule: i}
		next := base + int32(pc) + 1
		switch in.Op {
		case OpSave, OpCap:
			f.op, f.x = OpJmp, next
		case OpMoved:
			f.op, f.x = OpSplit, next
		case OpCut:
			f.op = OpJmp
		case OpAt:
			f.x, f.y = int32(in.X), next
		case OpLook:
			if c := oneCharLook(p, in); c != nil {
				f.op, f.back, f.set = opSet, c.Back, add(c.Set)
				if c.Back && !l.addBehind(f.set) {
					l.follow[i] = false
				}
			} else if l.follow[i] {
				f.op, looks = opEnds, true
			} else {
				f.op, f.x = OpJmp, f.y
			}
		}
		l.code = append(l.code, f)
	}
	// The last instruction of a cut's body goes on after the cut.
	for pc := range p.Code {
		if in := &p.Code[pc]; in.Op == OpCut {
			after := base + int32(in.Y)
			l.code[after-1] = lazyInst{op: OpJmp, x: after, rule: i}
		}
	}
	l.looks = append(l.looks, looks)
	if looks {
		for pc := base; pc < int32(len(l.code)); pc++ {
			if f := &l.code[pc]; f.op == opEnds {
				l.reach(f.x, l.inLook)
			}
		}
	}
	// Only the sets of instructions that a run comes to split the classes.
	reached := make([]bool, len(l.code))
	l.reach(base, reached)
	for pc := base; pc < int32(len(l.code)); pc++ {
		if f := &l.code[pc]; reached[pc] && f.op == OpChar {
			f.set = add(p.Code[pc-base].Set)
		}
	}
}

// oneCharLook gives the instruction that tests the one character which in,
// a look, looks at, or nil when it looks at more.
func oneCharLook(p *Prog, in *Inst) *Inst {
	if in.X+1 < len(p.Code) && p.Code[in.X].Op == OpChar && p.Code[in.X+1].Op == OpMatch {
		return &p.Code[in.X]
	}
	return nil
}

// addBehind gives the set a bit of traits, or false when none is left.
func (l *lazyRules) addBehind(set int32) bool {
	if l.bits[set] != 0 {
		return true
	}
	if len(l.behind) == maxBehind {
		return false
	}
	l.bits[set] = inBehind << len(l.behind)
	l.behind = append(l.behind, set)
	return true
}

// reach marks the instructions that a run from an instruction may come to.
func (l *lazyRules) reach(from int32, marked []bool) {
	todo := []int32{from}
	for len(todo) > 0 {
		pc := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if marked[pc] {
			continue
		}
		marked[pc] = true
		switch f := &l.code[pc]; f.op {
		case OpChar:
			todo = append(todo, pc+1)
		case OpSplit:
			todo = append(todo, f.x, f.y)
		case OpJmp, opEnds:
			todo = append(todo, f.x)
		case opSet, OpAt:
			todo = append(todo, f.y)
		}
	}
}
