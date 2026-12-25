# reglex

reglex makes fast lexers for syntax highlighting, in Go, C or JavaScript, for 320 languages. A lexer is the part of a highlighter that splits source code into tokens, eg keywords, strings and comments, so that each kind can get its colour.

The languages come from [chroma](https://github.com/alecthomas/chroma), a syntax highlighter written in Go and used by eg the site generator Hugo. chroma describes most of its languages in XML files, many of them converted from the Python highlighter [Pygments](https://pygments.org), as rules made of regular expressions, and runs those through a regex engine each time it lexes a text. reglex reads the same files once and writes each language as code of its own.

The code gives the same tokens for far less work. Over 25 common languages the generated Go takes a median 23 times fewer CPU cycles than chroma v3.1.1 and the C 164, as [doc/bench.md](doc/bench.md) shows. A program in another language can call the C, and the JavaScript colours code in a browser.

The tokens are chroma's, except that empty ones are left out and a run of one-character tokens of one type comes as one. All 320 XML files translate, and no output differed from chroma's in the checks that [doc/checks.md](doc/checks.md) describes. Three languages that chroma writes in Go are missing: Haxe, HTTP and Raku. [doc/departures.md](doc/departures.md) lists every difference from chroma.

## Install

reglex needs Go 1.26 or later.

```
git clone https://github.com/unixfile/reglex
cd reglex
go build
```

chroma's XML files come with it, in Go's module cache. The languages and the themes lie in two directories:

```
chroma=$(go list -m -f '{{.Dir}}' github.com/alecthomas/chroma/v3)
xml=$chroma/lexers/embedded
styles=$chroma/styles
```

Every command takes a directory to write to and then the files, so `"$xml"/*.xml` writes all languages.

## A lexer in Go

Write the lexer into a directory of your module, where it becomes a package of its own, `lexers/json`:

```
reglex go lexers "$xml/json.xml"
```

The package registers the lexer under chroma's name for the language. It is a `chroma.Lexer`, so chroma's styles and formatters take it.

[doc/go.md](doc/go.md) has a `main.go` and covers lexers that call others, eg ERB, which needs HTML and Ruby, and a faster call that gives positions instead of strings.

## A lexer in C

Write the lexer, those it calls and the runtime into one directory, and compile it with your program:

```
reglex c out "$xml/json.xml"
cc -O2 -Iout main.c out/*.c
```

The directory needs only a C11 compiler. [doc/c.md](doc/c.md) has a `main.c` and the build for WebAssembly.

## A lexer in JavaScript

Write it the same way, and import it from a page or from Node:

```
reglex js out "$xml/json.xml"
```

```js
import json from "./out/json.js";

const text = '{"a": 1}';
const spans = json.spans(text);
for (let i = 0; i < spans.length; i += 3)
	console.log(spans[i], text.slice(spans[i + 1], spans[i + 2]));
```

[doc/js.md](doc/js.md) has the use in a page and a demo.

## A theme

chroma's 80 themes become style sheets, with any of the commands, beside lexers or alone:

```
reglex js out "$xml/json.xml" "$styles"/{github,dracula}.xml
```

[doc/themes.md](doc/themes.md) has their use.

## Help

`reglex -h` prints:

```
Usage:
  reglex (go | js | dump) [--] OUT FILE...
  reglex c [--code-states=N] [--] OUT FILE...
  reglex [-C DIR] < FILE
  reglex -h | --help
  reglex -V | --version

Turns chroma's XML files into code in the directory OUT. Each FILE is a
lexer or a theme, in any order, eg "$xml"/*.xml.

A lexer NAME.xml becomes:
  go    the Go package OUT/NAME
  c     OUT/NAME.c, with the runtime, so that OUT builds alone
  js    the JavaScript module OUT/NAME.js, with the runtime
  dump  OUT/NAME.rlx, a listing of its instructions

The lexers it calls by name, eg CSS from HTML, are written too, from the
XML files beside it. A theme NAME.xml becomes the style sheet OUT/NAME.css.
OUT/LICENSE.reglex holds the licenses to pass on with the code.

Without a command, reads a lexer on stdin and prints its instructions.

Options:
  --code-states=N  Write automata of at most N states as C code, 0 none
                   and max all; the more, the longer the C takes to
                   build [default: 1250].
  -C DIR           Find the lexers that the one on stdin imports among the
                   XML files in DIR [default: .].
  -h --help        Show this screen.
  -V --version     Show where and from which commit reglex was built.
```

## Docs

To use the lexers:

- [doc/go.md](doc/go.md): the generated Go, a program with it, and how large it is
- [doc/c.md](doc/c.md): the generated C, its bounds, compiler flags, WebAssembly and fuzzing
- [doc/js.md](doc/js.md): the generated JavaScript, in a page, and the runtime
- [doc/themes.md](doc/themes.md): chroma's themes as CSS
- [doc/dump.md](doc/dump.md): the listing of instructions, for a runtime in another language

To judge them:

- [doc/checks.md](doc/checks.md): how the tokens are compared with chroma's, and the result
- [doc/bench.md](doc/bench.md): chroma, the Go and the C timed on 1 MB of files per language
- [doc/departures.md](doc/departures.md): where reglex departs from chroma, and why

To work on reglex:

- [doc/design.md](doc/design.md): how a regex becomes instructions, an automaton and code
- [doc/speed.md](doc/speed.md): the log of speed work, with what was tried and dropped
- [doc/update.md](doc/update.md): how to take reglex to a new chroma release
- [doc/release.md](doc/release.md): how to pack reglex with chroma's XML files

## What it builds on

The rules for the languages are the work of others:

- [Pygments](https://pygments.org), the Python highlighter by Georg Brandl and many contributors. The model of lexers as states and rules, the token types and many of the lexers and themes come from there.
- [chroma](https://github.com/alecthomas/chroma), by Alec Thomas. It brought Pygments to Go, turned the lexers into XML and added more. reglex reads those files, and chroma's output is what reglex is checked against.
- [regexp2](https://github.com/dlclark/regexp2), by Doug Clark, a port of .NET's regex engine to Go. chroma matches with it, and reglex reads each pattern with its parser.

## License

reglex is under the MIT license, see [LICENSE](LICENSE). Pygments is under BSD, chroma and regexp2 under MIT. Pass on `LICENSE.reglex`, which reglex writes beside its code.
