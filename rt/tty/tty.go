// Package tty writes texts in colour for a terminal, straight from the spans
// of reglex's lexers. What it writes is what chroma's terminal formatter gives
// for the same tokens, with neighbours of one type merged.
package tty

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/rt"
)

// A Writer writes texts in one style. It may be used by many goroutines.
type Writer struct {
	formatter chroma.Formatter
	style     *chroma.Style
	index     [minType + maxType]uint8
	list      []escape
}

// escape is what turns a style on, empty where the text stands plain. One of
// at most 32 bytes is in short too.
type escape struct {
	short       [32]byte
	text        string
	size, close int // the lengths of text and of what ends it
}

// Types from -minType to maxType have their escapes in a table.
const (
	minType = 32
	maxType = 10_000
)

const resetText = "\033[0m"

var reset = [8]byte([]byte(resetText + "    "))

// New gives a writer for one of the terminal formatters of chroma's package
// formatters, eg formatters.TTY256, and a style. It asks the formatter for the
// colours of every type, so keep the writer. It gives an error for a formatter
// of another kind.
func New(f chroma.Formatter, style *chroma.Style) (*Writer, error) {
	w := &Writer{formatter: f, style: style}
	types := make([]chroma.TokenType, len(w.index))
	for i := range types {
		types[i] = chroma.TokenType(i - minType)
	}
	texts, err := w.ask(types)
	if err != nil {
		return nil, err
	}
	known := map[string]uint8{}
	for i, text := range texts {
		n, ok := known[text]
		if !ok {
			if len(w.list) > math.MaxUint8 {
				return nil, errors.New("tty: over 256 kinds of token")
			}
			n = uint8(len(w.list))
			known[text] = n
			w.list = append(w.list, makeEscape(text))
		}
		w.index[i] = n
	}
	return w, nil
}

func makeEscape(text string) (e escape) {
	if text != "" {
		copy(e.short[:], text)
		e.text, e.size, e.close = text, len(text), len(resetText)
	}
	return e
}

// ask gives what the formatter writes before a token of each type.
func (w *Writer) ask(types []chroma.TokenType) ([]string, error) {
	var b bytes.Buffer
	err := w.formatter.Format(&b, w.style, func(yield func(chroma.Token) bool) {
		for _, t := range types {
			if !yield(chroma.Token{Type: t, Value: "\x00\n"}) {
				return
			}
		}
	})
	lines := strings.Split(b.String(), "\n")
	if err != nil {
		return nil, err
	}
	if len(lines) != len(types)+1 {
		return nil, errForm
	}
	lines = lines[:len(types)]
	for i, l := range lines {
		before, after, ok := strings.Cut(l, "\x00")
		if !ok || after != "" && after != resetText || (before == "") != (after == "") {
			return nil, errForm
		}
		lines[i] = before
	}
	return lines, nil
}

var errForm = errors.New("tty: not a terminal formatter")

func (w *Writer) of(typ int32) *escape {
	if i := int(typ) + minType; i >= 0 && i < len(w.index) {
		return &w.list[w.index[i]]
	}
	text, err := w.ask([]chroma.TokenType{chroma.TokenType(typ)})
	if err != nil {
		panic(err)
	}
	e := makeEscape(text[0])
	return &e
}

// maxKept is the most spans a list may have room for that is kept for the
// next text.
const maxKept = 1 << 16

var lists = sync.Pool{New: func() any { return new([]rt.Span) }}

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

// slack is the room kept past the text still to copy.
const slack = 128

// AppendSpans is Append for spans that a lexer gave with src.
func (w *Writer) AppendSpans(dst []byte, src string, spans []rt.Span) []byte {
	buf, n := dst[:cap(dst)], len(dst)
	room := func(need int) {
		if len(buf)-n < need+slack {
			buf = slices.Grow(buf[:n], need+slack)
			buf = buf[:cap(buf)]
		}
	}
	room(len(src) + 12*len(spans))
	// The open token has the escape e, and close bytes end it, 0 where
	// nothing does. src has no line end from from up to
	// line, which is one or the end.
	var e *escape
	typ, open, close, from, line := int32(0), false, 0, 0, -1
	for i := 0; i < len(spans); {
		s := spans[i]
		at, end := int(s.Start), int(s.End)
		for i++; i < len(spans) && spans[i].Type == s.Type && int(spans[i].Start) == end; i++ {
			end = int(spans[i].End)
		}
		if at == end {
			continue
		}
		if e == nil || s.Type != typ {
			if len(buf)-n < slack {
				room(0)
			}
			*(*[8]byte)(buf[n:]) = reset
			n += close
			e, typ, open, close = w.of(s.Type), s.Type, false, 0
		}
		for at < end {
			if len(buf)-n < end-at+e.size+slack {
				room(end - at + e.size)
			}
			if !open {
				if e.size <= len(e.short) {
					*(*[32]byte)(buf[n:]) = e.short
					n += e.size
				} else {
					n += copy(buf[n:], e.text)
				}
				open, close = true, e.close
			}
			if at < from || at > line {
				from = at
				if k := strings.IndexByte(src[at:], '\n'); k >= 0 {
					line = at + k
				} else {
					line = len(src)
				}
			}
			k := min(end, line)
			if k-at <= 16 && at+16 <= len(src) {
				*(*[16]byte)(buf[n:]) = [16]byte([]byte(src[at : at+16]))
				n += k - at
			} else {
				n += copy(buf[n:], src[at:k])
			}
			if k == end {
				break
			}
			// chroma ends the style before each line end, and before a
			// carriage return that is part of it.
			if close == 0 {
				buf[n] = '\n'
				n++
			} else {
				tail := "\n"
				if buf[n-1] == '\r' {
					n--
					tail = "\r\n"
				}
				n += copy(buf[n:], resetText)
				n += copy(buf[n:], tail)
				open, close = false, 0
			}
			at = k + 1
		}
	}
	room(0)
	n += copy(buf[n:n+close], resetText)
	return buf[:n]
}
