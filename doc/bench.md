# Speed

Over 25 languages the generated Go is a median 39 times faster than chroma v3.1.1 and the C 126 times.

`BenchmarkCorpus` times chroma, the generated Go and the C on at least 1 MB of different files per language, taken from the projects `testdata/corpus/SOURCES` lists. [speed.md](speed.md) holds the steps that made the lexers this fast.

Most timings in that file come from `testdata/bench`, one file of 10 to 57 kB per language lexed thousands of times. The CPU's branch predictor learns such a file, so they show speeds a file read once does not reach. Here a round lexes hundreds of files before it comes back to the first.

The tables are for reglex 4dcadaa against chroma v3.1.1 on 2026-12-23, as medians of four rounds on a Core Ultra 5 125H, pinned to its 8 performance threads, with Go 1.27.1 and gcc 14.2. They are made from the recorded run, [bench/results/bench.txt](../bench/results/bench.txt), and "Running it" below repeats it. ns/B is wall time per byte of text, and misses/kB the branches the CPU mispredicted per 1,000 bytes. The last columns say how many times faster than chroma each is.

| Language | kB | chroma, ns/B | Go | Go, spans | C | chroma, misses/kB | Go | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 1,001 | 206 | 5.38 | 3.21 | 2.06 | 2,061 | 160 | 117 | 38 | 100 |
| C | 1,016 | 445 | 9.28 | 5.87 | 3.28 | 4,760 | 273 | 181 | 48 | 136 |
| C# | 1,018 | 182 | 5.48 | 3.03 | 1.85 | 1,766 | 138 | 86.6 | 33 | 98 |
| C++ | 1,002 | 604 | 10.1 | 5.88 | 3.32 | 5,722 | 287 | 189 | 60 | 182 |
| CSS | 1,033 | 670 | 10.6 | 5.96 | 5.01 | 5,730 | 217 | 112 | 63 | 134 |
| Docker | 288 | 231 | 10.0 | 6.66 | 3.21 | 2,625 | 265 | 129 | 23 | 72 |
| Go | 1,017 | 378 | 7.26 | 3.52 | 2.08 | 3,726 | 203 | 124 | 52 | 182 |
| HTML | 1,001 | 180 | 6.12 | 3.24 | 1.40 | 2,358 | 99.6 | 17.3 | 29 | 128 |
| Java | 1,001 | 387 | 6.69 | 4.02 | 2.68 | 3,674 | 205 | 147 | 58 | 145 |
| JavaScript | 1,006 | 409 | 11.7 | 7.13 | 4.38 | 4,066 | 326 | 211 | 35 | 93 |
| JSON | 1,000 | 156 | 5.28 | 2.44 | 1.21 | 1,745 | 95.1 | 28.3 | 30 | 129 |
| Kotlin | 1,004 | 269 | 6.84 | 3.68 | 2.50 | 2,630 | 197 | 131 | 39 | 108 |
| Lua | 1,053 | 229 | 7.57 | 4.26 | 2.49 | 2,762 | 197 | 124 | 30 | 92 |
| Makefile | 1,000 | 263 | 11.8 | 7.67 | 3.95 | 2,840 | 331 | 190 | 22 | 67 |
| markdown | 1,001 | 844 | 7.11 | 5.73 | 4.00 | 7,414 | 217 | 166 | 119 | 211 |
| MySQL | 1,014 | 402 | 9.29 | 4.39 | 2.50 | 3,684 | 228 | 115 | 43 | 161 |
| Nix | 1,001 | 515 | 7.39 | 3.54 | 2.46 | 5,202 | 207 | 131 | 70 | 210 |
| PHP | 1,021 | 185 | 5.45 | 2.92 | 1.86 | 2,017 | 171 | 114 | 34 | 99 |
| Python | 1,056 | 766 | 8.23 | 4.48 | 2.91 | 6,954 | 256 | 163 | 93 | 263 |
| Ruby | 1,002 | 834 | 8.14 | 4.55 | 3.03 | 6,094 | 253 | 176 | 102 | 276 |
| Rust | 1,014 | 400 | 8.47 | 4.61 | 3.17 | 4,378 | 276 | 184 | 47 | 126 |
| TOML | 955 | 206 | 8.04 | 3.15 | 2.01 | 2,176 | 195 | 79.4 | 26 | 103 |
| TypeScript | 1,002 | 406 | 9.67 | 6.16 | 4.26 | 4,317 | 304 | 228 | 42 | 95 |
| XML | 1,012 | 52.6 | 3.29 | 1.60 | 1.07 | 773 | 75.8 | 35.0 | 16 | 49 |
| YAML | 1,008 | 134 | 5.72 | 3.26 | 2.11 | 1,279 | 191 | 116 | 23 | 63 |

By wall time the generated Go is a median 39.3 times faster than chroma, from 16 times for XML to 119 for markdown. The C is 126 times faster, from 49 for XML to 276 for Ruby. The median spread of a time's four rounds was 1.2% for chroma, 1.7% for Go and 2.8% for the C.

The Go column is the tokens of `Tokenise`, collected. The next is `Spans`, which gives the same tokens as positions without strings. It takes a median 0.56 of the time of the tokens and is 66 times faster than chroma.

Docker and TOML have less than 1 MB in the corpus, so they are timed on all there is.

## Cycles, with and without the garbage collector

chroma and the generated Go go from a source to a list of tokens, which Go's garbage collector then has to read. It runs on other threads, so it adds cycles and little wall time. The C is timed in C alone, from code points to tokens, and has no collector. So each language was also timed with the collector off, `GOGC=off`, in rounds that took turns with the others. The last columns are ratios of those cycles.

| Language | chroma, cycles/B | Go | C | chroma, no collector | Go | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|---|---|
| Bash | 1,192 | 52.1 | 9.16 | 864 | 18.5 | 9.16 | 47 | 94 |
| C | 2,534 | 88.5 | 14.3 | 1,906 | 32.0 | 14.1 | 60 | 136 |
| C# | 1,210 | 54.2 | 8.17 | 758 | 18.5 | 8.19 | 41 | 93 |
| C++ | 3,371 | 99.1 | 14.7 | 2,592 | 33.1 | 14.5 | 78 | 179 |
| CSS | 3,638 | 110 | 22.1 | 2,888 | 33.7 | 22.3 | 86 | 129 |
| Docker | 1,396 | 96.3 | 15.2 | 953 | 35.5 | 14.2 | 27 | 67 |
| Go | 2,130 | 80.3 | 9.19 | 1,631 | 22.9 | 9.19 | 71 | 178 |
| HTML | 1,338 | 65.3 | 6.18 | 722 | 20.3 | 6.19 | 36 | 117 |
| Java | 2,184 | 63.5 | 11.9 | 1,636 | 22.8 | 11.7 | 72 | 139 |
| JavaScript | 2,658 | 112 | 19.2 | 1,689 | 40.6 | 19.1 | 42 | 88 |
| JSON | 1,108 | 59.3 | 5.30 | 628 | 17.1 | 5.32 | 37 | 118 |
| Kotlin | 1,637 | 71.1 | 11.1 | 1,103 | 22.8 | 11.1 | 48 | 99 |
| Lua | 1,568 | 76.9 | 11.1 | 925 | 26.2 | 11.0 | 35 | 84 |
| Makefile | 1,616 | 111 | 17.5 | 1,086 | 42.6 | 17.3 | 25 | 63 |
| markdown | 5,054 | 48.5 | 17.8 | 3,534 | 28.7 | 17.7 | 123 | 200 |
| MySQL | 2,388 | 107 | 10.9 | 1,678 | 29.3 | 10.7 | 57 | 158 |
| Nix | 3,572 | 79.5 | 11.6 | 2,092 | 24.5 | 10.8 | 85 | 193 |
| PHP | 1,186 | 56.1 | 8.16 | 763 | 18.0 | 8.17 | 42 | 93 |
| Python | 3,992 | 85.9 | 12.8 | 3,342 | 26.1 | 12.5 | 128 | 268 |
| Ruby | 4,247 | 80.7 | 13.2 | 3,618 | 26.2 | 13.2 | 138 | 275 |
| Rust | 2,378 | 86.0 | 14.0 | 1,667 | 27.8 | 14.0 | 60 | 119 |
| TOML | 1,381 | 99.0 | 10.1 | 839 | 23.5 | 8.74 | 36 | 96 |
| TypeScript | 2,421 | 86.2 | 18.8 | 1,706 | 34.7 | 18.7 | 49 | 91 |
| XML | 405 | 35.4 | 5.02 | 213 | 10.9 | 4.59 | 20 | 46 |
| YAML | 784 | 56.0 | 9.77 | 562 | 19.3 | 9.05 | 29 | 62 |

With the collector off the generated Go takes a median 48.3 times fewer cycles than chroma and the C 117 times fewer. With it on the ratios are 23.0 and 164, since the collector weighs on chroma and more on the generated Go: 80.3 cycles per byte against 26.1 without it, at the median. `Spans` takes 32.4 with it and 17.4 without.

The wall time does not fall with the collector off: the generated Go takes 8.54 ns/B against 7.57. The median spread of the cycles' four rounds was 1.1% to 2.3%.

## Running it

[bench/run.sh](../bench/run.sh) does it all from a clone of the repository: it fetches the 44 projects into `CORPUS`, 7.5 GB, builds the lexers and times them. It needs Go, git and a C compiler, and a machine at rest, since it refuses to time when more than 1% of the CPU time is busy.

```
bench/run.sh --collector-off CORPUS OUT
bench/table.py < OUT/record.txt
bench/table.py --against=bench/results/bench.txt < OUT/record.txt
```

The run took 29 minutes there with the build, without the download. `OUT/record.txt` holds what ran, on what and each round's times. The first `table.py` prints the tables of this page. The second compares the run with the recorded one.

Two runs give the same result when the multiple of chroma's time moved by at most 3% at the median of the languages and 10% for one language, on the same CPU model. Three runs on the machine above, on 2026-12-23, moved by at most 0.2% at the median and 4.3% for one language. On another CPU model `table.py` shows both and does not judge. The versions of Go and the C compiler are in the record and are not pinned.

The benchmark, `BenchmarkCorpus`, takes a language's files in the order of a hash of their paths, until it has 1,000,000 bytes. 43 languages have that much; the rest take all they have. `testdata/corpus/SUMS` holds a hash of the files taken for each language, and the run fails when they differ. `--lang=NAME` times one language and `--rounds=N` sets the rounds, 4 by default.

The cycles and branch misses come from the CPU's counters through Linux's `perf_event_open`, in user space, over all threads of the process. They need `kernel.perf_event_paranoid` at 2 or less; without them the benchmark gives the time alone. On a CPU with cores of two kinds they count on the performance cores, so `run.sh` pins the run to those.

## Comparing two commits

```
bench/compare.sh OLD NEW CORPUS OUT
```

This times both commits in turns and prints the time of `NEW` over that of `OLD` for each language. It checks the gain of a step in [speed.md](speed.md). For an `OLD` from before `BenchmarkCorpus`, d0a33cc, it times the generated Go alone.

## Smaller benchmarks

Two smaller benchmarks need no download. The first times the instructions against chroma on chroma's samples. The second times a directory of files, one per language, eg `testdata/bench`: 25 files from published projects, listed with their commits and licences in `testdata/bench/SOURCES`. With the tags `gen` and `c`, and the lexers written as [checks.md](checks.md) and [c.md](c.md) show, it times the generated Go and the C too.

```
go test -run '^$' -bench Samples .
REGLEX_BENCH=testdata/bench go test -run '^$' -bench Files .
```
