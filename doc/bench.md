# Speed on 1 MB of different files

`BenchmarkCorpus` times chroma, the generated Go and the C on at least 1 MB of different files per language, taken from the projects `testdata/corpus/SOURCES` lists. [speed.md](speed.md) and [c.md](c.md) hold the steps that made the lexers this fast.

The timings in those two files come from `testdata/bench`, one file of 10 to 57 kB per language lexed thousands of times. The CPU's branch predictor learns such a file, so they show speeds a file read once does not reach. Here a round lexes hundreds of files before it comes back to the first.

The table is for reglex a3161ab against chroma v3.1.1 on 2026-12-22, as medians of four rounds on a Core Ultra 5 125H, pinned to its 8 performance threads. ns/B is wall time per byte of text, and misses/kB the branches the CPU mispredicted per 1,000 bytes. The median spread of a figure's four rounds was 1.5%.

| Language | kB | chroma, ns/B | Go | C | chroma, cycles/B | Go | C | chroma, misses/kB | Go | C | Go over chroma | C over chroma |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 1,001 | 205 | 8.42 | 4.15 | 1,178 | 70.8 | 18.5 | 2,057 | 214 | 150 | 0.041 | 0.020 |
| C | 1,016 | 441 | 16.3 | 7.57 | 2,528 | 124 | 33.8 | 4,807 | 365 | 230 | 0.037 | 0.017 |
| C# | 1,018 | 178 | 7.91 | 3.25 | 1,124 | 67.2 | 14.5 | 1,695 | 147 | 89.3 | 0.045 | 0.018 |
| C++ | 1,002 | 593 | 14.2 | 5.82 | 3,290 | 118 | 26.0 | 5,734 | 308 | 186 | 0.024 | 0.010 |
| CSS | 1,033 | 672 | 19.4 | 8.81 | 3,644 | 148 | 39.5 | 5,739 | 276 | 149 | 0.029 | 0.013 |
| Docker | 288 | 229 | 18.2 | 8.70 | 1,383 | 175 | 38.8 | 2,628 | 398 | 187 | 0.080 | 0.038 |
| Go | 1,017 | 380 | 12.0 | 4.54 | 2,260 | 111 | 20.3 | 3,896 | 250 | 132 | 0.031 | 0.012 |
| HTML | 1,001 | 178 | 11.5 | 5.07 | 1,322 | 92.3 | 22.6 | 2,365 | 147 | 56.9 | 0.065 | 0.029 |
| Java | 1,001 | 383 | 11.0 | 6.35 | 2,020 | 87.5 | 28.4 | 3,519 | 231 | 184 | 0.029 | 0.017 |
| JavaScript | 1,006 | 401 | 16.7 | 7.13 | 2,475 | 148 | 31.9 | 3,918 | 366 | 215 | 0.042 | 0.018 |
| JSON | 1,000 | 153 | 7.24 | 2.39 | 1,086 | 70.6 | 10.7 | 1,740 | 109 | 36.9 | 0.047 | 0.016 |
| Kotlin | 1,004 | 265 | 10.4 | 4.43 | 1,621 | 90.7 | 19.8 | 2,638 | 216 | 130 | 0.039 | 0.017 |
| Lua | 1,053 | 225 | 10.7 | 4.64 | 1,479 | 90.5 | 20.8 | 2,662 | 208 | 125 | 0.047 | 0.021 |
| Makefile | 1,000 | 259 | 22.7 | 11.7 | 1,531 | 198 | 52.2 | 2,756 | 489 | 279 | 0.088 | 0.045 |
| markdown | 1,001 | 829 | 11.9 | 8.78 | 4,972 | 82.2 | 39.1 | 7,444 | 270 | 178 | 0.014 | 0.011 |
| MySQL | 1,014 | 397 | 14.0 | 6.70 | 2,472 | 126 | 30.0 | 3,886 | 247 | 131 | 0.035 | 0.017 |
| Nix | 1,001 | 503 | 11.3 | 4.37 | 3,342 | 113 | 19.5 | 4,920 | 253 | 131 | 0.023 | 0.009 |
| PHP | 1,021 | 183 | 8.19 | 3.74 | 1,168 | 71.5 | 16.7 | 2,039 | 186 | 114 | 0.045 | 0.020 |
| Python | 1,056 | 763 | 12.1 | 6.03 | 3,870 | 104 | 26.9 | 6,835 | 270 | 172 | 0.016 | 0.008 |
| Ruby | 1,002 | 833 | 11.7 | 5.97 | 4,030 | 101 | 26.7 | 5,828 | 276 | 183 | 0.014 | 0.007 |
| Rust | 1,014 | 393 | 12.2 | 5.33 | 2,294 | 110 | 23.8 | 4,367 | 293 | 177 | 0.031 | 0.014 |
| TOML | 955 | 203 | 12.5 | 3.56 | 1,360 | 151 | 15.9 | 2,188 | 263 | 86.1 | 0.062 | 0.018 |
| TypeScript | 1,002 | 406 | 13.9 | 6.49 | 2,491 | 110 | 29.0 | 4,500 | 330 | 229 | 0.034 | 0.016 |
| XML | 1,012 | 51.5 | 4.64 | 1.67 | 396 | 51.5 | 7.46 | 764 | 95.9 | 36.3 | 0.090 | 0.032 |
| YAML | 1,008 | 135 | 11.1 | 4.28 | 827 | 116 | 19.1 | 1,358 | 292 | 136 | 0.083 | 0.032 |

The generated Go takes a median 0.039 times chroma's time, from 0.014 for Ruby and Markdown to 0.090 for XML. The C takes 0.017 times, from 0.007 for Ruby to 0.045 for Makefile, and 0.44 times the generated Go's.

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
