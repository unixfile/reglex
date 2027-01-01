# Speed

Over 25 languages the generated Go takes a median 30 times fewer CPU cycles than chroma v3.1.1 and the generated C 164 times fewer. By wall time they are 44 and 127 times faster, and the compact Go is 23 times faster.

Cycles lead here because they count all the work. Go's garbage collector runs on other cores, so its work hardly shows in the wall time. With it the generated Go takes 57.8 cycles a byte, and 22.4 without.

Each round lexes about 1 MB of different files before any file comes back. A benchmark that repeats one small file lets the CPU learn its branches, and then shows speeds that a file read once does not reach. Docker has only 288 kB in the corpus, so its files come back sooner.

`BenchmarkCorpus` times chroma, the generated Go and C and the compact Go on at least 1 MB of different files per language, taken from the projects `testdata/corpus/SOURCES` lists. [speed.md](speed.md) holds the steps that made the lexers this fast.

Most timings in that file come from `testdata/bench`, one file of 10 to 57 kB per language lexed thousands of times, so they are of the kind a file read once does not reach.

The tables are for reglex 50968ef against chroma v3.1.1 on 2027-01-01, as medians of four rounds on a Core Ultra 5 125H, pinned to its 8 performance threads, with Go 1.27.1 and gcc 14.2. They are made from the recorded run, [bench/results/bench.txt](../bench/results/bench.txt), and "Running it" below repeats it.

## Cycles

cycles/B is CPU cycles per byte of text, summed over all threads, and misses/kB the branches the CPU mispredicted per 1,000 bytes. "chroma over Go" says how many times more cycles chroma takes.

The Go column is the tokens of `Tokenise`, collected. The next is `Spans`, which gives the same tokens as positions without strings. After it comes `SpansAppend`, which puts the spans in a list the program uses again. The compact Go, that of [reglex-compact](go.md#every-language-in-a-small-program), is timed with `Tokenise` and `SpansAppend`. The generated C is timed in C alone, from code points to tokens.

| Language | kB | chroma, cycles/B | Go | Go, spans | Go, spans in a used list | compact Go | compact Go, spans in a used list | C | chroma over Go | chroma over compact Go | chroma over C | chroma, misses/kB | Go | C |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 1,001 | 1,221 | 38.2 | 20.9 | 9.37 | 61.5 | 29.7 | 9.20 | 32 | 20 | 133 | 2,114 | 143 | 122 |
| C | 1,016 | 2,476 | 75.0 | 35.0 | 15.8 | 102 | 43.6 | 13.8 | 33 | 24 | 179 | 4,766 | 242 | 183 |
| C# | 1,018 | 1,108 | 43.5 | 20.1 | 9.12 | 60.8 | 26.1 | 8.10 | 25 | 18 | 137 | 1,679 | 126 | 89.7 |
| C++ | 1,002 | 3,217 | 85.0 | 38.5 | 16.0 | 116 | 42.0 | 14.6 | 38 | 28 | 221 | 5,626 | 262 | 194 |
| CSS | 1,033 | 3,550 | 97.9 | 45.5 | 15.5 | 268 | 171 | 21.4 | 36 | 13 | 166 | 5,670 | 203 | 109 |
| Docker | 288 | 1,369 | 45.1 | 24.4 | 14.6 | 77.6 | 45.8 | 14.5 | 30 | 18 | 94 | 2,631 | 162 | 134 |
| Go | 1,017 | 2,074 | 69.3 | 28.8 | 9.12 | 95.6 | 32.7 | 8.76 | 30 | 22 | 237 | 3,649 | 193 | 124 |
| HTML | 1,001 | 1,274 | 56.7 | 24.6 | 6.99 | 141 | 60.4 | 5.93 | 22 | 9 | 215 | 2,288 | 85.6 | 17.3 |
| Java | 1,001 | 1,956 | 50.4 | 24.5 | 11.8 | 86.5 | 45.0 | 11.4 | 39 | 23 | 171 | 3,439 | 187 | 148 |
| JavaScript | 1,006 | 2,494 | 90.6 | 48.0 | 22.7 | 113 | 43.4 | 18.9 | 28 | 22 | 132 | 3,946 | 299 | 210 |
| JSON | 1,000 | 1,044 | 49.4 | 18.5 | 6.32 | 65.7 | 22.2 | 5.31 | 21 | 16 | 197 | 1,692 | 84.5 | 28.3 |
| Kotlin | 1,004 | 1,598 | 57.8 | 26.3 | 10.2 | 79.9 | 31.6 | 10.2 | 28 | 20 | 156 | 2,666 | 184 | 138 |
| Lua | 1,053 | 1,486 | 66.4 | 30.5 | 10.7 | 92.6 | 34.5 | 9.70 | 22 | 16 | 153 | 2,705 | 187 | 123 |
| Makefile | 1,000 | 1,457 | 63.0 | 32.7 | 18.1 | 146 | 107 | 17.6 | 23 | 10 | 83 | 2,674 | 237 | 195 |
| markdown | 1,001 | 4,756 | 28.3 | 19.0 | 14.0 | 72.6 | 60.7 | 15.3 | 168 | 66 | 310 | 7,189 | 192 | 174 |
| MySQL | 1,014 | 2,350 | 92.5 | 39.1 | 10.9 | 133 | 42.3 | 10.6 | 25 | 18 | 221 | 3,748 | 218 | 114 |
| Nix | 1,001 | 3,370 | 53.0 | 23.8 | 9.99 | 72.8 | 28.7 | 10.7 | 64 | 46 | 316 | 5,105 | 174 | 127 |
| PHP | 1,021 | 1,100 | 44.3 | 18.6 | 8.25 | 71.0 | 30.0 | 8.00 | 25 | 15 | 137 | 1,952 | 160 | 115 |
| Python | 1,056 | 3,819 | 73.7 | 34.0 | 12.5 | 102 | 35.6 | 12.1 | 52 | 38 | 316 | 6,757 | 247 | 165 |
| Ruby | 1,002 | 4,194 | 63.2 | 30.2 | 13.2 | 96.9 | 40.5 | 13.9 | 66 | 43 | 302 | 6,048 | 233 | 175 |
| Rust | 1,014 | 2,230 | 66.5 | 31.2 | 13.3 | 92.3 | 35.3 | 13.6 | 34 | 24 | 164 | 4,216 | 256 | 190 |
| TOML | 955 | 1,302 | 51.0 | 21.5 | 7.25 | 72.1 | 28.1 | 9.60 | 26 | 18 | 136 | 2,156 | 134 | 80.5 |
| TypeScript | 1,002 | 2,410 | 75.3 | 38.3 | 20.0 | 101 | 43.9 | 18.5 | 32 | 24 | 130 | 4,429 | 295 | 230 |
| XML | 1,012 | 377 | 20.8 | 9.81 | 4.49 | 32.5 | 17.5 | 4.96 | 18 | 12 | 76 | 758 | 56.5 | 34.8 |
| YAML | 1,008 | 762 | 33.8 | 17.6 | 10.6 | 71.2 | 46.8 | 8.55 | 23 | 11 | 89 | 1,268 | 160 | 113 |

The generated Go takes a median 29.9 times fewer cycles than chroma, from 18 times for XML to 168 for markdown. The generated C takes 164 times fewer, from 76 for XML to 316 for Nix. `Spans` takes 60.6 times fewer than chroma, and a median 0.46 of the cycles of the tokens. `SpansAppend` takes 165 times fewer than chroma, and a median 0.44 of the cycles of `Spans`. The compact Go takes 19.9 times fewer than chroma, from 9 for HTML to 66 for markdown, and its `SpansAppend` 46.9 times fewer. The median spread of the four rounds was 1.8% for chroma, 1.9% for Go, 3.0% for the compact Go and 1.8% for C.

Docker and TOML have less than 1 MB in the corpus, so they are timed on all there is.

## Wall time

| Language | chroma, ns/B | Go | Go, spans | Go, spans in a used list | compact Go | compact Go, spans in a used list | C | chroma over Go | chroma over compact Go | chroma over C |
|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 205 | 4.62 | 3.00 | 2.10 | 10.0 | 6.64 | 2.14 | 44 | 20 | 96 |
| C | 449 | 8.39 | 5.03 | 3.54 | 15.3 | 9.72 | 3.15 | 53 | 29 | 143 |
| C# | 181 | 4.87 | 2.85 | 2.04 | 9.22 | 5.82 | 1.86 | 37 | 20 | 97 |
| C++ | 604 | 9.32 | 5.32 | 3.57 | 16.0 | 9.39 | 3.33 | 65 | 38 | 181 |
| CSS | 681 | 10.1 | 5.71 | 3.46 | 47.5 | 38.4 | 4.86 | 67 | 14 | 140 |
| Docker | 232 | 6.14 | 4.13 | 3.27 | 13.7 | 10.3 | 3.38 | 38 | 17 | 69 |
| Go | 382 | 6.79 | 3.38 | 2.04 | 12.7 | 7.31 | 1.99 | 56 | 30 | 192 |
| HTML | 180 | 5.63 | 2.90 | 1.56 | 21.1 | 13.5 | 1.35 | 32 | 9 | 133 |
| Java | 388 | 5.88 | 3.62 | 2.64 | 14.3 | 10.0 | 2.62 | 66 | 27 | 148 |
| JavaScript | 413 | 10.7 | 7.06 | 5.08 | 15.7 | 9.79 | 4.30 | 39 | 26 | 96 |
| JSON | 155 | 4.79 | 2.32 | 1.41 | 8.82 | 4.97 | 1.22 | 32 | 18 | 127 |
| Kotlin | 269 | 6.15 | 3.50 | 2.28 | 11.8 | 7.11 | 2.34 | 44 | 23 | 115 |
| Lua | 228 | 6.83 | 3.73 | 2.40 | 13.1 | 7.71 | 2.22 | 33 | 17 | 103 |
| Makefile | 261 | 7.85 | 5.34 | 4.04 | 29.1 | 24.0 | 4.08 | 33 | 9 | 64 |
| markdown | 828 | 4.56 | 3.74 | 3.13 | 15.4 | 13.6 | 3.46 | 182 | 54 | 239 |
| MySQL | 403 | 8.71 | 4.33 | 2.45 | 17.4 | 9.47 | 2.42 | 46 | 23 | 166 |
| Nix | 520 | 5.87 | 3.37 | 2.24 | 10.5 | 6.43 | 2.50 | 89 | 50 | 208 |
| PHP | 183 | 4.77 | 2.65 | 1.85 | 10.4 | 6.71 | 1.83 | 38 | 18 | 100 |
| Python | 781 | 7.63 | 4.34 | 2.79 | 13.8 | 7.97 | 2.76 | 102 | 57 | 282 |
| Ruby | 855 | 7.06 | 4.24 | 2.95 | 14.3 | 9.05 | 3.18 | 121 | 60 | 269 |
| Rust | 409 | 7.37 | 4.42 | 2.97 | 12.9 | 7.88 | 3.14 | 56 | 32 | 130 |
| TOML | 204 | 5.17 | 2.58 | 1.62 | 10.2 | 6.28 | 2.03 | 40 | 20 | 101 |
| TypeScript | 405 | 9.12 | 6.06 | 4.46 | 15.2 | 9.82 | 4.22 | 44 | 27 | 96 |
| XML | 52.9 | 2.35 | 1.41 | 1.00 | 5.50 | 3.90 | 1.07 | 23 | 10 | 50 |
| YAML | 134 | 4.40 | 2.93 | 2.37 | 13.2 | 10.5 | 2.00 | 30 | 10 | 67 |

By wall time the generated Go is a median 44.4 times faster than chroma, from 23 times for XML to 182 for markdown. The generated C is 127 times faster, from 50 for XML to 282 for Python. `Spans` is 77 times faster than chroma and takes a median 0.59 of the time of the tokens. The compact Go is 23 times faster than chroma, from 9 for HTML to 60 for Ruby. The median spread of a time's four rounds was 1.1% for chroma, 1.7% for Go, 2.4% for the compact Go and 2.0% for C.

## Cycles without the garbage collector

chroma and the generated Go go from a source to a list of tokens, which the collector then has to read. The generated C has no collector. So each language was also timed with the collector off, `GOGC=off`, in rounds that took turns with the others.

| Language | chroma, cycles/B | Go | Go, spans | Go, spans in a used list | compact Go | compact Go, spans in a used list | C | chroma over Go | chroma over compact Go | chroma over C |
|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 867 | 17.1 | 12.8 | 9.37 | 39.0 | 29.7 | 9.31 | 51 | 22 | 93 |
| C | 1,922 | 29.5 | 21.2 | 15.8 | 59.9 | 43.7 | 14.1 | 65 | 32 | 137 |
| C# | 763 | 17.3 | 12.2 | 9.11 | 36.0 | 26.0 | 8.23 | 44 | 21 | 93 |
| C++ | 2,568 | 31.9 | 22.0 | 16.0 | 61.3 | 41.8 | 14.6 | 81 | 42 | 176 |
| CSS | 2,934 | 33.8 | 23.0 | 15.4 | 198 | 171 | 21.4 | 87 | 15 | 137 |
| Docker | 985 | 23.3 | 17.6 | 14.6 | 55.7 | 45.3 | 14.6 | 42 | 18 | 67 |
| Go | 1,646 | 22.4 | 13.9 | 9.06 | 49.0 | 32.9 | 8.90 | 73 | 34 | 185 |
| HTML | 746 | 18.5 | 11.5 | 7.04 | 84.5 | 60.4 | 5.78 | 40 | 9 | 129 |
| Java | 1,675 | 20.9 | 15.5 | 11.8 | 57.2 | 45.0 | 11.5 | 80 | 29 | 146 |
| JavaScript | 1,742 | 39.2 | 29.4 | 22.6 | 61.7 | 43.4 | 18.9 | 44 | 28 | 92 |
| JSON | 649 | 16.4 | 9.33 | 6.37 | 33.1 | 22.1 | 5.32 | 40 | 20 | 122 |
| Kotlin | 1,140 | 21.6 | 14.5 | 10.2 | 45.0 | 31.6 | 10.3 | 53 | 25 | 111 |
| Lua | 958 | 23.7 | 15.6 | 10.8 | 49.8 | 34.4 | 9.73 | 40 | 19 | 98 |
| Makefile | 1,105 | 30.1 | 22.6 | 18.1 | 124 | 107 | 17.5 | 37 | 9 | 63 |
| markdown | 3,602 | 19.0 | 16.0 | 14.2 | 67.3 | 60.7 | 15.2 | 189 | 53 | 237 |
| MySQL | 1,733 | 29.1 | 17.2 | 11.0 | 65.3 | 41.9 | 10.7 | 60 | 27 | 162 |
| Nix | 2,166 | 20.9 | 13.7 | 10.1 | 42.1 | 28.5 | 10.6 | 103 | 51 | 204 |
| PHP | 786 | 16.9 | 11.3 | 8.34 | 41.0 | 30.0 | 7.99 | 47 | 19 | 98 |
| Python | 3,337 | 26.3 | 17.9 | 12.5 | 53.4 | 35.6 | 12.2 | 127 | 63 | 274 |
| Ruby | 3,672 | 24.9 | 17.7 | 13.0 | 55.5 | 40.1 | 14.0 | 147 | 66 | 262 |
| Rust | 1,724 | 25.9 | 18.3 | 13.4 | 50.4 | 35.0 | 13.7 | 67 | 34 | 125 |
| TOML | 865 | 18.1 | 10.4 | 7.30 | 40.5 | 28.1 | 8.64 | 48 | 21 | 100 |
| TypeScript | 1,733 | 33.8 | 25.4 | 19.9 | 59.7 | 43.6 | 18.8 | 51 | 29 | 92 |
| XML | 220 | 8.75 | 5.93 | 4.46 | 22.2 | 17.8 | 4.49 | 25 | 10 | 49 |
| YAML | 573 | 17.1 | 12.7 | 10.7 | 55.1 | 46.6 | 8.53 | 33 | 10 | 67 |

With the collector off the generated Go takes a median 51.2 times fewer cycles than chroma and the generated C 122 times fewer. The collector weighs on chroma and more on the generated Go: 57.8 cycles per byte against 22.4 without it, at the median. `Spans` takes 26.3 with it and 15.6 without.

The wall time does not fall with the collector off: the generated Go takes 7.23 ns/B against 6.15. The median spread of these cycles' four rounds was 1.1% to 2.3%.

## Each way to use it

The speed of one call, as the medians of the 25 languages by wall time. chroma gives tokens at 2.6 MB/s, and 2.4 in the second run below:

| Call | Gives | MB/s | Times faster than chroma | From | To |
|---|---|---|---|---|---|
| reglex-go, `Tokenise` | tokens | 163 | 44 | 23 for XML | 182 for markdown |
| reglex-go, `SpansAppend` | spans | 408 | 118 | 53 for XML | 290 for Ruby |
| reglex-compact, `Tokenise` | tokens | 73 | 23 | 9 for HTML | 60 for Ruby |
| reglex-compact, `SpansAppend` | spans | 110 | 38 | 11 for Makefile | 98 for Python |
| C | spans | 400 | 127 | 50 for XML | 282 for Python |
| reglex-ludicrous, `Tokenise` | tokens | 144 | 45 | 20 for XML | 167 for markdown |
| reglex-ludicrous, `SpansAppend` | spans | 409 | 139 | 60 for XML | 304 for Python |
| reglex-ludicrous, `SpansAppend` and `rt/html` | HTML | 210 | 74 | 32 for XML | 186 for markdown |
| JavaScript, `spans` | spans | 89 | 28 | 10 for XML | 80 for markdown |
| Python, `html` | HTML | 83 | 32 | 12 for XML | 94 for markdown |
| Ruby, `html` | HTML | 81 | 31 | 12 for XML | 93 for markdown |

A span is a type with a start and an end in the text. HTML is set against chroma's own HTML with classes, which it writes at 2.1 MB/s, and the rest against chroma's tokens. The generated C is timed without the decoding of UTF-8.

The figures for reglex-go, reglex-compact and C are of the run above. [bench/calls.sh](../bench/calls.sh) timed the others and chroma beside them on the same files and the same CPU, on 2027-01-01, with Node 20.19, Python 3.13 and Ruby 3.3. So compare two rows of different runs only roughly. [bench/results/calls.txt](../bench/results/calls.txt) is its record, with the time of all threads too. This repeats it, in nine minutes there:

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

The run took 43 minutes there with the build, without the download. A run that you stop, or that finds the machine busy, keeps its finished rounds: the same command with `--resume` added goes on from there. `OUT/record.txt` holds what ran, on what and each round's times. The first `table.py` prints the tables of this page. The second compares the run with the recorded one. [bench/all.sh](../bench/all.sh) runs the checks and this timing unattended, as [checks.md](checks.md) describes.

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

On 2027-01-01 it gave these medians of five rounds with reglex-compact v0.4.0, on the machine above:

| | With chroma | With reglex-compact |
|---|---|---|
| Hugo's documentation | 1.17 s | 1.14 s |
| A page for each of 2,483 files of code | 1.94 s | 0.97 s |
| The program | 64.3 MB | 63.0 MB |

None of the 4,980 files of the two sites differed. [bench/results/hugo.txt](../bench/results/hugo.txt) is the record.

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
