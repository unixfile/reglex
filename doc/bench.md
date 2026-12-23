# Speed

Over 25 languages the generated Go is a median 39 times faster than chroma v3.1.1 and the C 123 times.

`BenchmarkCorpus` times chroma, the generated Go and the C on at least 1 MB of different files per language, taken from the projects `testdata/corpus/SOURCES` lists. [speed.md](speed.md) holds the steps that made the lexers this fast.

Most timings in that file come from `testdata/bench`, one file of 10 to 57 kB per language lexed thousands of times. The CPU's branch predictor learns such a file, so they show speeds a file read once does not reach. Here a round lexes hundreds of files before it comes back to the first.

The tables are for reglex 47ff3aa against chroma v3.1.1 on 2026-12-23, as medians of four rounds on a Core Ultra 5 125H, pinned to its 8 performance threads. ns/B is wall time per byte of text, and misses/kB the branches the CPU mispredicted per 1,000 bytes. The last columns say how many times faster than chroma each is.

| Language | kB | chroma, ns/B | Go | Go, spans | C | chroma, misses/kB | Go | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 1,001 | 202 | 5.40 | 3.22 | 2.05 | 2,067 | 160 | 117 | 37 | 99 |
| C | 1,016 | 433 | 9.27 | 5.85 | 3.24 | 4,818 | 272 | 183 | 47 | 134 |
| C# | 1,018 | 177 | 5.43 | 3.03 | 1.86 | 1,724 | 138 | 88.5 | 33 | 95 |
| C++ | 1,002 | 584 | 10.1 | 5.93 | 3.29 | 5,770 | 287 | 188 | 58 | 178 |
| CSS | 1,033 | 669 | 10.5 | 5.99 | 4.97 | 5,794 | 213 | 115 | 64 | 135 |
| Docker | 288 | 225 | 10.0 | 6.59 | 3.12 | 2,646 | 265 | 127 | 23 | 72 |
| Go | 1,017 | 371 | 7.22 | 3.50 | 2.04 | 3,747 | 202 | 123 | 51 | 182 |
| HTML | 1,001 | 178 | 6.16 | 3.26 | 1.35 | 2,369 | 100 | 17.3 | 29 | 132 |
| Java | 1,001 | 383 | 6.62 | 4.02 | 2.69 | 3,699 | 204 | 148 | 58 | 143 |
| JavaScript | 1,006 | 398 | 11.7 | 7.15 | 4.26 | 4,002 | 324 | 211 | 34 | 93 |
| JSON | 1,000 | 153 | 5.28 | 2.44 | 1.20 | 1,760 | 95.2 | 28.4 | 29 | 128 |
| Kotlin | 1,004 | 265 | 6.79 | 3.69 | 2.49 | 2,722 | 195 | 131 | 39 | 106 |
| Lua | 1,053 | 225 | 7.56 | 4.30 | 2.45 | 2,768 | 195 | 124 | 30 | 92 |
| Makefile | 1,000 | 257 | 11.8 | 7.67 | 3.90 | 2,852 | 330 | 189 | 22 | 66 |
| markdown | 1,001 | 818 | 7.05 | 5.73 | 3.86 | 7,454 | 216 | 167 | 116 | 212 |
| MySQL | 1,014 | 392 | 9.22 | 4.38 | 2.48 | 3,688 | 225 | 115 | 43 | 158 |
| Nix | 1,001 | 515 | 7.40 | 3.53 | 2.40 | 5,242 | 208 | 129 | 70 | 215 |
| PHP | 1,021 | 181 | 5.41 | 2.90 | 1.83 | 2,046 | 169 | 115 | 34 | 99 |
| Python | 1,056 | 756 | 8.22 | 4.46 | 2.91 | 6,994 | 255 | 164 | 92 | 260 |
| Ruby | 1,002 | 826 | 8.03 | 4.57 | 2.98 | 6,147 | 255 | 176 | 103 | 277 |
| Rust | 1,014 | 394 | 8.49 | 4.64 | 3.21 | 4,405 | 276 | 186 | 46 | 123 |
| TOML | 955 | 201 | 8.00 | 3.17 | 1.92 | 2,190 | 195 | 76.5 | 25 | 104 |
| TypeScript | 1,002 | 399 | 9.67 | 6.22 | 4.16 | 4,354 | 308 | 228 | 41 | 96 |
| XML | 1,012 | 51.8 | 3.30 | 1.61 | 1.01 | 768 | 75.9 | 34.1 | 16 | 51 |
| YAML | 1,008 | 134 | 5.69 | 3.33 | 2.02 | 1,276 | 189 | 114 | 24 | 66 |

By wall time the generated Go is a median 39.0 times faster than chroma, from 15.7 times for XML to 116 for markdown. The C is 123 times faster, from 51 for XML to 277 for Ruby. The median spread of a time's four rounds was 1.1% for chroma, 1.7% for Go and 2.3% for the C.

The Go column is the tokens of `Tokenise`, collected. The next is `Spans`, which gives the same tokens as positions without strings. It takes a median 0.57 of the time of the tokens and is 64 times faster than chroma.

Docker and TOML have less than 1 MB in the corpus, so they are timed on all there is.

## Cycles, with and without the garbage collector

chroma and the generated Go go from a source to a list of tokens, which Go's garbage collector then has to read. It runs on other threads, so it adds cycles and little wall time. The C is timed in C alone, from code points to tokens, and has no collector. So each language was also timed with the collector off, `GOGC=off`, in rounds that took turns with the others. The last columns are ratios of those cycles.

| Language | chroma, cycles/B | Go | C | chroma, no collector | Go | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|---|---|
| Bash | 1,166 | 51.5 | 9.07 | 842 | 18.1 | 9.08 | 47 | 93 |
| C | 2,502 | 87.4 | 14.2 | 1,860 | 31.1 | 14.2 | 60 | 131 |
| C# | 1,144 | 53.9 | 8.30 | 754 | 18.1 | 8.38 | 42 | 90 |
| C++ | 3,278 | 99.5 | 14.5 | 2,545 | 31.9 | 14.5 | 80 | 176 |
| CSS | 3,634 | 108 | 22.1 | 2,900 | 33.0 | 21.8 | 88 | 133 |
| Docker | 1,381 | 95.4 | 13.9 | 930 | 34.7 | 14.1 | 27 | 66 |
| Go | 2,102 | 79.2 | 9.02 | 1,603 | 22.1 | 9.08 | 72 | 177 |
| HTML | 1,337 | 65.9 | 6.03 | 700 | 20.4 | 6.18 | 34 | 113 |
| Java | 2,164 | 63.0 | 11.9 | 1,625 | 22.2 | 11.8 | 73 | 138 |
| JavaScript | 2,534 | 112 | 18.9 | 1,662 | 40.1 | 19.1 | 41 | 87 |
| JSON | 1,091 | 59.3 | 5.33 | 608 | 16.6 | 5.21 | 37 | 117 |
| Kotlin | 1,658 | 69.8 | 11.0 | 1,079 | 22.0 | 10.9 | 49 | 99 |
| Lua | 1,548 | 76.5 | 10.8 | 902 | 26.0 | 10.9 | 35 | 83 |
| Makefile | 1,588 | 110 | 17.4 | 1,064 | 41.5 | 17.4 | 26 | 61 |
| markdown | 4,935 | 48.4 | 17.2 | 3,452 | 28.2 | 17.3 | 122 | 200 |
| MySQL | 2,345 | 105 | 10.9 | 1,638 | 28.5 | 10.8 | 57 | 152 |
| Nix | 3,573 | 80.1 | 10.7 | 2,038 | 24.3 | 10.6 | 84 | 192 |
| PHP | 1,172 | 55.2 | 8.14 | 753 | 17.8 | 8.29 | 42 | 91 |
| Python | 3,956 | 84.8 | 12.8 | 3,295 | 25.9 | 12.6 | 127 | 261 |
| Ruby | 4,198 | 79.8 | 13.2 | 3,540 | 25.6 | 13.1 | 138 | 270 |
| Rust | 2,355 | 85.9 | 14.2 | 1,647 | 27.5 | 14.3 | 60 | 115 |
| TOML | 1,362 | 98.7 | 8.54 | 815 | 23.2 | 8.40 | 35 | 97 |
| TypeScript | 2,386 | 88.1 | 18.6 | 1,670 | 34.0 | 18.6 | 49 | 90 |
| XML | 396 | 35.6 | 4.49 | 208 | 10.8 | 4.50 | 19 | 46 |
| YAML | 771 | 55.6 | 8.90 | 557 | 19.4 | 8.94 | 29 | 62 |

With the collector off the generated Go takes a median 49.1 times fewer cycles than chroma and the C 113 times fewer. With it on the ratios are 22.7 and 165, since the collector weighs on chroma and more on the generated Go: 79.8 cycles per byte against 25.7 without it, at the median. `Spans` takes 32.2 with it and 17.8 without.

The wall time does not fall with the collector off: the generated Go takes 8.37 ns/B against 7.56. The median spread of the cycles' four rounds was 1.1% to 2.5%.

## Running it

```
testdata/corpus/fetch.sh DIR
mkdir -p lexers && REGLEX_GO=$PWD/lexers go test -count=1 -run '^TestWriteGo$' .
REGLEX_C=$PWD/clexers go test -count=1 -run '^TestWriteC$' -timeout 1800s .
REGLEX_CORPUS=DIR go test -tags 'gen c' -run '^$' -bench '^BenchmarkCorpus$' -timeout 0 .
```

It takes a language's files in the order of a hash of their paths, until it has `REGLEX_CORPUS_BYTES`, by default 1,000,000. 46 languages have that much; the rest take all they have. `-bench 'Corpus/lang=(Go|C)$'` picks languages. Without the tag `gen` or `c` that side is left out.

The cycles and branch misses come from the CPU's counters through Linux's `perf_event_open`, in user space, over all threads of the process. They need `kernel.perf_event_paranoid` at 2 or less; without them the benchmark gives the time alone. On a CPU with cores of two kinds they count on the performance cores, so pin it to those with `taskset`.

Two smaller benchmarks need no download. The first times the instructions against chroma on chroma's samples. The second times a directory of files, one per language, eg `testdata/bench`: 25 files from published projects, listed with their commits and licences in `testdata/bench/SOURCES`. With the tags `gen` and `c` it times the generated Go and the C too.

```
go test -run '^$' -bench Samples .
REGLEX_BENCH=testdata/bench go test -run '^$' -bench Files .
```
