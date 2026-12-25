# Speed

Over 25 languages the generated Go takes a median 23 times fewer CPU cycles than chroma v3.1.1 and the C 164 times fewer. By wall time they are 39 and 125 times faster.

Cycles lead here because they count all the work. Go's garbage collector runs on other cores, so its work hardly shows in the wall time. With it the generated Go takes 80.8 cycles a byte, and 24.5 without.

`BenchmarkCorpus` times chroma, the generated Go and the C on at least 1 MB of different files per language, taken from the projects `testdata/corpus/SOURCES` lists. [speed.md](speed.md) holds the steps that made the lexers this fast.

Most timings in that file come from `testdata/bench`, one file of 10 to 57 kB per language lexed thousands of times. The CPU's branch predictor learns such a file, so they show speeds a file read once does not reach. Here a round lexes hundreds of files before it comes back to the first.

The tables are for reglex b7bc0f1 against chroma v3.1.1 on 2026-12-25, as medians of four rounds on a Core Ultra 5 125H, pinned to its 8 performance threads, with Go 1.27.1 and gcc 14.2. They are made from the recorded run, [bench/results/bench.txt](../bench/results/bench.txt), and "Running it" below repeats it.

## Cycles

cycles/B is CPU cycles per byte of text, summed over all threads, and misses/kB the branches the CPU mispredicted per 1,000 bytes. "chroma over Go" says how many times more cycles chroma takes.

The Go column is the tokens of `Tokenise`, collected. The next is `Spans`, which gives the same tokens as positions without strings. The C is timed in C alone, from code points to tokens.

| Language | kB | chroma, cycles/B | Go | Go, spans | C | chroma over Go | chroma over C | chroma, misses/kB | Go | C |
|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 1,001 | 1,176 | 52.1 | 23.1 | 9.01 | 23 | 131 | 2,082 | 161 | 120 |
| C | 1,016 | 2,503 | 88.7 | 46.3 | 13.7 | 28 | 183 | 4,843 | 277 | 184 |
| C# | 1,018 | 1,186 | 53.4 | 22.0 | 8.03 | 22 | 148 | 1,796 | 138 | 87.9 |
| C++ | 1,002 | 3,290 | 99.0 | 46.5 | 14.1 | 33 | 234 | 5,771 | 290 | 193 |
| CSS | 1,033 | 3,630 | 109 | 49.8 | 22.1 | 33 | 164 | 5,786 | 219 | 113 |
| Docker | 288 | 1,416 | 97.3 | 49.9 | 15.5 | 15 | 92 | 2,716 | 270 | 136 |
| Go | 1,017 | 2,090 | 80.8 | 30.7 | 9.00 | 26 | 232 | 3,773 | 206 | 125 |
| HTML | 1,001 | 1,360 | 66.6 | 30.1 | 6.07 | 20 | 224 | 2,430 | 103 | 17.9 |
| Java | 1,001 | 2,148 | 63.0 | 28.6 | 11.5 | 34 | 188 | 3,726 | 205 | 147 |
| JavaScript | 1,006 | 2,608 | 113 | 51.5 | 19.1 | 23 | 137 | 4,140 | 328 | 212 |
| JSON | 1,000 | 1,086 | 60.3 | 20.7 | 5.32 | 18 | 204 | 1,754 | 97.7 | 28.5 |
| Kotlin | 1,004 | 1,688 | 70.8 | 29.2 | 11.0 | 24 | 154 | 2,786 | 198 | 131 |
| Lua | 1,053 | 1,554 | 76.7 | 35.1 | 11.0 | 20 | 141 | 2,782 | 198 | 122 |
| Makefile | 1,000 | 1,586 | 112 | 55.5 | 17.3 | 14 | 92 | 2,880 | 335 | 190 |
| markdown | 1,001 | 4,914 | 48.5 | 32.6 | 17.1 | 101 | 288 | 7,526 | 219 | 166 |
| MySQL | 1,014 | 2,338 | 104 | 41.0 | 10.8 | 22 | 217 | 3,728 | 226 | 113 |
| Nix | 1,001 | 3,572 | 80.7 | 27.0 | 11.3 | 44 | 317 | 5,272 | 211 | 130 |
| PHP | 1,021 | 1,170 | 56.0 | 21.9 | 8.02 | 21 | 146 | 2,049 | 172 | 115 |
| Python | 1,056 | 3,942 | 85.1 | 36.8 | 11.8 | 46 | 333 | 7,010 | 258 | 162 |
| Ruby | 1,002 | 4,176 | 80.8 | 33.9 | 12.9 | 52 | 323 | 6,262 | 256 | 175 |
| Rust | 1,014 | 2,360 | 85.5 | 35.1 | 14.1 | 28 | 167 | 4,410 | 276 | 187 |
| TOML | 955 | 1,361 | 99.7 | 30.5 | 9.76 | 14 | 139 | 2,202 | 199 | 78.4 |
| TypeScript | 1,002 | 2,403 | 87.0 | 42.5 | 18.8 | 28 | 128 | 4,396 | 308 | 230 |
| XML | 1,012 | 395 | 35.9 | 11.4 | 4.87 | 11 | 81 | 766 | 76.7 | 34.8 |
| YAML | 1,008 | 772 | 55.2 | 21.5 | 9.18 | 14 | 84 | 1,274 | 191 | 114 |

The generated Go takes a median 23.1 times fewer cycles than chroma, from 11 times for XML to 101 for markdown. The C takes 164 times fewer, from 81 for XML to 333 for Python. `Spans` takes 54.0 times fewer than chroma, and a median 0.43 of the cycles of the tokens. The median spread of the four rounds was 1.4% for chroma, 2.4% for Go and 2.3% for the C.

Docker and TOML have less than 1 MB in the corpus, so they are timed on all there is.

## Wall time

| Language | chroma, ns/B | Go | Go, spans | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|
| Bash | 203 | 5.40 | 3.20 | 2.05 | 37 | 99 |
| C | 435 | 9.30 | 5.87 | 3.12 | 47 | 140 |
| C# | 178 | 5.46 | 3.03 | 1.81 | 33 | 98 |
| C++ | 590 | 10.1 | 5.92 | 3.17 | 58 | 186 |
| CSS | 670 | 10.6 | 5.96 | 4.99 | 63 | 134 |
| Docker | 227 | 10.1 | 6.73 | 3.29 | 23 | 69 |
| Go | 370 | 7.34 | 3.55 | 2.05 | 50 | 181 |
| HTML | 179 | 6.16 | 3.24 | 1.38 | 29 | 130 |
| Java | 381 | 6.69 | 4.01 | 2.59 | 57 | 147 |
| JavaScript | 404 | 11.7 | 7.12 | 4.32 | 35 | 93 |
| JSON | 152 | 5.34 | 2.42 | 1.21 | 28 | 125 |
| Kotlin | 266 | 6.81 | 3.68 | 2.48 | 39 | 107 |
| Lua | 225 | 7.51 | 4.23 | 2.51 | 30 | 90 |
| Makefile | 258 | 11.8 | 7.67 | 3.89 | 22 | 66 |
| markdown | 814 | 7.14 | 5.76 | 3.83 | 114 | 213 |
| MySQL | 393 | 9.23 | 4.41 | 2.45 | 43 | 161 |
| Nix | 510 | 7.48 | 3.60 | 2.37 | 68 | 215 |
| PHP | 181 | 5.43 | 2.89 | 1.82 | 33 | 99 |
| Python | 755 | 8.23 | 4.47 | 2.70 | 92 | 279 |
| Ruby | 822 | 8.05 | 4.48 | 2.96 | 102 | 278 |
| Rust | 398 | 8.46 | 4.63 | 3.18 | 47 | 125 |
| TOML | 200 | 8.14 | 3.19 | 1.93 | 25 | 103 |
| TypeScript | 400 | 9.65 | 6.13 | 4.25 | 41 | 94 |
| XML | 52.1 | 3.32 | 1.62 | 1.03 | 16 | 50 |
| YAML | 132 | 5.65 | 3.24 | 1.97 | 23 | 67 |

By wall time the generated Go is a median 39.0 times faster than chroma, from 16 times for XML to 114 for markdown. The C is 125 times faster, from 50 for XML to 279 for Python. `Spans` is 65 times faster than chroma and takes a median 0.56 of the time of the tokens. The median spread of a time's four rounds was 1.1% for chroma, 1.3% for Go and 2.9% for the C.

## Cycles without the garbage collector

chroma and the generated Go go from a source to a list of tokens, which the collector then has to read. The C has no collector. So each language was also timed with the collector off, `GOGC=off`, in rounds that took turns with the others.

| Language | chroma, cycles/B | Go | Go, spans | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|
| Bash | 843 | 17.9 | 13.5 | 9.00 | 47 | 94 |
| C | 1,866 | 30.8 | 23.9 | 13.8 | 61 | 136 |
| C# | 748 | 17.8 | 12.8 | 8.02 | 42 | 93 |
| C++ | 2,552 | 31.2 | 24.4 | 14.0 | 82 | 182 |
| CSS | 2,898 | 31.9 | 24.1 | 22.1 | 91 | 131 |
| Docker | 932 | 34.8 | 27.3 | 14.5 | 27 | 64 |
| Go | 1,599 | 21.7 | 14.6 | 9.04 | 74 | 177 |
| HTML | 704 | 19.7 | 12.6 | 5.98 | 36 | 118 |
| Java | 1,606 | 21.8 | 16.9 | 11.3 | 74 | 142 |
| JavaScript | 1,662 | 39.2 | 29.4 | 18.9 | 42 | 88 |
| JSON | 610 | 16.4 | 9.86 | 5.24 | 37 | 116 |
| Kotlin | 1,085 | 21.6 | 15.1 | 11.0 | 50 | 99 |
| Lua | 907 | 24.5 | 17.5 | 10.9 | 37 | 83 |
| Makefile | 1,066 | 41.0 | 31.6 | 17.4 | 26 | 61 |
| markdown | 3,452 | 28.4 | 24.6 | 17.0 | 121 | 203 |
| MySQL | 1,642 | 27.9 | 17.9 | 10.6 | 59 | 155 |
| Nix | 2,026 | 24.5 | 14.5 | 10.5 | 83 | 194 |
| PHP | 752 | 17.6 | 12.3 | 7.98 | 43 | 94 |
| Python | 3,266 | 25.4 | 18.5 | 12.0 | 129 | 273 |
| Ruby | 3,568 | 25.2 | 18.6 | 12.9 | 142 | 276 |
| Rust | 1,662 | 26.8 | 19.1 | 14.2 | 62 | 117 |
| TOML | 821 | 23.0 | 12.5 | 8.49 | 36 | 97 |
| TypeScript | 1,681 | 32.7 | 25.8 | 18.8 | 51 | 90 |
| XML | 204 | 10.8 | 6.85 | 4.50 | 19 | 45 |
| YAML | 559 | 19.0 | 13.8 | 8.59 | 29 | 65 |

With the collector off the generated Go takes a median 50.3 times fewer cycles than chroma and the C 116 times fewer. The collector weighs on chroma and more on the generated Go: 80.8 cycles per byte against 24.5 without it, at the median. `Spans` takes 32.6 with it and 17.5 without.

The wall time does not fall with the collector off: the generated Go takes 8.00 ns/B against 7.51. The median spread of these cycles' four rounds was 1.1% to 1.9%.

## Running it

[bench/run.sh](../bench/run.sh) does it all from a clone of the repository: it fetches the 44 projects into `CORPUS`, 7.5 GB, builds the lexers and times them. It needs Go, git and a C compiler, and a machine at rest, since it refuses to time when more than 1% of the CPU time is busy.

```
bench/run.sh --collector-off CORPUS OUT
bench/table.py < OUT/record.txt
bench/table.py --against=bench/results/bench.txt < OUT/record.txt
```

The run took 29 minutes there with the build, without the download. A run that you stop, or that finds the machine busy, keeps its finished rounds: the same command with `--resume` added goes on from there. `OUT/record.txt` holds what ran, on what and each round's times. The first `table.py` prints the tables of this page. The second compares the run with the recorded one. [bench/all.sh](../bench/all.sh) runs the checks and this timing unattended, as [checks.md](checks.md) describes.

Two runs give the same result when the multiple of chroma's cycles moved by at most 3% at the median of the languages and 10% for one language, on the same CPU model. Five runs on the machine above, from 2026-12-24 to 2026-12-25, moved by at most 1.8% at the median and 6.3% for one language between two runs of the same lexers. `table.py` shows how far the wall time moved and does not judge it, unless a record lacks cycles. On another CPU model it judges neither. The versions of Go and the C compiler are in the record and are not pinned.

The benchmark, `BenchmarkCorpus`, takes a language's files in the order of a hash of their paths, until it has 1,000,000 bytes. 43 languages have that much; the rest take all they have. `testdata/corpus/SUMS` holds a hash of the files taken for each language, and the run fails when they differ. `--lang=NAME` times one language, `--all-langs` every one with files and `--rounds=N` sets the rounds, 4 by default.

The cycles and branch misses come from the CPU's counters through Linux's `perf_event_open`, in user space, over all threads of the process. They need `kernel.perf_event_paranoid` at 2 or less; without them the benchmark gives the time alone. On a CPU with cores of two kinds they count on the performance cores, so `run.sh` pins the run to those.

## Comparing two commits

```
bench/compare.sh OLD NEW CORPUS OUT
```

This times both commits in turns and prints the cycles and the wall time of `NEW` over those of `OLD` for each language. A step is judged by its cycles. It checks the gain of a step in [speed.md](speed.md), whose figures until 2026-12-25 are times where they do not say cycles. For an `OLD` from before `BenchmarkCorpus`, d0a33cc, it times the generated Go alone.

## Smaller benchmarks

Two smaller benchmarks need no download. The first times the instructions against chroma on chroma's samples. The second times a directory of files, one per language, eg `testdata/bench`: 25 files from published projects, listed with their commits and licences in `testdata/bench/SOURCES`. With the tags `gen` and `c`, and the lexers written as [checks.md](checks.md) and [c.md](c.md) show, it times the generated Go and the C too.

```
go test -run '^$' -bench Samples .
REGLEX_BENCH=testdata/bench go test -run '^$' -bench Files .
```
