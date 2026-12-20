package main

import (
	"fmt"
	"runtime"
	"slices"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/unixfile/reglex/rt"
)

// TestChunks checks that each lexer's samples, cut into 16 chunks at line
// starts, give the tokens or the panic that the whole text gives, and the
// same first half when the caller stops there.
func TestChunks(t *testing.T) {
	pairs, _ := load()
	defer func(min, procs int) {
		rt.ChunkMin = min
		runtime.GOMAXPROCS(procs)
	}(rt.ChunkMin, runtime.GOMAXPROCS(16))
	type job struct {
		file, text string
		l          *rt.Lexer
		want       []chroma.Token
		wantFail   string
	}
	var jobs []job
	rt.ChunkMin = 0
	for _, p := range pairs {
		l := p.vm
		if p.gen != nil {
			l = p.gen
		}
		for _, text := range p.texts {
			j := job{file: p.file, text: text, l: l}
			j.want, j.wantFail = chunkTokens(l, text)
			jobs = append(jobs, j)
		}
	}
	rt.ChunkMin = 1
	for _, j := range jobs {
		got, fail := chunkTokens(j.l, j.text)
		if fail != j.wantFail {
			t.Errorf("%s: chunks panic %q, whole %q", j.file, fail, j.wantFail)
			continue
		}
		if half := len(j.want) / 2; j.wantFail == "" && half > 0 {
			if part := firstTokens(j.l, j.text, half); !slices.Equal(part, j.want[:half]) {
				t.Errorf("%s: chunks stopped after %d tokens differ", j.file, half)
			}
		}
		if !slices.Equal(got, j.want) {
			i := 0
			for i < min(len(got), len(j.want)) && got[i] == j.want[i] {
				i++
			}
			t.Errorf("%s: chunks differ at token %d of %d", j.file, i, len(j.want))
		}
	}
	t.Logf("%d texts", len(jobs))
}

// chunkTokens gives l's tokens of text, or what it panicked with.
func chunkTokens(l *rt.Lexer, text string) (toks []chroma.Token, fail string) {
	defer func() {
		if v := recover(); v != nil {
			fail = fmt.Sprint(v)
		}
	}()
	it, err := l.Tokenise(text)
	if err != nil {
		return nil, err.Error()
	}
	return slices.Collect(it), ""
}

// firstTokens gives the first n of l's tokens of text, stopping the
// iterator there.
func firstTokens(l *rt.Lexer, text string, n int) []chroma.Token {
	it, err := l.Tokenise(text)
	if err != nil {
		return nil
	}
	var out []chroma.Token
	for tok := range it {
		out = append(out, tok)
		if len(out) == n {
			break
		}
	}
	return out
}
