# Speed

Over 25 languages the generated Go takes a median 24 times fewer CPU cycles than chroma v3.1.1 and the C 163 times fewer. By wall time they are 39 and 125 times faster.

Cycles lead here because they count all the work. Go's garbage collector runs on other cores, so its work hardly shows in the wall time. With it the generated Go takes 79.9 cycles a byte, and 26.0 without.

Each round lexes about 1 MB of different files before any file comes back. A benchmark that repeats one small file lets the CPU learn its branches, and then shows speeds that a file read once does not reach. Docker has only 288 kB in the corpus, so its files come back sooner.

`BenchmarkCorpus` times chroma, the generated Go and the C on at least 1 MB of different files per language, taken from the projects `testdata/corpus/SOURCES` lists. [speed.md](speed.md) holds the steps that made the lexers this fast.

Most timings in that file come from `testdata/bench`, one file of 10 to 57 kB per language lexed thousands of times, so they are of the kind a file read once does not reach.

The tables are for reglex 1ac7b67 against chroma v3.1.1 on 2026-12-26, as medians of four rounds on a Core Ultra 5 125H, pinned to its 8 performance threads, with Go 1.27.1 and gcc 14.2. They are made from the recorded run, [bench/results/bench.txt](../bench/results/bench.txt), and "Running it" below repeats it.

## Cycles

cycles/B is CPU cycles per byte of text, summed over all threads, and misses/kB the branches the CPU mispredicted per 1,000 bytes. "chroma over Go" says how many times more cycles chroma takes.

The Go column is the tokens of `Tokenise`, collected. The next is `Spans`, which gives the same tokens as positions without strings. The C is timed in C alone, from code points to tokens.

| Language | kB | chroma, cycles/B | Go | Go, spans | C | chroma over Go | chroma over C | chroma, misses/kB | Go | C |
|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 1,001 | 1,198 | 51.0 | 23.0 | 8.94 | 23 | 134 | 2,062 | 160 | 119 |
| C | 1,016 | 2,528 | 88.9 | 46.1 | 13.7 | 28 | 184 | 4,804 | 275 | 183 |
| C# | 1,018 | 1,202 | 53.3 | 22.2 | 7.96 | 23 | 151 | 1,762 | 139 | 87.8 |
| C++ | 1,002 | 3,370 | 99.0 | 46.6 | 14.3 | 34 | 235 | 5,734 | 289 | 192 |
| CSS | 1,033 | 3,630 | 108 | 49.9 | 22.2 | 34 | 163 | 5,765 | 215 | 113 |
| Docker | 288 | 1,399 | 95.4 | 50.2 | 15.5 | 15 | 91 | 2,627 | 267 | 134 |
| Go | 1,017 | 2,151 | 79.8 | 31.0 | 8.81 | 27 | 244 | 3,739 | 204 | 125 |
| HTML | 1,001 | 1,360 | 65.2 | 29.4 | 6.04 | 21 | 225 | 2,400 | 101 | 17.8 |
| Java | 1,001 | 2,182 | 62.6 | 28.4 | 11.6 | 35 | 188 | 3,704 | 205 | 150 |
| JavaScript | 1,006 | 2,642 | 111 | 51.9 | 19.0 | 24 | 139 | 4,050 | 325 | 214 |
| JSON | 1,000 | 1,096 | 58.5 | 20.7 | 5.32 | 19 | 206 | 1,756 | 94.9 | 28.4 |
| Kotlin | 1,004 | 1,666 | 69.9 | 29.2 | 11.2 | 24 | 149 | 2,714 | 197 | 132 |
| Lua | 1,053 | 1,566 | 76.3 | 34.6 | 10.9 | 21 | 143 | 2,755 | 197 | 121 |
| Makefile | 1,000 | 1,600 | 111 | 55.1 | 17.3 | 14 | 92 | 2,842 | 333 | 192 |
| markdown | 1,001 | 5,020 | 48.2 | 32.3 | 16.9 | 104 | 296 | 7,434 | 218 | 166 |
| MySQL | 1,014 | 2,382 | 106 | 40.7 | 10.5 | 22 | 227 | 3,698 | 228 | 113 |
| Nix | 1,001 | 3,575 | 79.9 | 26.7 | 11.4 | 45 | 314 | 5,216 | 210 | 130 |
| PHP | 1,021 | 1,178 | 55.4 | 21.7 | 7.80 | 21 | 151 | 2,021 | 171 | 111 |
| Python | 1,056 | 4,017 | 85.9 | 36.2 | 12.0 | 47 | 335 | 7,022 | 258 | 163 |
| Ruby | 1,002 | 4,272 | 80.1 | 34.4 | 13.0 | 53 | 328 | 6,114 | 255 | 176 |
| Rust | 1,014 | 2,388 | 85.4 | 35.1 | 14.2 | 28 | 169 | 4,380 | 277 | 190 |
| TOML | 955 | 1,377 | 98.9 | 30.3 | 9.94 | 14 | 139 | 2,187 | 198 | 79.4 |
| TypeScript | 1,002 | 2,426 | 87.9 | 42.7 | 18.8 | 28 | 129 | 4,315 | 309 | 228 |
| XML | 1,012 | 397 | 35.5 | 11.2 | 4.79 | 11 | 83 | 765 | 76.3 | 34.6 |
| YAML | 1,008 | 780 | 55.5 | 20.9 | 9.39 | 14 | 83 | 1,270 | 190 | 115 |

The generated Go takes a median 23.8 times fewer cycles than chroma, from 11 times for XML to 104 for markdown. The C takes 163 times fewer, from 83 for XML to 335 for Python. `Spans` takes 54.9 times fewer than chroma, and a median 0.43 of the cycles of the tokens. The median spread of the four rounds was 0.9% for chroma, 2.0% for Go and 2.5% for the C.

Docker and TOML have less than 1 MB in the corpus, so they are timed on all there is.

## Wall time

| Language | chroma, ns/B | Go | Go, spans | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|
| Bash | 207 | 5.41 | 3.20 | 2.03 | 38 | 102 |
| C | 446 | 9.24 | 5.87 | 3.15 | 48 | 142 |
| C# | 183 | 5.47 | 3.01 | 1.80 | 33 | 101 |
| C++ | 605 | 10.1 | 5.97 | 3.25 | 60 | 186 |
| CSS | 670 | 10.5 | 6.03 | 5.02 | 64 | 134 |
| Docker | 232 | 9.99 | 6.66 | 3.31 | 23 | 70 |
| Go | 381 | 7.23 | 3.54 | 1.99 | 53 | 191 |
| HTML | 181 | 6.15 | 3.26 | 1.37 | 29 | 132 |
| Java | 387 | 6.68 | 4.03 | 2.63 | 58 | 147 |
| JavaScript | 410 | 11.7 | 7.13 | 4.28 | 35 | 96 |
| JSON | 155 | 5.30 | 2.45 | 1.22 | 29 | 127 |
| Kotlin | 269 | 6.83 | 3.70 | 2.53 | 39 | 106 |
| Lua | 229 | 7.60 | 4.30 | 2.48 | 30 | 92 |
| Makefile | 263 | 11.8 | 7.66 | 3.94 | 22 | 67 |
| markdown | 838 | 7.10 | 5.79 | 3.79 | 118 | 221 |
| MySQL | 402 | 9.26 | 4.35 | 2.40 | 43 | 167 |
| Nix | 517 | 7.42 | 3.55 | 2.42 | 70 | 214 |
| PHP | 185 | 5.43 | 2.90 | 1.77 | 34 | 105 |
| Python | 772 | 8.25 | 4.48 | 2.74 | 94 | 282 |
| Ruby | 842 | 8.10 | 4.57 | 2.97 | 104 | 283 |
| Rust | 400 | 8.50 | 4.68 | 3.20 | 47 | 125 |
| TOML | 206 | 8.01 | 3.16 | 1.94 | 26 | 106 |
| TypeScript | 407 | 9.74 | 6.25 | 4.25 | 42 | 96 |
| XML | 52.2 | 3.29 | 1.60 | 1.02 | 16 | 51 |
| YAML | 133 | 5.72 | 3.28 | 1.97 | 23 | 68 |

By wall time the generated Go is a median 39.4 times faster than chroma, from 16 times for XML to 118 for markdown. The C is 125 times faster, from 51 for XML to 283 for Ruby. `Spans` is 65 times faster than chroma and takes a median 0.56 of the time of the tokens. The median spread of a time's four rounds was 0.9% for chroma, 1.4% for Go and 2.8% for the C.

## Cycles without the garbage collector

chroma and the generated Go go from a source to a list of tokens, which the collector then has to read. The C has no collector. So each language was also timed with the collector off, `GOGC=off`, in rounds that took turns with the others.

| Language | chroma, cycles/B | Go | Go, spans | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|
| Bash | 863 | 18.2 | 13.4 | 8.95 | 48 | 96 |
| C | 1,910 | 31.8 | 24.3 | 13.7 | 60 | 140 |
| C# | 762 | 18.2 | 12.9 | 8.02 | 42 | 95 |
| C++ | 2,600 | 32.8 | 24.5 | 14.0 | 79 | 186 |
| CSS | 2,900 | 34.1 | 24.7 | 22.0 | 85 | 132 |
| Docker | 949 | 35.0 | 26.9 | 14.2 | 27 | 67 |
| Go | 1,635 | 22.5 | 14.5 | 8.86 | 73 | 185 |
| HTML | 721 | 20.8 | 12.6 | 6.17 | 35 | 117 |
| Java | 1,650 | 22.8 | 17.2 | 11.6 | 73 | 142 |
| JavaScript | 1,691 | 40.7 | 29.2 | 18.9 | 42 | 89 |
| JSON | 619 | 17.1 | 9.86 | 5.21 | 36 | 119 |
| Kotlin | 1,118 | 22.4 | 15.3 | 11.2 | 50 | 100 |
| Lua | 930 | 26.0 | 17.7 | 11.0 | 36 | 85 |
| Makefile | 1,084 | 42.7 | 31.6 | 17.3 | 25 | 63 |
| markdown | 3,544 | 28.6 | 24.6 | 16.8 | 124 | 212 |
| MySQL | 1,677 | 29.2 | 17.8 | 10.4 | 57 | 161 |
| Nix | 2,078 | 24.7 | 14.3 | 10.7 | 84 | 195 |
| PHP | 766 | 17.8 | 12.2 | 7.71 | 43 | 99 |
| Python | 3,366 | 26.0 | 18.5 | 12.0 | 129 | 281 |
| Ruby | 3,630 | 26.1 | 19.1 | 13.1 | 139 | 278 |
| Rust | 1,674 | 27.7 | 19.4 | 14.1 | 60 | 119 |
| TOML | 834 | 23.5 | 12.5 | 8.43 | 35 | 99 |
| TypeScript | 1,721 | 34.5 | 26.4 | 18.8 | 50 | 92 |
| XML | 212 | 10.9 | 6.67 | 4.52 | 19 | 47 |
| YAML | 567 | 19.4 | 14.1 | 8.76 | 29 | 65 |

With the collector off the generated Go takes a median 49.9 times fewer cycles than chroma and the C 117 times fewer. The collector weighs on chroma and more on the generated Go: 79.9 cycles per byte against 26.0 without it, at the median. `Spans` takes 32.3 with it and 17.7 without.

The wall time does not fall with the collector off: the generated Go takes 8.47 ns/B against 7.60. The median spread of these cycles' four rounds was 1.1% to 2.2%.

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
