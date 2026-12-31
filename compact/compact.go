// Package compact gives chroma's lexers from rules that reglex has packed.
//
// A program does not import it by itself: reglex writes a package lexers
// with the packed rules of the languages asked for, and that package opens
// them here. Each lexer unpacks its rules at its first use and builds its
// automata as texts visit their states.
package compact

import (
	"compress/flate"
	"io"
	"strings"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/rt"
)

// Open gives a registry of the lexers in rules, which reglex packed, and
// then of more. Each lexer of rules is a *rt.Lexer. Open panics on rules
// that another version of reglex packed in another form.
func Open(rules string, more ...chroma.Lexer) *chroma.LexerRegistry {
	r := &reader{rules}
	if r.uint() != Format {
		panic("compact: the rules are of another version of reglex than this package")
	}
	index, sets, reg := reader{r.string()}, newSetList(r.string()), chroma.NewLexerRegistry()
	for index.rest != "" {
		conf := index.config()
		packed, patterns := r.bytes(index.uint()), r.bytes(index.uint())
		l := &rt.Lexer{
			Name: conf.Name, Delegate: conf.Delegate, EnsureNL: conf.EnsureNL, Conf: conf,
			Load: func(l *rt.Lexer) { unpack(l, inflate(packed), sets) },
		}
		if conf.Name == "HTTP" {
			l.Body = httpBody
		}
		if f := analyser(conf, patterns, sets); f != nil {
			l.SetAnalyser(f)
		}
		reg.Register(l)
	}
	for _, l := range more {
		reg.Register(l)
	}
	return reg
}

func inflate(packed string) string {
	var b strings.Builder
	if _, err := io.Copy(&b, flate.NewReader(strings.NewReader(packed))); err != nil {
		panic("compact: the rules are damaged: " + err.Error())
	}
	return b.String()
}
