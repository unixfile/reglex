# Changelog

## v0.4.0

The lexers are those of chroma v3.1.1.

- `Spans` and `SpansAppend` in Go give an error as a third result, where they panicked before. Each call has to change: `src, spans, err := l.Spans(text)`. The calls are now the same in reglex-go and reglex-ludicrous
- The Python package is on PyPI and has a command: `uvx reglex setup.py > setup.html` writes a file as a web page, with nothing installed first
- `bench/calls.sh` times reglex-ludicrous, the JavaScript, the Python package and the gem beside chroma, and [doc/bench.md](doc/bench.md) has the speed of each
- `bench/run.sh` records whether heat slowed the CPU down during the timing
- Two builds of the Python package for Windows give the same file
- `examples/` has six small programs that use reglex, each run with `make`
- The homepage shows how to start in Python and Ruby, and says why there is no command for macOS
- The Go module [reglex-compact](https://github.com/unixfile/reglex-compact) has every language. A program that uses it is smaller than one with chroma's own lexers, and it lexes 23 times faster than they do. A program that uses chroma changes one import. `reglex compact` writes the same package, with rules of your own too
- The search on the downloads page now accepts a whole file name, eg `main.rs`
- The C lexers and reglex-ludicrous read the name of an embedded language past a NUL, as chroma does. Before, they lexed `typescript` followed by a NUL as TypeScript
- Small texts made to be slow no longer hold a CPU for minutes. A file of 4 KB in LilyPond took over a minute. Fuzzing found 845 such texts. Each now takes under two seconds in every version. For ordinary files the JavaScript takes 3.5% longer at the median, and `SpansAppend` in Go 2%
- The C lexers leave out the empty tokens of a state that loops without reading any text. Those tokens took 500 MB of memory for a file of 64 KB in Jungle
- `Span.TokenType` in Go gives the type of a span as a chroma token type

## v0.3.0

The lexers are those of chroma v3.1.1.

- `reglex js` writes `page.js`, a script that colours the code blocks of a web page and loads only the lexers they need
- A generated Go package has the name of its language and exports its lexer, eg `json.Lexer`
- `reglex python` and `reglex ruby` write a Python package and a Ruby gem with the lexers you name, which `uv` and `gem` compile
- A Python package, `python/`, writes highlighted HTML with every lexer and theme, for Linux and Windows
- A Ruby gem, `ruby/`, does the same for Linux
- `reglex-VERSION-wasm-npm.tgz` in the release, from `wasm/`, has every lexer as WebAssembly, which is faster than the JavaScript. It is not on npm
- `rx_tokens_utf8` in C lexes a text in UTF-8, and `rx_html` writes its tokens as highlighted HTML, the same as chroma's formatter gives with classes
- CSS in C takes 3% fewer cycles, and HTML 2%
- The JavaScript lexers take 7% fewer CPU cycles
- `rt/tty` in Go writes a text in colour for the terminal, the same as chroma's four terminal formatters give
- `html.New` in Go writes the HTML of any chroma formatter that writes all lines alike, eg with the colours in the elements
- The Go module [reglex-go](https://github.com/unixfile/reglex-go) has every lexer as Go code, eg `github.com/unixfile/reglex-go/json`. Its first build is slow, once
- The Go module [reglex-ludicrous](https://github.com/unixfile/reglex-ludicrous) has every lexer as ready machine code for Linux on amd64, with nothing to compile
- `bench/kernel.sh` writes the Linux kernel as coloured HTML with chroma and with that module, times both and compares them
- The Go lexers build in less time: all 320 take 19% less of the CPU, and CSS alone 39% less time
- Each C file holds a table once that several of its automata have in common
- Apple's systems are not a target, and the downloads no longer have the command for macOS
- The homepage shows its version at the top, with a link to the release
- The runtimes name their version in the first line, and a program can ask for it: `VERSION` in JavaScript, `rx_version` in C and `rt.Version()` in Go
- Each package names the version of chroma its lexers come from
- The downloads of one language and of the themes have the version in their names, eg `json-v0.3.0-c.tar.gz`

## v0.2.0

The lexers are those of chroma v3.1.1.

- A Go lexer finds the lexers it calls among those the program imports, without `SetRegistry` or `FindLexer`. Before, eg Go panicked on a raw string and HTML on a script. The text for a lexer that is not imported comes out plain. Write the lexers again to get this for aliases too
- `rt/html` in Go writes a text as highlighted HTML, the same as chroma's formatter gives with classes
- `SpansAppend` in Go gives the spans in a list that the program uses again
- `Config` of a generated Go lexer has chroma's aliases, file names and priority
- The Go lexers use the working memory of one text again for the next, so many short texts leave the garbage collector little to do
- Markdown and Lua lex faster in Go, and so do languages that call others for short texts, eg Makefile and Docker
- The JavaScript lexers take about a fifth fewer CPU cycles, Nix a third and Markdown over two thirds
- `release.sh` writes the JavaScript lexers as an npm package too, with types for TypeScript
- The generated Go scans runs of characters with a table of bytes, which is faster
- The cursor stays on the text when the code box of the homepage scrolls
- The generated C needs only a C99 compiler, not C11. The code is unchanged

## v0.1.0

The first release.

- reglex writes lexers as Go, C and JavaScript from the 320 XML files of chroma v3.1.1, and chroma's 80 themes as CSS
- The tokens are chroma's, apart from [the departures](doc/departures.md)
- Each generated file names the versions of reglex and chroma it was made with
- The release has the command for Linux, macOS and Windows, and every lexer as C and as JavaScript
