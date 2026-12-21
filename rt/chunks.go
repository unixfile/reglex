package rt

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v3"
)

// ChunkMin, when not 0, is the length in bytes from which a text that is
// not nested lexes in chunks, one goroutine each; 0 keeps chunks off. At
// 4 MiB no bench language lexed slower in chunks than whole; doc/speed.md
// has the timings.
var ChunkMin = 4 << 20

// keep is how many states from the top of the stack a mark keeps, and
// how many a chunk starts with.
const keep = 16

// learnMax is how far into the text the loop counts the states it stands
// in at line starts, before the chunks start.
const learnMax = 32 << 10

// chunk is what the loop gave for one chunk lexed from its start.
type chunk struct {
	out   []chroma.Token
	pos   int
	stack []int // the stack at the end, nil when the chunk panicked
	marks []mark
	tops  []int // the states the marks keep, from the bottom up
	run   Run
}

// mark is a token boundary of a chunk: its position, the tokens and the
// slow matches before it, the stack's depth there and its least depth
// since the mark before, and where its top states start in tops.
type mark struct {
	pos, tok, slow int
	depth, low     int
	top            int
}

// stackKey gives states as a key of a map.
func stackKey(states []int) string {
	key := make([]byte, 0, 4*len(states))
	for _, s := range states {
		key = binary.LittleEndian.AppendUint32(key, uint32(s))
	}
	return string(key)
}

// states gives the top states mk keeps, at most keep of them.
func (ch *chunk) states(mk mark) []int {
	return ch.tops[mk.top : mk.top+min(mk.depth, keep)]
}

// lexChunks lexes t as loop does from the start in state top, with the
// text cut into chunks at line starts, one for each processor. The loop
// lexes the first lines and counts the stacks it stands in at each line
// start. Then each chunk after the first is lexed from its start in the
// commonest stack, with state top below it to keep states, while the loop
// lexes on through the first chunk. A chunk notes a mark at the first
// token boundary past each line start.
//
// The loop reads only the top of the stack, so from a mark where it
// stands at the chunk's position with the same states on top, it does
// what the chunk did for as long as the chunk does not pop below those
// states. It takes the chunk's tokens up to the last mark before that,
// with the states the chunk pushed on its own stack, and lexes on itself
// from there to the next mark. With flush, as for loop, it hands the
// tokens over in batches and each run of a chunk's tokens as one, without
// a copy. It gives false when the text has no line start to cut at.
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
	// The loop lexes the first lines itself and counts the stacks it
	// stands in at line starts, by their top keep states. Each chunk
	// starts in the commonest, with state top below it to keep states.
	counts := map[string]int{}
	best, start := 0, []int{top}
	pos, stack := 0, []int{top}
	for learn := min(starts[0], learnMax); pos < learn && len(stack) > 0 && !stopped; {
		next := learn
		if nl := strings.IndexByte(t[pos:learn], '\n'); nl >= 0 {
			next = pos + nl + 1
		}
		out, pos, stack = l.loop(c, r, m, t, text, pos, end, top, stack, next, flush, out)
		on := stack[len(stack)-min(len(stack), keep):]
		if len(on) == 0 || slices.Min(on) < 0 {
			continue
		}
		key := stackKey(on)
		counts[key]++
		if counts[key] > best {
			best, start = counts[key], slices.Clone(on)
		}
	}
	if stopped {
		return nil, true
	}
	start = append(slices.Repeat([]int{top}, keep-len(start)), start...)
	chunks := make([]chunk, len(starts))
	var wg sync.WaitGroup
	for i, b := range starts {
		wg.Go(func() {
			ch := &chunks[i]
			defer func() { recover() }()
			ch.run.Limit = r.Limit
			cm := &M{Text: t, Limit: r.Limit}
			lim := limit(i)
			pos, stack := b, slices.Clone(start)
			ch.out = make([]chroma.Token, 0, (lim-b)/8+16)
			ch.tops = append(ch.tops, stack...)
			ch.marks = make([]mark, 1, (lim-b)/32+2)
			ch.marks[0] = mark{pos: pos, depth: keep, low: keep}
			for pos < lim && len(stack) > 0 {
				next := lim
				if nl := strings.IndexByte(t[pos:lim], '\n'); nl >= 0 {
					next = pos + nl + 1
				}
				was := len(stack)
				ch.run.low = was
				ch.out, pos, stack = l.loop(c, &ch.run, cm, t, text, pos, end, top, stack, next, nil, ch.out)
				d := len(stack)
				prev := ch.marks[len(ch.marks)-1]
				mk := mark{pos, len(ch.out), len(ch.run.Slow), d, ch.run.low, prev.top}
				// A stack that kept its depth and never went below it
				// is the one before.
				if d != was || ch.run.low < was {
					mk.top = len(ch.tops)
					ch.tops = append(ch.tops, stack[d-min(d, keep):]...)
				}
				ch.marks = append(ch.marks, mk)
			}
			ch.pos, ch.stack = pos, stack
		})
	}
	if pos < starts[0] && len(stack) > 0 {
		out, pos, stack = l.loop(c, r, m, t, text, pos, end, top, stack, starts[0], flush, out)
	}
	wg.Wait()
	for i := range starts {
		ch := &chunks[i]
		for j := 0; j < len(ch.marks) && !stopped && pos < end && len(stack) > 0; {
			mk := ch.marks[j]
			if mk.pos < pos {
				j++
				continue
			}
			if mk.pos > pos {
				out, pos, stack = l.loop(c, r, m, t, text, pos, end, top, stack, mk.pos, flush, out)
				continue
			}
			// The states on top that the loop and the chunk share, and
			// the depth of the chunk's stack below them.
			tops := ch.states(mk)
			n := 0
			for n < min(len(stack), len(tops)) && stack[len(stack)-1-n] == tops[len(tops)-1-n] {
				n++
			}
			below := mk.depth - n
			last := j
			for last+1 < len(ch.marks) && ch.marks[last+1].low > below {
				last++
			}
			done := last == len(ch.marks)-1 && ch.stack != nil
			for last > j && !done && ch.marks[last].depth-below > keep {
				last--
			}
			if n == 0 || last == j {
				j++
				continue
			}
			to := ch.marks[last]
			if flush != nil {
				if !flush(out) || !flush(ch.out[mk.tok:to.tok]) {
					break
				}
				out = out[:0]
			} else {
				out = append(out, ch.out[mk.tok:to.tok]...)
			}
			r.Slow = append(r.Slow, ch.run.Slow[mk.slow:to.slow]...)
			pushed := ch.states(to)
			if done {
				pushed = ch.stack
			}
			stack = append(stack[:len(stack)-n], pushed[len(pushed)-(to.depth-below):]...)
			pos = to.pos
			j = last + 1
		}
		if stopped {
			return nil, true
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
