package rt

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v3"
)

// ChunkMin, when not 0, is the length in bytes from which a text that is
// not nested lexes in chunks, one goroutine each. It is 0 by default: on
// alpha1 in December 2026 chunks took 0.83 of the time on 4 MiB texts in
// the median, but 2.04 times for C++, whose chunks seldom rejoin the loop.
var ChunkMin = 0

// chunk is what the loop gave for one chunk lexed from its start.
type chunk struct {
	out   []chroma.Token
	pos   int
	stack []int
	marks []mark // where the chunk's loop stood after each line start
	run   Run
	fail  any // what the loop panicked with, or nil
}

// mark is a token boundary of a chunk: its position, the tokens and the
// slow matches before it, and the stack there.
type mark struct {
	pos, tok, slow int
	stack          []int
}

// lexChunks lexes t as loop does from the start in state top, with the
// text cut into chunks at line starts, one for each processor. Each chunk
// after the first is lexed from its start in state top while the loop
// lexes the first, and notes a mark at the first token boundary past each
// line start. The loop takes a chunk's tokens from the first of its marks
// where it stands at the same position with the same stack, since from
// there it would do what the chunk did; before that mark it lexes on
// itself. With flush, as for loop, it hands the tokens over in batches
// and each kept chunk's tokens as one, without a copy. It gives false
// when the text has no line start to cut at.
func (l *Lexer) lexChunks(c *compiled, r *Run, m *M, t, text string, end, top int, out []chroma.Token, flush func([]chroma.Token) bool) ([]chroma.Token, bool) {
	k := runtime.GOMAXPROCS(0)
	var starts []int
	for i := 1; i < k; i++ {
		at := i * end / k
		nl := strings.IndexByte(t[at:end], '\n')
		if nl < 0 {
			break
		}
		b := at + nl + 1
		if b >= end {
			break
		}
		if len(starts) == 0 || b > starts[len(starts)-1] {
			starts = append(starts, b)
		}
	}
	if len(starts) == 0 {
		return nil, false
	}
	limit := func(i int) int {
		if i+1 < len(starts) {
			return starts[i+1]
		}
		return end
	}
	stopped := false
	if flush != nil {
		give := flush
		flush = func(toks []chroma.Token) bool {
			if !give(toks) {
				stopped = true
			}
			return !stopped
		}
	}
	chunks := make([]chunk, len(starts))
	var wg sync.WaitGroup
	for i, b := range starts {
		wg.Go(func() {
			ch := &chunks[i]
			defer func() { ch.fail = recover() }()
			ch.run.Limit = r.Limit
			cm := &M{Text: t, Limit: r.Limit}
			lim := limit(i)
			pos, stack := b, []int{top}
			out := make([]chroma.Token, 0, (lim-b)/8+16)
			ch.marks = append(ch.marks, mark{pos, 0, 0, []int{top}})
			for pos < lim && len(stack) > 0 {
				next := lim
				if nl := strings.IndexByte(t[pos:lim], '\n'); nl >= 0 {
					next = pos + nl + 1
				}
				out, pos, stack = l.loop(c, &ch.run, cm, t, text, pos, end, top, stack, next, nil, out)
				ch.marks = append(ch.marks, mark{pos, len(out), len(ch.run.Slow), slices.Clone(stack)})
			}
			ch.out, ch.pos, ch.stack = out, pos, stack
		})
	}
	out, pos, stack := l.loop(c, r, m, t, text, 0, end, top, []int{top}, starts[0], flush, out)
	wg.Wait()
	for i := range starts {
		if stopped {
			return nil, true
		}
		ch := &chunks[i]
		for j := 0; j < len(ch.marks); j++ {
			mk := ch.marks[j]
			if mk.pos < pos {
				continue
			}
			if mk.pos > pos {
				out, pos, stack = l.loop(c, r, m, t, text, pos, end, top, stack, mk.pos, flush, out)
				if stopped {
					return nil, true
				}
			}
			if pos == mk.pos && slices.Equal(stack, mk.stack) {
				if ch.fail != nil {
					panic(ch.fail)
				}
				if flush != nil {
					if !flush(out) || !flush(ch.out[mk.tok:]) {
						return nil, true
					}
					out = out[:0]
				} else {
					out = append(out, ch.out[mk.tok:]...)
				}
				pos, stack = ch.pos, ch.stack
				r.Slow = append(r.Slow, ch.run.Slow[mk.slow:]...)
				break
			}
		}
		if pos < limit(i) && len(stack) > 0 {
			stop := -1
			if i+1 < len(starts) {
				stop = starts[i+1]
			}
			out, pos, stack = l.loop(c, r, m, t, text, pos, end, top, stack, stop, flush, out)
		}
	}
	if stopped {
		return nil, true
	}
	if pos < end && len(stack) > 0 {
		panic(fmt.Sprintf("rt: chunks stopped at %d of %d", pos, end))
	}
	return out, true
}
