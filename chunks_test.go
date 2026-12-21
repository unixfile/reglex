package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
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

// TestChunksLarge checks that each bench file, repeated four times and
// cut into 8 chunks, gives the tokens the whole text gives. C++'s stack
// grows with each block there, past the states a mark keeps.
func TestChunksLarge(t *testing.T) {
	pairs, _ := load()
	defer func(min, procs int) {
		rt.ChunkMin = min
		runtime.GOMAXPROCS(procs)
	}(rt.ChunkMin, runtime.GOMAXPROCS(8))
	dir := "testdata/bench"
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		l := lexers.Match(f.Name())
		if f.IsDir() || l == nil {
			continue
		}
		i := slices.IndexFunc(pairs, func(p *pair) bool { return p.mine.name == l.Config().Name })
		if i < 0 {
			continue
		}
		lx := pairs[i].vm
		if pairs[i].gen != nil {
			lx = pairs[i].gen
		}
		src, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Repeat(string(src), 4)
		rt.ChunkMin = 0
		want, wantFail := chunkTokens(lx, text)
		rt.ChunkMin = 1
		got, fail := chunkTokens(lx, text)
		if fail != wantFail {
			t.Errorf("%s: chunks panic %q, whole %q", f.Name(), fail, wantFail)
			continue
		}
		if !slices.Equal(got, want) {
			n := 0
			for n < min(len(got), len(want)) && got[n] == want[n] {
				n++
			}
			t.Errorf("%s: chunks differ at token %d of %d", f.Name(), n, len(want))
		}
	}
}

// TestChunksUnknownState checks that a push of an unknown state at a line
// start, while the loop counts the states it stands in, panics as the
// whole text does.
func TestChunksUnknownState(t *testing.T) {
	const x = `<lexer><config><name>T</name></config><rules>
<state name="root">
<rule pattern="x\n"><token type="Text"/><push state="other"/></rule>
<rule pattern="[^\n]*\n"><token type="Text"/></rule>
</state>
<state name="other">
<rule pattern="\n"><token type="Text"/></rule>
</state>
</rules></lexer>`
	l, err := readLexer(strings.NewReader(x), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func(min, procs int) {
		rt.ChunkMin = min
		runtime.GOMAXPROCS(procs)
	}(rt.ChunkMin, runtime.GOMAXPROCS(4))
	text := "a\nx\n" + strings.Repeat("a\n", 64)
	lx := l.runtime(vm)
	// reglex refuses an unknown state when it reads the rules, so the
	// test names one after.
	lx.States["root"][0].Moves[0].State = "nowhere"
	rt.ChunkMin = 0
	_, want := chunkTokens(lx, text)
	rt.ChunkMin = 1
	_, got := chunkTokens(lx, text)
	if want == "" || got != want {
		t.Errorf("chunks panic %q, whole %q", got, want)
	}
}

// TestChunksSwitch checks chunks of a text whose lines switch the state on
// top without changing the stack's depth: a chunk that starts in the wrong
// state and switches must not be taken where the loop stands in the state
// the chunk left.
func TestChunksSwitch(t *testing.T) {
	const x = `<lexer><config><name>T</name></config><rules>
<state name="root">
<rule pattern="A"><token type="Keyword"/><push state="a"/></rule>
<rule pattern="[^\n]"><token type="Text"/></rule>
<rule pattern="\n"><token type="Text"/></rule>
</state>
<state name="a">
<rule pattern="S"><token type="Keyword"/><pop depth="1"/><push state="b"/></rule>
<rule pattern="\."><token type="Name"/></rule>
<rule pattern="\n"><token type="Text"/></rule>
</state>
<state name="b">
<rule pattern="S"><token type="Keyword"/><pop depth="1"/><push state="a"/></rule>
<rule pattern="\."><token type="NameClass"/></rule>
<rule pattern="\n"><token type="Text"/></rule>
</state>
</rules></lexer>`
	l, err := readLexer(strings.NewReader(x), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func(min, procs int) {
		rt.ChunkMin = min
		runtime.GOMAXPROCS(procs)
	}(rt.ChunkMin, runtime.GOMAXPROCS(8))
	lx := l.runtime(vm)
	for n := 1; n <= 8; n++ {
		text := "A\n" + strings.Repeat(".\n", 200) + strings.Repeat("S\n"+strings.Repeat(".\n", n), 200)
		rt.ChunkMin = 0
		want, _ := chunkTokens(lx, text)
		rt.ChunkMin = 1
		got, _ := chunkTokens(lx, text)
		if !slices.Equal(got, want) {
			t.Errorf("%d lines between switches: chunks differ from the whole text", n)
		}
	}
}
