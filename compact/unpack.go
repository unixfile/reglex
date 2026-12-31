package compact

import (
	"encoding/binary"
	"math"
	"sync"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/rt"
)

// Format is the number of the packed form, which pack.go of reglex writes
// and this file reads. A change of the form takes a new number.
//
// Numbers are varints, and a string or a list has its length first. The
// rules are the format, the index and the sets, each a string, and then two
// deflated blocks for each lexer: its rules, and the patterns that analyse a
// text, empty without any. The index has the config of each lexer and the
// lengths of its blocks.
const Format = 1

// reader reads packed values from the start of rest.
type reader struct{ rest string }

func (r *reader) uint() int {
	v := 0
	for i := 0; ; i++ {
		c := r.rest[i]
		v |= int(c&127) << (7 * i)
		if c < 128 {
			r.rest = r.rest[i+1:]
			return v
		}
	}
}

func (r *reader) int() int {
	u := r.uint()
	return u>>1 ^ -(u & 1)
}

func (r *reader) bool() bool { return r.uint() == 1 }

func (r *reader) float() float32 { return math.Float32frombits(uint32(r.uint())) }

func (r *reader) bytes(n int) string {
	s := r.rest[:n]
	r.rest = r.rest[n:]
	return s
}

func (r *reader) string() string { return r.bytes(r.uint()) }

func (r *reader) strings() []string {
	n := r.uint()
	if n == 0 {
		return nil
	}
	out := make([]string, n)
	for i := range out {
		out[i] = r.string()
	}
	return out
}

func (r *reader) config() *chroma.Config {
	c := &chroma.Config{
		Name: r.string(), Aliases: r.strings(), Filenames: r.strings(), AliasFilenames: r.strings(), MimeTypes: r.strings(),
		CaseInsensitive: r.bool(), DotAll: r.bool(), NotMultiline: r.bool(), EnsureNL: r.bool(),
		Priority: r.float(), Delegate: r.string(),
	}
	if r.bool() {
		c.Analyse = &chroma.AnalyseConfig{First: r.bool()}
		for range r.uint() {
			c.Analyse.Regexes = append(c.Analyse.Regexes, chroma.RegexConfig{Pattern: r.string(), Score: r.float()})
		}
	}
	return c
}

// setList is the character sets that the lexers share, unpacked as they are
// asked for.
type setList struct {
	mu     sync.Mutex
	packed []string
	sets   []*rt.Set
}

func newSetList(packed string) *setList {
	r := reader{packed}
	l := &setList{packed: make([]string, r.uint())}
	l.sets = make([]*rt.Set, len(l.packed))
	for i := range l.packed {
		l.packed[i] = r.string()
	}
	return l
}

func (l *setList) get(i int) *rt.Set {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sets[i] == nil {
		s, r := &rt.Set{}, reader{l.packed[i]}
		for half := range s.ASCII {
			s.ASCII[half] = binary.LittleEndian.Uint64([]byte(r.bytes(8)))
		}
		// The bounds of the ranges rise, so each is packed as its distance
		// from the one before.
		last := rune(0)
		for r.rest != "" {
			last += rune(r.uint())
			s.Ranges = append(s.Ranges, last)
		}
		l.sets[i] = s
	}
	return l.sets[i]
}

// unpack fills the states and the automata of l from its block.
func unpack(l *rt.Lexer, block string, shared *setList) {
	r := &reader{block}
	sets := r.sets(shared)
	progs := make([]*rt.Prog, r.uint())
	for i := range progs {
		progs[i] = r.prog(sets)
	}
	l.States, l.Automata = map[string][]*rt.Rule{}, map[string]*rt.DFA{}
	// A rule that several states share is packed once, and then by its
	// number.
	type packedRule struct {
		*rt.Rule
		prog   *rt.Prog
		follow bool
	}
	var known []packedRule
	for range r.uint() {
		state := r.string()
		rules := make([]*rt.Rule, r.uint())
		code, follow := make([]*rt.Prog, len(rules)), make([]bool, len(rules))
		for i := range rules {
			n := r.uint()
			if n == 0 {
				p := packedRule{prog: progs[r.uint()], follow: r.bool()}
				p.Rule = r.rule(p.prog, sets)
				known = append(known, p)
				n = len(known)
			}
			rules[i], code[i], follow[i] = known[n-1].Rule, known[n-1].prog, known[n-1].follow
		}
		l.States[state], l.Automata[state] = rules, rt.NewLazy(code, follow)
	}
}

// unpackSearches reads the patterns that analyse a text.
func unpackSearches(block string, shared *setList) []*rt.Search {
	r := &reader{block}
	sets := r.sets(shared)
	out := make([]*rt.Search, r.uint())
	for i := range out {
		out[i] = &rt.Search{Prog: r.prog(sets), Regs: r.uint(), First: sets[r.uint()]}
	}
	return out
}

// sets reads the sets of a block, which number 0, none, comes before.
func (r *reader) sets(shared *setList) []*rt.Set {
	sets := make([]*rt.Set, r.uint()+1)
	for i := range sets[1:] {
		sets[i+1] = shared.get(r.uint())
	}
	return sets
}

// prog reads the instructions of a rule. The targets of jumps are packed
// as distances.
func (r *reader) prog(sets []*rt.Set) *rt.Prog {
	code := make([]rt.Inst, r.uint())
	for pc := range code {
		in, head := &code[pc], r.uint()
		in.Op = rt.Op(head & 15)
		in.Back, in.Not, in.Memo, in.Fold = head&16 != 0, head&32 != 0, head&64 != 0, head&128 != 0
		switch in.Op {
		case rt.OpChar:
			in.Set = sets[r.uint()]
		case rt.OpSplit, rt.OpLook, rt.OpCut:
			in.X, in.Y = pc+r.int(), pc+r.int()
			if in.Op != rt.OpSplit {
				break
			}
			// A split has its own use for three of the flags.
			of := in.Not
			in.All, in.Yes, in.Back, in.Not, in.Fold = in.Back, in.Fold, false, false, false
			if of {
				in.Of = make([]int, r.uint())
				for i := range in.Of {
					in.Of[i] = r.uint()
				}
				if r.bool() {
					in.Need = &rt.Need{Group: r.uint(), Pre: r.string(), Post: r.string(), From: r.uint()}
					for i := range in.Need.Stop {
						in.Need.Stop[i] = uint64(uint32(r.uint()))
						in.Need.Stop[i] |= uint64(uint32(r.uint())) << 32
					}
				}
			}
		case rt.OpMoved:
			in.X, in.Y = r.uint(), pc+r.int()
		case rt.OpCap:
			in.X, in.Y = r.uint(), r.uint()
		case rt.OpJmp:
			in.X = pc + r.int()
		case rt.OpSave, rt.OpSame, rt.OpAt:
			in.X = r.uint()
		case rt.OpMatch:
			in.Yes, in.Fold = in.Fold, false
		}
	}
	return &rt.Prog{Code: code}
}

func (r *reader) rule(p *rt.Prog, sets []*rt.Set) *rt.Rule {
	ru := &rt.Rule{Match: p.Match, Regs: r.uint(), Groups: r.uint(), First: sets[r.uint()], One: sets[r.uint()]}
	for range r.uint() {
		ru.Moves = append(ru.Moves, rt.Move{State: r.string(), Pop: r.uint(), Check: r.bool(), Saved: rt.Saved(r.uint())})
	}
	if r.bool() {
		ru.Emit = r.emitter()
	}
	return ru
}

func (r *reader) emitter() *rt.Emitter {
	e := &rt.Emitter{Kind: r.string(), Type: chroma.TokenType(r.int()), Name: r.string(), Lexer: r.uint(), Code: r.uint()}
	for range r.uint() {
		e.Remap = append(e.Remap, [2]chroma.TokenType{chroma.TokenType(r.int()), chroma.TokenType(r.int())})
	}
	for range r.uint() {
		e.Kids = append(e.Kids, r.emitter())
	}
	return e
}
