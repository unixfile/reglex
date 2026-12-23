//go:build c

package main

import (
	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/native"
	"github.com/unixfile/reglex/rt"
)

// With the tag c, every check runs on the lexers written as C, which
// TestWriteC builds in clexers/.
func init() { cSideOf, cTimer = useC, timeC }

// timeC gives native.Lexer's Timer for p's C lexer, with calls going where
// the checks send them.
func timeC(p *pair, byName map[string]*pair, text string) (func() int, func()) {
	c := &cSide{nativeLexer(p.mine.name), byName}
	return c.l.Timer(text, c.find)
}

func useC(p *pair, byName map[string]*pair) {
	l := nativeLexer(p.mine.name)
	states := l.States()
	for s, rules := range states {
		for i, ru := range rules {
			ru.Pattern = p.mine.states[s][i].pattern
		}
	}
	p.nat, p.natStates = &cSide{l, byName}, states
}

func nativeLexer(name string) *native.Lexer {
	l := native.Get(name)
	if l == nil {
		panic("no C lexer for " + name)
	}
	return l
}

// cSide is a C lexer as the checks run it: its calls go where finder
// sends a Go lexer's.
type cSide struct {
	l      *native.Lexer
	byName map[string]*pair
}

func (c *cSide) find(name string) (*native.Lexer, native.Host) {
	q, l := resolve(c.byName, name)
	switch {
	case q != nil:
		return nativeLexer(q.mine.name), nil
	case l != nil:
		return nil, func(text string, nested bool) []chroma.Token { return chromaTokens(l, text, nested) }
	}
	return nil, nil
}

// Lex lexes text from the state first, past any delegate.
func (c *cSide) Lex(r *rt.Run, text, first string, nested bool) []chroma.Token {
	return (&cSide{c.l.At(first), c.byName}).Tokens(r, text, nested)
}

func (c *cSide) Tokens(r *rt.Run, text string, nested bool) []chroma.Token {
	toks, slow, trouble := c.l.Tokens(text, nested, r.Limit, c.find)
	for _, s := range slow {
		pattern := ""
		if q := c.byName[s.Lexer]; q != nil && s.Rule < len(q.mine.states[s.State]) {
			pattern = q.mine.states[s.State][s.Rule].pattern
		}
		r.Slow = append(r.Slow, rt.Slow{Lexer: s.Lexer, State: s.State, Pattern: pattern, Text: s.Text, Pos: s.Pos})
	}
	if trouble != "" {
		panic(rt.Trouble(trouble))
	}
	return toks
}
