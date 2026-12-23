# Checks against chroma

reglex's one test of correctness is that its tokens are chroma's. The tests compare the two on chroma's own samples, on texts made from the rules and on files of real projects.

## Running them

```
go test -count=1 -v -timeout 1800s .
```

This checks the instructions, run by a small virtual machine. On 2026-12-18 it took 379 s on the 8 performance threads of a Core Ultra 5 125H. With `REGLEX_PARSED=1` the same tests run on lexers read back from their listings, which checks that a listing holds the whole lexer.

To check the generated Go, write every lexer into `lexers/`, then run the tests with the tag `gen`. The files build only with that tag, so a plain `go build ./...` leaves them out:

```
mkdir -p lexers && REGLEX_GO=$PWD/lexers go test -count=1 -run '^TestWriteGo$' .
go test -tags gen -count=1 -v -timeout 1800s .
```

[c.md](c.md) has the commands for the C. "Files of real projects" below has those for `TestCorpus`, which needs a download.

One more test parses the command's help with docopt-ng, the maintained Python docopt parser, run through `uv`. It skips when `uv` is missing.

## Result for chroma v3.1.1, 2026-12-18

chroma v3.1.1 and regexp2 v2.10.1. All 320 XML files translate, 11,523 rules into 668,411 instructions, and no output differs from chroma.

| Check | Comparisons | Differ | Left out |
|---|---|---|---|
| each language on its own samples | 720 | 0 | 0 |
| each language on every language's samples, 250 MB | 233,280 | 0 | 24 |
| each language on texts generated from its own rules | 48,000 | 0 | 0 |
| each rule at each position of a text, with the groups it captures | 8,580,157 | 0 | 0 |

The checks of the instructions and of the generated Go ran again on 2026-12-19 on a Core Ultra 5 125H, after reglex stopped capturing groups that nothing reads. No output differed, and chroma gave up on 18 texts in each run.

The first three checks compare tokens after joining neighbours of one type and dropping empty ones. reglex gives a run of characters, which chroma gives one token at a time, as one token, so its own tokens are fewer. The checks of the instructions, the generated Go and the C ran again on 2026-12-19 on a Core Ultra 5 125H, after that change, and no output differed.

73 languages have no sample in chroma, so for them the last three checks are the evidence. With `split` trying its second branch first, 532 of the 720 samples and 3,334 rules differ, so the checks do see an error.

Run one at a time on the performance cores of a Core Ultra 5 125H, the 720 samples take 0.42 s in the instructions and 0.89 s in chroma.

## What chroma v3 added

v3 adds four things to the XML files, and reglex follows each:

- A word list, eg `words="if else for"`, which chroma matches with a trie: the longest word whose prefix and suffix hold. reglex writes it as the pattern chroma would. Where case is ignored, chroma compares lower case by Go's `unicode.ToLower`, which differs from regexp2's rule for some characters, eg `İ`, so each character becomes the class of all characters with that lower case.
- An import, which takes another lexer's states, eg Blade's from PHP.
- A delegate, eg HTML for ERB, which lexes the text the lexer gives as `Other`.
- A remap of token types in a call to another lexer.

v3's loop ends on every text. A match of nothing that leaves the state as it was gives one character as an error, and so do 1,000 rounds at one position. A pop of more states than the stack holds empties it. reglex does the same.

A lexer that chroma writes in Go, eg Haxe, HTTP or Raku, is not translated. A call to one goes to chroma. Plan 9 rc has both: its XML file is translated and compared, but chroma's registry gives its Go lexer.

## Left out

A text is left out when chroma gives up on it, after its 2 s per match. Then chroma has no answer to compare with, and where it gives up depends on the machine. Where a match here runs past 5,000,000 steps and chroma answers, reglex runs again without a bound and is compared.

Asked one at a time, chroma gives up on 18 texts, all foreign to the language. They come from one rule each in Devicetree, 11 texts, Luau, 5 texts, and Caddyfile with Caddyfile Directives, 2 texts. reglex rewrites those rules, as [departures.md](departures.md) describes, and finishes all 18. Before the rewrite, it ran past the bound on 33 texts; chroma answered 15 of them, eg INI on a line of 4,000 spaces, and reglex gave the same tokens.

In a full run, 8 jobs at a time on an i7-10510U, chroma gave up on 24: two more from Devicetree, one more from Luau, and three that take it over 2 s only under load, from V's and V shell's `(?<=module\s+\w[^\n]*\s+)(//[^\n]+\n)+(?=\n)` and JSONata's `'(\\|\\'|[^'])*'`.

## The generated Go

The same four checks run on the generated lexers with the tag `gen`, on 2026-12-18. No output differs from chroma.

| Check | Comparisons | Differ | Left out |
|---|---|---|---|
| each language on its own samples | 720 | 0 | 0 |
| each language on every language's samples, 250 MB | 233,280 | 0 | 18 |
| each language on texts generated from its own rules | 48,000 | 0 | 0 |
| each rule at each position of a text, with the groups it captures | 8,580,157 | 0 | 0 |

The 18 left out are the texts chroma gives up on when asked one at a time, listed above. Run one at a time on the performance cores of a Core Ultra 5 125H, the 720 samples take 0.33 s in the generated lexers, 0.42 s in the instructions and 0.89 s in chroma. Half the generated lexers' time goes to the 54 rules written as instructions.

## Files of real projects

`TestCorpus` compares each language with chroma on files of 44 published projects, which `testdata/corpus/SOURCES` lists with their commits. Two of them, GitHub's linguist and Pygments, hold samples sorted by language, so they reach languages the others lack. The files stay out of git; the script fetches them, and run again it goes on where it stopped.

```
testdata/corpus/fetch.sh DIR
REGLEX_CORPUS=DIR go test -count=1 -v -timeout 7200s -run '^TestCorpus$' .
```

It takes at most 40 files of a language, or `REGLEX_CORPUS_FILES`, chosen by a hash of their paths, so every run takes the same. It leaves out files over 100,000 bytes and those that are not UTF-8. With the tags `gen` and `c` it checks the generated Go and the C.

On 2026-12-22, 266 of the 320 languages had files, among them 68 of the 73 without a chroma sample. No output differed from chroma's.

| Side | Files of a language | Comparisons | Bytes | Differ |
|---|---|---|---|---|
| instructions | 40 | 4,066 | 22 MB | 0 |
| generated Go | 40 | 4,066 | 22 MB | 0 |
| C | 40 | 4,066 | 22 MB | 0 |
| instructions | 600 | 29,770 | 171 MB | 0 |
| generated Go | 600 | 29,770 | 171 MB | 0 |
| C | 600 | 29,770 | 171 MB | 0 |

The 40-file run took 54 s for the instructions on 10 threads of a Core Ultra 5 125H, the 600-file run 120 s.
