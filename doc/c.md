# Lexers as C

reglex writes each lexer as C as well as Go. The C runs without Go: `crt/` holds the runtime, `reglex.h` and `rt.c`, which do what package `rt` does. That covers the state a matcher works in, chroma's loop of states, its delegation and emitters, and the instructions of a rule too large to write as code. Any language can call the lexers through the C ABI, and Clang can compile them to wasm.

Each rule becomes C in the shape of the Go that `doc/go.md` describes. Every instruction a run can come to has a label, a jump is a `goto`, and a run that fails takes the last branch off the stack and goes back to it through a `switch` on its instruction. Go's `goto` and C's are the same here, so the two backends share their analyses: the runs of characters, the first characters of each branch and the exact sets.

A token is a type, chroma's `TokenType` number, and a span of a buffer. Buffer 0 is the text `rx_tokens` was given. The runtime adds a buffer for each text it makes: one with a newline added for a lexer that ensures one, the Other text it gives a delegate, and the tokens of a host's lexer. A text is an array of code points, `int32_t`, so a span counts characters.

A call to a lexer goes through `rx_run.resolve`, which gives a lexer of the library or a host's lexer by a number of its own. Without a resolver, `rx_find_lexer` finds a lexer of the library by its name or an alias, as it is or else in lower case, as chroma's registry does. It does not go on to match file names, as the registry does last. The host lexes its texts through `rx_run.hostlex`, eg chroma's lexers written in Go, such as HTTP.

Where chroma panics, eg on a call to a lexer that does not exist, `rx_tokens` returns -1 and sets `rx_run.trouble`. `rx_run_free` clears it, so one `rx_run` can lex text after text.

## Bounds

Two bounds are the C's own, and passing one gives trouble too.

Calls inside each other go at most 1,024 deep, or `rx_run.maxdepth`. Each takes some 600 bytes of the C stack, which would overflow with no way to report it. A text can ask for more: RPMSpec lexes the rest of a line after `Name:` with itself, so `Name:` 20,000 times on one line overflowed a stack of 8 MB before the bound. chroma lexes such a text, since Go's stack grows to 1 GB. A caller with a small stack, eg a thread or wasm, sets `maxdepth` lower.

A text holds at most 2^30 characters, `RX_MAX_TEXT`, so that every position fits in an `int32_t`.

A number in the text that is no code point, eg -1, is safe, but its tokens may differ with `RX_SIMD` and without. Memory that runs out ends the process through `abort`.

## Writing

```
reglex c -C DIR OUT
cc -std=c11 -O3 -c OUT/*.c
```

`reglex c` writes every XML file in `DIR` as `OUT/NAME.c`, where `NAME.xml` is the file and `NAME` is made a C name, eg `c_.c` for `c#.xml`. Beside them it writes `tables.c`, the token types and Unicode tables the runtime takes from the Go and chroma that reglex was built with, and `all.c`, the list of the lexers written, with their names and aliases, which `rx_find_lexer` searches. It copies the runtime, `reglex.h` and `rt.c`, so `OUT` builds with a C compiler and nothing of reglex. reglex does not compile: the compiler, its flags and the target, eg wasm, are the caller's.

`--code-states=N` writes the automata of at most N states as C code, and the larger ones as rows of cells, which the runtime's loop follows. It trades build time for speed: `max` writes all as code, and the default is 1,250. 0 writes none as code and all as tables, which take half the room of rows and more time. All three forms note where the groups of a rule lie, so a rule needs its matcher in none of them. Where an automaton under the cap would have to leave rules to their matchers, reglex writes the larger one that follows them as rows. TestWriteC takes the same values in `REGLEX_CODE_STATES`.

`--lang=NAME` writes only the lexer of that name, alias or XML file, and may be repeated. The lexers it delegates to or calls by a fixed name are written too, and theirs, eg CSS, HTML, JavaScript and Ruby for ERB. A call to a name no XML file has is reported on stderr, for the host to answer. A name that comes from the text, eg of a code block in Markdown, cannot be known: name the lexers such texts need, or the block is lexed as chroma lexes one of an unknown language.

`-DRX_SIMD` no longer makes the lexers faster at the median, see "SIMD picked at run time" below. With it the runtime tests 16 characters at a time where a loop takes a run of ASCII characters, through the byte shuffle of SSSE3, a feature of x86 CPUs since 2006. It checks the CPU at run time and tests one character at a time where SSSE3 is missing, so one build runs on every x86 CPU. On other CPUs and compilers than gcc and Clang the flag changes nothing. The tokens are the same with it and without.

A file that does not translate is reported and the rest are written, as with `dump`. So is a file whose C name another file or the runtime already has, eg `rt.xml`; the first in order is written. All 320 take 13 s.

### Compilers and flags

`-O3` takes a median 0.978 of the time of `-O2`, and no language gets slower. The tests build with `-O2`, as do the timings elsewhere in these docs.

For a program that ships, gcc's profile feedback takes 0.942. gcc builds the program once with counters, the program lexes typical files, and gcc builds it again with what it counted. With `main.c` a program that lexes the files it is given:

```
gcc -std=c11 -O2 -fprofile-generate -IOUT -c main.c OUT/*.c
gcc -fprofile-generate *.o -o train
./train FILES
gcc -std=c11 -O2 -fprofile-use -IOUT -c main.c OUT/*.c
gcc *.o -o main
```

Both compile steps run in one directory, since gcc finds the counts by the names of the object files. Train on files of every language the program lexes, for gcc treats code that never ran as rare.

The table gives the times over `gcc -O2`, on 2026-12-23 at b1aa760: gcc 14.2 and clang 19.1.7, 23 languages on 1 MB of files each, on one performance core of a Core Ultra 5 125H. Each figure is a median of three rounds with three orders of functions, and the median spread was 0.9%. The profiles came from other files than the timed ones, 1.5 MB per language. Every build gave the same tokens.

| Build | Median | Least | Most |
|---|---|---|---|
| gcc -O1 | 1.069 | 0.973 | 1.162 |
| gcc -Os | 1.390 | 1.232 | 1.783 |
| gcc -O3 | 0.978 | 0.938 | 1.003 |
| gcc -O2 -march=native | 1.001 | 0.943 | 1.032 |
| gcc -O2, BOLT | 0.971 | 0.897 | 0.999 |
| gcc -O2, profile | 0.942 | 0.882 | 0.993 |
| gcc -O2, profile, BOLT | 0.944 | 0.884 | 1.003 |
| clang -O1 | 0.987 | 0.898 | 1.206 |
| clang -O2 | 0.970 | 0.896 | 1.184 |
| clang -O3 | 0.963 | 0.899 | 1.167 |
| clang -O2 -march=native | 0.972 | 0.894 | 1.194 |
| clang -O2, BOLT | 0.961 | 0.873 | 1.140 |
| clang -O2, profile | 0.941 | 0.869 | 1.124 |
| clang -O2, profile, BOLT | 0.936 | 0.867 | 1.117 |

BOLT, LLVM's tool that reorders a linked program by a recorded run, gains 3% on a plain gcc build and next to nothing on top of a profile. clang compiles in half the time of gcc, but its HTML lexer is slower in every build. The branch misses stay within 3% in all of them.

`-O3` gains nothing on top of a profile. It was timed later, at 47ff3aa, on the same 23 languages and with the same training files, in three rounds with a median spread of 0.7%. The figures are times over `gcc -O2` of that commit, whose own steps leave a profile less to gain.

| Build | Median | Least | Most | Build time |
|---|---|---|---|---|
| gcc -O3 | 0.980 | 0.935 | 1.020 | 113 s |
| gcc -O2, profile | 0.955 | 0.918 | 1.008 | 283 s |
| gcc -O3, profile | 0.955 | 0.907 | 1.013 | 509 s |

### WebAssembly

Clang builds the C for wasm32 as it is. With Debian's `wasi-libc`, `lld` and `libclang-rt-dev-wasm32`:

```
clang --target=wasm32-wasi -O2 -IOUT main.c OUT/*.c -Wl,-z,stack-size=8388608 -o main.wasm
```

The linker gives a program 64 KiB of stack by default. Nested calls need up to 1,024 times some 600 bytes in the native build, so give it more or lower `maxdepth`.

The wasm takes a median 1.46 times the native time in node 20 and 1.62 times in wasmtime 52, and gives the same tokens. This was timed at 47ff3aa on the 25 languages of [bench.md](bench.md), against clang 19 `-O2` for the machine itself, in three rounds with a median spread of 0.4%. In node the least is 1.21 for Bash and Nix and the most 2.27 for Java; in wasmtime 1.49 for Go and 1.99 for HTML and YAML. The time to compile the module is not in these figures: wasmtime takes 2 s for it ahead of time.

The module holds 44 lexers in 40.1 MB, 4.5 MB with gzip. The native program is 43.4 MB. Clang takes 107 s to build it on 16 threads, against 47 s for the native one.

## Checking

```
REGLEX_C=$PWD/clexers go test -count=1 -run '^TestWriteC$' -timeout 1800s .
go test -tags c -count=1 -v -timeout 3600s .
```

The first writes the same tree as `reglex c` to `clexers/`, which `.gitignore` keeps out of git, and builds it into `clexers/libreglex.a` with `CC`, by default `cc`, and with the flags in `REGLEX_CFLAGS` besides its own. The second runs the four checks on the C lexers through package `native`, the cgo glue, with chroma's lexers written in Go as the host's.

The 320 lexers are 9,361,351 lines of C and 146 MB of code and tables, on 2026-12-23 at the default cap. gcc 14 took 5 min 55 s to build them with `-O2` on the 18 threads of a Core Ultra 5 125H, with the writing of the C included.

## Fuzzing

`crt/fuzz.c` is a target for libFuzzer, Clang's fuzzer, which feeds a program mutated texts and keeps those that reach new code. The target lexes each text and checks that every token lies in its buffer, under the address and undefined-behaviour sanitizers. The first two bytes of a text pick the lexer, unless `REGLEX_FUZZ` names one.

```
reglex c -C DIR --code-states=0 OUT
clang -std=c11 -O1 -g1 -w -fsanitize=fuzzer,address,undefined -fno-sanitize-recover=undefined -IOUT crt/fuzz.c OUT/*.c -o fuzz
mkdir corpus && ./fuzz -fork=8 -timeout=20 -max_len=4096 -max_total_time=1800 corpus
```

All 320 lexers take 217 s to build on 14 threads of a Core Ultra 5 125H, one file per `clang`. With automata as code the sanitizers take far longer.

On 2026-12-22 each of chroma's 729 samples went through each of the 320 lexers in this build, 233,280 texts, and nothing faulted. 25 lexers that delegate, call others or have large automata ran the same samples under Clang's memory sanitizer, which finds reads of memory never written, without a fault.

The same day the fuzzers ran 35 minutes with calls found by alias, after 17 and 12 minutes before that. No input crashed, ran out of memory or took over 20 s. The coverage is what libFuzzer counts at the end, edges of the code reached.

| Build | Processes | Texts, 35 minutes | Texts before | Edges |
|---|---|---|---|---|
| all 320 lexers, automata as tables | 5 | 848,565 | 583,858 | 116,360 |
| 27 lexers, automata of at most 1,000 states as code, `RX_SIMD` | 4 | 1,309,370 | 518,713 | 78,396 |

The first build has 2,254,860 edges, so the fuzzer reached 5% of them: most lexers saw a few thousand texts. A longer run may find more.

On 2026-12-23 the same two builds, made from 47ff3aa, went on from the corpora of the day before for 80 minutes. The first lexed 2,622,618 texts and the second 5,558,876. No input crashed, ran out of memory or took over 20 s.

## Against chroma v3.1.1, 2026-12-18

The four checks run on the C lexers with the tag `c`. No output differs from chroma.

| Check | Comparisons | Differ | Left out |
|---|---|---|---|
| each language on its own samples | 720 | 0 | 0 |
| each language on every language's samples, 250 MB | 233,280 | 0 | 25 |
| each language on texts generated from its own rules | 48,000 | 0 | 0 |
| each rule at each position of a text, with the groups it captures | 8,580,157 | 0 | 0 |

The checks ran again on 2026-12-19 on a Core Ultra 5 125H, after reglex stopped capturing groups that nothing reads. No output differed, and chroma gave up on 18 texts.

The 25 left out are texts chroma gives up on under the load of a full run, as `doc/checks.md` describes. On two of them, a C match ran out of steps too: Fortran's string rule on a WebAssembly text and JSONata's `'(\\|\\'|[^'])*'` on a TLA+ text.

On the 720 samples, one run after another on all 8 threads of a Core Ultra 5 125H, chroma takes 1.59 s, the instructions 0.78 s, the generated Go 0.54 s and the generated C 0.41 s. The 54 rules written as instructions run in the C runtime's VM, as they run in Go's.

## Against the generated Go, 2026-12-22

With the tags `gen` and `c`, `BenchmarkFiles` times the C lexers beside chroma and the generated Go in two ways. `c-cgo` is what a Go caller pays: the text goes to C as code points and the tokens come back as Go strings. `c` times the lexing in C alone, on text already in C, with the tokens left in C.

At reglex eb02379 the C lexers lack the speed work the Go lexers got after e041898. On alpha1, pinned to its 8 performance threads, as medians of five runs on `testdata/bench`, `c` took a median 2.34 times the generated Go's time, from 1.18 for HTML to 8.25 for Markdown, and `c-cgo` 3.25 times. Markdown, CSS and Ruby took the longest, at 7.7 to 8.3 times.

```
REGLEX_GO=$PWD/lexers go test -count=1 -run TestWriteGo .
REGLEX_C=$PWD/clexers go test -count=1 -run '^TestWriteC$' -timeout 1800s .
REGLEX_BENCH=testdata/bench go test -tags 'gen c' -run '^$' -bench Files .
```

The four checks passed under the tag `c` at eb02379 in 1,507 s on alpha1, where TestWriteC built the C lexers in 80 s.

## The speed work of the Go target in C, 2026-12-22

From 325b58e to 8b8e3c3 the C lexers took the Go target's speed work step by step, except chunks. Each step was timed on alpha1 against the generated Go of 79e42fc: 10 rounds, each round timing every step's `c` side in turn, pinned to the 8 performance threads, once the load was below 1. The figures are medians of the C's time over the generated Go's on `testdata/bench`; the median spread of a language's 10 rounds was 4.4 to 6.5%.

| Step | Commit | C over Go | Least | Most |
|---|---|---|---|---|
| Before, at 79e42fc | | 2.30 | 1.17 HTML | 8.24 Markdown |
| Lists of rules by first character, runs of one character, emit kinds | 325b58e | 1.54 | 1.12 PHP | 7.40 CSS |
| Plain loops, inline cuts, word tries | 6b8623f, automaton off | 1.14 | 0.86 XML | 4.48 Markdown |
| The automaton | 6b8623f | 0.58 | 0.47 TOML | 1.25 Markdown |
| Bygroups tokens as code | 8b8e3c3, automata as tables | 0.57 | 0.48 Bash | 1.29 Markdown |
| Automata of at most 1,000 states as code | 8b8e3c3 | 0.46 | 0.37 TOML | 1.02 Markdown |

The C now takes a median 0.46 times the generated Go's time, and less than it on every bench language but Markdown, where the two are level. The automaton gives the most: it halves the time of every language, and takes Python from 2.97 to 0.58 times Go and Ruby from 4.10 to 0.58. Bygroups tokens as code change only HTML, from 0.62 to 0.50; elsewhere they are within the spread.

The automata as code cost in the build. gcc 12 with `-O2` took 38 min for `css.c` with automata of up to 6,000 states as code, Go's cap, against 10 s at 1,000, so the C keeps its own cap, 1,000 then and 1,250 since 2026-12-23, which `--code-states` sets. At 1,000 the C is 7.8 M lines, and TestWriteC writes and builds it on alpha1 in 230 s, against 82 s with the automata as tables.

At 1,000, 71 of the 2,084 automata stay tables, in 48 lexers, among them CSS, SCSS and Stylus with four each. What they would gain as code is unmeasured.

## SIMD, 2026-12-22

`RX_SIMD` and its three parts, `RX_SIMD_RUN`, `RX_SIMD_TAKE` and `RX_SIMD_DFA`, were timed on alpha1 like the steps above: 10 rounds of six builds, against the generated Go. Every build passed the four checks under the tag c, the plain one and the one with `RX_SIMD` on in full; a build with one part alone runs a subset of that code.

| Build | C over Go | Least | Most |
|---|---|---|---|
| 8b8e3c3 | 0.45 | 0.36 TOML | 1.04 Markdown |
| Plain, without `RX_SIMD` | 0.46 | 0.33 TOML | 1.02 Markdown |
| `RX_SIMD_RUN` | 0.47 | 0.34 TOML | 1.07 Lua |
| `RX_SIMD_TAKE` | 0.46 | 0.34 TOML | 1.04 Markdown |
| `RX_SIMD_DFA` | 0.42 | 0.28 TOML | 1.01 Markdown |
| `RX_SIMD` | 0.42 | 0.29 TOML | 1.06 Markdown |

The gain is the automaton's: its loop over a state's characters takes XML from 0.44 to 0.30 times Go and JSON from 0.42 to 0.32. A run of one character and a loop that need not give back gain nothing beyond the spread, since the runs they take on these texts are short.

The part switches and the compile-time choice timed here are gone: `RX_SIMD` is the one switch and picks the scan at run time, as the next section tells.

Lua took 1.00 times Go in the plain build against 0.43 at 8b8e3c3, where nothing in its code changed. It did not show outside the Go test binary: built alone on alpha1, the Lua lexer took 55.8 µs a run against 54.3. The plain build with `-falign-loops=32` took Lua back to 0.46. A change in where the code of a 9.4 M-line library lands can move a language that far, so one language's figure in one build is not evidence of a change in its code.

## SIMD picked at run time, 2026-12-22

gcc does not inline a function built for SSSE3 into code that is not, so the run-time choice costs a call per scan. It was timed on alpha1, on one performance thread of a Core Ultra 5 125H, in C alone with `perf stat`. The figures are cycles over the plain build's, medians over the languages; wall time agreed.

| Text | SSSE3 at compile time | Picked at run time |
|---|---|---|
| The 25 files of `testdata/bench`, repeated, 10 rounds | 0.928 | 0.934 |
| 4 MB of different files for each of ten texts, 3 rounds | 0.909 | 0.928 |

On 4 MB, picked at run time, the least is 0.83 for JSON and the most 1.01 for one of two YAML texts. C takes 0.95, XML 0.87 and CSS 0.99.

On the YAML file of `testdata/bench` SIMD is slower, 1.40 times plain. That comes from the repeats: the CPU's branch predictor learns a 12 kB file lexed thousands of times, so the plain build misses 209 of 99,826 branches a run and its branch on every character looks free. On 4 MB of YAML the plain build misses 98 branches per kB and SIMD 59.

The same holds for every lexer timed on `testdata/bench`: its figures are for texts the CPU has learned, and a file read once takes longer.

Since 2404862, on 2026-12-23, the plain scan looks up a byte per character, and `RX_SIMD` gains nothing over it at the median. On the 25 languages of [bench.md](bench.md), in three rounds with a spread of 0.5%, it takes 1.010 of the plain build's time. The least is 0.885 for Makefile and the most 1.170 for MySQL; XML takes 0.992 and JSON 1.102. It still mispredicts 35% fewer branches, but each scan costs a call and what follows waits for its result. The tables above are from before.

An AVX2 scan, 32 characters at a time, is not written. From the lengths of the runs on `testdata/bench` it would save an estimated median 0.3% of cycles, and 3% at most.
