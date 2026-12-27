package rt

import (
	"sync"
	"sync/atomic"

	"github.com/alecthomas/chroma/v3"
)

// registered holds the lexers that Register was given, by name, and order
// the same ones in the order they came.
var (
	registered = map[string]*Lexer{}
	order      []*Lexer
)

// known is a registry of the registered lexers. The first call that needs
// it after a Register makes it, under making, since a lexer without a config
// gets one then.
var (
	known  atomic.Pointer[chroma.LexerRegistry]
	making sync.Mutex
)

// Register keeps l under its name, as its XML file's config gives it. A
// program registers its lexers before it lexes, eg as it starts.
func Register(name string, l *Lexer) *Lexer {
	registered[name] = l
	order = append(order, l)
	known.Store(nil)
	return l
}

// Registered gives the lexer of that name, or nil.
func Registered(name string) *Lexer { return registered[name] }

// lookup gives the registered lexer that a call names, or nil. chroma's
// registry looks for it, so names, aliases and file names count as they do
// in chroma.
func lookup(name string) *Lexer {
	reg := known.Load()
	if reg == nil {
		reg = makeKnown()
	}
	if e, ok := reg.Get(name).(entry); ok {
		return e.Lexer
	}
	return nil
}

func makeKnown() *chroma.LexerRegistry {
	making.Lock()
	defer making.Unlock()
	if reg := known.Load(); reg != nil {
		return reg
	}
	reg := chroma.NewLexerRegistry()
	for _, l := range order {
		reg.Register(entry{l})
	}
	known.Store(reg)
	return reg
}

// entry is a lexer in known, which must not become the registry of the
// lexer itself.
type entry struct{ *Lexer }

func (e entry) SetRegistry(*chroma.LexerRegistry) chroma.Lexer { return e }
