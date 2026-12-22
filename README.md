# reglex

reglex builds lexers from chroma's deterministically. It reads one of chroma's XML lexer files, turns every regex in it into a list of simple instructions, and runs that list in a small loop, or writes it as Go or C. A lexer generated as Go is a `chroma.Lexer`, so chroma's styles and formatters work with it, and its tokens are chroma's.

The form is Ken Thompson's, "Regular Expression Search Algorithm", 1968, in the spelling of Rob Pike's and Russ Cox's virtual machine. Four instructions are his: `char`, `split`, `jmp` and `match`. Seven more cover what chroma's regexes add:

- `save` notes the position in a register, and `group` makes a group from a register to here; a group that neither a backreference nor the rule's emitter reads gets neither
- `look` runs a list without moving, for lookahead and lookbehind
- `cut` runs a list and drops its untried branches, for atomic groups
- `same` matches the text of an earlier group again
- `at` checks a place, eg the start of a line or the edge of a word
- `moved` ends a loop whose last round matched nothing

Around the rules stand `emit`, `call`, `push` and `pop`: give a group its token type, hand it to a lexer, and change the state.

A match that has taken 10,000 steps starts to remember where it has failed. reglex marks each `split` from which the rest of the run reads no group or register before it sets it. From such a split the outcome depends on the position alone, so a run that comes back to it at the same position fails at once. A rule that would try the same text in exponentially many ways then tries each way once at each position.

## Run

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
                   build [default: 1000].
  --lang=NAME      Write only this lexer, by its name, alias or XML file,
                   and the lexers it calls by name; repeat for more.
  -h --help        Show this screen.
  -V --version     Show where and from which commit reglex was built.
```

A test parses the help with docopt-ng, the maintained Python docopt parser, run through `uv`. It skips when `uv` is missing.

```
go run . -C DIR < blade.xml
go run . gen -C DIR < blade.xml > blade.go
go run . dump -C DIR dump
go run . c -C DIR OUT
go test -count=1 -v -timeout 1800s .
go test -run '^$' -bench Samples .
```

The first prints a lexer's instructions, and the second writes it as Go, for a package named with `--package=NAME`, by default `lexers`. An import in the file names another lexer, which reglex finds among the XML files in `DIR`, by default the current directory. The XML files are in the module cache, under `github.com/alecthomas/chroma/v3@v3.1.1/lexers/embedded`.

The third writes the instructions of every XML file in `DIR` to `dump/NAME.rlx`, which `.gitignore` keeps out of git. A change in chroma or in reglex shows as a `diff -r` of two dumps. All 320 take 8 s and 31 MB.

The fourth writes every lexer as C to `OUT`, or with `--lang=NAME` one and those it calls, with a runtime in C, so `OUT` builds with a C compiler alone; [doc/c.md](doc/c.md) says how.

The fifth compares the instructions with chroma. On 2026-12-18 it took 379 s on the 8 performance threads of a Core Ultra 5 125H. The last times them against chroma. To time them on a directory of files, one per language, name it, eg `testdata/bench`, which holds 25 files from published projects, listed with their commits and licences in `testdata/bench/SOURCES`; with the tag `gen` the generated Go is timed too:

```
REGLEX_BENCH=DIR go test -run '^$' -bench Files .
```

With `REGLEX_PARSED=1` the same tests run on lexers read back from their listings, which checks that a listing holds the whole lexer.

To check the generated Go instead, write every lexer into `lexers/`, then run the same tests with the tag `gen`. The files in `lexers/` build only with that tag, so a plain `go build ./...` leaves them out:

```
mkdir lexers && REGLEX_GO=$PWD/lexers go test -run TestWriteGo .
go test -tags gen -count=1 -v -timeout 1800s .
```

## Docs

- [doc/checks.md](doc/checks.md): what the checks compare, their result against chroma v3.1.1, and the texts they leave out
- [doc/go.md](doc/go.md): how reglex writes a lexer as Go
- [doc/c.md](doc/c.md): how reglex writes a lexer as C, with a runtime of its own, and how to check it
- [doc/dump.md](doc/dump.md): the format of the instruction listing, for a reader outside reglex
- [doc/departures.md](doc/departures.md): the three rules reglex writes differently from chroma, and why
- [doc/update.md](doc/update.md): how to take reglex to a new chroma release with `update-chroma.sh`
- [doc/bench.md](doc/bench.md): chroma, the generated Go and the C timed on 1 MB of different files per language
- [doc/speed.md](doc/speed.md): how fast the generated lexers, the instructions and chroma lex, and where the time goes
