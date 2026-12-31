package main

import (
	"bytes"
	"fmt"
	"math/bits"
	"unicode"
	"unicode/utf8"

	"github.com/unixfile/reglex/rt"
)

// A greedy loop of one set of characters gives characters back one at a
// time when what follows fails. Where giving back cannot help, the loop
// is written as a plain for loop that takes all it can: when a match
// follows, which ends the run, or when what follows must start with a
// character outside the set, which a character given back is not.

// loopCore reports whether pc starts the core of a greedy loop of one
// set: a forward char at pc and, after it, a split back to it whose other
// way goes on right after the split.
func loopCore(p *prog, pc int) bool {
	if pc+1 >= len(p.code) {
		return false
	}
	c, s := &p.code[pc], &p.code[pc+1]
	return c.op == opChar && !c.back && s.op == opSplit && s.x == pc && s.y == pc+2
}

// possessive reports whether the loop whose core starts at pc may take
// all it can.
func possessive(p *prog, pc int) bool {
	if !loopCore(p, pc) {
		return false
	}
	e := pc + 2
	if p.code[e].op == opMatch {
		return true
	}
	f := follow(p, e)
	if f == nil {
		return false
	}
	s := p.code[pc].class.runes()
	if s.ascii[0]&f.ascii[0] != 0 || s.ascii[1]&f.ascii[1] != 0 {
		return false
	}
	return !rangesMeet(s.ranges, f.ranges)
}

func rangesMeet(a, b []rune) bool {
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i+1] < b[j]:
			i += 2
		case b[j+1] < a[i]:
			j += 2
		default:
			return true
		}
	}
	return false
}

// follow gives a set that holds every character that can come next for
// a run from pc to match, or nil when none is known: some way on can
// match without taking one, other than at the end of a line or the text.
func follow(p *prog, pc int) *runeSet { return followPast(p, pc, 4) }

// followPast is follow, and takes what a look rules out from the set for up to
// as many looks in a row.
func followPast(p *prog, pc, looks int) *runeSet {
	out := &runeSet{}
	add := func(s *runeSet) { out = out.union(s) }
	seen := map[int]bool{}
	nl := &runeSet{ascii: [2]uint64{1 << '\n', 0}}
	var walk func(pc int) bool
	walk = func(pc int) bool {
		if seen[pc] {
			return true
		}
		if seen[pc] = true; len(seen) > firstCap {
			return false
		}
		in := &p.code[pc]
		switch in.op {
		case opChar:
			if in.back {
				return false
			}
			out = out.union(in.class.runes())
			return true
		case opSplit:
			return walk(in.x) && walk(in.y)
		case opJmp:
			return walk(in.x)
		case opSave, opCap:
			return walk(pc + 1)
		case opAt:
			switch in.x {
			case atLineEnd, atLastLineEnd:
				// What comes next is \n or nothing.
				out = out.union(nl)
				return true
			case atTextEnd:
				return true
			}
			return walk(pc + 1)
		case opMoved:
			return walk(pc+1) && walk(in.y)
		case opLook:
			if out := notNext(p, pc); out != nil && looks > 0 {
				after := followPast(p, in.y, looks-1)
				if after == nil {
					// Whatever takes no character, the look rules these out.
					after = &runeSet{ascii: [2]uint64{^uint64(0), ^uint64(0)}, ranges: []rune{128, unicode.MaxRune}}
				}
				add(after.minus(out))
				return true
			}
			return walk(in.y)
		}
		return false
	}
	if !walk(pc) {
		return nil
	}
	return out
}

// notNext gives the characters that the look at pc keeps from coming next, or
// nil where it is another kind of look.
func notNext(p *prog, pc int) *runeSet {
	in := &p.code[pc]
	c := &p.code[in.x]
	if !in.not || c.op != opChar || c.back || p.code[in.x+1].op != opMatch {
		return nil
	}
	return c.class.runes()
}

// minus gives the characters of s that are not in o.
func (s *runeSet) minus(o *runeSet) *runeSet {
	out := &runeSet{ascii: [2]uint64{s.ascii[0] &^ o.ascii[0], s.ascii[1] &^ o.ascii[1]}}
	for i := 0; i < len(s.ranges); i += 2 {
		lo, hi := s.ranges[i], s.ranges[i+1]
		for k := 0; k < len(o.ranges) && lo <= hi; k += 2 {
			if o.ranges[k+1] < lo || o.ranges[k] > hi {
				continue
			}
			if o.ranges[k] > lo {
				out.ranges = append(out.ranges, lo, o.ranges[k]-1)
			}
			lo = o.ranges[k+1] + 1
		}
		if lo <= hi {
			out.ranges = append(out.ranges, lo, hi)
		}
	}
	return out
}

// simpleCut reports whether the body of the cut at pc is characters and
// loops that take all they can, which the cut's function writes inline.
func simpleCut(p *prog, pc int) bool {
	in := &p.code[pc]
	if in.op != opCut {
		return false
	}
	for at := in.x; at < in.y-1; {
		c := &p.code[at]
		switch {
		case possessive(p, at):
			at += 2
		case c.op == opJmp && c.x > at && possessive(p, c.x-1) && c.x-1 == at+1:
			// A loop that may take nothing enters at its split.
			at += 3
		case c.op == opChar && !c.back:
			at++
		default:
			return false
		}
	}
	return p.code[in.y-1].op == opMatch
}

// charTest writes the test of the forward char at pc, which goes to fail
// when it does not hold and moves past the character when it does.
func (g *generator) charTest(w *bytes.Buffer, p *prog, pc int) {
	s := p.code[pc].class.runes()
	if len(s.ranges) == 0 {
		fmt.Fprintf(w, "if pos >= len(t) || !%s {\ngoto fail\n}\npos++\n", g.byteTest(s, "t[pos]"))
		return
	}
	fmt.Fprintf(w, "if pos < len(t) && t[pos] < 128 {\nc, n = rune(t[pos]), 1\n} else {\nc, n = m.CharWide(pos)\n}\nif n == 0 || !%s {\ngoto fail\n}\npos += n\n", g.test(s, "c"))
}

// takeAll writes a loop that takes every character of the char at pc's
// set that follows. Where the match may still fail after it, it notes how far
// a long run went, so that the matches from the next positions need not read
// it again.
func (g *generator) takeAll(w *bytes.Buffer, p *prog, pc int) {
	stop := "len(t)"
	if !p.matches(pc + 2) {
		// A long run is noted, and one that comes to it goes to its end.
		stop = "stop"
		fmt.Fprintf(w, "from, stop = pos, len(t)\nif m.Took() {\npos, stop = m.Taken(%d, pos)\n}\n", pc+1)
		defer fmt.Fprintf(w, "if pos-from > %d || m.Took() {\npos = m.Take(%d, from, pos)\n}\n", rt.FarAhead, pc+1)
	}
	s := p.code[pc].class.runes()
	if len(s.ranges) == 0 {
		fmt.Fprintf(w, "for pos < %s && %s {\npos++\n}\n", stop, g.byteTest(s, "t[pos]"))
		return
	}
	fmt.Fprintf(w, "for pos < %s {\nif t[pos] < 128 {\nc, n = rune(t[pos]), 1\n} else {\nc, n = m.CharWide(pos)\n}\nif !%s {\nbreak\n}\npos += n\n}\n", stop, g.test(s, "c"))
}

// matches reports whether a run at pc matches whatever follows.
func (p *prog) matches(pc int) bool {
	for ; pc < len(p.code); pc++ {
		switch in := &p.code[pc]; in.op {
		case opSave, opCap:
		case opJmp:
			if in.x <= pc {
				return false
			}
			pc = in.x - 1
		default:
			// The end of the body of a cut is not that of the rule.
			return in.op == opMatch && pc == len(p.code)-1
		}
	}
	return false
}

// inlineCut writes the body of the simple cut at pc.
func (g *generator) inlineCut(w *bytes.Buffer, p *prog, pc int) {
	in := &p.code[pc]
	for at := in.x; at < in.y-1; {
		c := &p.code[at]
		switch {
		case possessive(p, at):
			g.charTest(w, p, at)
			g.takeAll(w, p, at)
			at += 2
		case c.op == opJmp:
			g.takeAll(w, p, at+1)
			at += 3
		default:
			g.charTest(w, p, at)
			at++
		}
	}
}

// freeStart lists the instructions a run from 0 comes to before it takes
// a character, where the position is the rule's start.
func freeStart(p *prog) map[int]bool {
	seen := map[int]bool{}
	var walk func(pc int)
	walk = func(pc int) {
		if seen[pc] {
			return
		}
		seen[pc] = true
		in := &p.code[pc]
		switch in.op {
		case opSplit:
			walk(in.x)
			walk(in.y)
		case opJmp:
			walk(in.x)
		case opSave, opCap, opAt:
			walk(pc + 1)
		case opMoved:
			walk(pc + 1)
			walk(in.y)
		case opLook:
			walk(in.y)
		}
	}
	walk(0)
	return seen
}

// loopStop gives the one character, an ASCII one, at which a run can leave
// the loop whose split is at pc or fail there, whether the loop is greedy
// or lazy. The loop takes any other character and goes on, and leaves
// nothing to go back to.
func loopStop(p *prog, pc int) (byte, bool) {
	in := &p.code[pc]
	if in.op != opSplit {
		return 0, false
	}
	body, exit := in.x, in.y
	if !loopBody(p, body, pc) {
		body, exit = exit, body
	}
	if !loopBody(p, body, pc) {
		return 0, false
	}
	c, out := &p.code[body], first(p, exit)
	s := c.class.runes()
	if out == nil || len(out.ranges) > 0 || !allWide(s.ranges) {
		return 0, false
	}
	stop := [2]uint64{^s.ascii[0] | out.ascii[0], ^s.ascii[1] | out.ascii[1]}
	if bits.OnesCount64(stop[0])+bits.OnesCount64(stop[1]) != 1 {
		return 0, false
	}
	if stop[0] != 0 {
		return byte(bits.TrailingZeros64(stop[0])), true
	}
	return byte(64 + bits.TrailingZeros64(stop[1])), true
}

// loopBody reports whether a run from body takes one character and comes to
// the split at pc.
func loopBody(p *prog, body, pc int) bool {
	c := &p.code[body]
	if c.op != opChar || c.back || body+1 >= len(p.code) {
		return false
	}
	next := &p.code[body+1]
	return body+1 == pc || next.op == opJmp && next.x == pc
}

// allWide reports whether ranges hold every character past ASCII.
func allWide(ranges []rune) bool {
	next := rune(utf8.RuneSelf)
	for i := 0; i < len(ranges); i += 2 {
		if ranges[i] > next && !(next == 0xD800 && ranges[i] <= 0xE000) {
			return false
		}
		next = max(next, ranges[i+1]+1)
	}
	return next > utf8.MaxRune
}
