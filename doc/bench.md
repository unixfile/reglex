# Speed on 1 MB of different files

`BenchmarkCorpus` times chroma, the generated Go and the C on at least 1 MB of different files per language, taken from the projects `testdata/corpus/SOURCES` lists. [speed.md](speed.md) and [c.md](c.md) hold the steps that made the lexers this fast.

The timings in those two files come from `testdata/bench`, one file of 10 to 57 kB per language lexed thousands of times. The CPU's branch predictor learns such a file, so they show speeds a file read once does not reach. Here a round lexes hundreds of files before it comes back to the first.

The table is for reglex 0672754 against chroma v3.1.1 on 2026-12-22, as medians of four rounds on a Core Ultra 5 125H, pinned to its 8 performance threads. ns/B is wall time per byte of text, and misses/kB the branches the CPU mispredicted per 1,000 bytes. The median spread of a figure's four rounds was 1.9%.

| Language | kB | chroma, ns/B | Go | C | chroma, cycles/B | Go | C | chroma, misses/kB | Go | C | Go over chroma | C over chroma |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 1,001 | 208 | 6.86 | 2.58 | 1,202 | 65.5 | 11.5 | 2,052 | 182 | 118 | 0.033 | 0.012 |
| C | 1,016 | 448 | 14.1 | 5.47 | 2,556 | 115 | 24.5 | 4,744 | 362 | 220 | 0.031 | 0.012 |
| C# | 1,018 | 183 | 5.99 | 2.04 | 1,214 | 61.4 | 9.10 | 1,772 | 148 | 86.6 | 0.033 | 0.011 |
| C++ | 1,002 | 607 | 11.1 | 3.76 | 3,381 | 106 | 16.7 | 5,706 | 304 | 186 | 0.018 | 0.006 |
| CSS | 1,033 | 674 | 17.6 | 8.09 | 3,679 | 139 | 36.2 | 5,754 | 280 | 138 | 0.026 | 0.012 |
| Docker | 288 | 231 | 17.1 | 7.39 | 1,399 | 178 | 33.0 | 2,604 | 396 | 179 | 0.074 | 0.032 |
| Go | 1,017 | 385 | 9.55 | 2.69 | 2,283 | 106 | 12.0 | 3,889 | 246 | 124 | 0.025 | 0.007 |
| HTML | 1,001 | 179 | 10.8 | 4.24 | 1,336 | 89.5 | 18.9 | 2,359 | 135 | 36.3 | 0.060 | 0.024 |
| Java | 1,001 | 390 | 8.81 | 3.80 | 2,072 | 78.7 | 16.9 | 3,512 | 222 | 147 | 0.023 | 0.010 |
| JavaScript | 1,006 | 413 | 14.3 | 4.81 | 2,528 | 139 | 21.5 | 3,864 | 359 | 208 | 0.035 | 0.012 |
| JSON | 1,000 | 156 | 5.76 | 1.31 | 1,108 | 66.9 | 5.84 | 1,759 | 105 | 30.0 | 0.037 | 0.008 |
| Kotlin | 1,004 | 273 | 7.72 | 2.74 | 1,736 | 80.4 | 12.3 | 2,764 | 207 | 127 | 0.028 | 0.010 |
| Lua | 1,053 | 230 | 7.83 | 2.72 | 1,572 | 80.9 | 12.2 | 2,753 | 202 | 119 | 0.034 | 0.012 |
| Makefile | 1,000 | 263 | 21.3 | 10.3 | 1,613 | 197 | 45.7 | 2,826 | 486 | 275 | 0.081 | 0.039 |
| markdown | 1,001 | 851 | 9.25 | 4.59 | 5,070 | 69.3 | 20.4 | 7,421 | 264 | 182 | 0.011 | 0.005 |
| MySQL | 1,014 | 397 | 11.2 | 3.32 | 2,374 | 116 | 14.8 | 3,653 | 239 | 114 | 0.028 | 0.008 |
| Nix | 1,001 | 511 | 8.80 | 2.50 | 3,374 | 106 | 11.2 | 4,902 | 248 | 123 | 0.017 | 0.005 |
| PHP | 1,021 | 188 | 6.55 | 2.38 | 1,190 | 66.6 | 10.6 | 2,029 | 182 | 109 | 0.035 | 0.013 |
| Python | 1,056 | 777 | 9.35 | 3.16 | 3,971 | 95.6 | 14.1 | 6,832 | 269 | 160 | 0.012 | 0.004 |
| Ruby | 1,002 | 851 | 9.83 | 3.48 | 4,323 | 95.4 | 15.6 | 6,096 | 273 | 170 | 0.012 | 0.004 |
| Rust | 1,014 | 404 | 9.69 | 3.32 | 2,386 | 103 | 14.8 | 4,357 | 300 | 184 | 0.024 | 0.008 |
| TOML | 955 | 208 | 10.2 | 2.06 | 1,400 | 138 | 9.22 | 2,203 | 248 | 75.7 | 0.049 | 0.010 |
| TypeScript | 1,002 | 416 | 11.9 | 4.76 | 2,558 | 104 | 21.3 | 4,527 | 334 | 224 | 0.029 | 0.011 |
| XML | 1,012 | 52.9 | 4.04 | 1.13 | 410 | 49.6 | 5.05 | 784 | 96.4 | 33.3 | 0.076 | 0.021 |
| YAML | 1,008 | 136 | 10.7 | 3.80 | 836 | 116 | 17.0 | 1,366 | 292 | 134 | 0.079 | 0.028 |

The generated Go takes a median 0.031 times chroma's time, from 0.011 for Markdown to 0.081 for Makefile. The C takes 0.011 times, from 0.004 for Python and Ruby to 0.039 for Makefile, and 0.35 times the generated Go's. At reglex a3161ab, before the steps of [speed.md](speed.md) of 2026-12-22, the medians were 0.039, 0.017 and 0.44.

Docker and TOML have less than 1 MB in the corpus, so they are timed on all there is.

chroma and the generated Go go from a source to a list of tokens, which Go's garbage collector then has to read. Its threads count in the cycles, so these are more than the wall time alone would give. The C is timed in C alone, from code points to tokens.

## Running it

```
testdata/corpus/fetch.sh DIR
mkdir -p lexers && REGLEX_GO=$PWD/lexers go test -count=1 -run '^TestWriteGo$' .
REGLEX_C=$PWD/clexers go test -count=1 -run '^TestWriteC$' -timeout 1800s .
REGLEX_CORPUS=DIR go test -tags 'gen c' -run '^$' -bench '^BenchmarkCorpus$' -timeout 0 .
```

It takes a language's files in the order of a hash of their paths, until it has `REGLEX_CORPUS_BYTES`, by default 1,000,000. 46 languages have that much; the rest take all they have. `-bench 'Corpus/lang=(Go|C)$'` picks languages. Without the tag `gen` or `c` that side is left out.

The cycles and branch misses come from the CPU's counters through Linux's `perf_event_open`, in user space, over all threads of the process. They need `kernel.perf_event_paranoid` at 2 or less; without them the benchmark gives the time alone. On a CPU with cores of two kinds they count on the performance cores, so pin it to those with `taskset`.
