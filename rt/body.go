package rt

import "github.com/alecthomas/chroma/v3"

// BodyLexer picks the lexer for a token of Generic, eg the body of an HTTP
// message, by the spans of text before it. A nil lexer makes the token Text,
// and ok false leaves it as it is.
type BodyLexer func(reg *chroma.LexerRegistry, text string, before []Span) (lexer chroma.Lexer, ok bool)

// streams reports whether l's tokens are done as its loop gives them. Else
// another lexer works on some of them after all are there.
func (l *Lexer) streams() bool { return l.Delegate == "" && l.Body == nil }

// withBody lexes text from the state first as nest does, and its tokens of
// Generic with the lexers that Body picks.
func (l *Lexer) withBody(r *Run, out []Span, text, first string, nested bool) []Span {
	spans := l.nest(r, nil, text, first, nested)
	for i, s := range spans {
		if s.Type == int32(chroma.Generic) {
			lexer, ok := l.Body(l.registry, text, spans[:i])
			if ok && lexer != nil {
				n := len(out)
				out = callOf(lexer)(r, out, text[s.Start:s.End], false)
				shift(out[n:], int(s.Start))
				continue
			}
			if ok {
				s.Type = int32(chroma.Text)
			}
		}
		out = append(out, s)
	}
	return out
}
