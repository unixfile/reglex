package rt

import (
	"fmt"
	"iter"
	"math"
	"slices"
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
	// Find gives the lexer a call names. When nil, the registry that
	// SetRegistry set gives it, and without one the lexers registered.
	Find func(name string) Callee
	// FindLexer, when not nil, is asked before Find and gives the lexer a
	// call names where it is one of reglex's, else nil. Its spans need no
	// tokens in between.
	FindLexer func(name string) *Lexer
	// Automata gives a state the automaton that finds the first rule that
	// may match. A state without one tries its rules in order.
	Automata map[string]*DFA
	// MakeAutomata, when Automata is nil, builds them at the lexer's
	// first use.
	MakeAutomata func() map[string]*DFA
	// Load, when not nil, fills States and Automata at the lexer's first
	// use.
	Load func(l *Lexer)
	// Body, when not nil, picks the lexers of tokens of Generic.
	Body BodyLexer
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
	Tokens func(l *Lexer, r *Run, e *Emitter, out []Span, t string, regs []int) []Span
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
// stack. One with Saved does that alone.
type Move struct {
	State string
	Pop   int
	Check bool
	Saved Saved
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

func (t Trouble) Error() string { return "reglex: " + string(t) }

// Slow is a match that ran out of steps.
type Slow struct {
	Lexer, State, Pattern string
	Text                  string
	Pos                   int
}

// Run holds what the nested lexers of one text share.
type Run struct {
	callees callees
	Slow    []Slow
	Limit   int // steps a match may take, when 0 as MaxSteps and StepsPerByte say
	// low is the least depth of the stack since the caller set it; the
	// reset to the first state at a line end sets it to 0.
	low int
	// made holds the texts the lexers made, which chunks share.
	made *made
	// free holds what lexers called on this text have done with, for the
	// next one called.
	free []*scratch
	// batch is an empty list for the spans that lex hands on.
	batch []Span
	// kept are the stacks that the text being lexed keeps, see Saved.
	kept savedStacks
}

// scratch is what a lexer needs to lex a text, besides the text.
type scratch struct {
	m     M
	g     Sink
	stack []int
}

// take gives a scratch for t.
func (r *Run) take(t string) *scratch {
	var s *scratch
	if n := len(r.free); n > 0 {
		s, r.free = r.free[n-1], r.free[:n-1]
	} else {
		s = &scratch{}
	}
	s.m.forget()
	s.m.Text, s.m.Limit = t, matchLimit(t, r.Limit)
	return s
}

// maxStuck is how often chroma's loop stays at one position before it
// gives the character there as an error and moves on.
const maxStuck = 1000

// firstIdle is the round at one position from which the loop looks for rounds
// that repeat.
const firstIdle = 8

// rounds notes a round at a position, to find those that repeat: the state and
// the depth of the stack then, and the spans given.
type rounds struct{ round, state, depth, out int }

// skip is called at the start of round stuck at a position with the stack.
// What the loop does there depends on the top of the stack alone. So when the
// state noted is on top again, the loop has not gone below the depth noted,
// which low tells, and it gave no text, then the rounds since repeat and leave
// what they pushed each time. skip gives the round and the stack after as many
// repeats as there is room for, and the low to go on with.
func (o *rounds) skip(stuck int, stack []int, low int, out []Span) (int, []int, int) {
	top := stack[len(stack)-1]
	if stuck > firstIdle && stuck > o.round && top == o.state && low >= o.depth && len(out) >= o.out {
		n := stuck - o.round
		if times := (maxStuck - stuck) / n; times > 0 && !slices.ContainsFunc(out[o.out:], func(s Span) bool { return s.Start != s.End }) {
			pushed := slices.Clone(stack[o.depth:])
			for range times {
				stack = append(stack, pushed...)
			}
			stuck += times * n
		}
	}
	// The rounds may take some before they repeat, and what they pop below the
	// depth noted they may push again.
	if stuck&(stuck-1) == 0 || low < o.depth {
		*o = rounds{stuck, stack[len(stack)-1], len(stack), len(out)}
		low = len(stack)
	}
	return stuck, stack, low
}

// call lexes text for another lexer, appends its spans to out and gives
// them. Their positions are in text, or from madeAt on in a text made.
type call func(r *Run, out []Span, text string, nested bool) []Span

// callee gives the lexer that l calls by name, or nil. A text often calls
// the same one many times in a row, so r remembers the last.
func (r *Run) callee(l *Lexer, name string) call {
	if c := &r.callees; c.from != l || c.name != name || c.f == nil {
		*c = callees{l, name, l.callee(name)}
	}
	return r.callees.f
}

// callees is the last lexer looked up: the one that from calls name.
type callees struct {
	from *Lexer
	name string
	f    call
}

// alone reports whether nothing was set to give l the lexers it calls, so
// that those registered do.
func (l *Lexer) alone() bool { return l.FindLexer == nil && l.Find == nil && l.registry == nil }

// plain is called for the root lexer that a lexer alone lacks.
func plain(_ *Run, out []Span, text string, _ bool) []Span {
	if text == "" {
		return out
	}
	return append(out, span(chroma.Text, 0, len(text)))
}

// callee gives the lexer a call names, or nil.
func (l *Lexer) callee(name string) call {
	if l.FindLexer != nil {
		if q := l.FindLexer(name); q != nil {
			return q.called
		}
	}
	if l.Find != nil {
		f := l.Find(name)
		if f == nil {
			return nil
		}
		return func(r *Run, out []Span, text string, nested bool) []Span {
			return r.place(out, f(r, text, nested), text)
		}
	}
	if l.alone() {
		if q := lookup(name); q != nil {
			return q.called
		}
		return nil
	}
	if l.registry == nil {
		return nil
	}
	o := l.registry.Get(name)
	if o == nil {
		return nil
	}
	return callOf(o)
}

// callOf gives the call of a lexer of chroma's or reglex's.
func callOf(o chroma.Lexer) call {
	if q, ok := o.(*Lexer); ok {
		return q.called
	}
	return func(r *Run, out []Span, text string, nested bool) []Span {
		defer wrap(o)
		var opts []chroma.TokeniseOption
		if nested {
			opts = append(opts, nestedOption)
		}
		it, err := o.Tokenise(text, opts...)
		if err != nil {
			panic(err)
		}
		var toks []chroma.Token
		for t := range it {
			if t.Type != chroma.Ignore {
				toks = append(toks, t)
			}
		}
		return r.place(out, toks, text)
	}
}

// failed is what a lexer that is not reglex's panicked with or gave as its
// error.
type failed struct{ error }

// wrap makes a panic of o one with a failed.
func wrap(o chroma.Lexer) {
	e := recover()
	if e == nil {
		return
	}
	if err, ok := e.(error); ok {
		panic(failed{fmt.Errorf("reglex: the lexer %s: %w", o.Config().Name, err)})
	}
	panic(failed{fmt.Errorf("reglex: the lexer %s: %v", o.Config().Name, e)})
}

func nestedOption(o *chroma.TokeniseOptions) {
	o.State, o.Nested, o.EnsureLF = "root", true, false
}

// called is l as a call names it. As chroma's Tokenise does, it gives a
// text that is not nested the line ends \n.
func (l *Lexer) called(r *Run, out []Span, text string, nested bool) []Span {
	if nested || strings.IndexByte(text, '\r') < 0 {
		return l.all(r, out, text, nested)
	}
	text = ensureLF(text)
	n := len(out)
	out = l.all(r, out, text, nested)
	shift(out[n:], r.make(text))
	return out
}

func ensureLF(text string) string {
	if strings.IndexByte(text, '\r') < 0 {
		return text
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// all lexes text from the root state, as chroma's registry gives the
// lexer: through the delegate when the file names one.
func (l *Lexer) all(r *Run, out []Span, text string, nested bool) []Span {
	if l.Body != nil {
		return l.withBody(r, out, text, "root", nested)
	}
	if l.Delegate == "" {
		return l.nest(r, out, text, "root", nested)
	}
	root := r.callee(l, l.Delegate)
	if root == nil {
		if !l.alone() {
			panic(Trouble("no such lexer"))
		}
		root = plain
	}
	lang := l.nest(r, nil, text, "root", nested)
	var b strings.Builder
	mixed := false
	for _, s := range lang {
		if s.Type == int32(chroma.Other) {
			b.WriteString(r.text(text, s))
		} else if s.End > s.Start {
			mixed = true
		}
	}
	if !mixed {
		return root(r, out, text, nested)
	}
	// Each Other token takes its types from the root lexer's tokens of
	// the Other text, cut to its length in bytes.
	rest := root(r, nil, b.String(), nested)
	from := otherText{lang: lang}
	n := len(out)
	var cur Span
	for _, s := range lang {
		if s.Type != int32(chroma.Other) {
			out = join(out, n, s)
			continue
		}
		for left := s.End - s.Start; left > 0; {
			if cur.Start == cur.End {
				if len(rest) == 0 {
					break
				}
				cur, rest = rest[0], rest[1:]
				continue
			}
			cut := cur
			cut.End = min(cur.End, cur.Start+left)
			left -= cut.End - cut.Start
			cur.Start = cut.End
			for cut.Start < cut.End {
				piece := from.piece(cut)
				out = join(out, n, piece)
				cut.Start += piece.End - piece.Start
			}
		}
	}
	return out
}

// join appends s to out, or adds it to the last span past out[:n] where s
// goes on from there in the same type. It leaves out an empty span.
func join(out []Span, n int, s Span) []Span {
	switch last := len(out) - 1; {
	case s.Start == s.End:
	case last >= n && out[last].Type == s.Type && out[last].End == s.Start:
		out[last].End = s.End
	default:
		out = append(out, s)
	}
	return out
}

// otherText finds where the Other text of a lexer with a delegate came
// from: it is the text of lang's Other spans, one after the other.
type otherText struct {
	lang []Span
	i    int   // the span last looked at
	at   int32 // where it starts in the Other text
}

// piece gives the first part of s, a span of the Other text, that lies in
// one of lang's spans, as a span of what lang lies in.
func (o *otherText) piece(s Span) Span {
	if s.Start >= madeAt {
		return s
	}
	if s.Start < o.at {
		o.i, o.at = 0, 0
	}
	for {
		if l := o.lang[o.i]; l.Type == int32(chroma.Other) {
			if n := l.End - l.Start; s.Start < o.at+n {
				from := l.Start + s.Start - o.at
				return Span{s.Type, from, min(from+s.End-s.Start, l.End)}
			} else {
				o.at += n
			}
		}
		o.i++
	}
}

// sourceLen gives how long source makes text, before a newline it adds. A
// text that cannot reach MaxText gives its own length.
func sourceLen(text string) int {
	n := len(text)
	if n < MaxText/3 || n >= MaxText || utf8.ValidString(text) {
		return n
	}
	n = 0
	for _, c := range text {
		n += utf8.RuneLen(c)
	}
	return n
}

// source gives text as the lexer reads it from outside, and where its
// tokens end, before a newline the lexer adds. It panics on a text that is
// too long.
func (l *Lexer) source(text string, nested bool) (src string, end int) {
	if sourceLen(text) >= MaxText {
		panic(tooLong)
	}
	// regexp2 reads the text as characters, each byte of bad UTF-8 as
	// U+FFFD, so the tokens hold U+FFFD there too.
	if !utf8.ValidString(text) {
		text = string([]rune(text))
	}
	return l.ended(text, nested)
}

// ended gives text with the newline the lexer adds, and where text ends.
func (l *Lexer) ended(text string, nested bool) (src string, end int) {
	end = len(text)
	if !nested && l.EnsureNL && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text, end
}

// nest lexes text from the state first for a lexer that calls l and
// appends the spans to out. A newline that l adds is a text made. The text
// is one that source gave or a part of it, cut between characters.
func (l *Lexer) nest(r *Run, out []Span, text, first string, nested bool) []Span {
	n := len(out)
	t, end := l.ended(text, nested)
	out = l.run(r, out, t, end, first, nested, nil)
	if end == len(t) {
		return out
	}
	for i := n; i < len(out); i++ {
		if s := out[i]; int(s.End) > end && s.Start < madeAt {
			tail := slices.Clone(out[i:])
			out = out[:i]
			for _, s := range tail {
				if int(s.End) <= end || s.Start >= madeAt {
					out = append(out, s)
					continue
				}
				if int(s.Start) < end {
					out = append(out, Span{s.Type, s.Start, int32(end)})
				}
				at := r.make("\n")
				out = append(out, Span{s.Type, int32(at), int32(at + 1)})
			}
			break
		}
	}
	return out
}

// batch is how many spans run gathers before it hands them to flush.
const batch = 512

// run lexes t up to end as chroma's loop does and appends the spans to
// out. It panics with a Trouble where chroma panics. With flush, it hands
// the spans over in batches as it goes, stops when flush gives false, and
// gives the last batch.
func (l *Lexer) run(r *Run, out []Span, t string, end int, first string, nested bool, flush func([]Span) bool) []Span {
	// The depths of this stack say nothing of the stack of a lexer that
	// called this one.
	defer func(low int) { r.low = low }(r.low)
	c := l.compile()
	s := r.take(t)
	m := &s.m
	top := c.root
	if first != "root" {
		top = c.start(first)
	}
	// The stacks a text has kept lie outside what a chunk notes.
	if !nested && !c.saves && ChunkMin > 0 && len(t) >= ChunkMin && top >= 0 {
		if chunked, ok := l.lexChunks(c, r, m, &s.g, t, end, top, out, flush); ok {
			return chunked
		}
	}
	stack, kept := append(s.stack[:0], top), r.kept
	if c.saves {
		stack, r.kept = []int{top}, nil
	}
	out, _, s.stack = l.loop(c, r, m, &s.g, t, 0, end, top, stack, -1, flush, out)
	r.kept = kept
	r.free = append(r.free, s)
	return out
}

// loop lexes t from pos with the stack of states, to end or, when stop is
// not -1, to the first token that starts at or past stop. It gives the
// tokens appended to out, and the position and the stack it stopped at.
func (l *Lexer) loop(c *compiled, r *Run, m *M, g *Sink, t string, pos, end, top int, stack []int, stop int, flush func([]Span) bool, out []Span) ([]Span, int, []int) {
	last, stuck, low := -1, 0, 0
	var idle rounds
	limit := end
	if stop >= 0 {
		limit = min(end, stop)
	}
	*g = Sink{Limit: limit, End: end, Lexer: l, Run: r, m: m, states: len(c.states)}
	most := math.MaxInt
	if flush != nil {
		most = batch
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
		} else if stuck++; stuck >= firstIdle && !c.saves {
			stuck, stack, low = idle.skip(stuck, stack, low, out)
		}
		if stuck >= maxStuck {
			_, n := m.Char(pos)
			out = append(out, span(chroma.Error, pos, pos+n))
			pos, stuck = pos+n, 0
			continue
		}
		state := stack[len(stack)-1]
		if state < 0 {
			panic(Trouble("unknown state"))
		}
		st := c.states[state]
		dfa, follows := st.dfa, st.steps != nil
		g.at = state
		if m.left(state) {
			dfa, follows = nil, false
		}
		// The automaton names the first rule that may match; the ones
		// before it cannot. Where it follows that rule's match to its end,
		// the rule needs no matcher.
		w, wend := -1, -1
		if follows {
			// As long as it gives whole matches of rules that give one token
			// or none and move the stack by one state at most, the loop needs
			// nothing else, so it goes from a token straight on to the next.
			g.Out, g.state, g.Batch = out, st, most
			for {
				w, wend, pos = st.follow(st.dfa, t, pos, g)
				if pos >= limit || w < 0 && len(g.Out) >= g.Batch {
					w = stepped
					if pos == last {
						// The automaton is left, and the next round is this one
						// again.
						stuck--
					}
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
					wend = st.run(w, t, wend, end, g)
				}
				if a.token {
					g.Out = append(g.Out, span(a.typ, pos, wend))
				} else if a.whole {
					g.Emit(st.rules[w].Emit, t, pos, wend)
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
					if pos >= limit || state < 0 || c.states[state].steps == nil || m.left(state) {
						w = stepped
						break
					}
					st = c.states[state]
					g.state, g.at = st, state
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
		} else if dfa != nil {
			w = dfa.run(t, pos, g)
		}
		var ru *crule
		ri := -1
		matched := false
		next, size := m.Char(pos)
		cands := st.candidates(next)
		if dfa != nil {
			if w < 0 {
				cands = nil
			} else if ru, ri = st.rules[w], w; wend >= 0 && ru.emit != emitOther {
				matched = true
				m.Regs = append(m.Regs[:0], pos, wend)
			} else {
				m.begin(ru.Rule, pos)
				matched = ru.Match(m, pos)
				if m.steps > MemoAfter {
					m.judge(matched)
				}
				if m.slow {
					r.Slow = append(r.Slow, Slow{l.Name, c.names[state], ru.Pattern, t, pos})
				}
				for !matched && len(cands) > 0 && cands[0] <= w {
					cands = cands[1:]
				}
			}
		}
		for i := 0; !matched && i < len(cands); i++ {
			ru, ri = st.rules[cands[i]], cands[i]
			m.begin(ru.Rule, pos)
			matched = ru.Match(m, pos)
			if m.steps > MemoAfter {
				m.judge(matched)
			}
			if m.slow {
				r.Slow = append(r.Slow, Slow{l.Name, c.names[state], ru.Pattern, t, pos})
			}
		}
		if !matched {
			if next == '\n' && state != top {
				if c.saves {
					stack = []int{top}
				} else {
					stack = append(stack[:0], top)
				}
				r.low, low = 0, 0
				continue
			}
			out = append(out, span(chroma.Error, pos, pos+size))
			pos += size
			continue
		}
		regs := m.Regs
		if st.runs != nil && st.runs[ri] != nil {
			regs[1] = st.run(ri, t, regs[1], end, g)
		}
		pos = regs[1]
		depth := len(stack)
		for _, mv := range ru.moves {
			switch {
			case mv.check && len(stack) == 0:
				panic(Trouble("pop of an empty stack"))
			case mv.pop > 0:
				stack = stack[:len(stack)-min(mv.pop, len(stack))]
				r.low, low = min(r.low, len(stack)), min(low, len(stack))
			case mv.check:
				if mv.state < moveUnknown {
					stack = r.kept.move(mv.state, stack)
				}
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
			out = append(out, span(chroma.Error, pos, pos+n))
			pos += n
		}
		switch ru.emit {
		case emitToken:
			out = append(out, span(ru.Emit.Type, regs[0], regs[1]))
		case emitWhole:
			out = l.emit(r, out, ru.Emit, t, regs[:2])
		case emitOther:
			if ru.Tokens != nil {
				out = ru.Tokens(l, r, ru.Emit, out, t, regs)
				break
			}
			out = l.emit(r, out, ru.Emit, t, regs[:2*ru.Groups])
		}
	}
	if pos < end && len(stack) == 0 {
		out = append(out, span(chroma.Error, pos, end))
		pos = end
	}
	return out, pos, stack
}

// emit appends the spans e gives for the groups whose registers are regs,
// in t. A group that took no part has an empty text.
func (l *Lexer) emit(r *Run, out []Span, e *Emitter, t string, regs []int) []Span {
	from, to := regs[0], regs[1]
	if from < 0 {
		from, to = 0, 0
	}
	n := len(out)
	switch e.Kind {
	case "token":
		if e.Type == chroma.Ignore {
			return out
		}
		return append(out, span(e.Type, from, to))
	case "usingself":
		if from == to {
			return out
		}
		out = l.nest(r, out, t[from:to], e.Name, true)
		shift(out[n:], from)
		return out
	case "using":
		f := r.callee(l, e.Name)
		if f == nil && !l.alone() {
			panic(Trouble("no such lexer"))
		}
		if from == to {
			return out
		}
		if f == nil {
			// The text is plain, or what the call makes of text that the
			// other lexer leaves to others, eg a string.
			typ := chroma.Text
			for _, rm := range e.Remap {
				if rm[0] == chroma.Other {
					typ = rm[1]
				}
			}
			return append(out, span(typ, from, to))
		}
		out = f(r, out, t[from:to], true)
		shift(out[n:], from)
		kept := out[:n]
		for _, s := range out[n:] {
			for _, rm := range e.Remap {
				if s.Type == int32(rm[0]) {
					s.Type = int32(rm[1])
					break
				}
			}
			if s.Type != int32(chroma.Ignore) {
				kept = append(kept, s)
			}
		}
		return kept
	}
	if len(e.Kids) != len(regs)/2-1 {
		return append(out, span(chroma.Error, from, to))
	}
	group := func(i int) (int, int) {
		if regs[2*i] < 0 {
			return 0, 0
		}
		return regs[2*i], regs[2*i+1]
	}
	var sub call
	if e.Kind == "usingbygroup" {
		a, b := group(e.Lexer)
		sub = r.callee(l, t[a:b])
	}
	for i, k := range e.Kids {
		if sub != nil && i == e.Code-1 {
			a, b := group(i + 1)
			n := len(out)
			out = sub(r, out, t[a:b], false)
			shift(out[n:], a)
		} else {
			out = l.emit(r, out, k, t, regs[2*i+2:2*i+4])
		}
	}
	return out
}

// EmitGroup appends the spans that e, an emitter of one group, gives for
// group i of the match with the registers regs.
func (l *Lexer) EmitGroup(r *Run, out []Span, e *Emitter, t string, regs []int, i int) []Span {
	return l.emit(r, out, e, t, regs[2*i:2*i+2])
}

var _ chroma.Lexer = (*Lexer)(nil)

// Config is the lexer's config, for chroma.
func (l *Lexer) Config() *chroma.Config {
	if l.Conf == nil {
		l.Conf = &chroma.Config{Name: l.Name, EnsureNL: l.EnsureNL, Delegate: l.Delegate}
	}
	return l.Conf
}

// Tokens gives the tokens of text from the root state, as chroma's
// registry gives the lexer: through the delegate when the file names one.
func (l *Lexer) Tokens(r *Run, text string, nested bool) []chroma.Token {
	if l.streams() {
		return l.Lex(r, text, "root", nested)
	}
	src, _ := l.source(text, true)
	spans := l.all(r, nil, src, nested)
	return r.tokens(make([]chroma.Token, 0, len(spans)), src, spans)
}

// Lex gives the tokens of text from the state first, past any delegate, as
// chroma's loop does. It panics with a Trouble where chroma panics.
func (l *Lexer) Lex(r *Run, text, first string, nested bool) []chroma.Token {
	out := make([]chroma.Token, 0, len(text)/8+16)
	l.lex(r, text, first, nested, func(src string, spans []Span) bool {
		out = r.tokens(out, src, spans)
		return true
	})
	return out
}

// lex lexes text from the state first, past any delegate, and hands the
// spans to give in batches, with the text they lie in, until it gives
// false.
func (l *Lexer) lex(r *Run, text, first string, nested bool, give func(src string, spans []Span) bool) {
	src, end := l.source(text, nested)
	flush := func(spans []Span) bool { return give(src, spans) }
	out := r.batch
	if out == nil {
		out = make([]Span, 0, 2*batch)
	}
	r.batch = nil
	out = l.run(r, out, src, end, first, nested, flush)
	flush(out)
	r.batch = out[:0]
}

// Tokenise lexes text as chroma's lexer for the file does. A state other
// than root starts the lexer there, past any delegate. It gives an error
// for a text of MaxText bytes or more, with each byte of bad UTF-8 as the
// three of U+FFFD.
func (l *Lexer) Tokenise(text string, opts ...chroma.TokeniseOption) (iter.Seq[chroma.Token], error) {
	o := chroma.NewTokeniseOptions(opts...)
	if o.EnsureLF {
		text = ensureLF(text)
	}
	if n := sourceLen(text); n >= MaxText {
		return nil, fmt.Errorf("%s: a text of %d bytes, at most %d", l.Name, n, MaxText-1)
	}
	return func(yield func(chroma.Token) bool) {
		r := newRun()
		give := func(src string, spans []Span) bool {
			for _, s := range spans {
				if !yield(chroma.Token{Type: chroma.TokenType(s.Type), Value: r.text(src, s)}) {
					return false
				}
			}
			return true
		}
		if l.Body == nil && o.State != "root" || l.streams() {
			l.lex(r, text, o.State, o.Nested, give)
			r.done()
			return
		}
		src, _ := l.source(text, true)
		if l.Body != nil {
			give(src, l.withBody(r, nil, src, o.State, o.Nested))
		} else {
			give(src, l.all(r, nil, src, o.Nested))
		}
		r.done()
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

// AnalyseText scores how likely text is in the lexer's language, by the
// function that SetAnalyser set. Without one it gives 0.
func (l *Lexer) AnalyseText(text string) float32 {
	if l.analyser == nil {
		return 0
	}
	return l.analyser(text)
}
