package rt

import (
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v3"
)

// Span is a token without a string: its type, a chroma.TokenType, and
// where its text starts and ends in the source, in bytes. It is half as
// large as a token and holds no pointer, so Go's garbage collector does
// not read a list of them.
type Span struct {
	Type       int32
	Start, End int32
}

// TokenType gives the type of s as chroma's, eg to look up its colour in a
// chroma.Style.
func (s Span) TokenType() chroma.TokenType { return chroma.TokenType(s.Type) }

func span(typ chroma.TokenType, start, end int) Span {
	return Span{int32(typ), int32(start), int32(end)}
}

// MaxText is the length in bytes from which a text is too long to lex.
const MaxText = 1 << 30

// madeAt is where the positions of the texts start that lexers made and
// the source does not hold.
const madeAt = MaxText

// tooLong is the Trouble of a text of MaxText bytes or more.
const tooLong = Trouble("text too long")

// made holds the texts that lexers made: a newline added to a text that
// lacks one, and a token of a lexer that is not reglex's and gives a text
// it was not given.
type made struct {
	mu    sync.Mutex
	texts []string
	at    []int // where each starts
	n     int
}

// make keeps text and gives the position it starts at.
func (r *Run) make(text string) int {
	if r.made == nil {
		r.made = &made{}
	}
	d := r.made
	d.mu.Lock()
	defer d.mu.Unlock()
	at := madeAt + d.n
	if d.n+len(text) >= math.MaxInt32-madeAt {
		panic(tooLong)
	}
	d.texts, d.at, d.n = append(d.texts, text), append(d.at, at), d.n+len(text)
	return at
}

// text gives the text of s, whose positions are in src or in a text made.
func (r *Run) text(src string, s Span) string {
	if s.Start < madeAt {
		return src[s.Start:s.End]
	}
	return r.madeText(int(s.Start), int(s.End))
}

func (r *Run) madeText(start, end int) string {
	d := r.made
	d.mu.Lock()
	defer d.mu.Unlock()
	i := len(d.at) - 1
	for d.at[i] > start {
		i--
	}
	return d.texts[i][start-d.at[i] : end-d.at[i]]
}

// tokens appends chroma's token of each span to out.
func (r *Run) tokens(out []chroma.Token, src string, spans []Span) []chroma.Token {
	n := len(out)
	out = slices.Grow(out, len(spans))[:n+len(spans)]
	to := out[n:]
	for i, s := range spans[:len(to)] {
		to[i] = chroma.Token{Type: chroma.TokenType(s.Type), Value: r.text(src, s)}
	}
	return out
}

// shift moves spans, whose positions are in a text that starts at base of
// another, to positions in that one.
func shift(spans []Span, base int) {
	for i := range spans {
		if s := &spans[i]; s.Start < madeAt {
			s.Start += int32(base)
			s.End += int32(base)
		}
	}
}

// place appends the spans of toks, which a lexer that is not reglex's gave
// for text. They lie in text in their order, though it may leave out some
// of it; a token that is not there is a text made.
func (r *Run) place(out []Span, toks []chroma.Token, text string) []Span {
	at := 0
	for _, t := range toks {
		if i := strings.Index(text[at:], t.Value); i >= 0 {
			at += i
			out = append(out, span(t.Type, at, at+len(t.Value)))
			at += len(t.Value)
			continue
		}
		p := r.make(t.Value)
		out = append(out, span(t.Type, p, p+len(t.Value)))
	}
	return out
}

// Spans lexes text as Tokenise does and gives a span for each token, with
// src, the text the spans lie in. Take the text of a span from src and not
// from text: src is text with its line ends as \n and each byte of bad UTF-8
// as U+FFFD, and text itself where that changes nothing. A text that a lexer
// made follows it, eg the newline that some lexers add to a text without
// one. The token of span s is
// chroma.Token{Type: s.TokenType(), Value: src[s.Start:s.End]}.
// It gives an error where chroma panics and on a text of MaxText bytes or
// more.
func (l *Lexer) Spans(text string) (src string, spans []Span, err error) {
	return l.SpansAppend(nil, text)
}

// SpansAppend does what Spans does and appends the spans to out, so a
// caller that lexes many texts can use one list again, as out[:0]. The
// spans already in out are left as they are. With an error it gives text and
// out, and what lies past the end of out is not defined.
func (l *Lexer) SpansAppend(out []Span, text string) (src string, spans []Span, err error) {
	defer func() {
		switch e := recover().(type) {
		case nil:
		case Trouble:
			src, spans, err = text, out, e
		case failed:
			src, spans, err = text, out, e.error
		default:
			panic(e)
		}
	}()
	r := newRun()
	n := len(out)
	src = ensureLF(text)
	if l.streams() {
		var end int
		src, end = l.source(src, false)
		spans = l.run(r, slices.Grow(out, len(src)/8+16), src, end, "root", false, nil)
	} else {
		src, _ = l.source(src, true)
		spans = l.all(r, out, src, false)
	}
	if r.made != nil {
		for i := n; i < len(spans); i++ {
			if s := &spans[i]; s.Start >= madeAt {
				s.Start += int32(len(src) - madeAt)
				s.End += int32(len(src) - madeAt)
			}
		}
		src += strings.Join(r.made.texts, "")
	}
	r.done()
	return src, spans, nil
}
