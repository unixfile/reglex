# Lexers as C

`reglex c` writes lexers as C that builds with a C compiler alone, without Go. Any language can call them through the C ABI, and Clang can compile them to wasm.

The generated C is checked on Linux with gcc and Clang. Apple's systems are not a target: nothing here has run on macOS or iOS, since the project has no Mac.

## Ready-made

[The downloads](https://reglex.frans.sh/downloads.html) have every lexer as C, each alone with those it calls or all at once. They are what the command below writes.

## Writing

```sh
reglex c --all OUT
cc -std=c99 -O3 -c OUT/*.c
```

`reglex c` writes each lexer as `OUT/NAME.c`, where `NAME` is made a C name, eg `c_.c` for `c#`. Beside them it writes `tables.c`, the token types and Unicode tables the runtime takes from the versions of Go and chroma that reglex was built with, and `all.c`, the list of the lexers written, with the names, aliases and patterns of file names that `rx_find_lexer` and `rx_match_filename` search. It copies the runtime, `reglex.h` and `rt.c`, so `OUT` builds with a C compiler and nothing of reglex. `rx_version` is the version of reglex that wrote them, eg `"v0.3.0"`. reglex does not compile: the compiler, its flags and the target, eg wasm, are the caller's. `LICENSE.reglex` holds the licenses of reglex, chroma and Pygments: pass it on with the code.

`--code-states=N` writes the automata of at most N states as C code, and the larger ones as rows of cells, which the runtime's loop follows. It trades build time for speed: `max` writes all as code, and the default is 1,250. 0 writes none as code and all as tables, which take half the room of rows and more time. All three forms note where the groups of a rule lie, so a rule needs its matcher in none of them. Where an automaton under the cap would have to leave rules to their matchers, reglex writes the larger one that follows them as rows. TestWriteC takes the same values in `REGLEX_CODE_STATES`.

The lexers that one delegates to or calls by a fixed name are written too, and theirs, eg CSS, HTML, JavaScript and Ruby for ERB. reglex names them on stderr. A call to a name that no lexer has is reported there too, for the host to answer. A name that comes from the text, eg of a code block in Markdown, cannot be known: name the lexers such texts need, or the block is lexed as chroma lexes one of an unknown language.

A lexer of your own is an XML file in chroma's form, eg `mine.xml`. The lexers it calls come from the XML files beside it, or else from chroma's. Where files come from two directories, a file on the command line wins over one of its name elsewhere, and then the directory named first wins. With `--all`, a file takes the place of chroma's lexer of its name, so `reglex c --all OUT json.xml` writes chroma's lexers with a JSON of your own.

A name that chroma lacks, or a file that is missing or is neither a lexer nor a theme, keeps everything from being written. A lexer that does not translate is reported and the rest are written. So is a file whose C name another file or the runtime already has, eg `rt.xml`; the first in order is written. All 320 take 13 s.

## Calling

This prints the type of each token and where it starts and ends, in characters:

```sh
reglex c out json

cat >main.c <<'EOF'
#include <stdio.h>
#include "reglex.h"

int main(void) {
	static char text[1 << 20];
	size_t size = fread(text, 1, sizeof text, stdin);

	rx_run r = {0};
	if (rx_tokens_utf8(&r, rx_find_lexer("json"), text, size) != 0) {
		fprintf(stderr, "%s\n", r.trouble);
		return 1;
	}
	for (int32_t i = 0; i < r.out.n; i++)
		printf("%d %d to %d\n", r.out.t[i].type, r.out.t[i].start, r.out.t[i].end);
	rx_run_free(&r);
}
EOF

cc -std=c99 -O2 -Iout main.c out/*.c
echo '{"a": 1}' | ./a.out
```

For HTML, `rx_html` takes the same `rx_run` in place of the loop. It gives a `<pre class="chroma">` with an element for each line. With 0 in place of 1 it gives the tokens alone:

```c
char *html = rx_html(&r, 1, NULL);
puts(html);
free(html);
```

The HTML is the same as chroma's formatter gives with classes, so [the themes](themes.md) fit it.

A token is a type, chroma's `TokenType` number, and a span of a buffer. Buffer 0 is the text as `rx_tokens_utf8` decoded it. Each byte of bad UTF-8 is U+FFFD there, and `\r\n` and `\r` are `\n`, as in chroma. The runtime adds a buffer for each text it makes: one with a newline added for a lexer that ensures one, the Other text it gives a delegate, and the tokens of a host's lexer. A text is an array of code points, `int32_t`, so a span counts characters.

A caller that has code points already gives them to `rx_tokens`, which leaves `\r` as it is. The text of a token `t` is `r.bufs[t.buf].text` from `t.start` to `t.end`.

A call to a lexer goes through `rx_run.resolve`. It returns either a lexer of the library or a number that stands for a lexer of the host. Without a resolver, `rx_find_lexer` finds a lexer of the library by its name or an alias. It tries the name as given, then in lower case, as chroma's registry does. The registry matches file names last. `rx_find_lexer` does not, but `rx_match_filename` does. A resolver gets a NUL in a name as the bytes C0 80. The host's lexers, eg chroma's lexers written in Go, are called through `rx_run.hostlex`.

`rx_match_filename("src/main.go")` gives the lexer for a file by its name, or `NULL`. It follows chroma's `lexers.Match`: it takes the name after the last `/`, passes over the suffix of a backup, eg `.orig`, and where several lexers match, eg on `*.h`, takes the one of the higher priority. The name is UTF-8. It never reads the file, and it knows only the lexers written to `OUT`, so with fewer of them a name can give another lexer than chroma does.

Three languages of chroma are missing: Haxe, HTTP and Raku, which chroma writes in Go. `rx_find_lexer` gives `NULL` for them, and a Markdown block of one is lexed as one of an unknown language, unless `resolve` and `hostlex` supply a lexer. [departures.md](departures.md) lists every difference from chroma.

Where chroma panics, eg on a call to a lexer that does not exist, `rx_tokens` returns -1 and sets `rx_run.trouble`. `rx_run_free` clears it, so one `rx_run` can lex text after text.

## Bounds

Two bounds belong to the C version alone, and passing one gives trouble too.

Calls inside each other go at most 1,024 deep, or `rx_run.maxdepth`. Each takes up to some 700 bytes of the C stack with `-O2`, so the default fits in 1 MiB, and up to 1,700 without optimization. A stack that is too small overflows with no way to report it. A text can ask for more: RPMSpec lexes the rest of a line after `Name:` with itself, so `Name:` 20,000 times on one line overflowed a stack of 8 MB before the bound. chroma lexes such a text, since Go's stack grows to 1 GB. A caller with a small stack, eg a thread or wasm, sets `maxdepth` lower.

A text holds at most 2^30 characters, `RX_MAX_TEXT`, so that every position fits in an `int32_t`.

A number in the text that is no code point, eg -1, is safe. Memory that runs out ends the process through `abort`.

## Compilers and flags

`-O3` takes a median 0.978 of the time of `-O2`, and no language gets slower. The tests build with `-O2`, as do the timings elsewhere in these docs.

For a program that ships, gcc's profile feedback takes 0.942. gcc builds the program once with counters, the program lexes typical files, and gcc builds it again with what it counted. With `main.c` a program that lexes the files it is given:

```sh
gcc -std=c99 -O2 -fprofile-generate -IOUT -c main.c OUT/*.c
gcc -fprofile-generate *.o -o train
./train FILES
gcc -std=c99 -O2 -fprofile-use -IOUT -c main.c OUT/*.c
gcc *.o -o main
```

Both compile steps run in one directory, since gcc finds the counts by the names of the object files. Train on files of every language the program lexes, for gcc treats code that never ran as rare.

The figures of this section are trials: the scripts that made them are not in the repository. The table gives the times over `gcc -O2`, on 2026-12-23 at b1aa760: gcc 14.2 and clang 19.1.7, 23 languages on 1 MB of files each, on one performance core of a Core Ultra 5 125H. Each figure is a median of three rounds with three orders of functions, and the median spread was 0.9%. The profiles came from other files than the timed ones, 1.5 MB per language. Every build gave the same tokens.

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

The C version has no scan for one kind of CPU. One with SSSE3, behind the switch `RX_SIMD`, read 16 characters at a time until 2026-12-23. It was dropped when the plain scan got a table of bytes: it then took a median 1.010 of the plain time, as [speed.md](speed.md) tells.

### A small library

For a library that others download, eg in a package for a script language, size may count more than the last tenth of speed. These steps write all automata as tables, compile the lexers for size and the runtime for speed, and let LLVM's linker keep one copy of the tables that lexers have in common:

```sh
reglex c --all --code-states=0 OUT
for f in OUT/*.c; do
	case $f in
	*/rt.c | */tables.c | */all.c) set -- -O2 ;;
	*) set -- -Os -fvisibility=hidden ;;
	esac
	gcc -std=c99 "$@" -fPIC -fdata-sections -ffunction-sections -fno-asynchronous-unwind-tables -c "$f" -o "${f%.c}.o"
done
gcc -shared -s -fuse-ld=lld -Wl,--icf=all -Wl,--ignore-data-address-equality -o libreglex.so OUT/*.o
```

With all 320 lexers the library is 55.0 MB and 8.9 MB with `gzip -9`, on 2026-12-28 at e419a48 with gcc 14.2 and lld 19.1.7. GNU's linker, which folds nothing, gives 70.0 MB. A program finds the lexers with `rx_find_lexer`, since the library does not export their own names.

In a trial that day on eight common languages, automata as tables took 1.09 to 1.25 times as long as the default, with the writing of HTML included.

## WebAssembly

Clang builds the generated C for wasm32 as it is. With Debian's `wasi-libc`, `lld` and `libclang-rt-dev-wasm32`:

```sh
clang --target=wasm32-wasi -O2 -IOUT main.c OUT/*.c -Wl,-z,stack-size=8388608 -o main.wasm
```

The linker gives a program 64 KiB of stack by default. Nested calls need up to 1,024 times some 700 bytes in the native build, so give it more or lower `maxdepth`.

In a trial of 2026-12-23, the wasm takes a median 1.46 times the native time in node 20 and 1.62 times in wasmtime 52, and gives the same tokens. This was timed at 47ff3aa on the 25 languages of [bench.md](bench.md), against clang 19 `-O2` for the machine itself, in three rounds with a median spread of 0.4%. In node the least is 1.21 for Bash and Nix and the most 2.27 for Java; in wasmtime 1.49 for Go and 1.99 for HTML and YAML. The time to compile the module is not in these figures: wasmtime takes 2 s for it ahead of time.

The module holds 44 lexers in 40.1 MB, 4.5 MB with gzip. The native program is 43.4 MB. Clang takes 107 s to build it on 16 threads, against 47 s for the native one.

### One module for each language

[wasm/](../wasm) builds the npm package `reglex-wasm`. Each lexer is a module of its own, and every call to another lexer goes through `rx_run.resolve` and `rx_run.hostlex` to `wasm/reglex.js`, which loads a module when a text first calls it. So no lexer is in the package twice.

`wasm/package.py` builds it with clang. With `--wasm-opt` it also runs `wasm-opt` of [Binaryen](https://github.com/WebAssembly/binaryen) on each module, as a release does. That makes them a little smaller.

The automata are tables there, and the lexers are compiled with `-Os`. In a trial with automata as code, node still ran Python, Ruby and TypeScript several times slower after 3 s, probably since V8 was compiling their large functions.

The runtime is built with `RX_ORIGIN`. Each buffer that the lexers made then has `from`, where in the given text each of its characters lies. The wrapper needs that to give positions in the text for a token of a delegate, eg the HTML around ERB's code.

## How the C code is made

`crt/` holds the runtime, `reglex.h` and `rt.c`, which do what package `rt` does for Go. That covers the state a matcher works in, chroma's loop of states, its delegation and emitters, and the instructions of a rule too large to write as code.

Each rule becomes C in the shape of the Go code that [go.md](go.md) describes. Every instruction a run can come to has a label, a jump is a `goto`, and a run that fails takes the last branch off the stack and goes back to it through a `switch` on its instruction. Go's `goto` and C's are the same here, so the two backends share their analyses: the runs of characters, the first characters of each branch and the exact sets.

## Checking

```sh
REGLEX_C=$PWD/clexers go test -count=1 -run '^TestWriteC$' -timeout 1800s .
go test -tags c -count=1 -v -timeout 3600s .
```

The first writes the same tree as `reglex c` to `clexers/`, which `.gitignore` keeps out of git, and builds it into `clexers/libreglex.a` with `CC`, by default `cc`, and with the flags in `REGLEX_CFLAGS` besides its own. The second runs the checks on the C lexers through package `native`, the cgo glue, with chroma's lexers written in Go as the host's. [checks.md](checks.md) has the result.

The 320 lexers and the runtime are 9.2 million lines of C on 2026-12-29, at the default cap. On 2026-12-23 they were 146 MB of code and tables, and gcc 14 took 5 min 55 s to build them with `-O2` on the 18 threads of a Core Ultra 5 125H, with the writing of the C code included.

## Fuzzing

`crt/fuzz.c` is a target for libFuzzer, Clang's fuzzer, which feeds a program mutated texts and keeps those that reach new code. The target lexes each text and checks that every token lies in its buffer, under the address and undefined-behaviour sanitizers. The first two bytes of a text pick the lexer, unless `REGLEX_FUZZ` names one.

```sh
reglex c --all --code-states=0 OUT
clang -std=c99 -O1 -g1 -w -fsanitize=fuzzer,address,undefined -fno-sanitize-recover=undefined -IOUT crt/fuzz.c OUT/*.c -o fuzz
mkdir corpus && ./fuzz -fork=8 -timeout=20 -max_len=4096 -max_total_time=1800 corpus
```

All 320 lexers take 217 s to build on 14 threads of a Core Ultra 5 125H, one file per `clang`. With automata as code the sanitizers take far longer.

On 2026-12-22 each of chroma's 729 samples went through each of the 320 lexers in this build, 233,280 texts, and nothing faulted. 25 lexers that delegate, call others or have large automata ran the same samples under Clang's memory sanitizer, which finds reads of memory never written, without a fault.

The same day the fuzzers ran 35 minutes with calls found by alias, after 17 and 12 minutes before that. No input crashed, ran out of memory or took over 20 s. The coverage is what libFuzzer counts at the end, edges of the code reached.

| Build | Processes | Texts, 35 minutes | Texts before | Edges |
|---|---|---|---|---|
| all 320 lexers, automata as tables | 5 | 848,565 | 583,858 | 116,360 |
| 27 lexers, automata of at most 1,000 states as code, SSSE3 scan | 4 | 1,309,370 | 518,713 | 78,396 |

The first build has 2,254,860 edges, so the fuzzer reached 5% of them: most lexers saw a few thousand texts. A longer run may find more.

On 2026-12-23 the same two builds, made from 47ff3aa, went on from the corpora of the day before for 80 minutes. The first lexed 2,622,618 texts and the second 5,558,876. No input crashed, ran out of memory or took over 20 s.

In the night after, a build of all 320 lexers, from the C code as of 9f3dbf2, went on from the first corpus for 13.5 hours, with 6 processes on a Core Ultra 5 125H, and lexed 23,740,804 texts. No input crashed or ran out of memory. Five took over 20 s, all in the first 65 minutes, when other work shared the machine. In a trial, one of the slow texts, with valid characters, took 0.26 ms in plain C with the normal limit on steps. This target sets a low limit, so a match gives up at each position, and the sanitizers slow it down further.

That build lacks the folding of case that 35ff385 gave the C version. On 2026-12-24 a build of 767365c lexed the 88,134 texts kept so far, then fuzzed on from them for 30 minutes with 12 processes, another 1,307,831 texts. No input crashed, ran out of memory or took over 60 s, the limit of that run.
