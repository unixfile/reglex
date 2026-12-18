package rt

import (
	"slices"

	"github.com/alecthomas/chroma/v3"
)

// compiled is a lexer's states by number, each with the rules that can
// match before a given next character.
type compiled struct {
	names  []string
	index  map[string]int
	states []*cstate
}

// cstate is one state: its rules, and for each next character the rules
// whose first character can be it, in order. A rule whose First is nil is
// in every list.
type cstate struct {
	rules []*crule
	ascii [128][]int
	other []int // the rules for a character past ASCII
	dfa   *DFA
}

// crule is a rule with its moves by state number.
type crule struct {
	*Rule
	moves []cmove
	emit  int // how the rule gives its tokens: emitNone, emitToken or emitOther
}

const (
	emitNone  = iota // no token, eg no emitter or a token of Ignore
	emitToken        // one token of the match
	emitOther        // as the emitter says
)

// cmove is a Move with its state as a number: -1 for the state the rule
// is in, -2 for a state the lexer lacks.
type cmove struct {
	state int
	pop   int
	check bool
}

const (
	moveSame    = -1
	moveUnknown = -2
)

func (l *Lexer) compile() *compiled {
	l.once.Do(func() {
		if l.Automata == nil && l.MakeAutomata != nil {
			l.Automata = l.MakeAutomata()
		}
		c := &compiled{index: map[string]int{}}
		c.names = make([]string, 0, len(l.States))
		for name := range l.States {
			c.names = append(c.names, name)
		}
		slices.Sort(c.names)
		for i, name := range c.names {
			c.index[name] = i
		}
		done := map[*Rule]*crule{}
		for _, name := range c.names {
			s := &cstate{}
			for _, ru := range l.States[name] {
				cr := done[ru]
				if cr == nil {
					cr = &crule{Rule: ru, emit: emitOther}
					if e := ru.Emit; e == nil || e.Kind == "token" && e.Type == chroma.Ignore {
						cr.emit = emitNone
					} else if e.Kind == "token" {
						cr.emit = emitToken
					}
					for _, mv := range ru.Moves {
						m := cmove{state: moveSame, pop: mv.Pop, check: mv.Check}
						if mv.State != "" {
							m.state = moveUnknown
							if i, ok := c.index[mv.State]; ok {
								m.state = i
							}
						}
						cr.moves = append(cr.moves, m)
					}
					done[ru] = cr
				}
				s.rules = append(s.rules, cr)
			}
			s.lists()
			s.dfa = l.Automata[name]
			c.states = append(c.states, s)
		}
		l.compiled = c
	})
	return l.compiled
}

// lists fills the rules for each next character, sharing equal lists.
func (s *cstate) lists() {
	shared := map[string][]int{}
	pick := func(take func(*crule) bool) []int {
		var key []byte
		var out []int
		for i, cr := range s.rules {
			if take(cr) {
				key = append(key, byte(i), byte(i>>8))
				out = append(out, i)
			}
		}
		if prev, ok := shared[string(key)]; ok {
			return prev
		}
		shared[string(key)] = out
		return out
	}
	for c := range rune(128) {
		s.ascii[c] = pick(func(cr *crule) bool { return cr.First == nil || cr.First.Has(c) })
	}
	s.other = pick(func(cr *crule) bool { return cr.First == nil || len(cr.First.Ranges) > 0 })
}

// candidates are the rules of s that can match before c, by index.
func (s *cstate) candidates(c rune) []int {
	if c >= 0 && c < 128 {
		return s.ascii[c]
	}
	return s.other
}
