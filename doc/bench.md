# Speed

Over 25 languages the generated Go takes a median 29 times fewer CPU cycles than chroma v3.1.1 and the C 166 times fewer. By wall time they are 44 and 124 times faster.

Cycles lead here because they count all the work. Go's garbage collector runs on other cores, so its work hardly shows in the wall time. With it the generated Go takes 61.3 cycles a byte, and 22.1 without.

Each round lexes about 1 MB of different files before any file comes back. A benchmark that repeats one small file lets the CPU learn its branches, and then shows speeds that a file read once does not reach. Docker has only 288 kB in the corpus, so its files come back sooner.

`BenchmarkCorpus` times chroma, the generated Go and the C on at least 1 MB of different files per language, taken from the projects `testdata/corpus/SOURCES` lists. [speed.md](speed.md) holds the steps that made the lexers this fast.

Most timings in that file come from `testdata/bench`, one file of 10 to 57 kB per language lexed thousands of times, so they are of the kind a file read once does not reach.

The tables are for reglex 2b15607 against chroma v3.1.1 on 2026-12-27, as medians of four rounds on a Core Ultra 5 125H, pinned to its 8 performance threads, with Go 1.27.1 and gcc 14.2. They are made from the recorded run, [bench/results/bench.txt](../bench/results/bench.txt), and "Running it" below repeats it.

## Cycles

cycles/B is CPU cycles per byte of text, summed over all threads, and misses/kB the branches the CPU mispredicted per 1,000 bytes. "chroma over Go" says how many times more cycles chroma takes.

The Go column is the tokens of `Tokenise`, collected. The next is `Spans`, which gives the same tokens as positions without strings. After it comes `SpansAppend`, which puts the spans in a list the program uses again. The C is timed in C alone, from code points to tokens.

| Language | kB | chroma, cycles/B | Go | Go, spans | Go, spans in a used list | C | chroma over Go | chroma over C | chroma, misses/kB | Go | C |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 1,001 | 1,194 | 40.4 | 21.7 | 9.38 | 8.98 | 30 | 133 | 2,080 | 146 | 120 |
| C | 1,016 | 2,560 | 77.4 | 35.8 | 15.4 | 13.6 | 33 | 188 | 4,820 | 247 | 184 |
| C# | 1,018 | 1,210 | 46.3 | 20.7 | 8.80 | 7.88 | 26 | 154 | 1,804 | 130 | 88.0 |
| C++ | 1,002 | 3,378 | 92.3 | 41.0 | 15.6 | 13.9 | 37 | 243 | 5,795 | 273 | 190 |
| CSS | 1,033 | 3,656 | 102 | 48.6 | 14.9 | 22.0 | 36 | 166 | 5,809 | 208 | 112 |
| Docker | 288 | 1,400 | 46.8 | 24.7 | 14.2 | 14.4 | 30 | 97 | 2,664 | 164 | 132 |
| Go | 1,017 | 2,167 | 74.0 | 29.6 | 9.16 | 8.97 | 29 | 242 | 3,756 | 196 | 124 |
| HTML | 1,001 | 1,348 | 59.9 | 26.0 | 7.08 | 6.02 | 23 | 224 | 2,397 | 91.1 | 18.2 |
| Java | 1,001 | 2,193 | 54.0 | 24.9 | 11.7 | 11.6 | 41 | 189 | 3,732 | 192 | 149 |
| JavaScript | 1,006 | 2,544 | 94.2 | 48.8 | 21.9 | 18.9 | 27 | 135 | 3,916 | 303 | 214 |
| JSON | 1,000 | 1,116 | 52.8 | 19.0 | 6.03 | 5.22 | 21 | 214 | 1,792 | 87.2 | 28.7 |
| Kotlin | 1,004 | 1,632 | 61.3 | 27.0 | 10.2 | 11.3 | 27 | 144 | 2,672 | 186 | 133 |
| Lua | 1,053 | 1,574 | 71.6 | 30.8 | 10.6 | 11.1 | 22 | 142 | 2,796 | 193 | 124 |
| Makefile | 1,000 | 1,610 | 65.2 | 33.4 | 17.5 | 17.7 | 25 | 91 | 2,862 | 239 | 194 |
| markdown | 1,001 | 4,856 | 27.9 | 19.2 | 13.8 | 15.0 | 174 | 323 | 7,168 | 189 | 169 |
| MySQL | 1,014 | 2,394 | 98.5 | 40.5 | 10.8 | 10.7 | 24 | 223 | 3,736 | 220 | 113 |
| Nix | 1,001 | 3,594 | 55.1 | 25.1 | 9.98 | 11.5 | 65 | 312 | 5,274 | 174 | 130 |
| PHP | 1,021 | 1,153 | 47.6 | 19.4 | 8.47 | 7.94 | 24 | 145 | 2,001 | 162 | 112 |
| Python | 1,056 | 3,966 | 77.7 | 34.8 | 12.2 | 12.2 | 51 | 326 | 6,915 | 247 | 165 |
| Ruby | 1,002 | 4,265 | 68.1 | 31.2 | 13.4 | 13.0 | 63 | 328 | 6,142 | 235 | 175 |
| Rust | 1,014 | 2,385 | 70.4 | 33.2 | 13.2 | 14.0 | 34 | 171 | 4,418 | 256 | 186 |
| TOML | 955 | 1,397 | 55.0 | 22.4 | 7.18 | 9.61 | 25 | 145 | 2,228 | 137 | 78.1 |
| TypeScript | 1,002 | 2,432 | 77.1 | 39.2 | 19.5 | 18.7 | 32 | 130 | 4,346 | 292 | 228 |
| XML | 1,012 | 395 | 21.8 | 9.94 | 4.46 | 4.92 | 18 | 80 | 763 | 56.4 | 35.5 |
| YAML | 1,008 | 781 | 35.9 | 17.6 | 10.6 | 9.35 | 22 | 84 | 1,301 | 159 | 115 |

The generated Go takes a median 29.3 times fewer cycles than chroma, from 18 times for XML to 174 for markdown. The C takes 166 times fewer, from 80 for XML to 328 for Ruby. `Spans` takes 60.4 times fewer than chroma, and a median 0.46 of the cycles of the tokens. `SpansAppend` takes 0.43 of the cycles of `Spans`. The median spread of the four rounds was 1.8% for chroma, 1.5% for Go and 1.7% for the C.

Docker and TOML have less than 1 MB in the corpus, so they are timed on all there is.

## Wall time

| Language | chroma, ns/B | Go | Go, spans | Go, spans in a used list | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|---|
| Bash | 207 | 4.67 | 2.98 | 2.10 | 2.07 | 44 | 100 |
| C | 450 | 8.29 | 4.93 | 3.43 | 3.12 | 54 | 144 |
| C# | 183 | 4.93 | 2.80 | 1.97 | 1.82 | 37 | 101 |
| C++ | 608 | 9.36 | 5.26 | 3.49 | 3.19 | 65 | 191 |
| CSS | 674 | 10.2 | 5.78 | 3.34 | 4.99 | 66 | 135 |
| Docker | 231 | 6.08 | 4.04 | 3.17 | 3.34 | 38 | 69 |
| Go | 384 | 6.75 | 3.37 | 2.04 | 2.04 | 57 | 188 |
| HTML | 182 | 5.66 | 2.92 | 1.58 | 1.38 | 32 | 132 |
| Java | 390 | 5.97 | 3.60 | 2.60 | 2.64 | 65 | 148 |
| JavaScript | 414 | 10.5 | 6.86 | 4.92 | 4.26 | 39 | 97 |
| JSON | 156 | 4.83 | 2.25 | 1.35 | 1.21 | 32 | 129 |
| Kotlin | 269 | 6.21 | 3.54 | 2.29 | 2.58 | 43 | 104 |
| Lua | 232 | 6.92 | 3.70 | 2.36 | 2.53 | 33 | 92 |
| Makefile | 262 | 7.86 | 5.22 | 3.92 | 4.08 | 33 | 64 |
| markdown | 836 | 4.40 | 3.59 | 3.07 | 3.39 | 190 | 246 |
| MySQL | 404 | 8.78 | 4.32 | 2.42 | 2.44 | 46 | 165 |
| Nix | 519 | 5.91 | 3.39 | 2.23 | 2.49 | 88 | 208 |
| PHP | 185 | 4.84 | 2.68 | 1.89 | 1.82 | 38 | 102 |
| Python | 772 | 7.67 | 4.24 | 2.74 | 2.78 | 101 | 278 |
| Ruby | 842 | 7.23 | 4.29 | 2.99 | 2.97 | 116 | 283 |
| Rust | 401 | 7.38 | 4.39 | 2.95 | 3.24 | 54 | 124 |
| TOML | 208 | 5.25 | 2.62 | 1.61 | 1.92 | 40 | 109 |
| TypeScript | 408 | 9.08 | 5.88 | 4.36 | 4.22 | 45 | 97 |
| XML | 52.7 | 2.40 | 1.42 | 1.00 | 1.06 | 22 | 50 |
| YAML | 135 | 4.46 | 2.92 | 2.38 | 2.03 | 30 | 66 |

By wall time the generated Go is a median 44.4 times faster than chroma, from 22 times for XML to 190 for markdown. The C is 124 times faster, from 50 for XML to 283 for Ruby. `Spans` is 76 times faster than chroma and takes a median 0.57 of the time of the tokens. The median spread of a time's four rounds was 1.2% for chroma, 1.4% for Go and 2.1% for the C.

## Cycles without the garbage collector

chroma and the generated Go go from a source to a list of tokens, which the collector then has to read. The C has no collector. So each language was also timed with the collector off, `GOGC=off`, in rounds that took turns with the others.

| Language | chroma, cycles/B | Go | Go, spans | Go, spans in a used list | C | chroma over Go | chroma over C |
|---|---|---|---|---|---|---|---|
| Bash | 876 | 16.8 | 12.8 | 9.38 | 9.20 | 52 | 95 |
| C | 1,934 | 29.1 | 20.6 | 15.4 | 13.4 | 66 | 144 |
| C# | 774 | 17.2 | 11.9 | 8.84 | 7.98 | 45 | 97 |
| C++ | 2,650 | 31.8 | 21.9 | 15.7 | 14.1 | 83 | 189 |
| CSS | 2,928 | 33.4 | 23.4 | 15.0 | 22.1 | 88 | 133 |
| Docker | 979 | 23.0 | 17.2 | 14.3 | 14.6 | 43 | 67 |
| Go | 1,647 | 22.1 | 14.0 | 9.08 | 8.90 | 75 | 185 |
| HTML | 743 | 18.7 | 11.6 | 7.16 | 6.30 | 40 | 118 |
| Java | 1,680 | 20.8 | 15.4 | 11.6 | 11.6 | 81 | 145 |
| JavaScript | 1,754 | 38.7 | 28.6 | 21.9 | 19.0 | 45 | 92 |
| JSON | 656 | 15.8 | 9.12 | 6.06 | 5.29 | 41 | 124 |
| Kotlin | 1,131 | 21.3 | 14.6 | 10.3 | 11.2 | 53 | 101 |
| Lua | 962 | 23.5 | 15.5 | 10.5 | 11.1 | 41 | 87 |
| Makefile | 1,105 | 29.6 | 21.8 | 17.6 | 17.6 | 37 | 63 |
| markdown | 3,642 | 18.7 | 15.7 | 13.8 | 15.3 | 195 | 238 |
| MySQL | 1,726 | 28.8 | 17.1 | 10.8 | 10.9 | 60 | 158 |
| Nix | 2,133 | 21.0 | 13.8 | 10.0 | 10.5 | 102 | 203 |
| PHP | 790 | 16.7 | 11.5 | 8.47 | 8.00 | 47 | 99 |
| Python | 3,401 | 25.7 | 17.6 | 12.2 | 12.3 | 132 | 276 |
| Ruby | 3,653 | 25.1 | 18.3 | 13.2 | 13.1 | 146 | 279 |
| Rust | 1,734 | 26.3 | 18.1 | 13.1 | 14.0 | 66 | 124 |
| TOML | 879 | 18.3 | 10.4 | 7.22 | 8.39 | 48 | 105 |
| TypeScript | 1,754 | 33.4 | 25.0 | 19.6 | 18.8 | 53 | 93 |
| XML | 222 | 8.80 | 6.07 | 4.49 | 4.54 | 25 | 49 |
| YAML | 576 | 17.0 | 12.6 | 10.7 | 8.76 | 34 | 66 |

With the collector off the generated Go takes a median 52.6 times fewer cycles than chroma and the C 118 times fewer. The collector weighs on chroma and more on the generated Go: 61.3 cycles per byte against 22.1 without it, at the median. `Spans` takes 27.0 with it and 15.5 without.

The wall time does not fall with the collector off: the generated Go takes 7.17 ns/B against 6.21. The median spread of these cycles' four rounds was 0.9% to 2.6%.

## Running it

[bench/run.sh](../bench/run.sh) does it all from a clone of the repository: it fetches the 44 projects into `CORPUS`, 7.5 GB, builds the lexers and times them. It needs Go, git and a C compiler, and a machine at rest, since it refuses to time when more than 1% of the CPU time is busy.

```
bench/run.sh --collector-off CORPUS OUT
bench/table.py < OUT/record.txt
bench/table.py --against=bench/results/bench.txt < OUT/record.txt
```

The run took 34 minutes there with the build, without the download. A run that you stop, or that finds the machine busy, keeps its finished rounds: the same command with `--resume` added goes on from there. `OUT/record.txt` holds what ran, on what and each round's times. The first `table.py` prints the tables of this page. The second compares the run with the recorded one. [bench/all.sh](../bench/all.sh) runs the checks and this timing unattended, as [checks.md](checks.md) describes.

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
