package main

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/compact"
)

// packed is a list of bytes with values appended.
type packed []byte

func (b *packed) uint(v int) { *b = binary.AppendUvarint(*b, uint64(v)) }
func (b *packed) int(v int)  { *b = binary.AppendVarint(*b, int64(v)) }

func (b *packed) bool(v bool) {
	if v {
		b.uint(1)
	} else {
		b.uint(0)
	}
}

func (b *packed) float(v float32) { b.uint(int(math.Float32bits(v))) }

func (b *packed) string(s string) {
	b.uint(len(s))
	*b = append(*b, s...)
}

func (b *packed) strings(l []string) {
	b.uint(len(l))
	for _, s := range l {
		b.string(s)
	}
}

func (b *packed) config(c *chroma.Config) {
	b.string(c.Name)
	for _, l := range [][]string{c.Aliases, c.Filenames, c.AliasFilenames, c.MimeTypes} {
		b.strings(l)
	}
	for _, v := range []bool{c.CaseInsensitive, c.DotAll, c.NotMultiline, c.EnsureNL} {
		b.bool(v)
	}
	b.float(c.Priority)
	b.string(c.Delegate)
	b.bool(c.Analyse != nil)
	if c.Analyse != nil {
		b.bool(c.Analyse.First)
		b.uint(len(c.Analyse.Regexes))
		for _, r := range c.Analyse.Regexes {
			b.string(r.Pattern)
			b.float(r.Score)
		}
	}
}

// readConfigOf reads the whole config of an XML file, which holds more than
// the other targets need.
func readConfigOf(xmlFile []byte) (*chroma.Config, error) {
	var file struct {
		Config chroma.Config `xml:"config"`
	}
	err := xml.Unmarshal(xmlFile, &file)
	return &file.Config, err
}

// packedLexer is a lexer in the packed form that the package compact reads,
// but for the numbers of its sets among those of all lexers. unpack.go of
// compact describes the form.
type packedLexer struct {
	conf     *chroma.Config
	rules    packedBlock
	patterns packedBlock // of conf.Analyse
}

// packedBlock is a list of sets and what refers to them, by their places in
// the list from 1 on. 0 is no set.
type packedBlock struct {
	sets    []*runeSet
	numbers map[string]int // by key
	body    packed
}

// packLexers puts lexers together, with one list of the sets they share.
func packLexers(lexers []*packedLexer) []byte {
	var index, sets, blocks packed
	numbers := map[string]int{}
	add := func(b *packedBlock) {
		if len(b.body) == 0 {
			index.uint(0)
			return
		}
		var block packed
		block.uint(len(b.sets))
		for _, s := range b.sets {
			k := s.key()
			n, ok := numbers[k]
			if !ok {
				n = len(numbers)
				numbers[k] = n
				sets.set(s)
			}
			block.uint(n)
		}
		deflated := deflate(append(block, b.body...))
		index.uint(len(deflated))
		blocks = append(blocks, deflated...)
	}
	for _, l := range lexers {
		index.config(l.conf)
		add(&l.rules)
		add(&l.patterns)
	}
	var count, out packed
	count.uint(len(numbers))
	out.uint(compact.Format)
	out.string(string(index))
	out.string(string(append(count, sets...)))
	return append(out, blocks...)
}

func deflate(b []byte) []byte {
	var out bytes.Buffer
	w, err := flate.NewWriter(&out, flate.BestCompression)
	if err != nil {
		panic(err) // the level is one that flate has
	}
	w.Write(b) // a buffer takes every write
	w.Close()
	return out.Bytes()
}

// set appends s, the bounds of its ranges as distances.
func (b *packed) set(s *runeSet) {
	var one packed
	for _, half := range s.ascii {
		one = binary.LittleEndian.AppendUint64(one, half)
	}
	last := rune(0)
	for _, r := range s.ranges {
		one.uint(int(r - last))
		last = r
	}
	b.string(string(one))
}

// rulePacker packs the rules of one lexer.
type rulePacker struct {
	packedBlock
	progs map[string]int // the numbers of the instructions of rules
	code  packed         // the instructions of progs
	rules map[*rule]int
}

// packLexer packs l, whose XML file has the config conf.
func packLexer(l *lexer, conf *chroma.Config) (*packedLexer, error) {
	patterns, err := packPatterns(conf)
	if err != nil {
		return nil, err
	}
	p := &rulePacker{progs: map[string]int{}, rules: map[*rule]int{}}
	var states packed
	states.uint(len(l.states))
	for _, name := range slices.Sorted(maps.Keys(l.states)) {
		states.string(name)
		states.uint(len(l.states[name]))
		for _, ru := range l.states[name] {
			// A rule that an earlier state has too is its number.
			if n, ok := p.rules[ru]; ok {
				states.uint(n)
				continue
			}
			p.rules[ru] = len(p.rules) + 1
			states.uint(0)
			if err := p.rule(&states, ru); err != nil {
				return nil, err
			}
		}
	}
	p.body.uint(len(p.progs))
	p.body = slices.Concat(p.body, p.code, states)
	return &packedLexer{conf, p.packedBlock, patterns}, nil
}

// packPatterns packs the patterns by which conf analyses a text.
func packPatterns(conf *chroma.Config) (packedBlock, error) {
	var b packedBlock
	if conf.Analyse == nil {
		return b, nil
	}
	b.body.uint(len(conf.Analyse.Regexes))
	for _, r := range conf.Analyse.Regexes {
		pattern := r.Pattern
		if conf.CaseInsensitive {
			pattern = "(?i)" + pattern
		}
		p, err := compile(pattern, false)
		if err != nil {
			return b, fmt.Errorf("analyse %q: %w", r.Pattern, err)
		}
		code, err := b.prog(p)
		if err != nil {
			return b, err
		}
		b.body = append(b.body, code...)
		b.body.uint(p.regs)
		b.body.uint(b.set(first(p, 0)))
	}
	return b, nil
}

// set gives the number of s in the block, or 0 for nil.
func (b *packedBlock) set(s *runeSet) int {
	if s == nil {
		return 0
	}
	k := s.key()
	if b.numbers[k] == 0 {
		if b.numbers == nil {
			b.numbers = map[string]int{}
		}
		b.sets = append(b.sets, s)
		b.numbers[k] = len(b.sets)
	}
	return b.numbers[k]
}

func (p *rulePacker) rule(out *packed, ru *rule) error {
	code, err := p.prog(ru.prog)
	if err != nil {
		return err
	}
	n, ok := p.progs[string(code)]
	if !ok {
		n = len(p.progs)
		p.progs[string(code)] = n
		p.code = append(p.code, code...)
	}
	out.uint(n)
	out.bool(followable(ru))
	out.uint(ru.prog.regs)
	out.uint(ru.prog.groups)
	out.uint(p.set(first(ru.prog, 0)))
	out.uint(p.set(oneChar(ru.prog)))
	out.uint(len(ru.moves))
	for _, mv := range ru.moves {
		out.string(mv.state)
		out.uint(mv.pop)
		out.bool(mv.check)
		out.uint(int(mv.saved))
	}
	out.bool(ru.emit != nil)
	if ru.emit != nil {
		out.emitter(ru.emit)
	}
	return nil
}

func (b *packedBlock) prog(p *prog) (packed, error) {
	var out packed
	out.uint(len(p.code))
	for pc := range p.code {
		in := &p.code[pc]
		head := int(in.op)
		// A split uses the flags that it has no other use for.
		for i, flag := range []bool{in.back || in.all, in.not || len(in.of) > 0, in.memo, in.fold || in.yes} {
			if flag {
				head |= 16 << i
			}
		}
		out.uint(head)
		switch in.op {
		case opChar:
			out.uint(b.set(in.class.runes()))
		case opSplit, opLook, opCut:
			out.int(in.x - pc)
			out.int(in.y - pc)
			if in.op == opSplit && len(in.of) > 0 {
				out.uint(len(in.of))
				for _, g := range in.of {
					out.uint(g)
				}
				out.bool(in.need != nil)
				if in.need != nil {
					out.uint(in.need.Group)
					out.string(in.need.Pre)
					out.string(in.need.Post)
					out.uint(in.need.From)
					for _, w := range in.need.Stop {
						out.uint(int(uint32(w)))
						out.uint(int(uint32(w >> 32)))
					}
				}
			}
		case opMoved:
			out.uint(in.x)
			out.int(in.y - pc)
		case opCap:
			out.uint(in.x)
			out.uint(in.y)
		case opJmp:
			out.int(in.x - pc)
		case opSave, opSame, opAt:
			out.uint(in.x)
		case opMatch:
		default:
			return nil, fmt.Errorf("no packed form of instruction %d", in.op)
		}
	}
	return out, nil
}

func (b *packed) emitter(e *emitter) {
	b.string(e.kind)
	b.int(int(e.typ))
	b.string(e.name)
	b.uint(e.lexer)
	b.uint(e.code)
	b.uint(len(e.remap))
	for _, m := range e.remap {
		b.int(int(m[0]))
		b.int(int(m[1]))
	}
	b.uint(len(e.kids))
	for _, k := range e.kids {
		b.emitter(k)
	}
}
