package main

import (
	"encoding/binary"
	"slices"
	"strings"

	"github.com/unixfile/reglex/rt"
)

// The automaton of a state can follow a rule to the end of its match,
// where the rule gives one token and its instructions do nothing the
// automaton cannot decide exactly. Its threads then stay in the order
// regexp2 tries them, and a match cuts every thread after it, as a
// backtracking matcher that stops at its first match would never reach
// them. The end of the match that leads is the end of the rule's match,
// so the loop needs no matcher for that rule.

// markPC is the pc of a marker: a thread that has matched. A marker is
// always the last thread of a state, and the runtime keeps its end.
const markPC = 1<<32 - 1

// followable reports whether the automaton can follow ru's match to its
// end: ru gives one token or none, and the automaton decides each of its
// instructions exactly. A cut that regexp2 inserts never changes a match,
// so it counts as a plain group; a cut the pattern writes may.
func followable(ru *rule) bool {
	if e := ru.emit; e != nil && e.kind != "token" {
		return false
	}
	if strings.Contains(ru.pattern, "(?>") {
		return false
	}
	p := ru.prog
	for pc := range p.code {
		in := &p.code[pc]
		switch in.op {
		case opChar:
			if in.back && !(pc > 0 && p.code[pc-1].op == opLook && lookChar(p, &p.code[pc-1]) == in) {
				return false
			}
		case opSame, opMoved:
			return false
		case opLook:
			if lookChar(p, in) == nil {
				return false
			}
		case opAt:
			// \Z holds before a last \n only; the automaton allows any.
			if in.x == atLastLineEnd {
				return false
			}
		}
	}
	return true
}

// wstate is a state of an automaton that follows matches: its threads in
// the order they are tried, with at most one marker last.
type wstate struct {
	threads []thread
	prev    int
	start   bool
	accept  bool // a marker came about on the way in
	win     int  // the rule a settled state gives, or undecided
	exact   bool // the end of win's match is the end the runtime keeps
}

func (d *wstate) key() string {
	buf := make([]byte, 0, 8*len(d.threads)+16)
	buf = binary.AppendVarint(buf, int64(d.win))
	for _, f := range []bool{d.start, d.accept, d.exact} {
		if f {
			buf = append(buf, 1)
		} else {
			buf = append(buf, 0)
		}
	}
	if d.win != undecided {
		return string(buf)
	}
	buf = binary.AppendVarint(buf, int64(d.prev))
	for _, t := range d.threads {
		buf = binary.AppendUvarint(buf, uint64(t))
	}
	return string(buf)
}

// named gives the first rule of d that may match once every rule before
// it is ruled out and one rule's threads are left, else undecided.
func (d *wstate) named() int {
	if d.win != undecided {
		return d.win
	}
	r := d.threads[0].rule()
	for _, t := range d.threads {
		if t.pc() != markPC && t.rule() != r {
			return undecided
		}
	}
	return r
}

// settle sets win when d reads no further: no thread is left, a marker
// leads, or one rule is left that the automaton does not follow.
func (d *wstate) settle(follow []bool) {
	ts := d.threads
	switch {
	case len(ts) == 0:
		d.win = -1
	case ts[0].pc() == markPC:
		d.win, d.exact = ts[0].rule(), follow[ts[0].rule()]
	default:
		r := ts[0].rule()
		for _, t := range ts {
			if t.rule() != r {
				return
			}
		}
		if !follow[r] {
			d.win = r
		}
	}
	if d.win != undecided {
		d.threads, d.prev, d.start = nil, 0, false
	}
}

// wstep runs the threads of d in order at a position, where the next
// character is of class next, or noClass at the end. It gives the threads
// past the character, and whether a match came about at the position.
func (b *automatonBuilder) wstep(d *wstate, next int) ([]thread, bool) {
	seen := map[thread]bool{}
	var out []thread
	stopped, accept := false, false
	prevNL, prevWord, prevNone := d.prev&2 != 0, d.prev&4 != 0, d.prev&1 != 0
	nextNL := b.has(b.nl, next)
	nextWord := b.has(b.word, next)
	var walk func(t thread)
	walk = func(t thread) {
		if stopped || seen[t] {
			return
		}
		seen[t] = true
		if t.pc() == markPC {
			out = append(out, t)
			stopped = true
			return
		}
		p := b.rules[t.rule()]
		pc := t.pc()
		in := &p.code[pc]
		switch in.op {
		case opChar:
			if next != noClass && b.has(b.setAt[t.rule()][pc], next) {
				out = append(out, t.at(pc+1))
			}
		case opSplit:
			walk(t.at(in.x))
			walk(t.at(in.y))
		case opJmp:
			walk(t.at(in.x))
		case opSave, opCap:
			walk(t.at(pc + 1))
		case opMoved:
			walk(t.at(pc + 1))
			walk(t.at(in.y))
		case opMatch:
			if y, ok := b.cutEnd[t.rule()][pc]; ok {
				walk(t.at(y))
				break
			}
			out = append(out, t.at(markPC))
			stopped, accept = true, true
		case opSame:
			out = append(out, t.at(markPC))
			stopped, accept = true, true
		case opCut:
			walk(t.at(in.x))
		case opLook:
			c := lookChar(p, in)
			if c == nil {
				walk(t.at(in.y))
				break
			}
			k := b.setAt[t.rule()][in.x]
			found, known := b.has(k, next), true
			if c.back {
				found, known = b.behindHas(k, d.prev)
			}
			if !known || found != in.not {
				walk(t.at(in.y))
			}
		case opAt:
			ok := false
			switch in.x {
			case rt.LineStart:
				ok = prevNone || prevNL
			case rt.LineEnd, rt.LastLineEnd:
				ok = next == noClass || nextNL
			case rt.TextStart:
				ok = prevNone
			case rt.TextEnd:
				ok = next == noClass
			case rt.RuleStart:
				ok = d.start
			case rt.WordEdge:
				ok = prevWord != nextWord
			case rt.NoWordEdge:
				ok = prevWord == nextWord
			}
			if ok {
				walk(t.at(pc + 1))
			}
		}
	}
	for _, t := range d.threads {
		walk(t)
	}
	return out, accept
}

func (b *automatonBuilder) wneeds(ts []thread) int {
	mask := 0
	for _, t := range ts {
		if t.pc() != markPC {
			mask |= b.need(t)
		}
	}
	return mask
}

// newWhole builds the automaton of a state's rules that follows the
// matches of the rules follow marks, or gives nil when it would have more
// than maxStates states.
func newWhole(rules []*prog, follow []bool) *rt.DFA {
	b := newBuilder(rules)
	// A look behind at a set the automaton does not track passes, so its
	// rule cannot be followed.
	follow = slices.Clone(follow)
	for r, p := range rules {
		for pc := range p.code {
			in := &p.code[pc]
			if in.op == opLook && lookChar(p, in) != nil && p.code[in.x].back && !slices.Contains(b.behind, b.setAt[r][in.x]) {
				follow[r] = false
			}
		}
	}
	var states []*wstate
	index := map[string]int{}
	add := func(d *wstate) (int, bool) {
		if d.win == undecided {
			d.settle(follow)
		}
		k := d.key()
		if i, ok := index[k]; ok {
			return i, true
		}
		if len(states) >= maxStates {
			return 0, false
		}
		index[k] = len(states)
		states = append(states, d)
		return len(states) - 1, true
	}
	var first []thread
	for ri := range rules {
		first = append(first, th(ri, 0))
	}
	out := &rt.DFA{End: uint16(b.classes)}
	for r := range 128 {
		out.ASCII[r] = uint16(b.ascii[r])
	}
	out.Ranges = b.ranges
	for _, c := range b.rclass {
		out.RangeClass = append(out.RangeClass, uint16(c))
	}
	for c := 0; c <= b.classes; c++ {
		prev := noClass
		if c < b.classes {
			prev = c
		}
		i, ok := add(&wstate{threads: first, prev: b.signature(prev) & b.wneeds(first), start: true, win: undecided})
		if !ok {
			return nil
		}
		out.Start = append(out.Start, uint16(i))
	}
	for s := 0; s < len(states); s++ {
		d := states[s]
		var row []uint16
		var settled []bool
		if d.win == undecided {
			row = make([]uint16, b.classes+1)
			settled = make([]bool, b.classes+1)
			for c := 0; c <= b.classes; c++ {
				next := noClass
				if c < b.classes {
					next = c
				}
				ts, acc := b.wstep(d, next)
				nd := &wstate{threads: ts, prev: b.signature(next) & b.wneeds(ts), accept: acc, win: undecided}
				if next == noClass {
					// Past the end only a marker is left.
					nd.threads = slices.DeleteFunc(ts, func(t thread) bool { return t.pc() != markPC })
					nd.settle(follow)
				}
				i, ok := add(nd)
				if !ok {
					return nil
				}
				row[c] = uint16(i)
				settled[c] = states[i].win != undecided
			}
		}
		out.Win = append(out.Win, int16(d.win))
		out.Named = append(out.Named, int16(d.named()))
		var f uint8
		if d.accept {
			f |= rt.Accept
		}
		if d.exact {
			f |= rt.Exact
		}
		out.Flags = append(out.Flags, f)
		out.AddRow(row, settled)
	}
	out.Done()
	return out
}

// automatonOf builds the automaton of a state's rules: one that follows
// the matches of the rules it can, where one is followable and it fits,
// else one that only names the first rule that may match.
func automatonOf(rules []*rule) *rt.DFA {
	var progs []*prog
	follow := make([]bool, len(rules))
	for i, ru := range rules {
		progs = append(progs, ru.prog)
		follow[i] = followable(ru)
	}
	if slices.Contains(follow, true) {
		if d := newWhole(progs, follow); d != nil {
			return d
		}
	}
	return newAutomaton(progs)
}
