package rt

import (
	"encoding/binary"
	"slices"
	"sync/atomic"
)

// A state holds threads, in the order a backtracking matcher tries them. A
// thread is a place in the code, or -1-r once rule r has matched. A match
// cuts every thread after it, since the matcher would never reach them.

// stateBuilder holds what building a state needs, for the next one to use
// again.
type stateBuilder struct {
	seen, added []uint32 // by place in the code, the round that last ran or added it
	round       uint32
	needs       []traits // by place, what needsOf gave, with known
	surely      []int8   // by place, what matchesHere gave: 1 yes, 2 no
	key         []byte

	threads []int32 // of the state to come
	next    rune    // the character read, or -1 at the end
	nextIs  traits
	before  traits // of the character before
	start   bool   // no character was read yet
	cut     bool   // a match cuts the threads to come
	ends    matchEnd
	// endsBefore and endsHere say whether a thread was added whose match
	// ended before this position, and at it.
	endsBefore, endsHere bool
}

func newStateBuilder(places int) stateBuilder {
	return stateBuilder{
		seen: make([]uint32, places), added: make([]uint32, places),
		needs: make([]traits, places), surely: make([]int8, places),
	}
}

// matchEnd says where the match of a thread ends that runs a look at the
// end of its rule.
type matchEnd uint8

const (
	endOpen   matchEnd = iota // not known yet: the thread is in no such look
	endBefore                 // before this position
	endHere                   // at this position
)

// begin gives the state to begin in after a character of class c.
func (g *generation) begin(c uint16) *lazyState {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := g.state(g.entries, g.traits[c], true, false)
	g.starts[c].Store(s)
	return s
}

// step builds the state after s on a character of class c, or gives nil
// when this generation has to end.
func (g *generation) step(s *lazyState, c uint16) *lazyState {
	g.mu.Lock()
	defer g.mu.Unlock()
	if n := s.next[c].Load(); n != nil {
		return n
	}
	if g.clash >= 0 || len(g.states) >= g.limit {
		return nil
	}
	b := &g.builder
	b.round++
	b.threads, b.next, b.nextIs, b.before, b.start = b.threads[:0], g.chars[c], g.traits[c], s.before, s.start
	b.cut, b.endsBefore, b.endsHere = false, false, false
	for _, t := range s.threads {
		b.ends = endOpen
		if t >= 0 && g.inLook[t] {
			b.ends = endBefore
		}
		g.advance(t)
	}
	threads := b.threads
	if b.endsBefore && b.endsHere {
		// One state holds matches that end at two places, and a text keeps
		// only one. A rule that ends in a look brought them here.
		for _, t := range threads {
			if r := g.ruleOf(t); g.looks[r] {
				g.clash = int(r)
				return nil
			}
		}
	}
	if b.next < 0 {
		threads = slices.DeleteFunc(threads, func(t int32) bool { return t >= 0 })
	}
	n := g.state(threads, g.traits[c], false, b.endsHere)
	s.next[c].Store(n)
	return n
}

// advance runs thread t up to the character read and past it, and adds the
// threads it becomes.
func (g *generation) advance(t int32) {
	b := &g.builder
	if b.cut {
		return
	}
	if t < 0 {
		b.threads = append(b.threads, t)
		b.endsBefore = b.endsBefore || g.follow[-1-t]
		b.cut = true
		return
	}
	for !b.cut {
		if b.seen[t] == b.round {
			return
		}
		b.seen[t] = b.round
		f := &g.code[t]
		switch f.op {
		case OpChar:
			if b.next >= 0 && g.sets[f.set].Has(b.next) {
				g.add(t + 1)
			}
			return
		case OpSplit:
			g.advance(f.x)
			t = f.y
		case OpJmp:
			t = f.x
		case OpMatch, OpSame:
			// What follows a repeated group is not known, so the rule may
			// match from there.
			b.threads = append(b.threads, -1-f.rule)
			b.cut = true
			if f.op == OpMatch {
				if b.ends == endOpen && g.follow[f.rule] {
					b.ends = endHere
				}
				b.noteEnd()
			}
			return
		case opEnds:
			b.ends = endHere
			g.advance(f.x)
			b.ends = endOpen
			return
		case opSet:
			if !g.mayHold(f) {
				return
			}
			t = f.y
		case OpAt:
			if !b.at(int(f.x)) {
				return
			}
			t = f.y
		default:
			return
		}
	}
}

// add adds a thread at t, past the jumps there.
func (g *generation) add(t int32) {
	b := &g.builder
	for g.code[t].op == OpJmp {
		t = g.code[t].x
	}
	if b.added[t] == b.round {
		return
	}
	b.added[t] = b.round
	b.threads = append(b.threads, t)
	b.noteEnd()
	b.cut = g.matchesHere(t)
}

func (b *stateBuilder) noteEnd() {
	b.endsBefore = b.endsBefore || b.ends == endBefore
	b.endsHere = b.endsHere || b.ends == endHere
}

// mayHold reports whether f, a look at one character, may hold. A look at
// the character before may whatever it says, where its set has no bit.
func (g *generation) mayHold(f *lazyInst) bool {
	b := &g.builder
	if !f.back {
		return (b.next >= 0 && g.sets[f.set].Has(b.next)) != f.not
	}
	bit := g.bits[f.set]
	return bit == 0 || (b.before&bit != 0) != f.not
}

// at reports whether the position before the character read is at where.
func (b *stateBuilder) at(where int) bool {
	switch where {
	case LineStart:
		return b.before&(noChar|isNewline) != 0
	case LineEnd, LastLineEnd:
		return b.nextIs&(noChar|isNewline) != 0
	case TextStart:
		return b.before&noChar != 0
	case TextEnd:
		return b.next < 0
	case RuleStart:
		return b.start
	case WordEdge:
		return b.before&isWord != b.nextIs&isWord
	case NoWordEdge:
		return b.before&isWord == b.nextIs&isWord
	}
	return false
}

// matchesHere reports whether a thread at t matches whatever comes next.
func (g *generation) matchesHere(t int32) bool {
	b := &g.builder
	if v := b.surely[t]; v != 0 {
		return v == 1
	}
	b.surely[t] = 2 // for a loop that comes back here
	yes := false
	switch f := &g.code[t]; f.op {
	case OpSplit:
		yes = g.matchesHere(f.x) || g.matchesHere(f.y)
	case OpJmp:
		yes = g.matchesHere(f.x)
	case OpMatch:
		yes = true
	}
	if yes {
		b.surely[t] = 1
	}
	return yes
}

// needsOf gives the traits of the character before that a thread at t asks
// for before it reads on.
func (g *generation) needsOf(t int32) traits {
	const known traits = 1 << 63
	b := &g.builder
	if t < 0 {
		return 0
	}
	if n := b.needs[t]; n != 0 {
		return n &^ known
	}
	needs := traits(0)
	b.round++
	var walk func(t int32)
	walk = func(t int32) {
		if b.seen[t] == b.round {
			return
		}
		b.seen[t] = b.round
		switch f := &g.code[t]; f.op {
		case OpSplit:
			walk(f.x)
			walk(f.y)
		case OpJmp, opEnds:
			walk(f.x)
		case opSet:
			if f.back {
				needs |= g.bits[f.set]
			}
			walk(f.y)
		case OpAt:
			switch f.x {
			case LineStart:
				needs |= noChar | isNewline
			case TextStart:
				needs |= noChar
			case WordEdge, NoWordEdge:
				needs |= isWord
			}
			walk(f.y)
		}
	}
	walk(t)
	b.needs[t] = needs | known
	return needs
}

func (g *generation) ruleOf(t int32) int32 {
	if t < 0 {
		return -1 - t
	}
	return g.code[t].rule
}

// settled gives the rule that threads settle on, -1 for none, or undecided.
func (g *generation) settled(threads []int32) int32 {
	if len(threads) == 0 {
		return -1
	}
	first := g.ruleOf(threads[0])
	if threads[0] < 0 {
		return first
	}
	if g.follow[first] {
		return undecided
	}
	// The end of a rule that is not followed does not matter.
	for _, t := range threads {
		if g.ruleOf(t) != first {
			return undecided
		}
	}
	return first
}

// state gives the state of threads after a character with the traits
// before. With accept, a match ends at the position before that character.
func (g *generation) state(threads []int32, before traits, start, accept bool) *lazyState {
	s := lazyState{win: g.settled(threads), start: start}
	if accept {
		s.flags |= Accept
	}
	if s.win >= 0 && g.follow[s.win] {
		s.flags |= Exact
	}
	if s.win == undecided {
		for _, t := range threads {
			s.before |= g.needsOf(t)
		}
		s.before &= before
		s.threads = threads
	} else {
		s.start = false
	}
	key := append(g.builder.key[:0], s.flags)
	if s.start {
		key[0] |= 128
	}
	key = binary.AppendVarint(key, int64(s.win))
	key = binary.AppendUvarint(key, uint64(s.before))
	for _, t := range s.threads {
		key = binary.AppendVarint(key, int64(t))
	}
	g.builder.key = key
	if old, ok := g.states[string(key)]; ok {
		return old
	}
	if s.win == undecided {
		s.threads = slices.Clone(s.threads)
		s.next = make([]atomic.Pointer[lazyState], cap(g.chars))
	}
	g.states[string(key)] = &s
	return &s
}
