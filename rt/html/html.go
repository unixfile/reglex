// Package html writes texts as highlighted HTML, straight from the spans of
// reglex's lexers. The HTML is that of chroma's formatters/html with
// WithClasses(true) for the same tokens, with neighbours of one type merged,
// so style sheets made for chroma fit.
package html

import (
	"html"
	"sync"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/rt"
)

// Append lexes text with l and appends it to dst as a pre element with
// the class chroma, which holds an element for each line. It panics where
// SpansAppend does.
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
	preOpen   = `<pre class="chroma"><code>`
	preClose  = `</code></pre>`
	lineOpen  = `<span class="line"><span class="cl">`
	lineClose = `</span></span>`
	spanClose = `</span>`
)

// Types from -minType to maxType have their tags in a table.
const (
	minType = 32
	maxType = 10_000
)

// tags gives the tag that opens a token of a type, "" where chroma gives
// the type no class: opens[index[type+minType]].
type tags struct {
	index [minType + maxType]uint8
	opens []string
}

var table = sync.OnceValue(func() *tags {
	t := &tags{opens: []string{""}}
	known := map[string]uint8{"": 0}
	for i := range t.index {
		tag := makeTag(chroma.TokenType(i - minType))
		n, ok := known[tag]
		if !ok {
			n = uint8(len(t.opens))
			if int(n) != len(t.opens) {
				panic("html: over 256 classes")
			}
			known[tag] = n
			t.opens = append(t.opens, tag)
		}
		t.index[i] = n
	}
	return t
})

// open gives the tag that opens a token of type typ.
func (t *tags) open(typ int32) string {
	if i := int(typ) + minType; i >= 0 && i < len(t.index) {
		return t.opens[t.index[i]]
	}
	return makeTag(chroma.TokenType(typ))
}

// makeTag gives a type the class chroma's formatter does: its own or its
// nearest parent's.
func makeTag(t chroma.TokenType) string {
	class, ok := chroma.StandardTypes[t]
	for !ok && t != 0 {
		t = t.Parent()
		class, ok = chroma.StandardTypes[t]
	}
	if class == "" {
		return ""
	}
	return `<span class="` + html.EscapeString(class) + `">`
}

// special holds 1 for each byte that text in HTML has escaped, as
// html.EscapeString does, and 2 for the line end.
var special = [256]uint8{'&': 1, '\'': 1, '<': 1, '>': 1, '"': 1, '\n': 2}

func escape(c byte) string {
	switch c {
	case '&':
		return "&amp;"
	case '\'':
		return "&#39;"
	case '<':
		return "&lt;"
	case '>':
		return "&gt;"
	}
	return "&#34;"
}

// write appends spans of src to dst. With lines, a token that goes on past
// a line end is closed there and opened again in the next line.
func write(dst []byte, src string, spans []rt.Span, lines bool) []byte {
	t := table()
	if lines {
		dst = append(dst, preOpen...)
	}
	// Whether a line and a token are open, and the token's type and tag.
	inLine, inToken := !lines, false
	typ, tag := int32(0), ""
	for _, s := range spans {
		if s.Start == s.End {
			continue
		}
		if inToken && s.Type != typ {
			if tag != "" {
				dst = append(dst, spanClose...)
			}
			inToken = false
		}
		if s.Type != typ || !inToken {
			typ, tag = s.Type, t.open(s.Type)
		}
		text := src[s.Start:s.End]
		for text != "" {
			if !inLine {
				dst = append(dst, lineOpen...)
				inLine = true
			}
			if !inToken {
				dst = append(dst, tag...)
				inToken = true
			}
			i, n := 0, uint8(0)
			for i < len(text) {
				if n = special[text[i]]; n != 0 {
					break
				}
				i++
			}
			dst = append(dst, text[:i]...)
			if i == len(text) {
				break
			}
			if n == 1 {
				dst = append(dst, escape(text[i])...)
			} else {
				dst = append(dst, '\n')
			}
			text = text[i+1:]
			if n == 2 {
				// chroma's formatter cuts a token at each line end.
				if tag != "" {
					dst = append(dst, spanClose...)
				}
				inToken = false
				if lines {
					dst = append(dst, lineClose...)
					inLine = false
				}
			}
		}
	}
	if inToken && tag != "" {
		dst = append(dst, spanClose...)
	}
	if lines {
		if inLine {
			dst = append(dst, lineClose...)
		}
		dst = append(dst, preClose...)
	}
	return dst
}
