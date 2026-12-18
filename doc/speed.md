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

## Making the generated lexers faster

The columns below time the generated lexers alone, in µs a line, on the same machine, pinned the same way, as medians of five runs of `BenchmarkFiles`. The first is master at 968a754, with the memory of failed splits.

| Language | 968a754 | Rules by next character | Bytes | Automaton | Loops | Batches | Word lists | Emitters |
|---|---|---|---|---|---|---|---|---|
| Bash | 2.20 | 1.53 | 1.18 | 1.04 | 0.69 | 0.64 | 0.63 | 0.62 |
| C | 4.17 | 2.76 | 2.69 | 1.25 | 0.84 | 0.72 | 0.73 | 0.70 |
| C# | 1.73 | 1.32 | 1.08 | 0.86 | 0.48 | 0.44 | 0.44 | 0.43 |
| C++ | 5.17 | 2.91 | 2.70 | 1.39 | 0.96 | 0.84 | 0.85 | 0.82 |
| CSS | 5.42 | 4.77 | 4.92 | 1.33 | 1.15 | 1.06 | 0.54 | 0.54 |
| Docker | 2.99 | 2.24 | 1.83 | 1.61 | 0.97 | 0.94 | 0.93 | 0.92 |
| Go | 2.45 | 1.42 | 1.21 | 0.88 | 0.55 | 0.49 | 0.49 | 0.48 |
| HTML | 2.52 | 2.19 | 1.76 | 1.41 | 1.11 | 0.83 | 0.83 | 0.81 |
| Java | 2.20 | 1.33 | 1.18 | 0.95 | 0.57 | 0.54 | 0.53 | 0.53 |
| JavaScript | 1.54 | 1.15 | 1.01 | 0.72 | 0.49 | 0.45 | 0.45 | 0.43 |
| JSON | 1.35 | 1.16 | 0.95 | 0.79 | 0.49 | 0.48 | 0.47 | 0.47 |
| Kotlin | 2.76 | 1.89 | 1.64 | 1.06 | 0.72 | 0.60 | 0.60 | 0.59 |
| Lua | 1.88 | 1.42 | 1.22 | 0.76 | 0.58 | 0.49 | 0.49 | 0.47 |
| Makefile | 2.72 | 2.06 | 1.65 | 1.48 | 0.86 | 0.79 | 0.79 | 0.78 |
| Markdown | 13.0 | 5.28 | 4.90 | 2.59 | 2.18 | 1.76 | 1.75 | 1.67 |
| MySQL | 3.06 | 2.45 | 2.06 | 1.27 | 0.87 | 0.74 | 0.75 | 0.74 |
| Nix | 4.20 | 3.08 | 2.71 | 2.18 | 1.78 | 1.40 | 1.39 | 1.38 |
| PHP | 1.52 | 0.95 | 0.77 | 0.71 | 0.44 | 0.42 | 0.42 | 0.41 |
| Python | 4.70 | 2.37 | 2.16 | 1.03 | 0.67 | 0.61 | 0.61 | 0.58 |
| Ruby | 6.07 | 3.12 | 2.90 | 0.98 | 0.67 | 0.60 | 0.60 | 0.58 |
| Rust | 2.89 | 1.47 | 1.20 | 0.95 | 0.58 | 0.52 | 0.51 | 0.50 |
| TOML | 1.38 | 1.10 | 0.95 | 0.62 | 0.42 | 0.39 | 0.39 | 0.38 |
| TypeScript | 2.18 | 1.55 | 1.38 | 0.94 | 0.62 | 0.57 | 0.57 | 0.56 |
| XML | 0.53 | 0.52 | 0.40 | 0.35 | 0.13 | 0.12 | 0.12 | 0.12 |
| YAML | 0.88 | 0.77 | 0.66 | 0.60 | 0.33 | 0.32 | 0.32 | 0.31 |

### Where the time went at 968a754

A CPU profile of `BenchmarkFiles` on Python, Markdown and Ruby put 27% to 36% of the time in `M.Reset`. The loop tried every rule of the state at each position, and each try reset the rule's registers one by one before the rule's first test failed. Python's root state has 53 rules. CSS spent half its time in `Prog.run`: its long word lists run as instructions. The rest went to garbage collection, the `[]rune` copy of the text, a `string` copy of each group and the lookup of the state by name.

### Rules by next character

Each state keeps, for each ASCII character and for the rest, the list of its rules whose first character can be that one. A rule whose first character is not known is in every list. The loop tries only the list for the next character. States are numbered, so the stack holds numbers and a move needs no map. Reset copies the registers from a row of -1.

### Bytes

The text stays a string, and a position counts bytes. A group's text is a slice of it, with no copy. A test of a set without characters past ASCII reads one byte; any other test decodes the character there. Text that is not valid UTF-8 is first turned into characters and back, as regexp2 reads it, so each bad byte gives U+FFFD in the tokens, as in chroma.

### An automaton for each state

Each state gets an automaton, which reglex builds as it writes the lexer. From a position it reads the text once and gives the first of the state's rules that may match there, or none. The loop runs that rule. If the rule fails, the loop tries the later rules in order, so the tokens are those of trying every rule in order.

The automaton runs the instructions of all the state's rules at once, as sets of threads, one character at a time. Where a rule's instructions do what an automaton cannot, it allows more than the rule does, never less. A look whose body is more than one character passes. An atomic group may backtrack. A backreference matches anything. A look of one character, the starts and ends of lines and of the text, and the edges of words are decided exactly, from the characters on either side. A rule that is ruled out cannot match, and a rule that is named may still fail.

The automaton stops as soon as one rule is left before the best one found, and names that rule. It does not read through a long match, eg a string or a comment, that the rule's matcher reads anyway.

Characters fall into classes, so that two characters share a class when every set in the rules holds both or neither. A state of the automaton is a row of next states by class. Most rows send nearly every class to a state that reads no further, eg the rule for a name, so they share a template and list only the few other classes, eg the next letters of a keyword. An automaton of more than 6,000 states is not built; 5 states of 2,102 have none and try their rules in order. Julia's are the largest: 13 states with 6,726 rows in 133 classes.

### Loops

A greedy loop of one set, eg `[\w-]*` or `[^"]*`, gives characters back one at a time when what follows fails, so each round notes a way back. Where giving back cannot help, the loop is a plain `for` loop that takes all it can. That holds when a match follows, which ends the run, and when what follows must start with a character outside the set, since a character given back is in it, eg `[^"]*"` or `.*$`. An atomic group whose body is only characters and such loops is written in place, without a function of its own. regexp2 makes many loops atomic, eg the name in `[_\p{L}][_\p{L}\p{N}]*`. A `\G` that no character comes before is dropped, since it always holds.

Three smaller changes came with it. Go does not inline `Set.Has` or `M.Char`, as they are over its budget, so the generated code tests an ASCII character in place and calls them only past ASCII. The loop sizes its list of tokens from the text and gives a plain token without the emitter's switch. The instructions build their automata at a lexer's first use, which saves `load` about 40 s, one lexer after another.

Of the time left, `BenchmarkFiles`' own `slices.Collect` of the tokens is about 15% for Python and HTML, on every side alike.

### Batches

`Tokenise` gave its tokens from a list of all of them, so a large text grew one list of many megabytes, which Go cleared on each growth: Markdown spent 29% of its time in `memclr`. `Tokenise` now lexes in batches of 512 tokens and hands each one over before it goes on, and it stops when its caller stops. `Tokens` still gives one list. `TestTokenise` checks that both give the same tokens, and the same first 600 when the caller stops there.

### Word lists

A rule of more than 2,000 instructions is too large to write as Go and ran as instructions, eg CSS's lists of property and value names. Such a rule is mostly word lists: parts of characters and splits with no loop and one way out. reglex now writes each such part as a trie of its words. A run walks the trie and goes on after each word that matches, in the order of the words, as the instructions try them. Where that leaves a rule of 2,000 instructions or fewer, it is written as Go. regexp2 makes a repeated letter in a word an atomic group, eg a doubled `L` in SQL's keywords, and the trie takes such a group as its letters. CSS's three such rules are now Go, and of the 41 lexers that had one, 4 keep one: ABAP, AppleScript, Gnuplot and Racket. A shorter rule keeps its lists as code: as tries, they made eg Java and JavaScript 11% slower and Python 6%.

### Emitters

The loop compared the emitter's kind as a string for each token, and after the named rule matched it still skipped the rules before it in the list of candidates. Each rule now knows how it gives its tokens, and the loop skips candidates only when the named rule fails.

### Where it stands

The generated lexers now take 2.8 to 10.5 times less time than at 968a754, least for YAML and most for Ruby and CSS, and 10 to 45 times less than chroma v3.1.1 in the first table. Against hueview's own lexers in that table, Kotlin is as fast, 10 languages are within 2 times, 11 within 2.7 times, and JSON, HTML and Markdown take 3.1, 3.7 and 4.8 times as long. What is left is spread out: the loop's work per token, the automaton, the matchers and the reset of registers. A profile of Markdown shows no part of the lexer over 13%, and the last two steps gained under 10%.

A trail that notes each register once after each way back made every language 2% to 8% slower, and a cache of nested lexers by name gained under 4%; neither was kept.
### The C lexers

None of this reached `reglex c`. Four of the steps would carry over to `crt`. The automata are tables, so the C lexers can share them as generated data and run them with a loop of the same shape. Rules by next character and the emitter kinds are changes to the loop alone. Plain loops and word lists are found in the instructions, in `possessive.go` and `words.go`, before Go is written, so the C writer could use them as they are. Doing them in the instructions themselves, as new operations, would also speed the instructions run in Go.
