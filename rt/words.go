package rt

import "slices"

// Words is a list of words, each a sequence of sets of characters, as a
// trie: node n's edges are EdgeSet[EdgeOff[n]:EdgeOff[n+1]], with the
// nodes they lead to in EdgeTo, and Term[n] is the first word that ends
// at node n, or -1. Node 0 is the root.
type Words struct {
	EdgeOff []int32
	EdgeSet []int32 // an index into Sets
	EdgeTo  []int32
	Term    []int32
	Sets    []*Set
}

type wordEnd struct{ word, end int }

type wordAt struct{ node, pos int }

// Ends gives the ends of the words that match at pos, in the order of the
// words, as a run of the instructions tries them.
func (w *Words) Ends(m *M, pos int) []int {
	t := m.Text
	found := m.found[:0]
	stack := append(m.walk[:0], wordAt{0, pos})
	for len(stack) > 0 {
		at := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if k := w.Term[at.node]; k >= 0 {
			found = append(found, wordEnd{int(k), at.pos})
		}
		if at.pos >= len(t) {
			continue
		}
		c, n := rune(t[at.pos]), 1
		if c >= 0x80 {
			c, n = m.CharWide(at.pos)
		}
		for e := w.EdgeOff[at.node]; e < w.EdgeOff[at.node+1]; e++ {
			if w.Sets[w.EdgeSet[e]].Has(c) {
				stack = append(stack, wordAt{int(w.EdgeTo[e]), at.pos + n})
			}
		}
	}
	m.walk = stack
	if len(found) > 1 {
		slices.SortFunc(found, func(a, b wordEnd) int { return a.word - b.word })
	}
	m.found = found
	ends := m.ends[:0]
	for _, f := range found {
		ends = append(ends, f.end)
	}
	m.ends = ends
	return ends
}
