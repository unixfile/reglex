# Speed on 1 MB of different files

`BenchmarkCorpus` times chroma, the generated Go and the C on at least 1 MB of different files per language, taken from the projects `testdata/corpus/SOURCES` lists. [speed.md](speed.md) and [c.md](c.md) hold the steps that made the lexers this fast.

The timings in those two files come from `testdata/bench`, one file of 10 to 57 kB per language lexed thousands of times. The CPU's branch predictor learns such a file, so they show speeds a file read once does not reach. Here a round lexes hundreds of files before it comes back to the first.

The tables are for reglex b1aa760 against chroma v3.1.1 on 2026-12-22, as medians of four rounds on a Core Ultra 5 125H, pinned to its 8 performance threads. ns/B is wall time per byte of text, and misses/kB the branches the CPU mispredicted per 1,000 bytes. The last columns say how many times faster than chroma each is.

| Language | kB | chroma, ns/B | Go | C | chroma, misses/kB | Go | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|---|---|---|
| Bash | 1,001 | 207 | 6.07 | 2.15 | 2,042 | 174 | 113 | 34 | 96 |
| C | 1,016 | 450 | 10.7 | 3.87 | 4,750 | 299 | 180 | 42 | 117 |
| C# | 1,018 | 184 | 5.89 | 1.98 | 1,780 | 146 | 87.0 | 31 | 93 |
| C++ | 1,002 | 611 | 10.8 | 3.71 | 5,670 | 303 | 185 | 56 | 165 |
| CSS | 1,033 | 673 | 16.3 | 7.60 | 5,784 | 269 | 137 | 41 | 89 |
| Docker | 288 | 232 | 15.8 | 6.95 | 2,636 | 373 | 167 | 15 | 33 |
| Go | 1,017 | 388 | 9.30 | 2.65 | 3,866 | 244 | 127 | 42 | 146 |
| HTML | 1,001 | 179 | 7.12 | 1.84 | 2,362 | 110 | 22.7 | 25 | 97 |
| Java | 1,001 | 390 | 7.78 | 3.22 | 3,686 | 223 | 147 | 50 | 121 |
| JavaScript | 1,006 | 414 | 14.3 | 4.80 | 4,072 | 361 | 209 | 29 | 86 |
| JSON | 1,000 | 158 | 5.71 | 1.32 | 1,828 | 104 | 29.8 | 28 | 120 |
| Kotlin | 1,004 | 273 | 7.32 | 2.61 | 2,770 | 206 | 127 | 37 | 105 |
| Lua | 1,053 | 231 | 7.85 | 2.74 | 2,748 | 202 | 120 | 29 | 84 |
| Makefile | 1,000 | 264 | 20.5 | 9.85 | 2,830 | 478 | 266 | 13 | 27 |
| markdown | 1,001 | 853 | 8.93 | 4.43 | 7,412 | 257 | 170 | 95 | 193 |
| MySQL | 1,014 | 401 | 10.2 | 2.80 | 3,684 | 240 | 111 | 39 | 143 |
| Nix | 1,001 | 517 | 8.86 | 2.49 | 4,906 | 248 | 123 | 58 | 208 |
| PHP | 1,021 | 188 | 6.52 | 2.33 | 2,032 | 183 | 109 | 29 | 81 |
| Python | 1,056 | 779 | 8.72 | 3.17 | 7,006 | 267 | 159 | 89 | 246 |
| Ruby | 1,002 | 857 | 8.87 | 3.13 | 6,133 | 271 | 166 | 97 | 274 |
| Rust | 1,014 | 407 | 9.36 | 3.13 | 4,370 | 297 | 183 | 43 | 130 |
| TOML | 955 | 210 | 10.1 | 2.06 | 2,220 | 248 | 76.2 | 21 | 102 |
| TypeScript | 1,002 | 414 | 11.3 | 4.51 | 4,346 | 328 | 218 | 37 | 92 |
| XML | 1,012 | 52.9 | 4.03 | 1.14 | 769 | 94.9 | 33.3 | 13 | 46 |
| YAML | 1,008 | 136 | 9.15 | 2.74 | 1,363 | 268 | 118 | 15 | 50 |

By wall time the generated Go is a median 36.8 times faster than chroma, from 12.9 times for Makefile to 96.6 for Ruby. The C is 101.6 times faster, from 26.8 for Makefile to 274 for Ruby. The median spread of a time's four rounds was 1.2% for chroma, 1.8% for Go and 2.7% for the C, so 100 lies within the spread of the C's median.

The Go column is the tokens of `Tokenise`, collected. [speed.md](speed.md) gives the time of `Spans`, which holds the same tokens without strings: about half.

Docker and TOML have less than 1 MB in the corpus, so they are timed on all there is.

## Cycles, with and without the garbage collector

chroma and the generated Go go from a source to a list of tokens, which Go's garbage collector then has to read. It runs on other threads, so it adds cycles and little wall time. The C is timed in C alone, from code points to tokens, and has no collector. So each language was also timed with the collector off, `GOGC=off`, in rounds that took turns with the others. The last columns are ratios of those cycles.

| Language | chroma, cycles/B | Go | C | chroma, no collector | Go | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|---|---|
| Bash | 1,194 | 62.3 | 9.64 | 868 | 19.0 | 9.71 | 46 | 89 |
| C | 2,556 | 102 | 17.2 | 1,908 | 36.2 | 17.6 | 53 | 108 |
| C# | 1,216 | 60.8 | 8.86 | 759 | 19.2 | 9.01 | 40 | 84 |
| C++ | 3,384 | 106 | 16.6 | 2,610 | 34.9 | 16.3 | 75 | 160 |
| CSS | 3,658 | 134 | 34.0 | 2,884 | 57.0 | 34.1 | 51 | 85 |
| Docker | 1,411 | 168 | 31.0 | 954 | 52.5 | 30.9 | 18 | 31 |
| Go | 2,290 | 103 | 11.9 | 1,645 | 29.9 | 11.8 | 55 | 140 |
| HTML | 1,333 | 74.2 | 8.24 | 724 | 23.6 | 8.32 | 31 | 87 |
| Java | 2,165 | 74.2 | 14.4 | 1,678 | 27.5 | 14.6 | 61 | 115 |
| JavaScript | 2,676 | 138 | 21.4 | 1,710 | 47.4 | 21.6 | 36 | 79 |
| JSON | 1,152 | 66.3 | 5.89 | 633 | 17.6 | 6.05 | 36 | 105 |
| Kotlin | 1,735 | 78.8 | 11.7 | 1,123 | 23.9 | 11.5 | 47 | 98 |
| Lua | 1,575 | 80.5 | 12.2 | 935 | 26.5 | 12.6 | 35 | 74 |
| Makefile | 1,612 | 194 | 43.9 | 1,092 | 74.6 | 44.4 | 15 | 25 |
| markdown | 5,075 | 69.5 | 19.7 | 3,570 | 34.2 | 19.5 | 104 | 183 |
| MySQL | 2,382 | 114 | 12.5 | 1,666 | 31.8 | 12.5 | 52 | 133 |
| Nix | 3,412 | 106 | 11.1 | 2,109 | 26.5 | 11.2 | 80 | 189 |
| PHP | 1,194 | 67.3 | 10.4 | 773 | 21.5 | 10.3 | 36 | 75 |
| Python | 4,066 | 93.2 | 14.2 | 3,376 | 26.5 | 14.2 | 127 | 237 |
| Ruby | 4,334 | 91.9 | 14.0 | 3,685 | 26.9 | 13.8 | 137 | 267 |
| Rust | 2,427 | 101 | 14.0 | 1,688 | 28.4 | 14.1 | 59 | 120 |
| TOML | 1,414 | 138 | 9.18 | 846 | 25.0 | 9.06 | 34 | 93 |
| TypeScript | 2,459 | 102 | 20.1 | 1,726 | 39.8 | 20.1 | 43 | 86 |
| XML | 402 | 49.0 | 5.11 | 212 | 11.6 | 5.23 | 18 | 41 |
| YAML | 833 | 107 | 12.3 | 568 | 29.4 | 12.5 | 19 | 45 |

With the collector off the generated Go takes a median 45.7 times fewer cycles than chroma and the C 93.3 times fewer. With it on the ratios are 20.9 and 148.7, since the collector weighs on chroma and more on the generated Go: 101 cycles per byte against 27.5 without it, at the median.

The wall time does not fall with the collector off: the generated Go takes 9.51 ns/B against 8.93. The median spread of the cycles' four rounds was 1.0% to 3.1%.

## Running it

```
testdata/corpus/fetch.sh DIR
mkdir -p lexers && REGLEX_GO=$PWD/lexers go test -count=1 -run '^TestWriteGo$' .
REGLEX_C=$PWD/clexers go test -count=1 -run '^TestWriteC$' -timeout 1800s .
REGLEX_CORPUS=DIR go test -tags 'gen c' -run '^$' -bench '^BenchmarkCorpus$' -timeout 0 .
```

It takes a language's files in the order of a hash of their paths, until it has `REGLEX_CORPUS_BYTES`, by default 1,000,000. 46 languages have that much; the rest take all they have. `-bench 'Corpus/lang=(Go|C)$'` picks languages. Without the tag `gen` or `c` that side is left out.

The cycles and branch misses come from the CPU's counters through Linux's `perf_event_open`, in user space, over all threads of the process. They need `kernel.perf_event_paranoid` at 2 or less; without them the benchmark gives the time alone. On a CPU with cores of two kinds they count on the performance cores, so pin it to those with `taskset`.
