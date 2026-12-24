package main

import (
	"bytes"
	"fmt"
	"slices"
)

// A word list in a rule, eg chroma's keywords, is a part of its
// instructions made of characters and splits alone, with no loop and one
// way out. A run tries its words one after the other, in the order of
// its splits. reglex writes such a part as the list of its words, in
// that order, as a trie that rt walks; the ends it gives are tried in the
// order of their words, as the instructions try them.

// minWords is the fewest instructions a part has to be written as words.
const minWords = 48

// maxWords bounds the words of one part.
const maxWords = 100_000

// wordPart is a part of a rule's instructions that is a list of words.
type wordPart struct {
	start, exit int
	inside      map[int]bool
	words       [][]*runeSet
}

// wordParts finds the word lists in p, by the instruction each starts
// at.
func wordParts(p *prog) map[int]*wordPart {
	out := map[int]*wordPart{}
	// into counts, for each instruction, the instructions that go to it.
	into := make([][]int, len(p.code))
	for pc := range p.code {
		for _, to := range successors(p, pc) {
			if to >= 0 && to < len(p.code) {
				into[to] = append(into[to], pc)
			}
		}
	}
	taken := map[int]bool{}
	for pc := range p.code {
		if taken[pc] || p.code[pc].op != opSplit {
			continue
		}
		w := wordPartAt(p, pc, -1, into)
		if w == nil {
			// What follows the words may be a split too, eg of a loop.
			if stop := endOfChoice(p, pc); stop >= 0 {
				w = wordPartAt(p, pc, stop, into)
			}
		}
		if w == nil {
			continue
		}
		for q := range w.inside {
			taken[q] = true
		}
		out[pc] = w
	}
	return out
}

func successors(p *prog, pc int) []int {
	in := &p.code[pc]
	switch in.op {
	case opSplit:
		return []int{in.x, in.y}
	case opJmp:
		return []int{in.x}
	case opMatch:
		return nil
	case opMoved:
		return []int{pc + 1, in.y}
	case opLook, opCut:
		return []int{in.x, in.y}
	}
	return []int{pc + 1}
}

// endOfChoice gives where the ways of the choice that starts at the split
// at pc come together, as the jump at the end of the first way says, or -1
// where there is none.
func endOfChoice(p *prog, pc int) int {
	if last := p.code[pc].y - 1; last > pc && p.code[last].op == opJmp {
		return p.code[last].x
	}
	return -1
}

// wordPartAt gives the word list that starts at the split at start, or
// nil. The words end at stop, or, where it is -1, at the first instruction
// that is no part of a word.
func wordPartAt(p *prog, start, stop int, into [][]int) *wordPart {
	w := &wordPart{start: start, exit: -1, inside: map[int]bool{}}
	state := map[int]int{} // 1 while on the walk's path, 2 when done
	ok := true
	var walk func(pc int)
	walk = func(pc int) {
		if !ok {
			return
		}
		in := &p.code[pc]
		if body := fixedCut(p, pc); body != nil && pc != stop {
			if state[pc] == 1 {
				ok = false
				return
			}
			if state[pc] == 0 {
				state[pc] = 1
				w.inside[pc] = true
				for _, q := range body {
					w.inside[q] = true
				}
				walk(in.y)
				state[pc] = 2
			}
			return
		}
		if pc == stop || in.op != opSplit && in.op != opJmp && (in.op != opChar || in.back) {
			if w.exit >= 0 && w.exit != pc {
				ok = false
			}
			w.exit = pc
			return
		}
		switch state[pc] {
		case 1:
			ok = false // a loop
			return
		case 2:
			return
		}
		state[pc] = 1
		w.inside[pc] = true
		for _, to := range successors(p, pc) {
			walk(to)
		}
		state[pc] = 2
	}
	walk(start)
	if !ok || w.exit < 0 || len(w.inside) < minWords {
		return nil
	}
	// Nothing but the start may be come to from outside.
	for pc := range w.inside {
		if pc == start {
			continue
		}
		for _, from := range into[pc] {
			if !w.inside[from] {
				return nil
			}
		}
	}
	var word []*runeSet
	var expand func(pc int) bool
	expand = func(pc int) bool {
		if pc == w.exit {
			if len(w.words) >= maxWords {
				return false
			}
			w.words = append(w.words, slices.Clone(word))
			return true
		}
		in := &p.code[pc]
		if body := fixedCut(p, pc); body != nil {
			n := len(word)
			for _, q := range body[:len(body)-1] {
				word = append(word, p.code[q].class.runes())
			}
			ok := expand(in.y)
			word = word[:n]
			return ok
		}
		switch in.op {
		case opChar:
			word = append(word, in.class.runes())
			ok := expand(pc + 1)
			word = word[:len(word)-1]
			return ok
		case opSplit:
			return expand(in.x) && expand(in.y)
		case opJmp:
			return expand(in.x)
		}
		return false
	}
	if !expand(start) {
		return nil
	}
	return w
}

// writeWords writes the trie of w's words as the variable name.
func (g *generator) writeWords(name string, w *wordPart) {
	type node struct {
		kids map[string]int
		keys []string
		sets []*runeSet
		term int
	}
	nodes := []*node{{kids: map[string]int{}, term: -1}}
	for i, word := range w.words {
		at := 0
		for _, s := range word {
			k := s.key()
			next, ok := nodes[at].kids[k]
			if !ok {
				next = len(nodes)
				nodes = append(nodes, &node{kids: map[string]int{}, term: -1})
				nodes[at].kids[k] = next
				nodes[at].keys = append(nodes[at].keys, k)
				nodes[at].sets = append(nodes[at].sets, s)
			}
			at = next
		}
		if nodes[at].term < 0 {
			nodes[at].term = i
		}
	}
	setIndex := map[string]int{}
	var sets []string
	var off, edgeSet, edgeTo, term []int
	for _, n := range nodes {
		off = append(off, len(edgeSet))
		term = append(term, n.term)
		for i, k := range n.keys {
			si, ok := setIndex[k]
			if !ok {
				si = len(sets)
				setIndex[k] = si
				sets = append(sets, g.set(n.sets[i]))
			}
			edgeSet = append(edgeSet, si)
			edgeTo = append(edgeTo, n.kids[k])
		}
	}
	off = append(off, len(edgeSet))
	d := &g.defs
	fmt.Fprintf(d, "var %s = &rt.Words{\n", name)
	ints := func(field, typ string, xs []int) {
		fmt.Fprintf(d, "\t%s: []%s{", field, typ)
		for i, x := range xs {
			if i%32 == 0 {
				d.WriteString("\n")
			}
			fmt.Fprintf(d, "%d,", x)
		}
		d.WriteString("\n},\n")
	}
	ints("EdgeOff", "int32", off)
	ints("EdgeSet", "int32", edgeSet)
	ints("EdgeTo", "int32", edgeTo)
	ints("Term", "int32", term)
	fmt.Fprintf(d, "\tSets: []*rt.Set{")
	for i, s := range sets {
		if i%16 == 0 {
			d.WriteString("\n")
		}
		fmt.Fprintf(d, "%s,", s)
	}
	d.WriteString("\n},\n}\n\n")
}

// wordsCode writes the code of the word list at pc: it goes on after the
// list at the first end, and leaves the others to try if that fails.
func (g *generator) wordsCode(body *bytes.Buffer, name string, w *wordPart) {
	fmt.Fprintf(body, "ends = %s.Ends(m, pos)\nif len(ends) == 0 {\ngoto fail\n}\nfor k := len(ends) - 1; k > 0; k-- {\nm.Push(%d, ends[k])\n}\npos = ends[0]\ngoto L%d\n", name, w.exit, w.exit)
}

// fixedCut gives the instructions of the body of the cut at pc, its match
// last, if the body is characters alone, eg the `LL` regexp2 makes atomic
// in a word; else nil. Such a cut matches as its characters do.
func fixedCut(p *prog, pc int) []int {
	in := &p.code[pc]
	if in.op != opCut {
		return nil
	}
	var body []int
	for q := in.x; q < len(p.code); q++ {
		body = append(body, q)
		switch c := &p.code[q]; {
		case c.op == opMatch:
			if len(body) == 1 {
				return nil
			}
			return body
		case c.op != opChar || c.back:
			return nil
		}
	}
	return nil
}
