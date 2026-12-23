# reglex

reglex turns [chroma](https://github.com/alecthomas/chroma)'s syntax highlighting lexers into fast Go or C with the same tokens. It is for programs that highlight code and spend too long in the lexer, and for those outside Go that want chroma's 320 XML languages.

chroma describes most of its languages in XML files, as rules made of regular expressions, and runs them through a regex engine for each text. reglex reads the same files once and writes each language as code of its own. Over 25 common languages the generated Go is a median 39 times faster than chroma v3.1.1 and the C 123 times, as [doc/bench.md](doc/bench.md) shows.

The tokens are chroma's, except that empty ones are left out and a run of one-character tokens of one type comes as one. All 320 XML files translate, and no output differed from chroma's in the checks that [doc/checks.md](doc/checks.md) describes. The few languages chroma writes in Go, eg HTTP, are not translated.

## Install

reglex needs Go 1.26 or later.

```
git clone https://github.com/unixfile/reglex
cd reglex
go build
```

chroma's XML files come with it, in Go's module cache:

```
xml=$(go list -m -f '{{.Dir}}' github.com/alecthomas/chroma/v3)/lexers/embedded
```

## A lexer in Go

Write the lexer into a package of its own in your module:

```
mkdir json
reglex gen -C "$xml" --package=json < "$xml/json.xml" > json/json.go
```

The package registers the lexer under chroma's name for the language. It is a `chroma.Lexer`, so chroma's styles and formatters take it:

```go
package main

import (
	"io"
	"os"

	"github.com/alecthomas/chroma/v3/formatters"
	"github.com/alecthomas/chroma/v3/styles"
	"github.com/unixfile/reglex/rt"

	_ "example.com/hl/json"
)

func main() {
	text, err := io.ReadAll(os.Stdin)
	if err != nil {
		panic(err)
	}
	tokens, err := rt.Registered("JSON").Tokenise(string(text))
	if err != nil {
		panic(err)
	}
	formatters.Get("terminal256").Format(os.Stdout, styles.Get("monokai"), tokens)
}
```

[doc/go.md](doc/go.md) covers lexers that call others, eg ERB, which needs HTML and Ruby, and a faster call that gives positions instead of strings.

## A lexer in C

Write the lexer, those it calls and the runtime into one directory, and compile it with your program:

```
reglex c -C "$xml" --lang=JSON out
cc -O2 -Iout main.c out/*.c
```

The directory needs only a C11 compiler. [doc/c.md](doc/c.md) has a `main.c` and the build for WebAssembly.

## Help

`reglex -h` prints:

```
Usage:
  reglex [-C DIR] < FILE
  reglex gen [-C DIR] [--package=NAME] < FILE
  reglex dump [-C DIR] [--] OUT
  reglex c [-C DIR] [--code-states=N] [--lang=NAME]... [--] OUT
  reglex -h | --help
  reglex -V | --version

Reads one of chroma's XML lexer files on stdin and prints its
instructions, or with gen, the lexer as Go. With dump, writes the
instructions of every XML file in DIR to OUT/NAME.rlx, where NAME.xml is
the XML file. With c, writes every XML file in DIR as C to OUT/NAME.c,
with the runtime, so that OUT builds alone. An import in an XML file
names another lexer, which reglex finds in DIR.

Options:
  -C DIR           Find XML files in DIR [default: .].
  --package=NAME   Name the Go package that gen writes [default: lexers].
  --code-states=N  Write automata of at most N states as C code, 0 none
                   and max all; the more, the longer the C takes to
                   build [default: 1250].
  --lang=NAME      Write only this lexer, by its name, alias or XML file,
                   and the lexers it calls by name; repeat for more.
  -h --help        Show this screen.
  -V --version     Show where and from which commit reglex was built.
```

## Docs

To use the lexers:

- [doc/go.md](doc/go.md): the generated Go, how to call it and how large it is
- [doc/c.md](doc/c.md): the generated C, how to call it, its bounds, compiler flags, WebAssembly and fuzzing
- [doc/dump.md](doc/dump.md): the listing of a lexer's instructions, for a runtime in another language

To judge them:

- [doc/checks.md](doc/checks.md): how the tokens are compared with chroma's, how to run the checks and what they left out
- [doc/bench.md](doc/bench.md): chroma, the Go and the C timed on 1 MB of files per language, and how to time them
- [doc/departures.md](doc/departures.md): the five rules reglex writes differently from chroma, and why

To work on reglex:

- [doc/design.md](doc/design.md): how a regex becomes instructions, an automaton and code
- [doc/speed.md](doc/speed.md): the log of speed work, step by step, with what was tried and dropped
- [doc/update.md](doc/update.md): how to take reglex to a new chroma release
