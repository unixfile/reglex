# Speed

Over 25 languages the generated Go takes a median 29 times fewer CPU cycles than chroma v3.1.1 and the generated C 170 times fewer. By wall time they are 45 and 125 times faster.

Cycles lead here because they count all the work. Go's garbage collector runs on other cores, so its work hardly shows in the wall time. With it the generated Go takes 60.7 cycles a byte, and 22.3 without.

Each round lexes about 1 MB of different files before any file comes back. A benchmark that repeats one small file lets the CPU learn its branches, and then shows speeds that a file read once does not reach. Docker has only 288 kB in the corpus, so its files come back sooner.

`BenchmarkCorpus` times chroma and the generated Go and C on at least 1 MB of different files per language, taken from the projects `testdata/corpus/SOURCES` lists. [speed.md](speed.md) holds the steps that made the lexers this fast.

Most timings in that file come from `testdata/bench`, one file of 10 to 57 kB per language lexed thousands of times, so they are of the kind a file read once does not reach.

The tables are for reglex 75c4e04 against chroma v3.1.1 on 2026-12-28, as medians of four rounds on a Core Ultra 5 125H, pinned to its 8 performance threads, with Go 1.27.1 and gcc 14.2. They are made from the recorded run, [bench/results/bench.txt](../bench/results/bench.txt), and "Running it" below repeats it.

## Cycles

cycles/B is CPU cycles per byte of text, summed over all threads, and misses/kB the branches the CPU mispredicted per 1,000 bytes. "chroma over Go" says how many times more cycles chroma takes.

The Go column is the tokens of `Tokenise`, collected. The next is `Spans`, which gives the same tokens as positions without strings. After it comes `SpansAppend`, which puts the spans in a list the program uses again. The generated C is timed in C alone, from code points to tokens.

| Language | kB | chroma, cycles/B | Go | Go, spans | Go, spans in a used list | C | chroma over Go | chroma over C | chroma, misses/kB | Go | C |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 1,001 | 1,200 | 40.8 | 21.2 | 9.32 | 9.09 | 29 | 132 | 2,069 | 146 | 121 |
| C | 1,016 | 2,586 | 77.3 | 35.8 | 15.4 | 13.7 | 33 | 189 | 4,822 | 248 | 184 |
| C# | 1,018 | 1,207 | 45.8 | 20.4 | 8.67 | 8.02 | 26 | 151 | 1,806 | 129 | 88.6 |
| C++ | 1,002 | 3,380 | 91.2 | 41.4 | 15.8 | 13.9 | 37 | 243 | 5,753 | 271 | 189 |
| CSS | 1,033 | 3,655 | 102 | 48.5 | 15.0 | 21.5 | 36 | 170 | 5,796 | 206 | 110 |
| Docker | 288 | 1,402 | 47.3 | 24.7 | 14.2 | 14.4 | 30 | 97 | 2,648 | 165 | 134 |
| Go | 1,017 | 2,156 | 73.4 | 29.8 | 8.97 | 8.89 | 29 | 243 | 3,736 | 195 | 124 |
| HTML | 1,001 | 1,335 | 59.9 | 26.4 | 7.13 | 6.08 | 22 | 219 | 2,384 | 90.7 | 17.9 |
| Java | 1,001 | 2,204 | 54.1 | 24.8 | 11.5 | 11.5 | 41 | 191 | 3,732 | 192 | 148 |
| JavaScript | 1,006 | 2,537 | 91.8 | 48.5 | 21.6 | 19.1 | 28 | 133 | 3,920 | 300 | 216 |
| JSON | 1,000 | 1,102 | 52.5 | 19.0 | 6.03 | 5.36 | 21 | 206 | 1,786 | 87.0 | 28.9 |
| Kotlin | 1,004 | 1,696 | 60.7 | 26.8 | 10.2 | 11.3 | 28 | 151 | 2,745 | 186 | 133 |
| Lua | 1,053 | 1,574 | 70.6 | 31.3 | 10.6 | 11.1 | 22 | 142 | 2,808 | 191 | 124 |
| Makefile | 1,000 | 1,616 | 66.3 | 32.9 | 17.9 | 17.6 | 24 | 92 | 2,862 | 241 | 193 |
| markdown | 1,001 | 4,862 | 28.1 | 19.3 | 13.9 | 15.3 | 173 | 319 | 7,179 | 189 | 170 |
| MySQL | 1,014 | 2,404 | 97.5 | 40.2 | 10.9 | 10.9 | 25 | 221 | 3,694 | 217 | 113 |
| Nix | 1,001 | 3,586 | 55.6 | 25.1 | 9.91 | 11.6 | 64 | 310 | 5,286 | 176 | 130 |
| PHP | 1,021 | 1,186 | 47.8 | 19.9 | 8.42 | 7.78 | 25 | 152 | 2,046 | 162 | 111 |
| Python | 1,056 | 3,920 | 77.2 | 34.7 | 12.2 | 12.1 | 51 | 323 | 6,871 | 246 | 164 |
| Ruby | 1,002 | 4,278 | 68.2 | 30.9 | 13.2 | 12.9 | 63 | 331 | 6,192 | 237 | 175 |
| Rust | 1,014 | 2,418 | 70.3 | 33.0 | 13.2 | 13.8 | 34 | 175 | 4,443 | 258 | 183 |
| TOML | 955 | 1,378 | 54.4 | 22.8 | 7.48 | 9.70 | 25 | 142 | 2,208 | 135 | 77.9 |
| TypeScript | 1,002 | 2,445 | 77.6 | 38.9 | 19.6 | 18.7 | 31 | 131 | 4,350 | 294 | 230 |
| XML | 1,012 | 398 | 21.7 | 10.0 | 4.52 | 4.89 | 18 | 81 | 772 | 56.4 | 35.0 |
| YAML | 1,008 | 786 | 35.9 | 17.8 | 11.0 | 9.30 | 22 | 84 | 1,294 | 159 | 115 |

The generated Go takes a median 29.4 times fewer cycles than chroma, from 18 times for XML to 173 for markdown. The generated C takes 170 times fewer, from 81 for XML to 331 for Ruby. `Spans` takes 60.3 times fewer than chroma, and a median 0.45 of the cycles of the tokens. `SpansAppend` takes 183 times fewer than chroma, and a median 0.42 of the cycles of `Spans`. The median spread of the four rounds was 1.7% for chroma, 2.5% for Go and 1.8% for C.

Docker and TOML have less than 1 MB in the corpus, so they are timed on all there is.

## Wall time

| Language | chroma, ns/B | Go | Go, spans | Go, spans in a used list | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|---|
| Bash | 208 | 4.66 | 3.01 | 2.08 | 2.10 | 45 | 99 |
| C | 453 | 8.40 | 4.91 | 3.44 | 3.15 | 54 | 144 |
| C# | 184 | 4.87 | 2.79 | 1.94 | 1.85 | 38 | 99 |
| C++ | 612 | 9.29 | 5.33 | 3.54 | 3.20 | 66 | 191 |
| CSS | 676 | 10.1 | 5.78 | 3.36 | 4.85 | 67 | 139 |
| Docker | 233 | 6.11 | 4.07 | 3.18 | 3.33 | 38 | 70 |
| Go | 385 | 6.81 | 3.35 | 2.00 | 2.02 | 57 | 190 |
| HTML | 181 | 5.67 | 2.93 | 1.59 | 1.39 | 32 | 130 |
| Java | 391 | 5.99 | 3.58 | 2.58 | 2.63 | 65 | 149 |
| JavaScript | 415 | 10.4 | 6.85 | 4.84 | 4.33 | 40 | 96 |
| JSON | 154 | 4.80 | 2.26 | 1.35 | 1.23 | 32 | 125 |
| Kotlin | 271 | 6.20 | 3.48 | 2.28 | 2.59 | 44 | 105 |
| Lua | 232 | 6.91 | 3.72 | 2.36 | 2.54 | 34 | 92 |
| Makefile | 265 | 7.96 | 5.27 | 4.01 | 4.05 | 33 | 65 |
| markdown | 842 | 4.45 | 3.61 | 3.10 | 3.45 | 189 | 244 |
| MySQL | 404 | 8.88 | 4.31 | 2.44 | 2.48 | 45 | 163 |
| Nix | 521 | 5.89 | 3.37 | 2.22 | 2.51 | 88 | 207 |
| PHP | 186 | 4.87 | 2.71 | 1.88 | 1.79 | 38 | 104 |
| Python | 772 | 7.69 | 4.29 | 2.74 | 2.77 | 100 | 278 |
| Ruby | 845 | 7.27 | 4.31 | 2.95 | 2.97 | 116 | 284 |
| Rust | 408 | 7.41 | 4.40 | 2.96 | 3.20 | 55 | 128 |
| TOML | 206 | 5.27 | 2.68 | 1.67 | 1.95 | 39 | 106 |
| TypeScript | 411 | 9.07 | 5.91 | 4.38 | 4.27 | 45 | 96 |
| XML | 52.8 | 2.39 | 1.42 | 1.01 | 1.06 | 22 | 50 |
| YAML | 135 | 4.48 | 2.97 | 2.45 | 2.03 | 30 | 66 |

By wall time the generated Go is a median 44.6 times faster than chroma, from 22 times for XML to 189 for markdown. The generated C is 125 times faster, from 50 for XML to 284 for Ruby. `Spans` is 77 times faster than chroma and takes a median 0.57 of the time of the tokens. The median spread of a time's four rounds was 1.2% for chroma, 1.9% for Go and 2.2% for C.

## Cycles without the garbage collector

chroma and the generated Go go from a source to a list of tokens, which the collector then has to read. The generated C has no collector. So each language was also timed with the collector off, `GOGC=off`, in rounds that took turns with the others.

| Language | chroma, cycles/B | Go | Go, spans | Go, spans in a used list | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|---|
| Bash | 882 | 16.9 | 12.7 | 9.43 | 9.30 | 52 | 95 |
| C | 1,974 | 29.5 | 20.6 | 15.2 | 13.7 | 67 | 144 |
| C# | 783 | 17.2 | 11.7 | 8.72 | 8.04 | 46 | 97 |
| C++ | 2,650 | 31.9 | 22.0 | 15.7 | 14.0 | 83 | 190 |
| CSS | 2,916 | 33.9 | 23.4 | 15.0 | 21.6 | 86 | 135 |
| Docker | 987 | 23.4 | 17.2 | 14.2 | 14.4 | 42 | 68 |
| Go | 1,667 | 22.3 | 13.8 | 8.98 | 9.13 | 75 | 183 |
| HTML | 747 | 18.9 | 11.8 | 7.16 | 6.05 | 39 | 123 |
| Java | 1,684 | 21.0 | 15.1 | 11.6 | 11.6 | 80 | 145 |
| JavaScript | 1,764 | 38.6 | 28.3 | 21.6 | 19.1 | 46 | 92 |
| JSON | 656 | 15.7 | 9.20 | 6.05 | 5.15 | 42 | 127 |
| Kotlin | 1,146 | 21.3 | 14.5 | 10.4 | 11.3 | 54 | 101 |
| Lua | 976 | 23.5 | 15.4 | 10.7 | 10.9 | 42 | 90 |
| Makefile | 1,114 | 29.7 | 22.4 | 17.9 | 17.4 | 37 | 64 |
| markdown | 3,676 | 19.0 | 15.9 | 13.9 | 15.3 | 194 | 240 |
| MySQL | 1,740 | 28.6 | 17.3 | 10.9 | 11.0 | 61 | 159 |
| Nix | 2,154 | 21.1 | 13.7 | 10.0 | 10.5 | 102 | 204 |
| PHP | 798 | 17.1 | 11.4 | 8.49 | 7.75 | 47 | 103 |
| Python | 3,395 | 26.0 | 17.7 | 12.2 | 12.2 | 131 | 279 |
| Ruby | 3,700 | 25.3 | 18.1 | 13.3 | 13.0 | 146 | 285 |
| Rust | 1,758 | 26.2 | 18.2 | 13.1 | 14.0 | 67 | 126 |
| TOML | 878 | 18.5 | 10.7 | 7.52 | 8.22 | 47 | 107 |
| TypeScript | 1,768 | 33.1 | 24.8 | 19.6 | 18.8 | 53 | 94 |
| XML | 223 | 8.78 | 5.94 | 4.47 | 4.54 | 25 | 49 |
| YAML | 585 | 17.1 | 12.7 | 10.8 | 8.65 | 34 | 68 |

With the collector off the generated Go takes a median 53.4 times fewer cycles than chroma and the generated C 123 times fewer. The collector weighs on chroma and more on the generated Go: 60.7 cycles per byte against 22.3 without it, at the median. `Spans` takes 26.8 with it and 15.4 without.

The wall time does not fall with the collector off: the generated Go takes 7.16 ns/B against 6.20. The median spread of these cycles' four rounds was 1.0% to 2.4%.

## Each way to use it

The speed of one call, as the medians of the 25 languages by wall time. chroma gives tokens at 2.6 MB/s, and 2.4 in the second run below:

| Call | Gives | MB/s | Times faster than chroma | From | To |
|---|---|---|---|---|---|
| reglex-go, `Tokenise` | tokens | 161 | 45 | 22 for XML | 189 for markdown |
| reglex-go, `SpansAppend` | spans | 408 | 119 | 52 for XML | 286 for Ruby |
| C | spans | 386 | 125 | 50 for XML | 284 for Ruby |
| reglex-ludicrous, `Tokenise` | tokens | 141 | 45 | 20 for XML | 168 for markdown |
| reglex-ludicrous, `SpansAppend` | spans | 395 | 133 | 61 for XML | 310 for Ruby |
| reglex-ludicrous, `SpansAppend` and `rt/html` | HTML | 209 | 75 | 32 for XML | 188 for markdown |
| JavaScript, `spans` | spans | 91 | 29 | 10 for XML | 86 for markdown |
| Python, `html` | HTML | 84 | 31 | 12 for XML | 91 for markdown |
| Ruby, `html` | HTML | 82 | 31 | 12 for XML | 95 for markdown |

A span is a type with a start and an end in the text. HTML is set against chroma's own HTML with classes, which it writes at 2.1 MB/s, and the rest against chroma's tokens. The generated C is timed without the decoding of UTF-8.

The figures for the generated Go and C are of the run above. [bench/calls.sh](../bench/calls.sh) timed the others and chroma beside them on the same files and the same CPU, on 2026-12-29, with Node 20.19, Python 3.13 and Ruby 3.3. So compare two rows of different runs only roughly. [bench/results/calls.txt](../bench/results/calls.txt) is its record, with the time of all threads too. This repeats it, in nine minutes there:

```sh
bench/calls.sh CORPUS OUT
```

Two runs on the same CPU model give the same result when these medians moved by at most 10%.

## Running it

[bench/run.sh](../bench/run.sh) does it all from a clone of the repository: it fetches the 44 projects into `CORPUS`, 7.5 GB, builds the lexers and times them. It needs Go, git and a C compiler, and a machine at rest, since it refuses to time when more than 1% of the CPU time is busy.

```sh
bench/run.sh --collector-off CORPUS OUT
bench/table.py < OUT/record.txt
bench/table.py --against=bench/results/bench.txt < OUT/record.txt
```

The run took 33 minutes there with the build, without the download. A run that you stop, or that finds the machine busy, keeps its finished rounds: the same command with `--resume` added goes on from there. `OUT/record.txt` holds what ran, on what and each round's times. The first `table.py` prints the tables of this page. The second compares the run with the recorded one. [bench/all.sh](../bench/all.sh) runs the checks and this timing unattended, as [checks.md](checks.md) describes.

Two runs give the same result when the multiple of chroma's cycles moved by at most 3% at the median of the languages and 10% for one language, on the same CPU model. Five runs on the machine above, from 2026-12-24 to 2026-12-25, moved by at most 1.8% at the median and 6.3% for one language between two runs of the same lexers. `table.py` shows how far the wall time moved and does not judge it, unless a record lacks cycles. On another CPU model it judges neither. The versions of Go and the C compiler are in the record and are not pinned.

The benchmark, `BenchmarkCorpus`, takes a language's files in the order of a hash of their paths, until it has 1,000,000 bytes. 43 languages have that much; the rest take all they have. `testdata/corpus/SUMS` holds a hash of the files taken for each language, and the run fails when they differ. `--lang=NAME` times one language, `--all-langs` every one with files and `--rounds=N` sets the rounds, 4 by default.

The record also says how often, and for how many ms, heat slowed the CPU down in each part of the run. The figures come from the counters under `/sys/devices/system/cpu/cpu*/thermal_throttle`. `table.py` lists the parts where the CPU was slowed down. Such a part takes more time, but hardly more cycles.

The cycles and branch misses come from the CPU's counters through Linux's `perf_event_open`, in user space, over all threads of the process. They need `kernel.perf_event_paranoid` at 2 or less; without them the benchmark gives the time alone. On a CPU with cores of two kinds they count on the performance cores, so `run.sh` pins the run to those.

## Hugo

[bench/hugo.sh](../bench/hugo.sh) builds the site generator Hugo v0.174.0 as it is and with reglex-compact, a change of one import in three files. It runs Hugo's own highlighting tests on the build with reglex-compact. Then both build two sites in turn, and every file of the sites is compared:

```sh
bench/hugo.sh WORK OUT
```

One site is Hugo's own documentation. The other has a page of code for each source file of Hugo and each sample of chroma. `OUT` is the record: the times, the sizes of the two programs and how many files differ. A file that differs between two builds with chroma's lexers is counted separately. The script exits 5 when any other file differs. With `--check` it compares the sites and times nothing.

It needs Go, a C++ compiler, Python 3, curl and Node 22 or later with npm. By default it uses the published module. `--module=DIR` and `--reglex=DIR` make it use another.

## Comparing two commits

```sh
bench/compare.sh OLD NEW CORPUS OUT
```

This times both commits in turns and prints the cycles and the wall time of `NEW` over those of `OLD` for each language. A step is judged by its cycles. It checks the gain of a step in [speed.md](speed.md), whose figures until 2026-12-25 are times where they do not say cycles. For an `OLD` from before `BenchmarkCorpus`, d0a33cc, it times the generated Go alone.

## Smaller benchmarks

Two smaller benchmarks need no download. The first times the instructions against chroma on chroma's samples. The second times a directory of files, one per language, eg `testdata/bench`: 25 files from published projects, listed with their commits and licences in `testdata/bench/SOURCES`. With the tags `gen` and `c`, and the lexers written as [checks.md](checks.md) and [c.md](c.md) show, it times the generated Go and C too.

```sh
go test -run '^$' -bench Samples .
REGLEX_BENCH=testdata/bench go test -run '^$' -bench Files .
```
