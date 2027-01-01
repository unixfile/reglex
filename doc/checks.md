# Checks against chroma

reglex's one test of correctness is that its tokens are chroma's. The tests compare the two on chroma's own samples, on texts made from the rules and on files of real projects.

## Running them

[bench/check.sh](../bench/check.sh) runs every check on a commit, from a clone of the repository. It checks the instructions, the generated Go, C and JavaScript, and the compact Go. The texts are chroma's samples, files of real projects and texts made from the automata. It needs Go, git, node, a C compiler and 7.5 GB for the files, which it fetches into `CORPUS`.

```sh
bench/check.sh CORPUS OUT
bench/table.py < OUT/record.txt
bench/table.py --against=bench/results/checks.txt < OUT/record.txt
```

`OUT/record.txt` holds what ran, on what and the counts. The first `table.py` prints the table below, the second compares the counts with the recorded ones, [bench/results/checks.txt](../bench/results/checks.txt). The same result means equal counts, but for the texts left out, since chroma gives up by the clock. A text on which a lexer differs from chroma is kept whole in `OUT`.

All versions are checked at once, which needs more than 16 GB of memory. `--in-turn` checks one after another, here and in `bench/all.sh`.

A run that you stop keeps its build and the tests that passed: the same command with `--resume` added goes on from there.

[bench/all.sh](../bench/all.sh) runs these checks and then the timing of [bench.md](bench.md) with nobody there:

```sh
bench/all.sh CORPUS OUT
```

It waits while the machine is too busy to time, for at most three hours. The same command run again goes on where it stopped. `OUT/report.txt` holds the tables of both and how they compare with the recorded ones, and the last line of output says what came out. It exits 5 when a check fails, before the timing, and 34 when a count or a speed is not the recorded one. After a change to the lexers or the tests the counts may differ although every output is chroma's; then the record is old.

`--all-langs` adds one round of timing over every language that has files in `CORPUS`. The report shows it and does not judge it.

The checks also run by hand. This checks the instructions, run by a small virtual machine:

```sh
go test -count=1 -v -timeout 1800s .
```

With `REGLEX_PARSED=1` the same tests run on lexers read back from their listings, which checks that a listing holds the whole lexer.

To check the generated Go, write every lexer into `lexers/`, then run the tests with the tag `gen`. The files build only with that tag, so a plain `go build ./...` leaves them out:

```sh
mkdir -p lexers && REGLEX_GO=$PWD/lexers go test -count=1 -run '^TestWriteGo$' .
go test -tags gen -count=1 -v -timeout 1800s .
```

[c.md](c.md) has the commands for the C version, and [js.md](js.md) those for the JavaScript version.

`TestEdges` runs with `REGLEX_EDGES=1`. It makes texts from the automata instead of drawing them at random from the rules. Each transition of an automaton, a state and a class of characters, gets two texts that take it, one that goes on to a match and one that goes on at random. A text starts in the lexer's state the automaton belongs to, for reglex and for chroma. Rules get random texts too, kept where an instruction holds or fails as it did in no text before.

`TestFuzz` runs for the time `REGLEX_FUZZ_TIME` gives, eg `8h`. It changes texts at random, keeps those that reach a transition, a way of an instruction or a pair of rules that none did before, and compares every one with chroma on each side the build has. `REGLEX_FUZZ_DIR` names a directory for the texts it keeps, from which the next run goes on.

On 2026-12-23 it found that reglex compared lower case where regexp2 folds case, when a rule matches a group's text again. That took some 36 million texts, and 35ff385 fixes it. The fixed lexers, as instructions, Go and C, then ran on 621,979,863 texts in 12 hours on 10 threads of a Core Ultra 5 125H. No output differed. The texts kept by then took 20,687,732 of the 29,173,825 transitions.

On 2026-12-27 the lexers of 2b15607, the same as those of v0.2.0, ran on from the texts kept so far, in ten parts of an hour on a Xeon E5-2650 v4. The instructions and the generated Go and C ran on 300,069,623 texts, and the generated JavaScript on 122,713,347. No output differed.

Another 102,715 and 34,942 texts were left out, since chroma gave up on them or reglex ran out of steps. The texts kept by then took 22,452,498 of the transitions on the first side and 21,504,708 on the JavaScript side.

One more test parses the help of the commands with docopt-ng, the maintained Python docopt parser, run through `uv`. It skips when `uv` is missing.

## The pipeline

[ci/check.sh](../ci/check.sh) is a small check for each change. It compares all lexers with chroma on chroma's samples, as instructions and as JavaScript, and those of 25 common languages as C, built by gcc and by clang. It checks [the page](site.md) too. It leaves out `TestCross`, `TestRules` and `TestDepartures`, the slow tests, and the generated Go. `bench/check.sh` runs those.

The workflow `.github/workflows/check.yml` runs it in the image of `ci/Dockerfile` on each push to the branch `next`. If the push changes nothing but Markdown and the page's HTML and CSS, as [ci/changed.sh](../ci/changed.sh) finds, it runs `ci/check.sh text` instead, the tests of the docs and the page. `master` takes only a commit that has passed. Any machine with docker runs the same:

```sh
docker build --progress=plain --target test -f ci/Dockerfile .
```

`REGLEX_LANGS` limits the tests to some languages and those they call, by chroma's names with commas between them, eg `REGLEX_LANGS=Go,JSON go test -run '^TestSamples$' .`

## Result for chroma v3.1.1

All 320 XML files translate, 11,523 rules into 668,424 instructions, and no output differs from chroma's. This is the record of reglex 50968ef against chroma v3.1.1 and regexp2 v2.10.1, on 2027-01-01 on a Core Ultra 5 125H, with Go 1.27.1 and gcc 14.2.

| Check | Side | Comparisons | Text | Differ | Left out |
|---|---|---|---|---|---|
| each language on its own samples | instructions | 720 | 1 MB | 0 | 0 |
| each language on its own samples | Go | 720 | 1 MB | 0 | 0 |
| each language on its own samples | C | 720 | 1 MB | 0 | 0 |
| each language on its own samples | JavaScript | 720 | 1 MB | 0 | 0 |
| each language on its own samples | compact | 726 | 1 MB | 0 | 0 |
| each language on every language's samples | instructions | 233,280 | 250 MB | 0 | 18 |
| each language on every language's samples | Go | 233,280 | 250 MB | 0 | 18 |
| each language on every language's samples | C | 233,280 | 250 MB | 0 | 18 |
| each language on every language's samples | JavaScript | 233,280 | 250 MB | 0 | 18 |
| each language on every language's samples | compact | 234,738 | 252 MB | 0 | 18 |
| each language on texts generated from its own rules | instructions | 48,000 | 8 MB | 0 | 0 |
| each language on texts generated from its own rules | Go | 48,000 | 8 MB | 0 | 0 |
| each language on texts generated from its own rules | C | 48,000 | 8 MB | 0 | 0 |
| each language on texts generated from its own rules | JavaScript | 48,000 | 8 MB | 0 | 0 |
| each language on texts generated from its own rules | compact | 48,300 | 8 MB | 0 | 0 |
| each rule at each position of a text, with the groups it captures | instructions | 8,580,157 |  | 0 | 0 |
| each rule at each position of a text, with the groups it captures | Go | 8,580,157 |  | 0 | 0 |
| each rule at each position of a text, with the groups it captures | C | 8,580,157 |  | 0 | 0 |
| each rule at each position of a text, with the groups it captures | JavaScript | 8,580,157 |  | 0 | 0 |
| each rule at each position of a text, with the groups it captures | compact | 8,596,539 |  | 0 | 0 |
| files of real projects, at most 40 of a language | instructions | 4,066 | 22 MB | 0 | 0 |
| files of real projects, at most 40 of a language | Go | 4,066 | 22 MB | 0 | 0 |
| files of real projects, at most 40 of a language | C | 4,066 | 22 MB | 0 | 0 |
| files of real projects, at most 40 of a language | JavaScript | 4,066 | 22 MB | 0 | 0 |
| files of real projects, at most 40 of a language | compact | 4,074 | 23 MB | 0 | 0 |
| files of real projects, at most 600 of a language | instructions | 29,770 | 171 MB | 0 | 0 |
| files of real projects, at most 600 of a language | Go | 29,770 | 171 MB | 0 | 0 |
| files of real projects, at most 600 of a language | C | 29,770 | 171 MB | 0 | 0 |
| files of real projects, at most 600 of a language | JavaScript | 29,770 | 171 MB | 0 | 0 |
| files of real projects, at most 600 of a language | compact | 29,778 | 171 MB | 0 | 0 |
| texts made from the transitions of the automata | instructions | 57,882,956 | 588 MB | 0 | 0 |
| texts made from the transitions of the automata | Go | 57,882,956 | 588 MB | 0 | 0 |
| texts made from the transitions of the automata | C | 57,882,956 | 588 MB | 0 | 0 |
| texts made from the transitions of the automata | JavaScript | 57,882,956 | 588 MB | 0 | 0 |
| texts made from the transitions of the automata | compact | 58,008,436 | 589 MB | 0 | 0 |

The compact Go has two languages more, Haxe and HTTP, so its counts are larger.

The files of real projects reach 266 of the 320 languages, among them 68 of the 73 without a chroma sample.

The texts made from the automata take 28,942,342 of their 29,173,825 transitions, 99.2%.

The script ran the five sides one after another, with `--in-turn`, in 70 minutes with the build. Chroma gave up on the same 18 texts for each side, those below. The record names each. At the same time the sides weigh on each other, and chroma gives up on some more. The suite skipped the check of the help with docopt-ng, as `uv` was missing there.

The checks compare tokens after joining neighbours of one type and dropping empty ones. reglex gives a run of characters, which chroma gives one token at a time, as one token, so its own tokens are fewer. The check of each rule at each position compares the groups the rule captures.

For the 73 languages without a sample the checks but the first are the evidence. In a trial of 2026-12-18, with `split` trying its second branch first, 532 of the 720 samples and 3,334 rules differed, so the checks do see an error.

## What chroma v3 added

v3 adds four things to the XML files, and reglex follows each:

- A word list, eg `words="if else for"`, which chroma matches with a trie: the longest word whose prefix and suffix hold. reglex writes it as the pattern chroma would. Where case is ignored, chroma compares lower case by Go's `unicode.ToLower`, which differs from regexp2's rule for some characters, eg `İ`, so each character becomes the class of all characters with that lower case.
- An import, which takes another lexer's states, eg Blade's from PHP.
- A delegate, eg HTML for ERB, which lexes the text the lexer gives as `Other`.
- A remap of token types in a call to another lexer.

v3's loop ends on every text. A match of nothing that leaves the state as it was gives one character as an error, and so do 1,000 rounds at one position. A pop of more states than the stack holds empties it. reglex does the same.

The lexers that chroma writes in Go, Haxe, HTTP and Raku, are not translated. In the checks a call to one goes to chroma. Plan 9 rc has both: its XML file is translated and compared with chroma's lexer of that file, but chroma's registry gives its Go lexer. [departures.md](departures.md) says what a program gets.

## Left out

A text is left out when chroma gives up on it, after its 2 s per match. Then chroma has no answer to compare with, and where it gives up depends on the machine. Where a match here runs past the [bound on steps](departures.md) and chroma answers, reglex runs again without a bound and is compared. The record counts those texts since 2026-12-25, as `lexed_again_without_a_bound`. `TestLongLiterals` compares with the bound in place. It leaves a literal out when chroma gives up on it three times.

Asked one at a time, chroma gives up on 18 texts, all foreign to the language. They come from one rule each in Devicetree, 11 texts, Luau, 5 texts, and Caddyfile with Caddyfile Directives, 2 texts. reglex rewrites those rules, as [departures.md](departures.md) describes, and finishes all 18. Before the rewrite, it ran past a bound of 5,000,000 steps on 33 texts; chroma answered 15 of them, eg INI on a line of 4,000 spaces, and reglex gave the same tokens.

In a trial of 2026-12-18, a full run with 8 jobs at a time on an i7-10510U, chroma gave up on 24: two more from Devicetree, one more from Luau, and three that take it over 2 s only under load, from V's and V shell's `(?<=module\s+\w[^\n]*\s+)(//[^\n]+\n)+(?=\n)` and JSONata's `'(\\|\\'|[^'])*'`.

## Files of real projects

`TestCorpus` compares each language with chroma on files of 44 published projects, which `testdata/corpus/SOURCES` lists with their commits. Two of them, GitHub's linguist and Pygments, hold samples sorted by language, so they reach languages the others lack. The files stay out of git; the script fetches them, and run again it goes on where it stopped.

```sh
testdata/corpus/fetch.sh DIR
REGLEX_CORPUS=DIR go test -count=1 -v -timeout 7200s -run '^TestCorpus$' .
```

It takes at most 40 files of a language, or `REGLEX_CORPUS_FILES`, chosen by a hash of their paths, so every run takes the same. `testdata/corpus/SUMS` holds a hash of the files taken with 40 and with 600, and the test fails when they differ. It leaves out files over 100,000 bytes and those that are not UTF-8. With the tags `gen` and `c` it checks the generated Go and C.
