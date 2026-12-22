package main

import (
	"encoding/binary"
	"fmt"
	"slices"

	"github.com/unixfile/reglex/rt"
)

// table is an automaton as its builder makes it, before it becomes an
// rt.DFA. A row is nil for a state that settles, and holds the next state
// for each class of characters, and last for the end of the text.
type table struct {
	start []int
	rows  [][]int
	win   []int16
	named []int16 // nil for an automaton that only names
	flags []uint8 // nil as named is
	saves [][]int // the slots set to the position on the way into each state
	late  [][]int // and past the character that led there, for a state with Past
}

// settleEarly settles a state that every next character leads to the same
// settled state from, eg after the one character of a rule for a bracket,
// so the automaton stops without looking at the next character. Where the
// match ends at the position the state is in, the state takes Past. A
// start keeps its row, since no character has led to it.
func (t *table) settleEarly() {
	start := make([]bool, len(t.rows))
	for _, s := range t.start {
		start[s] = true
	}
	for changed := true; changed; {
		changed = false
		for s := len(t.rows) - 1; s >= 0; s-- {
			row := t.rows[s]
			if row == nil || start[s] || t.rows[row[0]] != nil {
				continue
			}
			to := row[0]
			if slices.ContainsFunc(row, func(n int) bool { return n != to }) {
				continue
			}
			if t.saves != nil && (len(t.late[to]) > 0 || len(t.saves[to]) > 0 && t.flags[to]&(rt.Exact|rt.Accept) != rt.Exact|rt.Accept) {
				continue
			}
			if t.flags != nil {
				switch f := t.flags[to]; {
				case f&rt.Past != 0:
					continue // the match ends a character on
				case f&rt.Exact == 0:
					t.flags[s] = 0
				case f&rt.Accept != 0:
					t.flags[s] = rt.Exact | rt.Past
					if t.saves != nil {
						t.late[s] = t.saves[to]
					}
				default:
					t.flags[s] = rt.Exact | t.flags[s]&rt.Accept
				}
				t.named[s] = t.win[to]
			}
			t.win[s], t.rows[s] = t.win[to], nil
			changed = true
		}
	}
}

// dropEnds clears Accept where no state reads the end it notes: every way
// on notes a later one first, or settles on a rule whose end is not
// exact. An identifier's states after its first letter and after the
// next then no longer differ.
func (t *table) dropEnds() {
	if t.flags == nil {
		return
	}
	reads := make([]bool, len(t.rows)) // the end noted so far may be given
	for s, row := range t.rows {
		reads[s] = row == nil && t.flags[s]&rt.Exact != 0 && t.flags[s]&rt.Past == 0
	}
	for changed := true; changed; {
		changed = false
		for s := len(t.rows) - 1; s >= 0; s-- {
			if reads[s] {
				continue
			}
			for _, n := range t.rows[s] {
				if reads[n] && t.flags[n]&rt.Accept == 0 {
					reads[s], changed = true, true
					break
				}
			}
		}
	}
	for s := range t.flags {
		if !reads[s] {
			t.flags[s] &^= rt.Accept
		}
	}
}

// merge makes one state of all states that give the same from every
// text, by Moore's refinement: states start in one block when they settle,
// name and note alike, and a block splits while its states move to
// different blocks on some class.
func (t *table) merge() {
	block := make([]int, len(t.rows))
	ids := map[string]int{}
	var key []byte
	for s := range t.rows {
		key = binary.AppendVarint(key[:0], int64(t.win[s]))
		if t.named != nil {
			key = binary.AppendVarint(key, int64(t.named[s]))
			key = append(key, t.flags[s])
		}
		if t.saves != nil {
			key = fmt.Append(key, t.saves[s], t.late[s])
		}
		id, ok := ids[string(key)]
		if !ok {
			id = len(ids)
			ids[string(key)] = id
		}
		block[s] = id
	}
	for n := len(ids); ; {
		next := make([]int, len(block))
		ids = map[string]int{}
		for s, row := range t.rows {
			key = binary.AppendUvarint(key[:0], uint64(block[s]))
			for _, to := range row {
				key = binary.AppendUvarint(key, uint64(block[to]))
			}
			id, ok := ids[string(key)]
			if !ok {
				id = len(ids)
				ids[string(key)] = id
			}
			next[s] = id
		}
		block = next
		if len(ids) == n {
			break
		}
		n = len(ids)
	}
	// The blocks are numbered by their first state, which stands for all.
	out := table{}
	for s, row := range t.rows {
		if block[s] != len(out.rows) {
			continue
		}
		if row != nil {
			row = slices.Clone(row)
			for c, to := range row {
				row[c] = block[to]
			}
		}
		out.rows = append(out.rows, row)
		out.win = append(out.win, t.win[s])
		if t.named != nil {
			out.named = append(out.named, t.named[s])
			out.flags = append(out.flags, t.flags[s])
		}
		if t.saves != nil {
			out.saves, out.late = append(out.saves, t.saves[s]), append(out.late, t.late[s])
		}
	}
	for _, s := range t.start {
		out.start = append(out.start, block[s])
	}
	*t = out
}

// classes makes one class of all classes of characters that every state
// moves alike on, and that a position may follow alike. It gives the new
// class of each old one; the end of the text keeps one of its own, the
// last.
func (t *table) classes() []int {
	end := len(t.start) - 1
	to := make([]int, end+1)
	ids := map[string]int{}
	var key []byte
	var kept []int
	for c := range end {
		key = binary.AppendUvarint(key[:0], uint64(t.start[c]))
		for _, row := range t.rows {
			if row != nil {
				key = binary.AppendUvarint(key, uint64(row[c]))
			}
		}
		id, ok := ids[string(key)]
		if !ok {
			id = len(ids)
			ids[string(key)] = id
			kept = append(kept, c)
		}
		to[c] = id
	}
	to[end] = len(kept)
	kept = append(kept, end)
	take := func(row []int) []int {
		if row == nil {
			return nil
		}
		out := make([]int, len(kept))
		for i, c := range kept {
			out[i] = row[c]
		}
		return out
	}
	t.start = take(t.start)
	for s, row := range t.rows {
		t.rows[s] = take(row)
	}
	return to
}

// dfa gives the automaton of t, whose classes are b's, with as few states
// and classes as give the same.
func (t *table) dfa(b *automatonBuilder) *rt.DFA {
	if t.saves != nil && !slices.ContainsFunc(t.saves, func(s []int) bool { return len(s) > 0 }) {
		t.saves = nil
	}
	if t.saves != nil {
		t.late = make([][]int, len(t.rows))
	}
	t.settleEarly()
	t.dropEnds()
	t.merge()
	class := t.classes()
	out := &rt.DFA{End: uint16(class[b.classes]), Win: t.win, Named: t.named, Flags: t.flags, Saves: t.saves, Late: t.late}
	for r := range 128 {
		out.ASCII[r] = uint16(class[b.ascii[r]])
	}
	for i, c := range b.rclass {
		c, n := uint16(class[c]), len(out.RangeClass)
		if n > 0 && out.RangeClass[n-1] == c && out.Ranges[2*n-1]+1 == b.ranges[2*i] {
			out.Ranges[2*n-1] = b.ranges[2*i+1]
			continue
		}
		out.Ranges = append(out.Ranges, b.ranges[2*i], b.ranges[2*i+1])
		out.RangeClass = append(out.RangeClass, c)
	}
	for _, s := range t.start {
		out.Start = append(out.Start, uint16(s))
	}
	for _, row := range t.rows {
		if row == nil {
			out.AddRow(nil, nil)
			continue
		}
		next := make([]uint16, len(row))
		settled := make([]bool, len(row))
		for c, s := range row {
			next[c], settled[c] = uint16(s), t.rows[s] == nil
		}
		out.AddRow(next, settled)
	}
	out.Done()
	return out
}
