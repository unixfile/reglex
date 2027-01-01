# reglex

reglex is a syntax highlighting library for JavaScript, C, Go, Python and Ruby. It has lexers for 320 languages, eg Python, HTML and YAML. A lexer splits source code into tokens, eg keywords, strings and comments, so that your program can give each kind its colour.

reglex brings the lexers of [chroma](https://github.com/alecthomas/chroma), a highlighting library written in Go, to programs beyond Go, with the same tokens and themes. The JavaScript version also runs in the browser, and languages such as Rust and Zig can call the C version. The Go version is 44 times faster than chroma, and the C version is 127 times faster.[^29]

Every version is checked against chroma, token by token: on 29,770 files of real projects and on 57,882,935 texts made to follow each path through the lexers. No output differed. [doc/checks.md](doc/checks.md) has the results, and one command repeats the checks.

You can [download the lexers](https://reglex.frans.sh/downloads.html) you need ready-made as JavaScript or C, or get them [as a Go module](https://github.com/unixfile/reglex-go). You can also generate them yourself with the command `reglex`, which makes the Python package and the Ruby gem as well.

[reglex.frans.sh](https://reglex.frans.sh/) has a demo of each language and nearly every theme.

The rules for each language come from chroma, which is used by the site generator Hugo, the Git forge Gitea and GitHub's command `gh`, among others. chroma keeps most of its lexers as XML files, many of them converted from the Python highlighter [Pygments](https://pygments.org). The rules are built on regular expressions, which chroma runs through a regex engine whenever it lexes a text. reglex reads the same files once and turns each into code that runs without one.

The lexers that reglex generates do far less work than chroma's to produce the same tokens. At the median of 25 common languages, the Go version uses 30 times fewer CPU cycles than chroma v3.1.1, and the C version uses 164 times fewer. The price is a larger program, because each pattern becomes code. Take only the languages you need. [doc/go.md](doc/go.md#size-and-build-time) has figures.

The tokens are chroma's, with two exceptions: empty tokens are left out, and some runs of single-character tokens of the same type are merged into one. reglex translates all 320 XML files. Haxe, HTTP and Raku are missing, because chroma defines them in Go code and not in XML files. [doc/departures.md](doc/departures.md) lists every difference from chroma.

## Install

[The downloads](https://reglex.frans.sh/downloads.html) have the command for Linux and Windows on amd64 and arm64. It needs nothing else and holds chroma's lexers and themes. Unpack it and put `reglex` in a directory of your `PATH`, eg on Linux:

```sh
tar xzf reglex-*-linux-amd64.tar.gz
install -D reglex/reglex ~/.local/bin/reglex
```

With [Go](https://go.dev/dl/) 1.26 or later, this builds it into `~/go/bin`:

```sh
go install github.com/unixfile/reglex@latest
```

The downloads also have every lexer ready-made, as C and as JavaScript, each alone or all at once.

The examples below are for a shell. A command names what to write, eg `go`, then a directory and then the lexers. [chroma/lexers](chroma/lexers) has their names, and `--all` writes all 320.

## A lexer in Go

The module [reglex-go](https://github.com/unixfile/reglex-go) has a package for each language. In a module of yours:

```sh
go get github.com/unixfile/reglex-go@latest
```

```go
import "github.com/unixfile/reglex-go/json"

tokens, err := json.Lexer.Tokenise(`{"tea": 2.5}`)
```

`Lexer` is a `chroma.Lexer`, so it works with chroma's styles and formatters.

Speed: 44 times faster than chroma. If you need only the start and end of each token, not its text, [a different function](doc/go.md#calling) is 118 times faster than chroma.

If your program needs every language and runs on Linux with an amd64 processor, use [reglex-ludicrous](https://github.com/unixfile/reglex-ludicrous) instead. Its lexers are already compiled, so the program builds in seconds. It has the same functions as chroma's package `lexers`, so in a program that uses chroma you change just one import, to `github.com/unixfile/reglex-ludicrous`. The finished program is 160 MB.

Speed: 45 times faster than chroma when called the same way. A function that gives only the positions of the tokens is 133 times faster than chroma. Its lexers come from the C version and are compiled to machine code.

If your program needs every language on any other system, or has to stay small, use [reglex-compact](https://github.com/unixfile/reglex-compact). It too has the functions of chroma's `lexers`, so you change one import, to `github.com/unixfile/reglex-compact`. The program is over 1 MB smaller than one with chroma's own lexers and builds as fast as that one.

Speed: 23 times faster than chroma when called the same way. The function that gives only the positions of the tokens is 38 times faster than chroma. reglex-compact packs the rules as data and builds its automata as it lexes. reglex-go has both as code.

The command writes the packages of reglex-go into a module of yours, eg to include rules of your own. `reglex compact` does the same for the package of reglex-compact:

```sh
reglex go lexers json
```

Some lexers call others, eg HTML those of CSS and JavaScript, and Go that of Go Template. The packages of reglex-go bring those along. For packages that the command wrote, import them as well, or their part of the text comes out plain.

[doc/go.md](doc/go.md) has a program, more on lexers that call others, a faster call that gives positions instead of strings, and one that writes highlighted HTML.

## A lexer in C

This writes the lexer, those it calls and the runtime into one directory, and compiles them with a program of yours, `main.c`:

```sh
reglex c out json
cc -O2 -Iout main.c out/*.c
```

Speed: 127 times faster than chroma, without the decoding of UTF-8.

The directory needs only a C99 compiler. [doc/c.md](doc/c.md) has a `main.c` and the build for WebAssembly.

## A lexer in JavaScript

npm has every language as one package, and a program takes those it imports:

```sh
npm install reglex
```

```js
import json from "reglex/json";
import { NAMES } from "reglex";

for (const [type, value] of json.tokens('{"a": 1}'))
	console.log(NAMES[type], value);
```

Speed: 29 times faster in Node than chroma in Go.

[npm/README.md](npm/README.md) has its use. The command writes the same modules without npm. This prints the type and the text of each token, with Node:

```sh
reglex js out json

cat >main.mjs <<'EOF'
import json from "./out/json.js";
import { NAMES } from "./out/reglex.js";

const text = '{"a": 1}';
const spans = json.spans(text);
for (let i = 0; i < spans.length; i += 3)
	console.log(NAMES[spans[i]], text.slice(spans[i + 1], spans[i + 2]));
EOF

node main.mjs
```

[doc/js.md](doc/js.md) has the use in a page and a demo.

## A package for Python

With [uv](https://docs.astral.sh/uv/) this writes a file as a web page, with nothing installed first:

```sh
uvx reglex setup.py > setup.html
```

`uv add reglex` adds the package, with every lexer, to a project. To have only the lexers you name, write a package of your own. This writes one and runs it, and needs a C compiler:

```sh
reglex python out json python
uv run --with ./out python -c 'import reglex; print(reglex.html("x = 1\n", "python"))'
```

Speed: 31 times faster from text to HTML than chroma in Go.

In a project of your own, `uv add ./out` adds it.

`reglex.css("github")` gives the style sheet of a theme. [doc/packages.md](doc/packages.md) has the other calls.

## A gem for Ruby

The gem has the same calls and takes a C compiler and make:

```sh
reglex ruby out json ruby
(cd out && gem build reglex.gemspec && gem install ./reglex-*.gem)
ruby -e 'require "reglex"; puts Reglex.html("x = 1\n", "ruby")'
```

Speed: 31 times faster from text to HTML than chroma in Go.

## A theme

The Python package and the gem hold all of chroma's 80 [themes](chroma/styles). The other commands write those you name as style sheets, beside lexers or alone:

```sh
reglex js out json styles/github styles/dracula
```

[doc/themes.md](doc/themes.md) has their use.

## Help

`reglex -h` prints:

```
Usage:
  reglex (go | compact | js | python | ruby | dump) [--all] [--] OUT [NAME...]
  reglex c [--all] [--code-states=N] [--] OUT [NAME...]
  reglex [-C DIR] < FILE
  reglex -h | --help
  reglex -V | --version

Writes chroma's lexers and themes as code into the directory OUT. NAME is
a lexer, eg json, or a theme, eg styles/github. A NAME that ends in .xml
is a file of your own in chroma's form. Give a NAME, --all or both.

A lexer becomes:
  go       the Go package OUT/NAME
  compact  part of the Go package OUT, for a small program
  c        OUT/NAME.c, with the runtime, so that OUT builds alone
  js       the JavaScript module OUT/NAME.js, with the runtime
  python   part of one Python package: uv add ./OUT
  ruby     part of one Ruby gem: gem build, in OUT, then gem install
  dump     OUT/NAME.rlx, a listing of its instructions

The lexers it calls by name, eg CSS from HTML, are written too. A theme
becomes the style sheet OUT/NAME.css; the Python package and the gem hold
all themes, and take a C compiler to install. OUT/LICENSE.reglex holds
the licenses to pass on with the code.

Without a command, reads a lexer on stdin and prints its instructions.

Options:
  --all            Write every lexer of chroma's; a file of your own takes
                   the place of the one of its name.
  --code-states=N  Write automata of at most N states as C code, 0 none
                   and max all; the more, the longer the C code takes to
                   build [default: 1250].
  -C DIR           Find the lexers that the one on stdin imports among the
                   XML files in DIR [default: .].
  -h --help        Show this screen.
  -V --version     Show where and from which commit reglex was built.
```

## Docs

To use the lexers:

- [examples](examples): small programs in C, Go, Python, Ruby and Rust, and a web page, each run with `make`
- [doc/go.md](doc/go.md): the generated Go, a program with it, and how large it is
- [doc/c.md](doc/c.md): the generated C, its bounds, compiler flags, WebAssembly and fuzzing
- [doc/js.md](doc/js.md): the generated JavaScript, in a page, and the runtime
- [npm/README.md](npm/README.md): the npm package
- [doc/packages.md](doc/packages.md): the Python package and the Ruby gem, how to install them and what they hold
- [doc/themes.md](doc/themes.md): chroma's themes as CSS
- [doc/instructions.md](doc/instructions.md): the instructions and their instruction sets, for a runtime in another language
- [doc/dump.md](doc/dump.md): the file format that lists a lexer's instructions

To judge them:

- [doc/checks.md](doc/checks.md): how the tokens are compared with chroma's, and the result
- [doc/bench.md](doc/bench.md): chroma and the generated Go and C, timed on 1 MB of files per language
- [doc/ludicrous.md](doc/ludicrous.md): the lexers as machine code in a Go module, how they are made and compared, and the Linux kernel as HTML
- [doc/departures.md](doc/departures.md): where reglex departs from chroma, and why

To work on reglex, for which the [Makefile](Makefile) has the common tasks:

- [doc/design.md](doc/design.md): how a regex becomes instructions, an automaton and code
- [doc/speed.md](doc/speed.md): the log of speed work, with what was tried and dropped
- [doc/update.md](doc/update.md): how to take reglex to a new chroma release
- [doc/release.md](doc/release.md): how to pack reglex for a release
- [doc/site.md](doc/site.md): the page with the demo and the downloads, and how to build and deploy it

## Closed Ecosystem Program

reglex does not target Apple's systems. Membership is open to Apple, for one Mac and a yearly fee paid to me.

Until then, nothing here has been tested on macOS or iOS. The downloads have no command for macOS, though `go install` above may well build one. The C version may build there too, but nothing checks either, and there is no Swift package.

## What it builds on

- [Pygments](https://pygments.org), by Georg Brandl and many contributors. The model of states and rules, the token types and many lexers and themes come from there.
- [chroma](https://github.com/alecthomas/chroma), by Alec Thomas. It brought Pygments to Go, turned the lexers into XML and added more.
- [regexp2](https://github.com/dlclark/regexp2), by Doug Clark, chroma's regex engine, a port of .NET's. reglex reads each pattern with its parser.

## License

reglex is under the MIT license, see [LICENSE](LICENSE). Pygments is under BSD, chroma and regexp2 under MIT. Pass on `LICENSE.reglex`, which reglex writes beside its code.

[^29]: The Go version was measured through chroma's own call, `Tokenise`. The call that gives only positions takes 165 times fewer CPU cycles than chroma. All figures here are medians over the same 25 languages, with about 1 MB of real files for each, measured on one laptop. Speeds are based on elapsed time, with one text lexed at a time. The figures for C leave out the decoding of UTF-8. [doc/bench.md](doc/bench.md) has the figures for each language and explains how to repeat the benchmark.
