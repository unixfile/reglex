package compact

import (
	"strings"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/rt"
)

// httpBody gives the lexer for the body of an HTTP message by the header
// Content-Type, as httpBodyContentTyper of chroma's http.go does. Where the
// header names no type, ok is false.
func httpBody(reg *chroma.LexerRegistry, text string, headers []rt.Span) (lexer chroma.Lexer, ok bool) {
	kind, isType := "", false
	for _, s := range headers {
		switch value := text[s.Start:s.End]; chroma.TokenType(s.Type) {
		case chroma.Name:
			isType = isType || strings.ToLower(value) == "content-type"
		case chroma.Literal:
			if isType {
				isType, kind = false, strings.TrimSpace(value)
				if i := strings.Index(kind, ";"); i > 0 {
					kind = strings.TrimSpace(kind[:i])
				}
			}
		}
	}
	if kind == "" {
		return nil, false
	}
	lexer = reg.MatchMimeType(kind)
	if i := strings.LastIndex(kind, "+"); lexer == nil && i >= 0 {
		// eg application/problem+json, which is JSON.
		lexer = reg.MatchMimeType(kind[:strings.Index(kind, "/")+1] + kind[i+1:])
	}
	return lexer, true
}
