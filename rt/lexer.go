package rt

import (
	"iter"
	"math"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v3"
)

// Lexer is one of chroma's XML files: its states, each a list of rules.
type Lexer struct {
	Name     string
	Delegate string // the lexer that lexes this one's Other tokens
	EnsureNL bool
	States   map[string][]*Rule
	// Find gives the lexer a call names. When nil, chroma's registry
	// gives it.
	Find func(name string) Callee
	// Automata gives a state the automaton that finds the first rule that
	// may match. A state without one tries its rules in order.
	Automata map[string]*DFA
	// MakeAutomata, when Automata is nil, builds them at the lexer's
	// first use.
	MakeAutomata func() map[string]*DFA
	// Conf is the config chroma's registry matches names and files by.
	Conf *chroma.Config

	registry *chroma.LexerRegistry
	analyser func(text string) float32
	once     sync.Once
	compiled *compiled
}

// Callee lexes the text of a group for another lexer.
type Callee func(r *Run, text string, nested bool) []chroma.Token

// Rule is a matcher, the moves of the stack of states that follow a
// match, and what the match gives.
type Rule struct {
	Pattern string
	// Match runs the rule at pos with m reset to Regs registers, and
	// leaves the groups in m.Regs.
	Match  func(m *M, pos int) bool
	Regs   int
	Groups int
	Moves  []Move
	Emit   *Emitter
	// Tokens, when not nil, gives the tokens of a bygroups match as Emit
	// says, from the registers, without empty tokens.
	Tokens func(l *Lexer, r *Run, e *Emitter, out []chroma.Token, t string, regs []int) []chroma.Token
	// First holds every character a match can start with, or is nil when
	// that is not known. The loop tries the rule only before one of them.
	First *Set
	// One, when not nil, says the rule matches one character, any of
	// One, and nothing else. The loop then takes a run of them in one
	// round, as far as no earlier rule of the state may match.
	One *Set
}

// Move changes the stack of states: it pushes State, pushes the state
// the rule is in again when State is empty, or drops Pop states, as many
// as there are. A move from a pop element, Check, panics on an empty
// stack.
type Move struct {
	State string
	Pop   int
	Check bool
}

// Emitter gives the groups of a match their tokens.
type Emitter struct {
	Kind  string // token, bygroups, using, usingself or usingbygroup
	Type  chroma.TokenType
	Name  string // the lexer of using, the state of usingself
	Kids  []*Emitter
	Lexer int // usingbygroup's group that names the lexer
	Code  int // usingbygroup's group of code
	Remap [][2]chroma.TokenType
}

// Trouble is a lexing that ends in a panic, as chroma's does.
type Trouble string

// Slow is a match that ran out of steps.
type Slow struct {
	Lexer, State, Pattern string
	Text                  string
	Pos                   int
}

// Run holds what the nested lexers of one text share.
type Run struct {
	Slow  []Slow
	Limit int // steps a match may take, MaxSteps when 0
	// low is the least depth of the stack since the caller set it; the
	// reset to the first state at a line end sets it to 0.
	low int
}

// maxStuck is how often chroma's loop stays at one position before it
// gives the character there as an error and moves on.
const maxStuck = 1000

func (l *Lexer) find(name string) Callee {
	if l.Find != nil {
		return l.Find(name)
	}
	if l.registry == nil {
		return nil
	}
	o := l.registry.Get(name)
	if o == nil {
		return nil
	}
	return func(r *Run, text string, nested bool) []chroma.Token {
		var opts []chroma.TokeniseOption
		if nested {
			opts = append(opts, nestedOption)
		}
		it, err := o.Tokenise(text, opts...)
		if err != nil {
			panic(err)
		}
		var out []chroma.Token
		for t := range it {
			if t.Type != chroma.Ignore {
				out = append(out, t)
			}
		}
		return out
	}
}

func nestedOption(o *chroma.TokeniseOptions) {
	o.State, o.Nested, o.EnsureLF = "root", true, false
}

// Tokens lexes text from the root state, as chroma's registry gives the
// lexer: through the delegate when the file names one.
func (l *Lexer) Tokens(r *Run, text string, nested bool) []chroma.Token {
	if l.Delegate == "" {
		return l.Lex(r, text, "root", nested)
	}
	root := l.find(l.Delegate)
	if root == nil {
		panic(Trouble("no such lexer"))
	}
	lang := Coalesce(l.Lex(r, text, "root", nested))
	var b strings.Builder
	mixed := false
	for _, t := range lang {
		if t.Type == chroma.Other {
			b.WriteString(t.Value)
		} else {
			mixed = true
		}
	}
	if !mixed {
		return root(r, text, nested)
	}
	// Each Other token takes its types from the root lexer's tokens of
	// the Other text, cut to its length in bytes.
	rest := Coalesce(root(r, b.String(), nested))
	var out []chroma.Token
	var cur, pending chroma.Token
	for _, t := range lang {
		if t.Type != chroma.Other {
			if pending.Value != "" {
				out = append(out, pending)
				pending = chroma.Token{}
			}
			out = append(out, t)
			continue
		}
		for left := len(t.Value); left > 0; {
			if cur.Value == "" {
				if len(rest) == 0 {
					break
				}
				cur, rest = rest[0], rest[1:]
				continue
			}
			n := min(left, len(cur.Value))
			if pending.Value == "" {
				pending = chroma.Token{Type: cur.Type, Value: cur.Value[:n]}
			} else {
				pending.Value += cur.Value[:n]
			}
			cur.Value = cur.Value[n:]
			left -= n
			if cur.Value == "" {
				out = append(out, pending)
				pending = chroma.Token{}
			}
		}
	}
	if pending.Value != "" {
		out = append(out, pending)
	}
	return out
}

// Coalesce joins tokens of one type that follow each other, as chroma
// does before it delegates.
func Coalesce(toks []chroma.Token) []chroma.Token {
	var out []chroma.Token
	for _, t := range toks {
		switch n := len(out); {
		case t.Value == "":
		case n > 0 && out[n-1].Type == t.Type && len(out[n-1].Value) < 8192:
			out[n-1].Value += t.Value
		default:
			out = append(out, t)
		}
	}
	return out
}

// Lex gives the tokens of text as chroma's loop does. It panics with a
// Trouble where chroma panics.
func (l *Lexer) Lex(r *Run, text, first string, nested bool) []chroma.Token {
	return l.lex(r, text, first, nested, nil)
}

// batch is how many tokens lex gathers before it hands them to flush.
const batch = 512

// lex is Lex. With flush, it hands the tokens over in batches as it goes,
// stops when flush gives false, and gives the last batch.
func (l *Lexer) lex(r *Run, text, first string, nested bool, flush func([]chroma.Token) bool) (out []chroma.Token) {
	// The depths of a nested lexer's stack say nothing of the stack of
	// the lexer that called it.
	if nested {
		defer func(low int) { r.low = low }(r.low)
	}
	c := l.compile()
	added := !nested && l.EnsureNL && !strings.HasSuffix(text, "\n")
	if added {
		text += "\n"
	}
	// regexp2 reads the text as characters, each byte of bad UTF-8 as
	// U+FFFD, so the tokens hold U+FFFD there too.
	if !utf8.ValidString(text) {
		text = string([]rune(text))
	}
	t := text
	end := len(t)
	if added {
		end--
	}
	m := &M{Text: t, Limit: r.Limit}
	if flush != nil {
		out = make([]chroma.Token, 0, 2*batch)
	} else {
		out = make([]chroma.Token, 0, len(t)/8+16)
	}
	top, ok := c.index[first]
	if !ok {
		top = moveUnknown
	}
	if !nested && ChunkMin > 0 && len(t) >= ChunkMin && top >= 0 {
		if chunked, ok := l.lexChunks(c, r, m, t, text, end, top, out, flush); ok {
			return chunked
		}
	}
	out, _, _ = l.loop(c, r, m, t, text, 0, end, top, []int{top}, -1, flush, out)
	return out
}

// loop lexes t from pos with the stack of states, to end or, when stop is
// not -1, to the first token that starts at or past stop. It gives the
// tokens appended to out, and the position and the stack it stopped at.
func (l *Lexer) loop(c *compiled, r *Run, m *M, t, text string, pos, end, top int, stack []int, stop int, flush func([]chroma.Token) bool, out []chroma.Token) ([]chroma.Token, int, []int) {
	var groups []string
	last, stuck := -1, 0
	limit := end
	if stop >= 0 {
		limit = min(end, stop)
	}
	g := &Sink{Limit: limit, Batch: math.MaxInt, End: end}
	if flush != nil {
		g.Batch = batch
	}
	for pos < limit && len(stack) > 0 {
		if flush != nil && len(out) >= batch {
			if !flush(out) {
				return nil, pos, stack
			}
			out = out[:0]
		}
		if pos != last {
			last, stuck = pos, 0
		} else if stuck++; stuck >= maxStuck {
			_, n := m.Char(pos)
			out = append(out, chroma.Token{Type: chroma.Error, Value: t[pos : pos+n]})
			pos, stuck = pos+n, 0
			continue
		}
		state := stack[len(stack)-1]
		if state < 0 {
			panic(Trouble("unknown state"))
		}
		st := c.states[state]
		// The automaton names the first rule that may match; the ones
		// before it cannot. Where it follows that rule's match to its end,
		// the rule needs no matcher.
		w, wend := -1, -1
		if st.steps != nil {
			// As long as it gives whole matches of rules that give one token
			// or none and move the stack by one state at most, the loop needs
			// nothing else, so it goes from a token straight on to the next.
			g.Out, g.state = out, st
			for {
				w, wend, pos = st.follow(st.dfa, t, pos, g)
				if pos >= limit || w < 0 && len(g.Out) >= g.Batch {
					w = stepped
					break
				}
				if wend <= pos {
					break
				}
				a := &st.steps[w]
				if a.kind == stepOther {
					break
				}
				if a.run {
					wend = st.run(w, t, wend, end)
				}
				if a.token {
					g.Out = append(g.Out, chroma.Token{Type: a.typ, Value: t[pos:wend]})
				}
				pos = wend
				if a.kind != stepStay {
					if a.kind == stepPop {
						stack = stack[:len(stack)-1]
						r.low = min(r.low, len(stack))
						if len(stack) == 0 {
							w = stepped
							break
						}
					} else {
						stack = append(stack, a.state)
					}
					state = stack[len(stack)-1]
					if pos >= limit || state < 0 || c.states[state].steps == nil {
						w = stepped
						break
					}
					st = c.states[state]
					g.state = st
				}
				if pos >= limit || len(g.Out) >= g.Batch {
					w = stepped
					break
				}
			}
			out = g.Out
			if w == stepped {
				continue
			}
			if pos != last {
				last, stuck = pos, 0
			}
		} else if st.dfa != nil {
			w = st.dfa.Run(t, pos)
		}
		var ru *crule
		ri := -1
		matched := false
		next, size := m.Char(pos)
		cands := st.candidates(next)
		if st.dfa != nil {
			if w < 0 {
				cands = nil
			} else if ru, ri = st.rules[w], w; wend >= 0 && ru.emit != emitOther {
				matched = true
				m.Regs = append(m.Regs[:0], pos, wend)
			} else {
				m.Reset(ru.Regs, pos)
				matched = ru.Match(m, pos)
				if m.slow {
					r.Slow = append(r.Slow, Slow{l.Name, c.names[state], ru.Pattern, text, pos})
				}
				for !matched && len(cands) > 0 && cands[0] <= w {
					cands = cands[1:]
				}
			}
		}
		for i := 0; !matched && i < len(cands); i++ {
			ru, ri = st.rules[cands[i]], cands[i]
			m.Reset(ru.Regs, pos)
			matched = ru.Match(m, pos)
			if m.slow {
				r.Slow = append(r.Slow, Slow{l.Name, c.names[state], ru.Pattern, text, pos})
			}
		}
		if !matched {
			if next == '\n' && state != top {
				stack = append(stack[:0], top)
				r.low = 0
				continue
			}
			out = append(out, chroma.Token{Type: chroma.Error, Value: t[pos : pos+size]})
			pos += size
			continue
		}
		regs := m.Regs
		if st.runs != nil && st.runs[ri] != nil {
			regs[1] = st.run(ri, t, regs[1], end)
		}
		pos = regs[1]
		depth := len(stack)
		for _, mv := range ru.moves {
			switch {
			case mv.check && len(stack) == 0:
				panic(Trouble("pop of an empty stack"))
			case mv.pop > 0:
				stack = stack[:len(stack)-min(mv.pop, len(stack))]
				r.low = min(r.low, len(stack))
			case mv.check:
			case mv.state == moveSame:
				stack = append(stack, state)
			default:
				stack = append(stack, mv.state)
			}
		}
		// A match of nothing that leaves the state as it was would never
		// move on, so chroma takes one character as an error.
		if regs[1] == regs[0] && len(stack) == depth && stack[len(stack)-1] == state {
			_, n := m.Char(pos)
			out = append(out, chroma.Token{Type: chroma.Error, Value: t[pos : pos+n]})
			pos += n
		}
		switch ru.emit {
		case emitToken:
			out = append(out, chroma.Token{Type: ru.Emit.Type, Value: t[regs[0]:regs[1]]})
		case emitOther:
			if ru.Tokens != nil {
				out = ru.Tokens(l, r, ru.Emit, out, t, regs)
				break
			}
			groups = groups[:0]
			for i := range ru.Groups {
				g := ""
				if regs[2*i] >= 0 {
					g = t[regs[2*i]:regs[2*i+1]]
				}
				groups = append(groups, g)
			}
			out = l.emit(r, out, ru.Emit, groups)
		}
	}
	if pos < end && len(stack) == 0 {
		out = append(out, chroma.Token{Type: chroma.Error, Value: t[pos:end]})
		pos = end
	}
	return out, pos, stack
}

func (l *Lexer) emit(r *Run, out []chroma.Token, e *Emitter, groups []string) []chroma.Token {
	switch e.Kind {
	case "token":
		if e.Type == chroma.Ignore {
			return out
		}
		return append(out, chroma.Token{Type: e.Type, Value: groups[0]})
	case "usingself":
		return append(out, l.Lex(r, groups[0], e.Name, true)...)
	case "using":
		f := l.find(e.Name)
		if f == nil {
			panic(Trouble("no such lexer"))
		}
		for _, t := range f(r, groups[0], true) {
			for _, rm := range e.Remap {
				if t.Type == rm[0] {
					t.Type = rm[1]
					break
				}
			}
			if t.Type != chroma.Ignore {
				out = append(out, t)
			}
		}
		return out
	}
	if len(e.Kids) != len(groups)-1 {
		return append(out, chroma.Token{Type: chroma.Error, Value: groups[0]})
	}
	var sub Callee
	if e.Kind == "usingbygroup" {
		sub = l.find(groups[e.Lexer])
	}
	for i, k := range e.Kids {
		if sub != nil && i == e.Code-1 {
			out = append(out, sub(r, groups[i+1], false)...)
		} else {
			out = l.emit(r, out, k, groups[i+1:i+2])
		}
	}
	return out
}

// EmitText gives the tokens of e, an emitter of one group, for text.
func (l *Lexer) EmitText(r *Run, out []chroma.Token, e *Emitter, text string) []chroma.Token {
	return l.emit(r, out, e, []string{text})
}

// Group gives the text of group i, or "" when it took no part.
func Group(t string, regs []int, i int) string {
	if regs[2*i] < 0 {
		return ""
	}
	return t[regs[2*i]:regs[2*i+1]]
}

var _ chroma.Lexer = (*Lexer)(nil)

// Config is the lexer's config, for chroma.
func (l *Lexer) Config() *chroma.Config {
	if l.Conf == nil {
		l.Conf = &chroma.Config{Name: l.Name, EnsureNL: l.EnsureNL, Delegate: l.Delegate}
	}
	return l.Conf
}

// Tokenise lexes text as chroma's lexer for the file does. A state other
// than root starts the lexer there, past any delegate.
func (l *Lexer) Tokenise(text string, opts ...chroma.TokeniseOption) (iter.Seq[chroma.Token], error) {
	o := chroma.NewTokeniseOptions(opts...)
	if o.EnsureLF {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	}
	return func(yield func(chroma.Token) bool) {
		give := func(toks []chroma.Token) bool {
			for _, t := range toks {
				if !yield(t) {
					return false
				}
			}
			return true
		}
		switch {
		case o.State != "root":
			give(l.lex(&Run{}, text, o.State, o.Nested, give))
		case l.Delegate == "":
			give(l.lex(&Run{}, text, "root", o.Nested, give))
		default:
			give(l.Tokens(&Run{}, text, o.Nested))
		}
	}, nil
}

// SetRegistry sets the registry that gives the lexers a call names.
func (l *Lexer) SetRegistry(r *chroma.LexerRegistry) chroma.Lexer {
	l.registry = r
	return l
}

// SetAnalyser sets the function AnalyseText calls.
func (l *Lexer) SetAnalyser(f func(text string) float32) chroma.Lexer {
	l.analyser = f
	return l
}

// AnalyseText scores how likely text is in the lexer's language.
func (l *Lexer) AnalyseText(text string) float32 {
	if l.analyser == nil {
		return 0
	}
	return l.analyser(text)
}

// registered holds the lexers that Register was given, by name.
var registered = map[string]*Lexer{}

// Register keeps l under its name, as its XML file's config gives it.
func Register(name string, l *Lexer) *Lexer {
	registered[name] = l
	return l
}

// Registered gives the lexer of that name, or nil.
func Registered(name string) *Lexer { return registered[name] }
