package rt

import (
	"slices"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v3"
)

// compiled is a lexer's states by number, each with the rules that can
// match before a given next character.
type compiled struct {
	names  []string
	index  map[string]int
	states []*cstate
	root   int  // the state that most texts start in
	saves  bool // whether a move keeps the stack
}

// start gives the number of the state name, or moveUnknown.
func (c *compiled) start(name string) int {
	if i, ok := c.index[name]; ok {
		return i
	}
	return moveUnknown
}

// cstate is one state: its rules, and for each next character the rules
// whose first character can be it, in order. A rule whose First is nil is
// in every list.
type cstate struct {
	rules []*crule
	ascii [128][]int
	other []int // the rules for a character past ASCII
	dfa   *DFA
	// runs holds, by rule, the run of a rule that matches one character
	// and gives one token, or nil; runs is nil when no rule has one.
	runs []*run
	// steps holds, by rule, what the loop does after a whole match that the
	// automaton gives; it is nil when the automaton follows no match.
	// follow is then the automaton, as code where it has some.
	steps  []step
	follow func(d *DFA, t string, pos int, g *Sink) (w, end, at int)
}

// step is what a match of a rule does where that is simple: a token of
// typ or none, and a move of the stack by one state at most.
type step struct {
	kind  uint8
	token bool
	run   bool // the match may go on over the next characters, as runs says
	whole bool // the rule's emitter gives the match to another lexer
	typ   chroma.TokenType
	state int // the state stepPush pushes
}

const (
	stepStay  = iota // the stack stays as it is
	stepPush         // a push of state
	stepPop          // a pop of one state
	stepOther        // anything else, which the loop does the long way
)

// stepped is the rule the loop notes once it has done what a match gives.
const stepped = -3

// run is where a rule that takes one character may take the next one in
// the same round: before a character of One that no earlier rule of the
// state may match at.
type run struct {
	ascii [2]uint64 // the ASCII characters of One no earlier rule starts with
	other bool      // whether no earlier rule starts with a character past ASCII
	one   *Set
}

// crule is a rule with its moves by state number.
type crule struct {
	*Rule
	moves []cmove
	emit  int // how the rule gives its tokens: emitNone, emitToken, emitWhole or emitOther
}

const (
	emitNone  = iota // no token, eg no emitter or a token of Ignore
	emitToken        // one token of the match
	emitWhole        // the tokens another lexer gives for the match
	emitOther        // as the emitter says
)

// cmove is a Move with its state as a number: -1 for the state the rule
// is in, -2 for a state the lexer lacks, and less for a Saved, with check set
// so that the loop finds it off its usual way.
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
		if l.Load != nil {
			l.Load(l)
		}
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
		c.root = c.start("root")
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
					} else if e.Kind == "using" || e.Kind == "usingself" {
						cr.emit = emitWhole
					}
					for _, mv := range ru.Moves {
						m := cmove{state: moveSame, pop: mv.Pop, check: mv.Check}
						if mv.State != "" {
							m.state = c.start(mv.State)
						} else if mv.Saved != 0 {
							m.state, m.check, c.saves = mv.Saved.stateOf(), true, true
						}
						cr.moves = append(cr.moves, m)
					}
					done[ru] = cr
				}
				s.rules = append(s.rules, cr)
			}
			s.lists()
			s.dfa = l.Automata[name]
			s.makeRuns()
			s.makeSteps(c.index[name])
			c.states = append(c.states, s)
		}
		l.compiled = c
	})
	return l.compiled
}

// makeSteps fills steps for s, which is state number self.
func (s *cstate) makeSteps(self int) {
	if s.dfa == nil || s.dfa.Named == nil {
		return
	}
	s.follow = (*DFA).runEnd
	if s.dfa.Code != nil {
		s.follow = s.dfa.Code
	}
	for i, cr := range s.rules {
		a := step{kind: stepOther}
		if cr.emit != emitOther || s.dfa.Grouped != nil && s.dfa.Grouped[i] {
			// The stack is never empty before a rule's first move, so Check
			// asks nothing of it.
			switch {
			case len(cr.moves) == 0:
				a.kind = stepStay
			case len(cr.moves) > 1 || cr.moves[0].pop > 1 || cr.moves[0].state < moveUnknown:
			case cr.moves[0].pop == 1:
				a.kind = stepPop
			case cr.moves[0].check:
				a.kind = stepStay
			case cr.moves[0].state == moveSame:
				a.kind, a.state = stepPush, self
			default:
				a.kind, a.state = stepPush, cr.moves[0].state
			}
		}
		// The code gives the tokens of a rule it notes groups or an end for.
		if s.dfa.Grouped == nil || !s.dfa.Grouped[i] {
			if cr.emit == emitToken {
				a.token, a.typ = true, cr.Emit.Type
			}
			a.whole = cr.emit == emitWhole
		}
		a.run = s.runs != nil && s.runs[i] != nil
		s.steps = append(s.steps, a)
	}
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

// makeRuns gives a run to each rule that takes one character of its One,
// moves no state and gives at most one token, so that its matches in a
// row give the tokens of one match of them all once merged.
func (s *cstate) makeRuns() {
	for i, cr := range s.rules {
		if cr.One == nil || len(cr.moves) > 0 || cr.emit == emitOther || cr.emit == emitWhole {
			continue
		}
		ru := &run{one: cr.One}
		for c := range rune(128) {
			if l := s.ascii[c]; cr.One.Has(c) && l[0] == i {
				ru.ascii[c>>6] |= 1 << (c & 63)
			}
		}
		ru.other = len(cr.One.Ranges) > 0 && s.other[0] == i
		if s.runs == nil {
			s.runs = make([]*run, len(s.rules))
		}
		s.runs[i] = ru
	}
}

// run gives where the run of rule i that starts at pos ends, before end:
// past each next character of its One where no earlier rule may match,
// by the lists of first characters or else by the automaton, whose reading in
// vain g notes.
func (s *cstate) run(i int, t string, pos, end int, g *Sink) int {
	ru := s.runs[i]
	for pos < end {
		c, n := rune(t[pos]), 1
		if c < utf8.RuneSelf {
			if ru.ascii[c>>6]>>(c&63)&1 != 0 {
				pos++
				continue
			}
		} else if c, n = utf8.DecodeRuneInString(t[pos:]); ru.other && ru.one.HasWide(c) {
			pos += n
			continue
		}
		if s.dfa == nil || !ru.one.Has(c) {
			break
		}
		// Where the automaton follows matches, it tells more surely that
		// no earlier rule matches, and as code it asks itself.
		w := -1
		if g.m.left(g.at) {
			break
		}
		if s.dfa.Named != nil {
			w, _, _ = s.dfa.runEnd(t, pos, g)
		} else {
			w = s.dfa.run(t, pos, g)
		}
		if w != i {
			break
		}
		pos += n
	}
	return pos
}
