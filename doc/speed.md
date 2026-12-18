# Speed

Lexing time in µs a line, for the files of hueview's benchmark, one per language:

| Language | hueview | Generated | Instructions | chroma v3.1.1 | chroma v2.27.0 |
|---|---|---|---|---|---|
| Bash | 0.25 | 2.15 | 4.19 | 9.66 | 15.0 |
| C | 0.30 | 3.88 | 6.87 | 16.9 | 23.7 |
| C# | 0.21 | 1.64 | 2.90 | 6.34 | 10.4 |
| C++ | 0.35 | 4.89 | 9.06 | 19.4 | 31.6 |
| CSS | 0.28 | 4.82 | 6.66 | 13.6 | 27.5 |
| Docker | 0.54 | 2.85 | 5.27 | 10.3 | 18.3 |
| Go | 0.30 | 2.21 | 5.19 | 11.2 | 18.2 |
| HTML | 0.22 | 2.38 | 3.06 | 8.18 | 10.4 |
| Java | 0.30 | 2.15 | 4.29 | 9.60 | 13.9 |
| JavaScript | 0.27 | 1.43 | 2.90 | 6.83 | 11.0 |
| JSON | 0.15 | 1.30 | 2.08 | 5.52 | 7.69 |
| Kotlin | 0.62 | 2.64 | 4.63 | 10.4 | 15.9 |
| Lua | 0.23 | 1.84 | 3.06 | 8.17 | 12.4 |
| Makefile | 0.55 | 2.57 | 4.61 | 8.91 | 17.7 |
| Markdown | 0.35 | 12.7 | 19.0 | 43.5 | 60.6 |
| MySQL | 0.56 | 2.90 | 5.71 | 12.6 | 20.3 |
| Nix | 1.19 | 3.98 | 7.03 | 16.7 | 31.6 |
| PHP | 0.20 | 1.48 | 2.49 | 5.54 | 9.69 |
| Python | 0.25 | 4.30 | 9.77 | 22.7 | 31.6 |
| Ruby | 0.49 | 5.72 | 14.7 | 26.4 | 45.4 |
| Rust | 0.19 | 2.72 | 6.93 | 12.6 | 24.2 |
| TOML | 0.18 | 1.28 | 2.06 | 5.30 | 4.24 |
| TypeScript | 0.27 | 2.05 | 4.21 | 9.63 | 12.5 |
| XML | 0.10 | 0.49 | 0.63 | 1.22 | 1.78 |
| YAML | 0.14 | 0.85 | 1.53 | 3.23 | 5.45 |

The generated lexers take 2.5 to 5.3 times less time than chroma v3.1.1, and the instructions take 37% to 56% of chroma's time. hueview's own lexers take 3.3 to 36 times less than the generated ones, least for Nix and Kotlin and most for Markdown, CSS and Python.

These are medians of five runs on 2026-12-18, on the performance cores of a Core Ultra 5 125H, pinned with `taskset -c 0-7`, with Go 1.27.1. reglex was at 287d94b and hueview at 82e0329. `BenchmarkFiles` timed the generated lexers, the instructions and chroma v3.1.1; hueview's `BenchmarkLex` timed hueview's own lexers and chroma v2.27.0, which hueview uses. Each side runs from a source to a list of tokens, but hueview's sides merge neighbouring tokens of one type and reglex's do not. The time a line depends on the file, so compare the columns rather than the rows.


The memory of failed splits, described in the README, came after these runs. On the same machine it left the instructions at 0.97 to 1.03 times these times and the generated lexers at 0.99 to 1.11, median 1.03. Long matches pay more: `TestCross`, which runs a match without a bound on its steps where chroma gives up, took 442 s on the instructions against 331 s before, and 49 s on the generated lexers against 45 s.
