//go:build c

// Package native runs the lexers reglex writes as C, from Go: the library
// that TestWriteC builds in clexers/ with the runtime in crt/.
package native

/*
#cgo CFLAGS: -I${SRCDIR}/../crt
#cgo LDFLAGS: ${SRCDIR}/../clexers/libreglex.a
#include "reglex.h"
#include <stdlib.h>
#include <string.h>

void rx_go_setup(rx_run *r, void *ctx, int64_t limit);
*/
import "C"

import (
	"math"
	"runtime/cgo"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// Lexer is a lexer of the library.
type Lexer struct {
	p    *C.rx_lexer
	Name string

	once   sync.Once
	states map[string][]*rt.Rule

	mu sync.Mutex
	at map[string]*Lexer
}

// At gives the lexer that starts in state, past any delegate. It panics
// where l has no such state.
func (l *Lexer) At(state string) *Lexer {
	l.mu.Lock()
	defer l.mu.Unlock()
	if q := l.at[state]; q != nil {
		return q
	}
	for i, s := range unsafe.Slice(l.p.states, int(l.p.nstates)) {
		if s.nrules >= 0 && C.GoString(s.name) == state {
			p := (*C.rx_lexer)(C.malloc(C.size_t(unsafe.Sizeof(*l.p))))
			*p = *l.p
			p.root, p.delegate = C.int32_t(i), nil
			if l.at == nil {
				l.at = map[string]*Lexer{}
			}
			l.at[state] = &Lexer{p: p, Name: l.Name}
			return l.at[state]
		}
	}
	panic("no state " + state)
}

var (
	mu     sync.Mutex
	byName map[string]*Lexer
)

// Get gives the lexer of that name, or nil.
func Get(name string) *Lexer {
	mu.Lock()
	defer mu.Unlock()
	if byName == nil {
		byName = map[string]*Lexer{}
		for _, p := range unsafe.Slice((**C.rx_lexer)(unsafe.Pointer(&C.rx_lexers)), int(C.rx_nlexers)) {
			n := C.GoString(p.name)
			byName[n] = &Lexer{p: p, Name: n}
		}
	}
	return byName[name]
}

// Host lexes the text of a call that no lexer of the library takes.
type Host func(text string, nested bool) []chroma.Token

// Finder gives the lexer a call names: one of the library's, or a host's,
// or neither.
type Finder func(name string) (*Lexer, Host)

// Slow is a match that ran out of steps: the rule at index Rule of State.
type Slow struct {
	Lexer, State string
	Rule, Pos    int
	Text         string
}

type call struct {
	find     Finder
	hosts    []Host
	panicked any
}

//export goResolve
func goResolve(name *C.char, ctx unsafe.Pointer, lexer **C.rx_lexer, host *C.int32_t) C.int {
	c := (*(*cgo.Handle)(ctx)).Value().(*call)
	l, h := c.find(strings.ReplaceAll(C.GoString(name), "\xc0\x80", "\x00"))
	switch {
	case l != nil:
		*lexer = l.p
	case h != nil:
		*host = C.int32_t(len(c.hosts))
		c.hosts = append(c.hosts, h)
	default:
		return 0
	}
	return 1
}

//export goHostLex
func goHostLex(host C.int32_t, text *C.int32_t, n C.int32_t, nested C.int, r *C.rx_run, out *C.rx_toks, ctx unsafe.Pointer) (failed C.int) {
	c := (*(*cgo.Handle)(ctx)).Value().(*call)
	defer func() {
		if e := recover(); e != nil {
			c.panicked = e
			failed = 1
		}
	}()
	toks := c.hosts[host](runes(text, n), nested != 0)
	if len(toks) == 0 {
		return 0
	}
	types := make([]C.int32_t, len(toks))
	lens := make([]C.int32_t, len(toks))
	var all []rune
	for i, t := range toks {
		rs := []rune(t.Value)
		types[i], lens[i] = C.int32_t(t.Type), C.int32_t(len(rs))
		all = append(all, rs...)
	}
	if len(all) == 0 {
		all = []rune{0}
	}
	C.rx_add_values(r, out, C.int32_t(len(toks)), &types[0], &lens[0], (*C.int32_t)(unsafe.Pointer(&all[0])))
	return 0
}

func runes(p *C.int32_t, n C.int32_t) string {
	if n == 0 {
		return ""
	}
	return string(unsafe.Slice((*rune)(unsafe.Pointer(p)), int(n)))
}

// Tokens lexes text from the root state, as rt.Lexer's Tokens does, with
// calls to other lexers given by find. limit bounds the steps of a match,
// the default bound when 0. It gives the tokens, the matches that ran out of
// steps, and where chroma would panic, the trouble. A host's panic is
// panicked again.
func (l *Lexer) Tokens(text string, nested bool, limit int, find Finder) ([]chroma.Token, []Slow, string) {
	rs := []rune(text)
	ct := (*C.int32_t)(C.malloc(C.size_t(4 * max(len(rs), 1))))
	defer C.free(unsafe.Pointer(ct))
	if len(rs) > 0 {
		copy(unsafe.Slice((*rune)(unsafe.Pointer(ct)), len(rs)), rs)
	}
	c := &call{find: find}
	h := cgo.NewHandle(c)
	defer h.Delete()
	hp := (*cgo.Handle)(C.malloc(C.size_t(unsafe.Sizeof(h))))
	defer C.free(unsafe.Pointer(hp))
	*hp = h
	lim := int64(limit)
	if limit == math.MaxInt {
		lim = math.MaxInt64
	}
	var r C.rx_run
	C.rx_go_setup(&r, unsafe.Pointer(hp), C.int64_t(lim))
	defer C.rx_run_free(&r)
	rc := C.rx_tokens(&r, l.p, ct, C.int32_t(len(rs)), b2c(nested))
	if c.panicked != nil {
		panic(c.panicked)
	}
	bufs := unsafe.Slice(r.bufs, int(r.nbufs))
	value := func(buf, start, end C.int32_t) string {
		if end <= start {
			return ""
		}
		b := bufs[buf]
		all := unsafe.Slice((*rune)(unsafe.Pointer(b.text)), int(b.n))
		return string(all[start:end])
	}
	var slow []Slow
	for _, s := range unsafe.Slice(r.slow, int(r.nslow)) {
		st := unsafe.Slice(s.lexer.states, int(s.lexer.nstates))
		slow = append(slow, Slow{
			Lexer: C.GoString(s.lexer.name), State: C.GoString(st[s.state].name),
			Rule: int(s.rule), Pos: int(s.pos), Text: value(s.buf, s.start, s.end),
		})
	}
	if rc != 0 {
		return nil, slow, C.GoString(r.trouble)
	}
	toks := make([]chroma.Token, 0, int(r.out.n))
	for _, t := range unsafe.Slice(r.out.t, int(r.out.n)) {
		toks = append(toks, chroma.Token{Type: chroma.TokenType(t._type), Value: value(t.buf, t.start, t.end)})
	}
	return toks, slow, ""
}

// HTML lexes text, which may be bad UTF-8, from the root state and gives
// it as HTML, with calls to other lexers given by find, and where chroma
// would panic, the trouble.
func (l *Lexer) HTML(text string, lines bool, find Finder) (string, string) {
	h := cgo.NewHandle(&call{find: find})
	defer h.Delete()
	hp := (*cgo.Handle)(C.malloc(C.size_t(unsafe.Sizeof(h))))
	defer C.free(unsafe.Pointer(hp))
	*hp = h
	var r C.rx_run
	C.rx_go_setup(&r, unsafe.Pointer(hp), C.int64_t(math.MaxInt64))
	defer C.rx_run_free(&r)
	// The C has the text for the call alone, as the header allows.
	ct := C.CBytes([]byte(text))
	failed := C.rx_tokens_utf8(&r, l.p, (*C.char)(ct), C.size_t(len(text)))
	C.free(ct)
	if failed != 0 {
		return "", C.GoString(r.trouble)
	}
	return htmlOf(&r, lines), ""
}

// HTMLOf gives tokens as HTML, by the C alone.
func HTMLOf(toks []chroma.Token, lines bool) string {
	var r C.rx_run
	defer C.rx_run_free(&r)
	types, lens, text := []C.int32_t{0}, []C.int32_t{0}, []rune{0}
	for _, t := range toks {
		rs := []rune(t.Value)
		types, lens, text = append(types, C.int32_t(t.Type)), append(lens, C.int32_t(len(rs))), append(text, rs...)
	}
	C.rx_add_values(&r, &r.out, C.int32_t(len(toks)), unsafe.SliceData(types[1:]), unsafe.SliceData(lens[1:]), (*C.int32_t)(unsafe.SliceData(text[1:])))
	return htmlOf(&r, lines)
}

func htmlOf(r *C.rx_run, lines bool) string {
	var size C.size_t
	s := C.rx_html(r, b2c(lines), &size)
	defer C.free(unsafe.Pointer(s))
	return C.GoStringN(s, C.int(size))
}

// Timer gives a function that lexes text as Tokens does, with the text
// already in C, and gives the number of tokens without handing them to Go:
// it times the lexing in C alone. free releases the text.
func (l *Lexer) Timer(text string, find Finder) (run func() int, free func()) {
	rs := []rune(text)
	ct := (*C.int32_t)(C.malloc(C.size_t(4 * max(len(rs), 1))))
	if len(rs) > 0 {
		copy(unsafe.Slice((*rune)(unsafe.Pointer(ct)), len(rs)), rs)
	}
	c := &call{find: find}
	h := cgo.NewHandle(c)
	hp := (*cgo.Handle)(C.malloc(C.size_t(unsafe.Sizeof(h))))
	*hp = h
	run = func() int {
		c.hosts = c.hosts[:0]
		var r C.rx_run
		C.rx_go_setup(&r, unsafe.Pointer(hp), C.int64_t(math.MaxInt64))
		defer C.rx_run_free(&r)
		if C.rx_tokens(&r, l.p, ct, C.int32_t(len(rs)), 0) != 0 {
			panic(rt.Trouble(C.GoString(r.trouble)))
		}
		if c.panicked != nil {
			panic(c.panicked)
		}
		return int(r.out.n)
	}
	free = func() {
		h.Delete()
		C.free(unsafe.Pointer(hp))
		C.free(unsafe.Pointer(ct))
	}
	return run, free
}

func b2c(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

// States gives the lexer's rules by state, each matching through the C
// matcher on the text of the rt.M it is given.
func (l *Lexer) States() map[string][]*rt.Rule {
	l.once.Do(func() {
		l.states = map[string][]*rt.Rule{}
		for _, s := range unsafe.Slice(l.p.states, int(l.p.nstates)) {
			if s.nrules < 0 {
				continue
			}
			var rules []*rt.Rule
			if s.nrules > 0 {
				for _, ru := range unsafe.Slice(s.rules, int(s.nrules)) {
					rules = append(rules, rule(ru))
				}
			}
			l.states[C.GoString(s.name)] = rules
		}
	})
	return l.states
}

// decoded is a text as the C matcher takes it, which counts characters
// where rt counts bytes: at holds the byte each character starts at, then
// the length of the text.
type decoded struct {
	from string
	text []rune // one character at least, for its address
	at   []int
}

// lastDecoded holds texts matched last, by where they lie in memory: a
// check matches one text at each of its positions, several at a time.
var lastDecoded [256]atomic.Pointer[decoded]

func decodedOf(text string) *decoded {
	p := unsafe.StringData(text)
	last := &lastDecoded[uintptr(unsafe.Pointer(p))>>4%256]
	if d := last.Load(); d != nil && len(d.from) == len(text) && unsafe.StringData(d.from) == p {
		return d
	}
	d := &decoded{from: text}
	for b, r := range text {
		d.text = append(d.text, r)
		d.at = append(d.at, b)
	}
	d.at = append(d.at, len(text))
	if len(d.text) == 0 {
		d.text = []rune{0}
	}
	last.Store(d)
	return d
}

func rule(ru *C.rx_rule) *rt.Rule {
	n := int(ru.regs)
	return &rt.Rule{
		Regs:   n,
		Groups: int(ru.groups),
		Match: func(m *rt.M, pos int) bool {
			regs := make([]C.int32_t, max(n, 1))
			var slow C.int
			lim := int64(m.Limit)
			d := decodedOf(m.Text)
			start, _ := slices.BinarySearch(d.at, pos)
			ok := C.rx_match(ru, (*C.int32_t)(unsafe.Pointer(&d.text[0])), C.int32_t(len(d.at)-1), C.int32_t(start), C.int64_t(lim), &regs[0], &slow) != 0
			for i := range n {
				if m.Regs[i] = int(regs[i]); regs[i] >= 0 {
					m.Regs[i] = d.at[regs[i]]
				}
			}
			if slow != 0 {
				m.SetSlow()
			}
			return ok
		},
	}
}
