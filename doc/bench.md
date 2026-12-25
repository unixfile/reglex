# Speed

Over 25 languages the generated Go is a median 39 times faster than chroma v3.1.1 and the C 125 times.

`BenchmarkCorpus` times chroma, the generated Go and the C on at least 1 MB of different files per language, taken from the projects `testdata/corpus/SOURCES` lists. [speed.md](speed.md) holds the steps that made the lexers this fast.

Most timings in that file come from `testdata/bench`, one file of 10 to 57 kB per language lexed thousands of times. The CPU's branch predictor learns such a file, so they show speeds a file read once does not reach. Here a round lexes hundreds of files before it comes back to the first.

The tables are for reglex b7bc0f1 against chroma v3.1.1 on 2026-12-25, as medians of four rounds on a Core Ultra 5 125H, pinned to its 8 performance threads, with Go 1.27.1 and gcc 14.2. They are made from the recorded run, [bench/results/bench.txt](../bench/results/bench.txt), and "Running it" below repeats it. ns/B is wall time per byte of text, and misses/kB the branches the CPU mispredicted per 1,000 bytes. The last columns say how many times faster than chroma each is.

| Language | kB | chroma, ns/B | Go | Go, spans | C | chroma, misses/kB | Go | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 1,001 | 203 | 5.40 | 3.20 | 2.05 | 2,082 | 161 | 120 | 37 | 99 |
| C | 1,016 | 435 | 9.30 | 5.87 | 3.12 | 4,843 | 277 | 184 | 47 | 140 |
| C# | 1,018 | 178 | 5.46 | 3.03 | 1.81 | 1,796 | 138 | 87.9 | 33 | 98 |
| C++ | 1,002 | 590 | 10.1 | 5.92 | 3.17 | 5,771 | 290 | 193 | 58 | 186 |
| CSS | 1,033 | 670 | 10.6 | 5.96 | 4.99 | 5,786 | 219 | 113 | 63 | 134 |
| Docker | 288 | 227 | 10.1 | 6.73 | 3.29 | 2,716 | 270 | 136 | 23 | 69 |
| Go | 1,017 | 370 | 7.34 | 3.55 | 2.05 | 3,773 | 206 | 125 | 50 | 181 |
| HTML | 1,001 | 179 | 6.16 | 3.24 | 1.38 | 2,430 | 103 | 17.9 | 29 | 130 |
| Java | 1,001 | 381 | 6.69 | 4.01 | 2.59 | 3,726 | 205 | 147 | 57 | 147 |
| JavaScript | 1,006 | 404 | 11.7 | 7.12 | 4.32 | 4,140 | 328 | 212 | 35 | 93 |
| JSON | 1,000 | 152 | 5.34 | 2.42 | 1.21 | 1,754 | 97.7 | 28.5 | 28 | 125 |
| Kotlin | 1,004 | 266 | 6.81 | 3.68 | 2.48 | 2,786 | 198 | 131 | 39 | 107 |
| Lua | 1,053 | 225 | 7.51 | 4.23 | 2.51 | 2,782 | 198 | 122 | 30 | 90 |
| Makefile | 1,000 | 258 | 11.8 | 7.67 | 3.89 | 2,880 | 335 | 190 | 22 | 66 |
| markdown | 1,001 | 814 | 7.14 | 5.76 | 3.83 | 7,526 | 219 | 166 | 114 | 213 |
| MySQL | 1,014 | 393 | 9.23 | 4.41 | 2.45 | 3,728 | 226 | 113 | 43 | 161 |
| Nix | 1,001 | 510 | 7.48 | 3.60 | 2.37 | 5,272 | 211 | 130 | 68 | 215 |
| PHP | 1,021 | 181 | 5.43 | 2.89 | 1.82 | 2,049 | 172 | 115 | 33 | 99 |
| Python | 1,056 | 755 | 8.23 | 4.47 | 2.70 | 7,010 | 258 | 162 | 92 | 279 |
| Ruby | 1,002 | 822 | 8.05 | 4.48 | 2.96 | 6,262 | 256 | 175 | 102 | 278 |
| Rust | 1,014 | 398 | 8.46 | 4.63 | 3.18 | 4,410 | 276 | 187 | 47 | 125 |
| TOML | 955 | 200 | 8.14 | 3.19 | 1.93 | 2,202 | 199 | 78.4 | 25 | 103 |
| TypeScript | 1,002 | 400 | 9.65 | 6.13 | 4.25 | 4,396 | 308 | 230 | 41 | 94 |
| XML | 1,012 | 52.1 | 3.32 | 1.62 | 1.03 | 766 | 76.7 | 34.8 | 16 | 50 |
| YAML | 1,008 | 132 | 5.65 | 3.24 | 1.97 | 1,274 | 191 | 114 | 23 | 67 |

By wall time the generated Go is a median 39.0 times faster than chroma, from 16 times for XML to 114 for markdown. The C is 125 times faster, from 50 for XML to 279 for Python. The median spread of a time's four rounds was 1.1% for chroma, 1.3% for Go and 2.9% for the C.

The Go column is the tokens of `Tokenise`, collected. The next is `Spans`, which gives the same tokens as positions without strings. It takes a median 0.56 of the time of the tokens and is 65 times faster than chroma.

Docker and TOML have less than 1 MB in the corpus, so they are timed on all there is.

## Cycles, with and without the garbage collector

chroma and the generated Go go from a source to a list of tokens, which Go's garbage collector then has to read. It runs on other threads, so it adds cycles and little wall time. The C is timed in C alone, from code points to tokens, and has no collector. So each language was also timed with the collector off, `GOGC=off`, in rounds that took turns with the others. The last columns are ratios of those cycles.

| Language | chroma, cycles/B | Go | C | chroma, no collector | Go | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|---|---|
| Bash | 1,176 | 52.1 | 9.01 | 843 | 17.9 | 9.00 | 47 | 94 |
| C | 2,503 | 88.7 | 13.7 | 1,866 | 30.8 | 13.8 | 61 | 136 |
| C# | 1,186 | 53.4 | 8.03 | 748 | 17.8 | 8.02 | 42 | 93 |
| C++ | 3,290 | 99.0 | 14.1 | 2,552 | 31.2 | 14.0 | 82 | 182 |
| CSS | 3,630 | 109 | 22.1 | 2,898 | 31.9 | 22.1 | 91 | 131 |
| Docker | 1,416 | 97.3 | 15.5 | 932 | 34.8 | 14.5 | 27 | 64 |
| Go | 2,090 | 80.8 | 9.00 | 1,599 | 21.7 | 9.04 | 74 | 177 |
| HTML | 1,360 | 66.6 | 6.07 | 704 | 19.7 | 5.98 | 36 | 118 |
| Java | 2,148 | 63.0 | 11.5 | 1,606 | 21.8 | 11.3 | 74 | 142 |
| JavaScript | 2,608 | 113 | 19.1 | 1,662 | 39.2 | 18.9 | 42 | 88 |
| JSON | 1,086 | 60.3 | 5.32 | 610 | 16.4 | 5.24 | 37 | 116 |
| Kotlin | 1,688 | 70.8 | 11.0 | 1,085 | 21.6 | 11.0 | 50 | 99 |
| Lua | 1,554 | 76.7 | 11.0 | 907 | 24.5 | 10.9 | 37 | 83 |
| Makefile | 1,586 | 112 | 17.3 | 1,066 | 41.0 | 17.4 | 26 | 61 |
| markdown | 4,914 | 48.5 | 17.1 | 3,452 | 28.4 | 17.0 | 121 | 203 |
| MySQL | 2,338 | 104 | 10.8 | 1,642 | 27.9 | 10.6 | 59 | 155 |
| Nix | 3,572 | 80.7 | 11.3 | 2,026 | 24.5 | 10.5 | 83 | 194 |
| PHP | 1,170 | 56.0 | 8.02 | 752 | 17.6 | 7.98 | 43 | 94 |
| Python | 3,942 | 85.1 | 11.8 | 3,266 | 25.4 | 12.0 | 129 | 273 |
| Ruby | 4,176 | 80.8 | 12.9 | 3,568 | 25.2 | 12.9 | 142 | 276 |
| Rust | 2,360 | 85.5 | 14.1 | 1,662 | 26.8 | 14.2 | 62 | 117 |
| TOML | 1,361 | 99.7 | 9.76 | 821 | 23.0 | 8.49 | 36 | 97 |
| TypeScript | 2,403 | 87.0 | 18.8 | 1,681 | 32.7 | 18.8 | 51 | 90 |
| XML | 395 | 35.9 | 4.87 | 204 | 10.8 | 4.50 | 19 | 45 |
| YAML | 772 | 55.2 | 9.18 | 559 | 19.0 | 8.59 | 29 | 65 |

With the collector off the generated Go takes a median 50.3 times fewer cycles than chroma and the C 116 times fewer. With it on the ratios are 23.1 and 164, since the collector weighs on chroma and more on the generated Go: 80.8 cycles per byte against 24.5 without it, at the median. `Spans` takes 32.6 with it and 17.5 without.

The wall time does not fall with the collector off: the generated Go takes 8.00 ns/B against 7.51. The median spread of the cycles' four rounds was 1.1% to 2.7%.

## Running it

[bench/run.sh](../bench/run.sh) does it all from a clone of the repository: it fetches the 44 projects into `CORPUS`, 7.5 GB, builds the lexers and times them. It needs Go, git and a C compiler, and a machine at rest, since it refuses to time when more than 1% of the CPU time is busy.

```
bench/run.sh --collector-off CORPUS OUT
bench/table.py < OUT/record.txt
bench/table.py --against=bench/results/bench.txt < OUT/record.txt
```

The run took 29 minutes there with the build, without the download. A run that you stop, or that finds the machine busy, keeps its finished rounds: the same command with `--resume` added goes on from there. `OUT/record.txt` holds what ran, on what and each round's times. The first `table.py` prints the tables of this page. The second compares the run with the recorded one.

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
