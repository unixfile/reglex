# Lexers as Go

`reglex go OUT NAME...` writes each lexer as a Go package, `OUT/NAME/lexer.go`, where `NAME` is made a plain name, eg `c_` for `c#`. The package has the name of its directory, except that Go's is `golexer`, since `go` is a keyword. Its variable `Lexer` is an `rt.Lexer`, eg `json.Lexer`. The package also registers it under the lexer's name, and `rt.Registered("JSON")` gives it back. `rt` is this module's runtime package: chroma's loop of states, its delegation and emitters, and the state a matcher works in. `rt.Version()` gives its version, as Go recorded it in the program. An `rt.Lexer` is a `chroma.Lexer`, so it takes chroma's options, styles and formatters. `LICENSE.reglex` in `OUT` holds the licenses of reglex, chroma and Pygments: pass it on with the code.

This makes a module with a program that colours JSON from stdin:

```sh
mkdir hl && cd hl
go mod init example.com/hl
reglex go lexers json

cat >main.go <<'EOF'
package main

import (
	"io"
	"os"

	"github.com/alecthomas/chroma/v3/formatters"
	"github.com/alecthomas/chroma/v3/styles"

	"example.com/hl/lexers/json"
)

func main() {
	text, err := io.ReadAll(os.Stdin)
	if err != nil {
		panic(err)
	}
	tokens, err := json.Lexer.Tokenise(string(text))
	if err != nil {
		panic(err)
	}
	formatters.Get("terminal256").Format(os.Stdout, styles.Get("monokai"), tokens)
}
EOF

go mod tidy
echo '{"a": 1}' | go run .
```

## Calling

`Tokenise` gives chroma's tokens one after another, as chroma's own lexers do. `l.Tokens(&rt.Run{}, text, false)` gives them as one list.

A chroma token holds its text as a string, so the garbage collector follows a pointer for every token of a list. `Spans` gives the same tokens without strings:

```go
src, spans := l.Spans(text)
for _, s := range spans {
	use(chroma.TokenType(s.Type), src[s.Start:s.End])
}
```

A span is three 32-bit numbers: the type, and where the token starts and ends in `src`, in bytes. `src` is the text as the lexer reads it, with `\n` as its line ends and U+FFFD for each byte of bad UTF-8. A text that a lexer made follows it, eg the newline some lexers add to a text without one. `Spans` panics where chroma does, apart from [the departures](departures.md), and on a text of 1 GiB or more, for which `Tokenise` gives an error.

`Spans` makes a new list for each text. A program that lexes many texts can use one list again with `SpansAppend`, which appends to the list it is given:

```go
var spans []rt.Span
for _, text := range texts {
	var src string
	src, spans = l.SpansAppend(spans[:0], text)
	use(src, spans)
}
```

The spans of a text are overwritten by those of the next. To keep several texts in one list, leave out `[:0]`: what is in the list stays as it is.

The lexers keep their working memory from one text for the next, also between goroutines, and the garbage collector frees it when it is not used. With one list used again, most texts then need no new memory.

## HTML

The package `rt/html` writes a text as highlighted HTML, straight from the spans, into a buffer that the program can use again:

```go
import "github.com/unixfile/reglex/rt/html"

page = html.Append(page[:0], l, text)
```

The HTML is that of chroma's formatter with `WithClasses(true)`, byte for byte, with neighbouring tokens of one type merged: a `pre` with the class `chroma`, an element for each line and one for each token. The style sheets of [themes.md](themes.md) fit it. `AppendInline` leaves out the `pre` and the elements of the lines, as chroma does with `PreventSurroundingPre(true)`. `AppendSpans` and `AppendSpansInline` do the same for spans that the program already has.

`html.New` gives a writer for any other form that chroma's formatter has, eg with the colours in the elements themselves. It learns the form from the formatter once, so keep the writer. Many goroutines may use one:

```go
import (
	chromahtml "github.com/alecthomas/chroma/v3/formatters/html"
	"github.com/alecthomas/chroma/v3/styles"
)

w, err := html.New(chromahtml.New(), styles.Get("monokai"))
page = w.Append(page[:0], l, text)
```

All lines must be written alike. For line numbers, highlighted lines or prompts, give the tokens of `Tokenise` to chroma's formatter.

## Terminal

The package `rt/tty` does the same for chroma's formatters `terminal`, `terminal16`, `terminal256` and `terminal16m`:

```go
import (
	"github.com/alecthomas/chroma/v3/formatters"
	"github.com/unixfile/reglex/rt/tty"
)

w, err := tty.New(formatters.TTY256, styles.Get("monokai"))
out = w.Append(out[:0], l, text)
```

## More than one lexer

Each lexer has a package of its own, since the generated files share names such as `_r0`. Some lexers call others, eg HTML those of CSS and JavaScript, and Go that of Go Template for a raw string. `reglex go` writes the lexers called by a fixed name too, but Go does not import them by itself. Import them beside the one you use:

```go
import (
	_ "example.com/hl/lexers/css"
	"example.com/hl/lexers/html"
	_ "example.com/hl/lexers/javascript"
)
```

A lexer finds those it calls among the lexers imported, by the names, aliases and file names that chroma's registry goes by. A name that comes from the text, eg of a code block in Markdown, is looked up the same way, so import the languages such texts need. The text for a lexer that is not imported comes out plain: as `Text`, or as `LiteralString` for a raw string of Go.

### chroma's lexers for the rest

A program can let chroma's own lexers take the calls to languages it has no generated lexer for, eg HTTP, which reglex lacks. This does it for one lexer. Do the same for each generated lexer that calls others:

```go
l := html.Lexer
l.SetRegistry(lexers.GlobalLexerRegistry)
l.FindLexer = func(name string) *rt.Lexer {
	c := lexers.GlobalLexerRegistry.Get(name)
	if c == nil {
		return nil
	}
	return rt.Registered(c.Config().Name)
}
```

`lexers` is chroma's package, and it brings all of chroma's lexers into the program. With a registry, `FindLexer` or `Find` set, a lexer no longer looks among those imported by itself, and a call by a fixed name that finds nothing panics with "no such lexer", as in chroma.

The lexers work in spans inside. `Tokenise` and `Tokens` make chroma's tokens from them. A lexer that calls another asks `FindLexer` for it, where that is set, before `Find`, whose lexers give tokens. `TestSpans` checks the spans against `Tokens` on every sample.

## The code

Each rule becomes a Go function that does what the instructions do, in the same order, so it gives the same groups and tries its ways in the same order. Every instruction a run can come to becomes a few lines with a label, and a `split` pushes its second branch and goes to its first. The body of each `look` and `cut` is a function of its own.

Three things make the code shorter or faster without changing what it matches:

- A run of character tests is one test, eg `m.Lit(pos, "false")`.
- A `split` becomes an `if` on the next character. For each branch reglex works out which characters the branch can take first. A branch that cannot take the next character is not tried, since it would fail at that character. A rule whose first character cannot be the next one is skipped before it starts.
- Each character class is a set of exact ranges. reglex finds them by asking regexp2 about every character, since regexp2 mixes ranges with Unicode categories.

Each state also gets an automaton, described in [design.md](design.md), written as tables of numbers. An automaton of at most 6,000 states is also written as one Go function, with a label for each state that reads on and a `switch` on the class of the next character that goes to the next state's label; the loop runs that function in place of the tables. All 2,084 automata are written so; at 2,500 states, 2,042 were.

A rule of more than 2,000 instructions is too large to write as it is. Go's compiler took 63 s and 13 GB for Racket's largest rule, 34,514 instructions written as code. 55 rules are past the bound, nearly all long lists of words, eg keywords and built-in names.

The word lists of such a rule become tries. A list may be followed by a loop or a choice, eg `\s*` or `(?:$|\s)`. If at most 2,000 instructions are left, the rule is written as code. Otherwise it is written as its instructions, which `rt` runs as the VM does. That holds for three rules, one each in ABAP, Gnuplot and Racket.

## Size and build time

The speed is paid for in size, since each pattern becomes code. chroma keeps its rules as XML and runs them all through one regex engine, so a language adds little to a program. Here TOML adds 238 kB to a program that has JSON, and Python is some 3.5 MB larger than JSON. So take only the languages you need.

The first build is slow, once. Go has to compile the code of each language, which takes from under a second for JSON to 24 s for CSS on a laptop, and minutes for all 320. It keeps the result, so later builds take seconds until the lexers, `rt` or the version of Go change. A CI job that starts with an empty cache pays each time, unless it keeps the directory that `go env GOCACHE` names. [speed.md](speed.md#the-build-time-of-the-generated-go-2026-12-28) has the figures.

These are programs that print the tokens of an argument, built on 2026-12-27 with Go 1.27.1 for Linux on amd64, with `CGO_ENABLED=0 go build -trimpath -ldflags='-s -w'`:

| Program | Bytes |
|---|---|
| prints one letter, without a lexer | 1,216,672 |
| reglex, JSON | 3,268,768 |
| reglex, C | 4,567,200 |
| reglex, Python | 6,725,792 |
| chroma v3.1.1, all its languages | 6,275,232 |

The first language brings the runtime and a part of chroma with it. To check a figure, write the lexer with `reglex go lexers NAME`, import it in place of JSON's in the program at the top of this page, and loop over `tokens` with `fmt.Println` in place of the formatter.

All 320 lexers are 12,942,091 lines of Go, 374 MB, on 2026-12-22. The test binary that holds them is 405 MB. A program holds little of that in memory, since the kernel reads in only the pages it touches; [speed.md](speed.md) has the figures. JSON alone is 5,533 lines.

Writing them takes most of its time in building the automata. On a Core Ultra 5 125H reglex wrote all 320 in 38 s, before the automata followed whole matches.

The code compresses well, since the code for each state repeats a few shapes. On 2026-12-20, at 280 MB, a tar of the source took 32 MB with `gzip -9` and 8.9 MB with `zstd -19`.

## Large texts in chunks

With `rt.ChunkMin` set, a text of at least that many bytes that is not nested is cut at line starts into one chunk per processor. The loop lexes the first 32 KiB line by line and counts the stacks it stands in at line starts. Then each chunk after the first is lexed on a goroutine of its own from the commonest of those stacks, with the first state below it to a depth of 16, while the loop lexes on through the first chunk.

Each chunk notes a mark after each line start: its position, the tokens before it, the stack's depth, the least depth since the mark before and the 16 states on top. The loop reads only the state on top of its stack, so where it stands at a mark with the same states on top as the chunk, it would lex as the chunk did until the chunk pops below them. It takes the chunk's tokens up to that point, adds the states the chunk pushed to its own stack, and lexes on itself to the next mark, where it tries again.

`Tokenise` gives a chunk's tokens without copying them. `ChunkMin` is 4 MiB by default, and 0 keeps chunks off; [speed.md](speed.md) says why.

`TestChunks` checks that 16 chunks give the whole text's tokens on every sample, and `TestChunksLarge` does the same with eight chunks of each bench file repeated four times. Two small lexers check a push of an unknown state and a switch between two states at one depth.

## The tag gen

The files that `TestWriteGo` writes into `lexers/` start with `//go:build gen`, so they build only with the tag `gen`. On 2026-12-20 gopls, run as a server for Claude Code, loaded all of `lexers/` and ran a computer with 15 GB out of memory. `reglex go` writes no tag.
