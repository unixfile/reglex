package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v3"

	"github.com/unixfile/reglex/rt"
)

// counters reads the CPU's counters over all threads of the process, when
// the system lets it.
type counters interface {
	// read gives the cycles and the mispredicted branches so far.
	read() (cycles, misses uint64)
	close()
}

// openCounters is set where the build can read the CPU's counters.
var openCounters func() (counters, error)

// BenchmarkCorpus times chroma, with the tag gen the generated Go, its
// spans and its spans in a list used again, and
// with the tag c the C lexers, on different files of real projects, which
// testdata/corpus/fetch.sh fetches into the directory REGLEX_CORPUS
// names. A round lexes each file of a language once, from a source to its
// tokens, at least REGLEX_CORPUS_BYTES of them, by default 1,000,000, or
// all there are. So many different files pass between two readings of one
// that the CPU's branch predictor has forgotten it, which it does not on
// one small file lexed over and over.
//
// It fails where the files are not those of testdata/corpus/SUMS.
//
// It gives the nanoseconds and the CPU's cycles per byte and the branches
// it mispredicted per 1,000 bytes. The last two need Linux and a
// kernel.perf_event_paranoid of at most 2; on a CPU with cores of two
// kinds they count on the performance cores alone, so pin it to those.
// The C lexers are timed in C alone, from code points in C to tokens in C.
func BenchmarkCorpus(b *testing.B) {
	dir := os.Getenv("REGLEX_CORPUS")
	if dir == "" {
		b.Skip("REGLEX_CORPUS names no directory")
	}
	least := envCount(b, "REGLEX_CORPUS_BYTES", 1_000_000)
	pairs, _ := load()
	byName := map[string]*pair{}
	for _, p := range pairs {
		byName[p.mine.name] = p
	}
	files, _ := corpusFiles(b, dir, pairs)
	for _, p := range pairs {
		texts, size := corpusBytes(b, dir, files[p], least)
		if len(texts) == 0 {
			checkCorpusSum(b, fmt.Sprintf("bytes=%d", least), p.file, texts)
			continue
		}
		b.Run("lang="+p.mine.name, func(b *testing.B) {
			checkCorpusSum(b, fmt.Sprintf("bytes=%d", least), p.file, texts)
			if b.Failed() {
				return
			}
			benchCorpus(b, p, byName, texts, size)
		})
	}
}

func benchCorpus(b *testing.B, p *pair, byName map[string]*pair, texts []sample, size int) {
	type side struct {
		name string
		run  func(b *testing.B, i int)
	}
	lexer := func(name string, l chroma.Lexer) side {
		tokens(b, l, "x\n")
		return side{name, func(b *testing.B, i int) { tokens(b, l, texts[i].text) }}
	}
	sides := []side{lexer("chroma", p.ref)}
	var used []rt.Span
	if p.gen != nil {
		sides = append(sides, lexer("gen", p.gen),
			side{"spans", func(_ *testing.B, i int) { p.gen.Spans(texts[i].text) }},
			side{"append", func(_ *testing.B, i int) { _, used, _ = p.gen.SpansAppend(used[:0], texts[i].text) }})
	}
	if p.gen != nil {
		l := compactRegistry().Get(p.mine.name).(*rt.Lexer)
		sides = append(sides, lexer("compact", l),
			side{"compactappend", func(_ *testing.B, i int) { _, used, _ = l.SpansAppend(used[:0], texts[i].text) }})
	}
	if p.nat != nil {
		var runs []func() int
		for _, t := range texts {
			run, free := cTimer(p, byName, t.text)
			defer free()
			runs = append(runs, run)
		}
		sides = append(sides, side{"c", func(_ *testing.B, i int) { runs[i]() }})
	}
	for _, s := range sides {
		b.Run("lexer="+s.name, func(b *testing.B) {
			var c counters
			if openCounters != nil {
				var err error
				if c, err = openCounters(); err != nil {
					b.Logf("no counters: %v", err)
				} else {
					defer c.close()
				}
			}
			var cycles, misses uint64
			rounds := 0
			for b.Loop() {
				if c != nil && rounds == 0 {
					cycles, misses = c.read()
				}
				for i := range texts {
					s.run(b, i)
				}
				rounds++
			}
			spent := b.Elapsed()
			bytes := float64(rounds) * float64(size)
			if c != nil {
				c2, m2 := c.read()
				b.ReportMetric(float64(c2-cycles)/bytes, "cycles/B")
				b.ReportMetric(1000*float64(m2-misses)/bytes, "misses/kB")
			}
			b.ReportMetric(float64(spent)/float64(time.Nanosecond)/bytes, "ns/B")
			b.ReportMetric(float64(size), "bytes")
			b.ReportMetric(float64(len(texts)), "files")
			b.ReportMetric(0, "ns/op")
		})
	}
}
