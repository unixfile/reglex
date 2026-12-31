package rt

import (
	"slices"
	"sync"
	"sync/atomic"
	"unicode/utf8"
)

// lazyDFA is an automaton whose states are built as texts visit them. It
// gives what an automaton gives that reglex builds whole and that follows
// matches, and holds only the states that some text has led to.
//
// Its states belong to a generation. One that is full, or that cannot tell
// where a match ends, is replaced by a new one, which starts empty.
type lazyDFA struct {
	progs  []*Prog
	follow []bool
	mu     sync.Mutex // held to replace the generation
	now    atomic.Pointer[generation]
}

// LazyStates is how many states a lazily built automaton keeps before it
// starts anew.
var LazyStates = 3000

const (
	// maxLazyStates bounds how far the limit of states is raised for a text
	// that does not get by with fewer.
	maxLazyStates = 1 << 20
	// newClasses is how many classes of characters past ASCII a generation
	// has room for, the first time.
	newClasses = 8
)

// undecided is the rule of a state that reads on.
const undecided = -2

// NewLazy gives the automaton of a state whose rules have the instructions
// progs. It is built as texts are lexed, and may be used by many goroutines.
// It follows rule i to the end of its match where follow[i] holds.
func NewLazy(progs []*Prog, follow []bool) *DFA {
	return &DFA{lazy: &lazyDFA{progs: progs, follow: follow}, Named: []int16{}}
}

// generation is one automaton of a lazyDFA. Texts run through it without a
// lock, by the atomic fields; mu is held to add a state or a class.
type generation struct {
	*lazyRules
	limit int // the states it may keep
	room  int // the classes of characters past ASCII it may add

	ascii [128]uint16
	end   uint16 // the class of the end of the text
	// wide holds the characters past ASCII last seen, by their low byte,
	// each with its class in the low 16 bits.
	wide [256]atomic.Uint64
	// starts holds the state to begin in, by the class of the character
	// before the position, and of the end for none.
	starts []atomic.Pointer[lazyState]

	mu       sync.Mutex
	chars    []rune   // one character of each class, or -1 for the end
	traits   []traits // by class
	wideKeys map[string]uint16
	states   map[string]*lazyState
	builder  stateBuilder
	full     bool // there was no room for a new class
	clash    int  // a rule that the next generation must not follow, or -1
}

// lazyState is a state: the places in the code where a match may go on.
type lazyState struct {
	next    []atomic.Pointer[lazyState] // by class, nil where none was built
	win     int32                       // the rule it settles on, -1 for none, or undecided
	flags   uint8
	start   bool   // no character was read yet
	before  traits // of the character before, those that matter here
	threads []int32
}

// current gives the generation to run.
func (l *lazyDFA) current() *generation {
	if g := l.now.Load(); g != nil {
		return g
	}
	return l.renew(nil, false)
}

// renew replaces the generation old, or gives the one that did. With grow
// the new one may keep four times the states. Only the caller that makes it
// raises the limit, so that callers at the same time raise it once.
func (l *lazyDFA) renew(old *generation, grow bool) *generation {
	l.mu.Lock()
	defer l.mu.Unlock()
	if g := l.now.Load(); g != old {
		return g
	}
	follow, limit, room := slices.Clone(l.follow), LazyStates, newClasses
	if old != nil {
		old.mu.Lock()
		follow, limit, room = slices.Clone(old.follow), old.limit, old.room
		if old.clash >= 0 {
			follow[old.clash] = false
		} else if old.full {
			room *= 4
		}
		old.mu.Unlock()
		if grow {
			limit = min(4*limit, maxLazyStates)
		}
	}
	g := newGeneration(newLazyRules(l.progs, follow), limit, room)
	l.now.Store(g)
	return g
}

// newGeneration gives an automaton without states, with room for as many
// new classes of characters past ASCII.
func newGeneration(rules *lazyRules, limit, room int) *generation {
	g := &generation{lazyRules: rules, limit: limit, room: room, clash: -1, states: map[string]*lazyState{}, wideKeys: map[string]uint16{}}
	classes := g.splitASCII()
	g.end = uint16(classes)
	g.chars = make([]rune, classes+1, classes+1+room)
	for c := range g.ascii {
		g.chars[g.ascii[c]] = rune(c)
	}
	g.chars[classes] = -1
	for _, r := range g.chars {
		g.traits = append(g.traits, g.traitsOf(r))
	}
	g.starts = make([]atomic.Pointer[lazyState], cap(g.chars))
	g.builder = newStateBuilder(len(g.code))
	return g
}

// splitASCII fills ascii and gives the number of classes. Two characters
// share a class when every set holds both or neither, and both or neither
// are \w and \n: each such property splits the classes so far.
func (g *generation) splitASCII() int {
	classes := 1
	split := func(has func(c rune) bool) {
		var in, out [128]bool
		for c, k := range g.ascii {
			if has(rune(c)) {
				in[k] = true
			} else {
				out[k] = true
			}
		}
		var to [128]uint16
		for k := range classes {
			if in[k] && out[k] {
				to[k] = uint16(classes)
				classes++
			}
		}
		for c, k := range g.ascii {
			if to[k] != 0 && has(rune(c)) {
				g.ascii[c] = to[k]
			}
		}
	}
	split(func(c rune) bool { return c == '\n' })
	split(IsWordChar)
	for _, s := range g.sets {
		split(func(c rune) bool { return s.ASCII[c>>6]>>(c&63)&1 != 0 })
	}
	return classes
}

// wideClass gives the class of a character past ASCII, or false when there
// is no room for a new one.
func (g *generation) wideClass(r rune) (uint16, bool) {
	slot := &g.wide[r&255]
	if v := slot.Load(); v != 0 && rune(v>>16) == r {
		return uint16(v), true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	key := make([]byte, len(g.sets)/8+1)
	if IsWordChar(r) {
		key[0] = 1
	}
	for i, s := range g.sets {
		if s.HasWide(r) {
			key[(i+1)>>3] |= 1 << ((i + 1) & 7)
		}
	}
	c, ok := g.wideKeys[string(key)]
	if !ok {
		if len(g.chars) == cap(g.chars) {
			g.full = true
			return 0, false
		}
		c = uint16(len(g.chars))
		g.wideKeys[string(key)] = c
		g.chars = append(g.chars, r)
		g.traits = append(g.traits, g.traitsOf(r))
	}
	slot.Store(uint64(r)<<16 | uint64(c))
	return c, true
}

// runEnd is runFar of the DFA.
func (l *lazyDFA) runEnd(t string, pos int) (w, end, far int) {
	g := l.current()
	for tries := 0; ; tries++ {
		if w, end, far, ok := g.run(t, pos); ok {
			return w, end, far
		}
		g = l.renew(g, tries > 2)
	}
}

// run is runEnd within one generation, or gives false when that has to end.
func (g *generation) run(t string, pos int) (w, end, far int, ok bool) {
	c := g.end
	if pos > 0 {
		if b := t[pos-1]; b < utf8.RuneSelf {
			c = g.ascii[b]
		} else {
			r, _ := utf8.DecodeLastRuneInString(t[:pos])
			if c, ok = g.wideClass(r); !ok {
				return 0, 0, 0, false
			}
		}
	}
	s := g.starts[c].Load()
	if s == nil {
		s = g.begin(c)
	}
	end = -1
	for s.win == undecided {
		n := 1
		if pos < len(t) && t[pos] < utf8.RuneSelf {
			c = g.ascii[t[pos]]
		} else if pos >= len(t) {
			c, n = g.end, 0
		} else {
			var r rune
			r, n = utf8.DecodeRuneInString(t[pos:])
			if c, ok = g.wideClass(r); !ok {
				return 0, 0, 0, false
			}
		}
		next := s.next[c].Load()
		if next == nil {
			if next = g.step(s, c); next == nil {
				return 0, 0, 0, false
			}
		}
		if next.flags&Accept != 0 {
			end = pos
		}
		pos += n
		s = next
	}
	if s.flags&Exact == 0 {
		end = -1
	}
	return int(s.win), end, pos, true
}
