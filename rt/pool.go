package rt

import "sync"

// maxKept is the most entries a list may have room for that a Run keeps
// for the next text.
const maxKept = 1 << 16

// runs holds what texts lexed before are done with, so a program that
// lexes many short texts leaves the garbage collector little to do.
var runs = sync.Pool{New: func() any { return &Run{} }}

// newRun gives a Run for a text. The caller hands it back with done once
// nothing of the text is needed. Where a lexer panics it is not handed
// back, since it may be in any state.
func newRun() *Run { return runs.Get().(*Run) }

// done hands r back, with nothing in it that holds on to the text.
func (r *Run) done() {
	kept := r.free[:0]
	for _, s := range r.free {
		if s.reset() {
			kept = append(kept, s)
		}
	}
	clear(r.free[len(kept):])
	batch := r.batch
	if cap(batch) > maxKept {
		batch = nil
	}
	*r = Run{free: kept, batch: batch}
	runs.Put(r)
}

// reset drops what s holds of its text, and reports whether s is small
// enough to keep. A match sets the rest anew.
func (s *scratch) reset() bool {
	m := &s.m
	if max(cap(m.Regs), cap(m.Stack), cap(m.trail), cap(m.found), cap(m.walk), cap(m.ends), cap(s.stack)) > maxKept {
		return false
	}
	m.Text, s.g = "", Sink{}
	// The bitmaps are as large as the text calls for, and rare.
	m.seen, m.noted = nil, nil
	return true
}
