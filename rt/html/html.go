// Package html writes texts as highlighted HTML, straight from the spans of
// reglex's lexers. The HTML is that of chroma's formatters/html with
// WithClasses(true) for the same tokens, with neighbours of one type merged,
// so style sheets made for chroma fit.
package html

import (
	"encoding/binary"
	"html"
	"math"
	"math/bits"
	"slices"
	"sync"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/rt"
)

// Append lexes text with l and appends it to dst as a pre element with
// the class chroma, which holds an element for each line. It panics where
// SpansAppend does. What dst has room for past its end may be written over.
func Append(dst []byte, l *rt.Lexer, text string) []byte {
	return lexed(dst, l, text, true)
}

// AppendInline is Append without the pre and the elements of the lines, as
// chroma gives with PreventSurroundingPre(true).
func AppendInline(dst []byte, l *rt.Lexer, text string) []byte {
	return lexed(dst, l, text, false)
}

// AppendSpans is Append for spans that a lexer gave with src.
func AppendSpans(dst []byte, src string, spans []rt.Span) []byte {
	return write(dst, src, spans, true)
}

// AppendSpansInline is AppendInline for spans that a lexer gave with src.
func AppendSpansInline(dst []byte, src string, spans []rt.Span) []byte {
	return write(dst, src, spans, false)
}

// maxKept is the most spans a list may have room for that is kept for the
// next text.
const maxKept = 1 << 16

var lists = sync.Pool{New: func() any { return new([]rt.Span) }}

func lexed(dst []byte, l *rt.Lexer, text string, lines bool) []byte {
	list := lists.Get().(*[]rt.Span)
	src, spans := l.SpansAppend((*list)[:0], text)
	dst = write(dst, src, spans, lines)
	if cap(spans) <= maxKept {
		*list = spans
		lists.Put(list)
	}
	return dst
}

const (
	preOpen  = `<pre class="chroma"><code>`
	preClose = `</code></pre>`
)

// The pieces written most are stored whole, with room behind them, since a
// store of a fixed size is cheaper than a copy of the exact one.
var (
	lineOpen  = [40]byte([]byte(lineOpenText + "      "))
	lineClose = [16]byte([]byte(lineCloseText + "  "))
	spanClose = [8]byte([]byte(spanCloseText + " "))
)

const (
	lineOpenText  = `<span class="line"><span class="cl">`
	lineCloseText = `</span></span>`
	spanCloseText = `</span>`
)

// tag is the text that opens a token, empty where chroma gives its type no
// class. One of at most 32 bytes is in short too.
type tag struct {
	short [32]byte
	text  string
	// The lengths of text and of what closes the token, both 0 without a
	// class.
	size, close int
}

// Types from -minType to maxType have their tags in a table.
const (
	minType = 32
	maxType = 10_000
)

// tags gives the tag of a type: list[index[typ+minType]].
type tags struct {
	index [minType + maxType]uint8
	list  []tag
}

var table = sync.OnceValue(func() *tags {
	t := &tags{list: []tag{{}}}
	known := map[string]uint8{"": 0}
	for i := range t.index {
		g := makeTag(chroma.TokenType(i - minType))
		n, ok := known[g.text]
		if !ok {
			n = uint8(len(t.list))
			if int(n) != len(t.list) {
				panic("html: over 256 classes")
			}
			known[g.text] = n
			t.list = append(t.list, g)
		}
		t.index[i] = n
	}
	return t
})

// of gives the tag of type typ.
func (t *tags) of(typ int32) *tag {
	if i := int(typ) + minType; i >= 0 && i < len(t.index) {
		return &t.list[t.index[i]]
	}
	g := makeTag(chroma.TokenType(typ))
	return &g
}

// makeTag gives a type the class chroma's formatter does: its own or its
// nearest parent's.
func makeTag(t chroma.TokenType) (g tag) {
	class, ok := chroma.StandardTypes[t]
	for !ok && t != 0 {
		t = t.Parent()
		class, ok = chroma.StandardTypes[t]
	}
	if class != "" {
		g.text = `<span class="` + html.EscapeString(class) + `">`
		copy(g.short[:], g.text)
		g.size, g.close = len(g.text), len(spanCloseText)
	}
	return g
}

// entities holds what stands in HTML for a byte that html.EscapeString
// changes, by the low five bits of the byte.
var entities = [32]struct {
	text [8]byte
	size int
}{
	'&' & 31:  {[8]byte{'&', 'a', 'm', 'p', ';'}, 5},
	'\'' & 31: {[8]byte{'&', '#', '3', '9', ';'}, 5},
	'<' & 31:  {[8]byte{'&', 'l', 't', ';'}, 4},
	'>' & 31:  {[8]byte{'&', 'g', 't', ';'}, 4},
	'"' & 31:  {[8]byte{'&', '#', '3', '4', ';'}, 5},
}

const (
	ones  = 0x0101010101010101
	highs = 0x8080808080808080
)

// special marks the bytes of x that HTML escapes and the line ends, by
// their high bits. The lowest bit set is right; one above it may be wrong.
func special(x uint64) uint64 {
	amp := (x | ones) ^ '\''*ones   // & and '
	less := (x | 2*ones) ^ '>'*ones // < and >
	quote := x ^ '"'*ones
	line := x ^ '\n'*ones
	return ((amp-ones)&^amp | (less-ones)&^less | (quote-ones)&^quote | (line-ones)&^line) & highs
}

// load8 gives the 8 bytes of b.
func load8(b string) uint64 {
	_ = b[7]
	return uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 |
		uint64(b[4])<<32 | uint64(b[5])<<40 | uint64(b[6])<<48 | uint64(b[7])<<56
}

// load gives the first 8 bytes of s, with 0 past its end.
func load(s string) uint64 {
	if len(s) >= 8 {
		return load8(s[:8])
	}
	var x uint64
	for i := len(s) - 1; i >= 0; i-- {
		x = x<<8 | uint64(s[i])
	}
	return x
}

// slack is the room kept past the text still to copy: for what stands
// between two pieces of text and for the end.
const slack = 192

// writer is where write stands.
type writer struct {
	*tags
	src string
	buf []byte // as long as there is room, and written up to n
	n   int
	// typ is the type of the open token, or noType. What closes the token
	// has closing bytes, 0 where it has no tag, and what opens the line of
	// the next one opening, 0 where the line is open.
	typ              int32
	closing, opening int
	lines            bool
	// from and next: src has none of the special bytes from from up to
	// next, which is one of them or the end.
	from, next int
}

// find looks for the next special byte from i on.
func (w *writer) find(i int) {
	w.from = i
	for ; i+8 <= len(w.src); i += 8 {
		if found := special(load8(w.src[i : i+8])); found != 0 {
			w.next = i + bits.TrailingZeros64(found)>>3
			return
		}
	}
	w.next = len(w.src)
	if found := special(load(w.src[i:])); found != 0 {
		w.next = i + bits.TrailingZeros64(found)>>3
	}
}

// noType is the type of no token.
const noType = math.MinInt32

// room makes room for need more bytes and the slack.
func (w *writer) room(need int) {
	if len(w.buf)-w.n < need+slack {
		w.buf = slices.Grow(w.buf[:w.n], need+slack)
		w.buf = w.buf[:cap(w.buf)]
	}
}

// fast writes spans up to the first that is long or holds a special byte,
// and gives how many. It holds little, so that all of it stays in registers.
func (w *writer) fast(spans []rt.Span) int {
	t, src, buf, n := w.tags, w.src, w.buf, w.n
	typ, closing, opening := w.typ, w.closing, w.opening
	from, next := w.from, w.next
	i := 0
	for ; i < len(spans); i++ {
		s := &spans[i]
		at, end := int(s.Start), int(s.End)
		if at < from || end > next || at+16 > len(src) || end-at > 16 || at == end || len(buf)-n < slack {
			break
		}
		if s.Type != typ {
			c := int(s.Type) + minType
			if uint(c) >= uint(len(t.index)) {
				break
			}
			g := &t.list[t.index[c]]
			if g.size > len(g.short) {
				break
			}
			*(*[8]byte)(buf[n:]) = spanClose
			n += closing
			if opening != 0 {
				*(*[40]byte)(buf[n:]) = lineOpen
				n += opening
				opening = 0
			}
			*(*[32]byte)(buf[n:]) = g.short
			n += g.size
			typ, closing = s.Type, g.close
		}
		b, x := buf[n:n+16], src[at:at+16]
		binary.LittleEndian.PutUint64(b, load8(x[:8]))
		binary.LittleEndian.PutUint64(b[8:], load8(x[8:]))
		n += end - at
	}
	w.n, w.typ, w.closing, w.opening = n, typ, closing, opening
	return i
}

// slow writes any span.
func (w *writer) slow(s rt.Span) {
	at, end := int(s.Start), int(s.End)
	if at == end {
		return
	}
	if at < w.from || at > w.next {
		w.find(at)
	}
	if s.Type != w.typ {
		w.closeToken()
	}
	g := w.of(s.Type)
	for {
		w.room(end - at + g.size)
		if w.typ == noType {
			if w.opening != 0 {
				*(*[40]byte)(w.buf[w.n:]) = lineOpen
				w.n += w.opening
			}
			if g.size <= len(g.short) {
				*(*[32]byte)(w.buf[w.n:]) = g.short
				w.n += g.size
			} else {
				w.n += copy(w.buf[w.n:], g.text)
			}
			w.typ, w.closing, w.opening = s.Type, g.close, 0
		}
		k := min(end, w.next)
		if k-at <= 8 && at+8 <= len(w.src) {
			binary.LittleEndian.PutUint64(w.buf[w.n:], load8(w.src[at:at+8]))
			w.n += k - at
		} else {
			w.n += copy(w.buf[w.n:], w.src[at:k])
		}
		if k == end {
			return
		}
		at = k + 1
		w.find(at)
		if c := w.src[k]; c != '\n' {
			e := &entities[c&31]
			*(*[8]byte)(w.buf[w.n:]) = e.text
			w.n += e.size
		} else {
			// chroma's formatter cuts a token at each line end.
			w.buf[w.n] = '\n'
			w.n++
			w.closeToken()
			if w.lines {
				*(*[16]byte)(w.buf[w.n:]) = lineClose
				w.n += len(lineCloseText)
				w.opening = len(lineOpenText)
			}
		}
		if at == end {
			return
		}
	}
}

func (w *writer) closeToken() {
	*(*[8]byte)(w.buf[w.n:]) = spanClose
	w.n += w.closing
	w.typ, w.closing = noType, 0
}

// write appends spans of src to dst. With lines, a token that goes on past
// a line end is closed there and opened again in the next line.
func write(dst []byte, src string, spans []rt.Span, lines bool) []byte {
	w := writer{tags: table(), src: src, buf: dst[:cap(dst)], n: len(dst), typ: noType, lines: lines}
	w.find(0)
	if len(w.buf)-w.n < len(src)+slack {
		w.room(2*len(src) + 16*len(spans))
	}
	if lines {
		w.n += copy(w.buf[w.n:], preOpen)
		w.opening = len(lineOpenText)
	}
	for len(spans) > 0 {
		if i := w.fast(spans); i < len(spans) {
			w.room(0)
			w.slow(spans[i])
			spans = spans[i+1:]
		} else {
			break
		}
	}
	w.room(0)
	w.closeToken()
	if lines {
		if w.opening == 0 {
			w.n += copy(w.buf[w.n:], lineCloseText)
		}
		w.n += copy(w.buf[w.n:], preClose)
	}
	return w.buf[:w.n]
}
