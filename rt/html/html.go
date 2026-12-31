// Package html writes texts as highlighted HTML, straight from the spans of
// reglex's lexers. The HTML is that of chroma's formatters/html for the same
// tokens, with neighbours of one type merged. The functions give the form with
// classes, which style sheets made for chroma fit, and New any other.
package html

import (
	"encoding/binary"
	"errors"
	"html"
	"math"
	"math/bits"
	"slices"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/rt"
)

// A Writer writes HTML of one form. It may be used by many goroutines.
type Writer struct {
	// head opens the text and its first line, next closes a line and opens
	// another, and tail closes the last line and the text. bare is the HTML
	// of an empty text.
	head, next, tail, bare string
	nextShort              [64]byte // next, where it fits
	tags                   tags
	of                     func(typ int32) (tag, error) // for types past the table
}

// block writes a pre element with the class chroma, which holds an element
// for each line, as chroma's formatter gives with WithClasses(true). inline is
// block without the pre and the elements of the lines, as with
// PreventSurroundingPre(true).
var (
	block  = sync.OnceValue(func() *Writer { return classes(preOpen, lineOpenText, lineCloseText, preClose) })
	inline = sync.OnceValue(func() *Writer { return classes("", "", "", "") })
)

func classes(pre, open, end, post string) *Writer {
	w := &Writer{of: func(typ int32) (tag, error) { return makeTag(chroma.TokenType(typ)), nil }}
	w.around(pre+open, end+open, end+post, pre+post)
	t := make([]tag, len(w.tags.index))
	for i := range t {
		t[i] = makeTag(chroma.TokenType(i - minType))
	}
	if err := w.tags.fill(t); err != nil {
		panic(err)
	}
	return w
}

func (w *Writer) around(head, next, tail, bare string) {
	w.head, w.next, w.tail, w.bare = head, next, tail, bare
	copy(w.nextShort[:], next)
}

// New gives a writer of the HTML that f, a formatter of chroma's package
// formatters/html, writes in style. It learns the HTML from f, so keep the
// writer. f may have any options under which all lines are written alike: not
// WithLineNumbers, for which New gives an error, and not HighlightLines or
// WithLinePrompts, which New finds only among the first 10,000 lines.
func New(f chroma.Formatter, style *chroma.Style) (*Writer, error) {
	w := &Writer{}
	format := func(toks ...chroma.Token) (string, error) {
		var b strings.Builder
		err := f.Format(&b, style, slices.Values(toks))
		return b.String(), err
	}
	// Text of each type stands between two marks. What is between two tokens
	// of a type is what closes it and what opens it.
	of := func(types []chroma.TokenType) ([]tag, error) {
		toks := make([]chroma.Token, 0, 2*len(types))
		for _, t := range types {
			toks = append(toks, chroma.Token{Type: t, Value: "\x00"}, chroma.Token{Type: t, Value: "\x00"})
		}
		out, err := format(toks...)
		if err != nil {
			return nil, err
		}
		pieces := strings.Split(out, "\x00")
		if len(pieces) != len(toks)+1 {
			return nil, errForm
		}
		tags := make([]tag, len(types))
		for i := range tags {
			between := pieces[2*i+1]
			open, ok := strings.CutPrefix(between, spanCloseText)
			if ok != (between != "") {
				return nil, errForm
			}
			tags[i] = newTag(open)
		}
		return tags, nil
	}
	w.of = func(typ int32) (tag, error) {
		t, err := of([]chroma.TokenType{chroma.TokenType(typ)})
		if err != nil {
			return tag{}, err
		}
		return t[0], nil
	}
	types := make([]chroma.TokenType, len(w.tags.index))
	for i := range types {
		types[i] = chroma.TokenType(i - minType)
	}
	list, err := of(types)
	if err != nil {
		return nil, err
	}
	if err := w.tags.fill(list); err != nil {
		return nil, err
	}
	bare, err := format()
	if err != nil {
		return nil, err
	}
	toks := make([]chroma.Token, len(types))
	for i, t := range types {
		toks[i] = chroma.Token{Type: t, Value: "\x00\n"}
	}
	out, err := format(toks...)
	if err != nil {
		return nil, err
	}
	pieces := strings.Split(out, "\x00\n")
	if len(pieces) != len(toks)+1 {
		return nil, errForm
	}
	for i, p := range pieces {
		ok := true
		if i > 0 && list[i-1].close > 0 {
			p, ok = strings.CutPrefix(p, spanCloseText)
		}
		if i < len(list) && ok {
			p, ok = strings.CutSuffix(p, list[i].text)
		}
		if !ok {
			return nil, errForm
		}
		pieces[i] = p
	}
	last := len(pieces) - 1
	for _, p := range pieces[1:last] {
		if p != pieces[1] {
			return nil, errForm
		}
	}
	w.around(pieces[0], pieces[1], pieces[last], bare)
	return w, nil
}

var errForm = errors.New("html: the formatter does not write all lines alike")

// Append lexes text with l and appends it to dst. It panics where SpansAppend
// gives an error. What dst has room for past its end may be written over.
func (w *Writer) Append(dst []byte, l *rt.Lexer, text string) []byte {
	list := lists.Get().(*[]rt.Span)
	src, spans, err := l.SpansAppend((*list)[:0], text)
	if err != nil {
		panic(err)
	}
	dst = w.AppendSpans(dst, src, spans)
	if cap(spans) <= maxKept {
		*list = spans
		lists.Put(list)
	}
	return dst
}

// Append lexes text with l and appends it to dst as a pre element with
// the class chroma, which holds an element for each line. It panics where
// SpansAppend gives an error. What dst has room for past its end may be written over.
func Append(dst []byte, l *rt.Lexer, text string) []byte {
	return block().Append(dst, l, text)
}

// AppendInline is Append without the pre and the elements of the lines, as
// chroma gives with PreventSurroundingPre(true).
func AppendInline(dst []byte, l *rt.Lexer, text string) []byte {
	return inline().Append(dst, l, text)
}

// AppendSpans is Append for spans that a lexer gave with src.
func AppendSpans(dst []byte, src string, spans []rt.Span) []byte {
	return block().AppendSpans(dst, src, spans)
}

// AppendSpansInline is AppendInline for spans that a lexer gave with src.
func AppendSpansInline(dst []byte, src string, spans []rt.Span) []byte {
	return inline().AppendSpans(dst, src, spans)
}

// maxKept is the most spans a list may have room for that is kept for the
// next text.
const maxKept = 1 << 16

var lists = sync.Pool{New: func() any { return new([]rt.Span) }}

const (
	preOpen  = `<pre class="chroma"><code>`
	preClose = `</code></pre>`
)

// The pieces written most are stored whole, with room behind them, since a
// store of a fixed size is cheaper than a copy of the exact one.
var spanClose = [8]byte([]byte(spanCloseText + " "))

const (
	lineOpenText  = `<span class="line"><span class="cl">`
	lineCloseText = `</span></span>`
	spanCloseText = `</span>`
)

// tag is the text that opens a token, empty where chroma gives its type no
// class. One of at most 32 bytes is in short too.
// A tag takes 64 bytes, so that finding one in a list is a shift.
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

func (t *tags) fill(all []tag) error {
	known := map[string]uint8{}
	for i := range all {
		n, ok := known[all[i].text]
		if !ok {
			if len(t.list) > math.MaxUint8 {
				return errors.New("html: over 256 kinds of token")
			}
			n = uint8(len(t.list))
			known[all[i].text] = n
			t.list = append(t.list, all[i])
		}
		t.index[i] = n
	}
	return nil
}

// tag gives the tag of type typ.
func (w *Writer) tag(typ int32) *tag {
	if i := int(typ) + minType; i >= 0 && i < len(w.tags.index) {
		return &w.tags.list[w.tags.index[i]]
	}
	g, err := w.of(typ)
	if err != nil {
		panic(err)
	}
	return &g
}

func newTag(text string) (g tag) {
	if text != "" {
		copy(g.short[:], text)
		g.text, g.size, g.close = text, len(text), len(spanCloseText)
	}
	return g
}

// makeTag gives a type the class chroma's formatter does: its own or its
// nearest parent's.
func makeTag(t chroma.TokenType) tag {
	class, ok := chroma.StandardTypes[t]
	for !ok && t != 0 {
		t = t.Parent()
		class, ok = chroma.StandardTypes[t]
	}
	if class != "" {
		return newTag(`<span class="` + html.EscapeString(class) + `">`)
	}
	return tag{}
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
	*Writer
	src string
	buf []byte // as long as there is room, and written up to n
	n   int
	// typ is the type of the open token, or noType. What closes the token
	// has closing bytes, 0 where it has no tag, and what stands between the
	// last line and that of the next token has opening, 0 where the line is
	// open.
	typ              int32
	closing, opening int
	// from and stop: src has none of the special bytes from from up to
	// stop, which is one of them or the end.
	from, stop int
}

// find looks for the next special byte from i on.
func (w *writer) find(i int) {
	w.from = i
	for ; i+8 <= len(w.src); i += 8 {
		if found := special(load8(w.src[i : i+8])); found != 0 {
			w.stop = i + bits.TrailingZeros64(found)>>3
			return
		}
	}
	w.stop = len(w.src)
	if found := special(load(w.src[i:])); found != 0 {
		w.stop = i + bits.TrailingZeros64(found)>>3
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
	t, src, buf, n := &w.tags, w.src, w.buf, w.n
	typ, closing, opening := w.typ, w.closing, w.opening
	from, stop := w.from, w.stop
	i := 0
	for ; i < len(spans); i++ {
		s := &spans[i]
		at, end := int(s.Start), int(s.End)
		if at < from || end > stop || at+16 > len(src) || end-at > 16 || at == end || len(buf)-n < slack {
			break
		}
		if s.Type != typ {
			c := int(s.Type) + minType
			if uint(c) >= uint(len(t.index)) {
				break
			}
			g := &t.list[t.index[c]]
			if g.size > len(g.short) || opening > len(w.nextShort) {
				break
			}
			*(*[8]byte)(buf[n:]) = spanClose
			n += closing
			if opening != 0 {
				*(*[64]byte)(buf[n:]) = w.nextShort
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
	if at < w.from || at > w.stop {
		w.find(at)
	}
	if s.Type != w.typ {
		w.closeToken()
	}
	g := w.tag(s.Type)
	for {
		w.room(end - at + g.size + w.opening)
		if w.typ == noType {
			if w.opening != 0 {
				w.n += copy(w.buf[w.n:], w.next)
			}
			w.n += copy(w.buf[w.n:], g.text)
			w.typ, w.closing, w.opening = s.Type, g.close, 0
		}
		k := min(end, w.stop)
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
			w.opening = len(w.next)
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

// AppendSpans is Append for spans that a lexer gave with src. A token that
// goes on past a line end is closed there and opened again in the next line.
func (h *Writer) AppendSpans(dst []byte, src string, spans []rt.Span) []byte {
	for len(spans) > 0 && spans[0].Start == spans[0].End {
		spans = spans[1:]
	}
	if len(spans) == 0 {
		return append(dst, h.bare...)
	}
	w := writer{Writer: h, src: src, buf: dst[:cap(dst)], n: len(dst), typ: noType}
	w.find(0)
	if len(w.buf)-w.n < len(src)+len(h.head)+slack {
		w.room(2*len(src) + 16*len(spans) + len(h.head))
	}
	w.n += copy(w.buf[w.n:], h.head)
	for len(spans) > 0 {
		if i := w.fast(spans); i < len(spans) {
			w.room(0)
			w.slow(spans[i])
			spans = spans[i+1:]
		} else {
			break
		}
	}
	w.room(len(h.tail))
	w.closeToken()
	w.n += copy(w.buf[w.n:], h.tail)
	return w.buf[:w.n]
}
