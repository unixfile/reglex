# The log of speed work

This is the record of how the lexers became fast, oldest first, with what was tried and dropped. [bench.md](bench.md) has the speed today and [design.md](design.md) how the lexers work now.

Each section describes the code of its date, and later sections change some of it. A figure compares only with others of its own table, since the texts and the machine's load differ between them. The sections up to 2026-12-22 time `testdata/bench`, one file per language lexed thousands of times. The CPU learns such a file, so a file read once takes longer.

[bench/compare.sh](../bench/compare.sh) times any two commits in turns, so the gain of a step can be checked, as [bench.md](bench.md) describes. It times the corpus of that page, so for the steps up to 2026-12-22 it gives other figures than the ones here.

A trial is a form that was timed and dropped, or a figure whose code was never committed. Each is marked as a trial with its date and the commit it was timed on. Its code is not in the repository, so its figures cannot be checked.

## The first timing, 2026-12-18

Lexing time in µs a line, for the files of hueview's benchmark, one per language. hueview is the program reglex was first made for, with lexers written by hand:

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

The memory of failed splits, described in [design.md](design.md), came after these runs. On the same machine it left the instructions at 0.97 to 1.03 times these times and the generated lexers at 0.99 to 1.11, median 1.03. Long matches pay more: `TestCross`, which runs a match without a bound on its steps where chroma gives up, took 442 s on the instructions against 331 s before, and 49 s on the generated lexers against 45 s.

## Making the generated lexers faster

The columns below time the generated lexers alone, in µs a line, on the same machine, pinned the same way, as medians of five runs of `BenchmarkFiles`. The first is master at 968a754, with the memory of failed splits.

| Language | 968a754 | Rules by next character | Bytes | Automaton | Loops | Batches | Word lists | Emitters | Groups | Runs | Whole matches | Bygroups as Go | Automata as Go |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| Bash | 2.20 | 1.53 | 1.18 | 1.04 | 0.69 | 0.64 | 0.63 | 0.62 | 0.57 | 0.58 | 0.43 | 0.42 | 0.36 |
| C | 4.17 | 2.76 | 2.69 | 1.25 | 0.84 | 0.72 | 0.73 | 0.70 | 0.71 | 0.65 | 0.51 | 0.52 | 0.45 |
| C# | 1.73 | 1.32 | 1.08 | 0.86 | 0.48 | 0.44 | 0.44 | 0.43 | 0.42 | 0.43 | 0.32 | 0.32 | 0.27 |
| C++ | 5.17 | 2.91 | 2.70 | 1.39 | 0.96 | 0.84 | 0.85 | 0.82 | 0.81 | 0.75 | 0.52 | 0.51 | 0.44 |
| CSS | 5.42 | 4.77 | 4.92 | 1.33 | 1.15 | 1.06 | 0.54 | 0.54 | 0.53 | 0.53 | 0.43 | 0.41 | 0.39 |
| Docker | 2.99 | 2.24 | 1.83 | 1.61 | 0.97 | 0.94 | 0.93 | 0.92 | 0.84 | 0.86 | 0.56 | 0.56 | 0.51 |
| Go | 2.45 | 1.42 | 1.21 | 0.88 | 0.55 | 0.49 | 0.49 | 0.48 | 0.46 | 0.47 | 0.37 | 0.37 | 0.32 |
| HTML | 2.52 | 2.19 | 1.76 | 1.41 | 1.11 | 0.83 | 0.83 | 0.81 | 0.81 | 0.82 | 0.80 | 0.55 | 0.49 |
| Java | 2.20 | 1.33 | 1.18 | 0.95 | 0.57 | 0.54 | 0.53 | 0.53 | 0.53 | 0.53 | 0.32 | 0.31 | 0.31 |
| JavaScript | 1.54 | 1.15 | 1.01 | 0.72 | 0.49 | 0.45 | 0.45 | 0.43 | 0.42 | 0.39 | 0.27 | 0.27 | 0.23 |
| JSON | 1.35 | 1.16 | 0.95 | 0.79 | 0.49 | 0.48 | 0.47 | 0.47 | 0.36 | 0.37 | 0.26 | 0.26 | 0.22 |
| Kotlin | 2.76 | 1.89 | 1.64 | 1.06 | 0.72 | 0.60 | 0.60 | 0.59 | 0.57 | 0.59 | 0.44 | 0.44 | 0.37 |
| Lua | 1.88 | 1.42 | 1.22 | 0.76 | 0.58 | 0.49 | 0.49 | 0.47 | 0.45 | 0.46 | 0.38 | 0.38 | 0.32 |
| Makefile | 2.72 | 2.06 | 1.65 | 1.48 | 0.86 | 0.79 | 0.79 | 0.78 | 0.75 | 0.76 | 0.55 | 0.54 | 0.49 |
| Markdown | 13.0 | 5.28 | 4.90 | 2.59 | 2.18 | 1.76 | 1.75 | 1.67 | 1.67 | 0.36 | 0.37 | 0.37 | 0.37 |
| MySQL | 3.06 | 2.45 | 2.06 | 1.27 | 0.87 | 0.74 | 0.75 | 0.74 | 0.72 | 0.73 | 0.51 | 0.50 | 0.50 |
| Nix | 4.20 | 3.08 | 2.71 | 2.18 | 1.78 | 1.40 | 1.39 | 1.38 | 1.37 | 0.40 | 0.30 | 0.30 | 0.26 |
| PHP | 1.52 | 0.95 | 0.77 | 0.71 | 0.44 | 0.42 | 0.42 | 0.41 | 0.44 | 0.45 | 0.28 | 0.28 | 0.23 |
| Python | 4.70 | 2.37 | 2.16 | 1.03 | 0.67 | 0.61 | 0.61 | 0.58 | 0.57 | 0.57 | 0.40 | 0.36 | 0.35 |
| Ruby | 6.07 | 3.12 | 2.90 | 0.98 | 0.67 | 0.60 | 0.60 | 0.58 | 0.56 | 0.57 | 0.36 | 0.35 | 0.35 |
| Rust | 2.89 | 1.47 | 1.20 | 0.95 | 0.58 | 0.52 | 0.51 | 0.50 | 0.49 | 0.49 | 0.37 | 0.37 | 0.32 |
| TOML | 1.38 | 1.10 | 0.95 | 0.62 | 0.42 | 0.39 | 0.39 | 0.38 | 0.35 | 0.35 | 0.22 | 0.23 | 0.20 |
| TypeScript | 2.18 | 1.55 | 1.38 | 0.94 | 0.62 | 0.57 | 0.57 | 0.56 | 0.55 | 0.55 | 0.33 | 0.33 | 0.28 |
| XML | 0.53 | 0.52 | 0.40 | 0.35 | 0.13 | 0.12 | 0.12 | 0.12 | 0.12 | 0.12 | 0.10 | 0.10 | 0.08 |
| YAML | 0.88 | 0.77 | 0.66 | 0.60 | 0.33 | 0.32 | 0.32 | 0.31 | 0.31 | 0.32 | 0.19 | 0.18 | 0.15 |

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

### Groups nothing reads

A rule captured every group of its pattern, though a rule that gives one token reads group 0 alone. JSON's string rule `"(\\\\|\\"|[^"])*"` captured its group at each character of a string: a save, a group of two registers and a note of each on the trail. reglex now captures a group only where a backreference or the rule's emitter reads it, and only bygroups and usingbygroup read groups past group 0. In the dumps of the 320 lexers, where a rule that several states include counts once for each, 7,735 of 36,568 groups go.

JSON took 23% less time, as the what-if below found. The other languages moved between 8% less and 8% more, median 1.6% less. These are medians of five runs on 2026-12-19, taken in turn with reglex at 367dc27, which agreed with the Emitters column within 0.01. PHP took 8% more although its lexer only lost work: 10 captures, and nothing else in its code changed. In its profile, one rule's function, the same Go before and after, took 50% more time. A move of that size in one language comes from where Go places the code, not from the step.

### Runs of one character

Where chroma's rule takes one character, eg Markdown's `.|\n` at the end of its inline state, each character of plain text was a round of the loop: the automaton, a reset, a match and a token. Of the 29,242 tokens of hueview's `GUIDE.md`, 28,729 came from that rule. reglex now finds each rule whose every way takes one character of a set and then matches, with at most a `\G` before it. Where such a rule matches, moves no state and gives one token or none, the loop takes the next character in the same round while no earlier rule of the state may match there. Each state knows the characters that no earlier rule can start with; at any other character of the set, the automaton decides whether the rule is still the first that may match. So the run goes on across a space after which no emphasis starts.

Joined, the tokens of a run are those its characters give one at a time, so the checks, which compare merged tokens, still find chroma's. 287 of chroma's 320 files have such a rule, eg `\n` or a set of brackets, 1,729 in all, where a rule that several states include counts once for each. Markdown now gives 1,111 tokens on `GUIDE.md` against chroma's 29,242 and hueview's 892, and Nix 2,477 against 11,490.

Markdown took 0.22 times its time and Nix 0.29 times. The other 23 languages moved between 8% less and 3% more, median 1% more. These are medians of five runs on 2026-12-19, taken in turn with reglex at 165ea22 and with the change; the first agreed with the Groups column within 0.01.

### Whole matches

The automaton named the first rule that may match, and then the rule's matcher read the same characters again to find where its match ends. Now the automaton reads on to that end itself, for each rule that gives one token or none and does nothing an automaton cannot decide exactly. Its threads keep the order in which regexp2 tries them, so a match cuts the threads after it, which a backtracking matcher would never reach. The match that leads when the threads run out is the rule's match, and the loop takes its end without a reset of registers or a matcher.

A rule is followed unless it has a backreference, a look of more than one character that does not end its pattern, a look behind at a set past the 24 the automaton tracks, `\Z`, a check for an empty round of a loop or an atomic group the pattern writes. The atomic groups regexp2 adds itself count as plain groups: compiled that way, all of the 13,965 but the 80 written ones, TestRules found no rule that differs from regexp2 at 8.58 million positions, and the samples and the cross check gave the same tokens. A rule that gives several tokens still runs its matcher, since the automaton gives where the match ends, not where its groups do.

Two things kept the first try from gaining everywhere. The runs of one character ask the automaton, at each character, only which rule comes first, and that answer comes before the end of the match; each state now notes the rule it names, and `Run` stops there as before. And a long token, eg the text between XML's tags, went through a table lookup at each character where the matcher had a plain loop. A state that leads back to itself on a set of ASCII bytes now skips them in a loop of its own, which `rt` finds in the tables at the automaton's first use.

The automata have about three times the states. Of 2,102 states in chroma's files, 19 would pass the cap of 6,000 and keep the automaton that only names, none of them in the languages above. The generated Go grew from 2,575,101 lines and 139 MB to 3,112,480 lines and 215 MB. `TestWholeEnds` compares each of the 1,256,195 ends the automata give at every position of each state's texts with the rule's matcher.

The generated lexers took 0.59 to 1.03 times their time, median 0.73: Java 0.59, TypeScript and YAML 0.60, Python 0.70, C 0.78, HTML 0.98 and Markdown 1.03. These are medians of five runs on 2026-12-19, taken in turn with reglex at 5f944f9; the first agreed with the Runs column within 0.01.

### Bygroups as Go

A rule that gives a token for each group, a bygroups rule, copied its groups into a list of strings, and `emit` walked the emitter's tree for each group with a switch on its kind. Each such rule now has a function of its own in the generated Go that appends its tokens straight from the registers and skips a group that matched nothing. A group for another lexer, `using` or `usingself`, still goes through the nested lexer, and a `usingbygroup` rule keeps the walk. The instructions run in Go keep the walk too, so they still give chroma's tokens one for one; the generated lexers give the same tokens without the empty ones. Merged, both are chroma's, and the checks compare merged tokens.

HTML took 0.68 times its time and Python 0.89. The other 23 languages moved between 3% less and 1% more, median 1% less. HTML's file has no `<script>` or `<style>`, so the nested lexers are not timed by it. godot's `misc/dist/html/editor.html`, 901 lines with both, took 0.96 times its time, 0.857 to 0.822 µs a line: most of its text goes through the nested JavaScript and CSS lexers, which this step leaves alone. These are medians of five runs on 2026-12-19, taken in turn with reglex at b9f372e and with the change; the first agreed with the Whole matches column within 0.01.

### Automata as Go

The automaton read its tables at each byte: whether the state settles, its loop of bytes, the byte's class, the template's next state, the row's own classes and the accept flag. An automaton of at most 1,000 states is now also a Go function, with a label for each state that reads on. At each label a plain loop takes the bytes that keep the automaton in that state, then a `switch` on the next character's class goes to the next state's label, or returns the rule of a state that settles. Whether a state accepts, and which rule it settles on, are written into the code. `TestDFACode` checks that each function gives what its tables give at every position of the lexer's samples.

The generated lexers took 0.84 to 1.00 times their time, median 0.86, and 0.037 of chroma v3.1.1's time against 0.040, eg Rust 0.85, C 0.89 and HTML 0.91. Java, MySQL, Python and Ruby moved 0% to 2%: an automaton of each is past the cap, at 1,101 to 2,168 states. Markdown moved 2% with all its automata as code. The lexers grew from 3,112,480 to 7,240,732 lines. These are medians of five runs on 2026-12-20 on a Core Ultra 5 125H, taken in turn with reglex at 68dc314 and with the change; the first agreed with the Bygroups as Go column within 0.01.

That was with a cap of 1,000 states. A cap of 2,500, which writes 2,042 automata as code, took Java to 0.87 of its time, MySQL to 0.84, Python to 0.87 and Ruby to 0.89, and left the other languages within 3%, as medians of five runs on 2026-12-20 on a Core Ultra 5 125H against 02582e1. The lexers grew to 9,853,996 lines. The size was judged to be no constraint.

A cap of 6,000 took CSS to 0.93 of its time and left Bash, JSON and XML within 1%, in one quick run on a Core Ultra 5 125H on 2026-12-22 against a8e6e84. CSS is the one bench language with automata between 2,500 and 6,000 states, four of them; 22 more languages hold such automata, eg Arduino, Julia, SCSS and Swift, but have no bench file. The lexers grew from 9,854,325 to 12,942,091 lines and the gen test binary from 348 MB to 405 MB. The size costs little memory, since the kernel reads in only the pages a program touches: a program that imports every lexer held 33 MB of its binary resident at start at either cap, and after lexing all 25 bench languages 49.1 MB at 2,500 and 50.3 MB at 6,000, in a binary of 344 MB and 400 MB. A forced GC took 0.7 to 2.3 ms at either cap.

### Chunks of a large text, from 4 MiB

`BenchmarkChunks` lexes each bench file repeated to 4 MiB, whole and in chunks, on the 8 threads of the 4 performance cores of a Core Ultra 5 125H. A first form, a trial of 2026-12-20 on the way to 5493b48, kept a chunk only when the loop stopped exactly at its start in the first state alone; C, C++, JSON, JavaScript, Lua, PHP and Rust kept none of 63 chunks, likely because a token such as `\n    ` spans the line start, and chunks took 1.61 times as long in the median. Marks after each line start, where the loop can rejoin a chunk, raised most languages to all 63, but chunks still took 1.33 times as long: they built every token in memory and copied them into one list, while the loop lexed whole reuses a batch of 512 tokens, and the garbage collector's share grew. Handing kept chunks to `Tokenise` without the copy gave a median of 0.83 of the whole text's time, eg Docker 0.61, Makefile 0.62 and markdown 0.37, but C 1.24 and C++ 2.04 times, whose chunks seldom rejoin the loop while their goroutines take the cores it runs on. These are medians of three runs on 2026-12-20. So `rt.ChunkMin` stayed 0.

C and C++ lost because a chunk rejoined the loop only where both stood on the same whole stack. In C++ `{` in `statement` pushes `root` and nothing pops it, so the stack grows with every block, and after the first copy of cache.cc no chunk matched again. A C chunk lexed a function body in `root` and never reached the `function` state the loop stood in. The loop reads only the top of its stack, so a chunk now rejoins where the states on top agree, until the chunk pops below them. That alone took C++ to 0.87 and CSS to 0.49 but left C at 1.26. Each chunk now starts in the stack the loop stood in most often at a line start in the first 32 KiB, with `root` below to a depth of 16, which took C to 0.92. Two fixes followed. A nested lexer's depths, eg Bash in Docker's `RUN`, had counted as pops of the chunk's stack, which took Docker to 1.06. Copying 16 states at each line took XML to 1.22 and YAML to 1.02, so a line that leaves the stack as it was now shares the states of the mark before.

Now no language takes longer in chunks than whole. The median is 0.82 of the whole text's time, eg C 0.87, C++ 0.78, CSS 0.77, Docker 0.62, Makefile 0.60 and markdown 0.37; the slowest are Lua at 0.98 and Python at 0.95. CSS took 0.49 when every chunk started in `root`. A chunk that starts one state too deep stays one too deep, so the loop lexes each line with a `}` itself, while a chunk that starts too shallow catches up at the next `}`. These are medians of three runs on 2026-12-21. `rt.ChunkMin` stayed 0 until a threshold was timed.

`REGLEX_CHUNK_LEN` sets the length `BenchmarkChunks` lexes, in bytes, default 4 MiB; the text is cut at the first line start from that length. Timed on a Core Ultra 5 125H on 2026-12-22 as medians of three runs, chunks took this share of the whole text's time:

| Length | Whole, median ms | Chunks over whole, median | Slowest |
|---|---|---|---|
| 16 KiB | 0.15 | 1.05 | Nix 1.49, XML 1.39, Java 1.37 |
| 64 KiB | 0.67 | 0.93 | Nix 1.21, JSON 1.12, Python 1.08 |
| 256 KiB | 2.8 | 0.91 | C 1.08, JSON 1.06, Lua 1.00 |
| 1 MiB | 12 | 0.84 | C 1.21, Lua 1.00 |
| 4 MiB | 56 | 0.83 | C 0.97, Lua 0.96 |

C at 1 MiB took 20.3 to 20.9 ms in chunks against 16.9 to 17.0 ms whole in all three runs, so its loss there is not noise. C at 4 MiB took 0.97, against 0.87 on 2026-12-21. Each text repeats one file, so the stack the loop learns in the first 32 KiB recurs in every copy; a large text that does not repeat itself may rejoin less often.

So `rt.ChunkMin` is 4 MiB by default, the one length timed at which no bench language took longer in chunks. A caller sets it to 0 to keep chunks off.

### Groups from the automaton, not kept

This is a trial of 2026-12-19 on 712b67f.

A later form, without the copies, is kept: see "Groups of bygroups rules from the automaton".

The next step had the automaton follow a bygroups rule to the end of its match too, with each thread carrying where its groups start and end, as a tagged DFA does (Laurikari, 2000). A move between states copied those positions between registers and set new ones to the position. The loop then took a bygroups rule's groups without a reset of registers or a matcher. `TestWholeEnds` found the groups equal to the matchers' at all 26,243 such matches in each state's texts, and both suites passed.

It was slower. In the states that hold a bygroups rule the automata had 1.57 times the states, and 7 more states passed the cap of 6,000. Medians of five runs on 2026-12-19, taken in turn with reglex at 712b67f: HTML 0.94 times its time, Makefile 0.95 and Markdown 0.99, but 14 languages 1.03 to 1.11 times, eg Go, Python, Rust, C# and C++ 1.07 to 1.08 and YAML 1.11; median 1.04. This was after two fixes: tag registers in place of a new slice of 251 for each nested lexer, which had made C++ 1.23 times, and automata without tags running the loops they had before. The matcher of a bygroups rule reads its match with plain loops in Go, while the automaton reads it with a table and copies registers on the way, so following such a rule saves little, and the larger tables cost in every state that holds one.

### Where it stands

The generated lexers now take 4.6 to 35 times less time than at 968a754, least for HTML and most for Markdown, and 12 to 118 times less than chroma v3.1.1 in the first table. Against hueview's own lexers in that table, Nix takes 0.25 times as long, Kotlin 0.71, Ruby 0.72, MySQL 0.90, XML 0.98 and Makefile 0.99, 18 more languages are within 2 times, and HTML takes 2.48 times as long; the median is 1.26. What is left is spread out: the loop's work per token, the automaton, and the matchers and resets of the rules it does not follow, mostly those that give several tokens.

Two trials of 2026-12-18, before 30a08e6, were not kept. A trail that notes each register once after each way back made every language 2% to 8% slower, and a cache of nested lexers by name gained under 4%.

### Why JSON, HTML and Markdown lag

Measured on the same machine, pinned the same way, as medians of five runs, with reglex at 30a08e6 and hueview at 82e0329. "Collected" is `BenchmarkFiles`, whose `slices.Collect` grows its list one token at a time. "Drained" runs the same iterator and keeps nothing. hueview's `Spans` is its lexer without the list of tokens that `Tokens` builds.

| | JSON | HTML | Markdown |
|---|---|---|---|
| Bytes | 56,817 | 24,341 | 40,701 |
| reglex tokens | 6,351 | 9,288 | 29,242 |
| of them empty | 0 | 3,546 | 53 |
| merged, and hueview's | 6,041 | 4,927 | 892 |
| reglex collected, µs a line | 0.462 | 0.806 | 1.66 |
| reglex drained | 0.373 | 0.448 | 0.946 |
| hueview `Tokens` | 0.156 | 0.237 | 0.348 |
| hueview `Spans` | 0.126 | 0.178 | 0.345 |

chroma v3.1.1 gives the same tokens as reglex, the empty ones included. Merged, they are hueview's. The collection takes 19% of reglex's time on JSON and 44% on HTML and Markdown; hueview's list takes 19%, 25% and 1%.

CPU profiles of the drained runs, with each sample counted under the innermost of these parts:

| Part | JSON | HTML | Markdown |
|---|---|---|---|
| Matchers | 62% | 36% | 25% |
| Loop | 18% | 26% | 36% |
| Automaton | 10% | 12% | 18% |
| Reset of registers | 7% | 5% | 15% |
| `emit` | 0% | 14% | 1% |
| Hand-over to the caller | 3% | 6% | 6% |

Each file lags for a reason of its own. Three trials of 2026-12-18 on 30a08e6, made in a copy and not kept, show how much each reason costs.

Markdown makes 33 times hueview's tokens. chroma's inline state ends in `.|\n`, so each character of plain text is a token: 28,729 of the 29,242. Each is a round of the loop, with the automaton, a reset and a match, at about 33 ns. A rule before it that takes a run of characters no earlier rule can start, `` (?:[^\s\\<`@#!\[]|[^\S\n](?![*_~]))+ ``, gave the same merged tokens on this file and on chroma's four samples, in 2,104 tokens. It took 0.422 µs a line, 1.2 times hueview. 51 of chroma's 320 files have a rule that takes any one character, eg Makefile, Nix and YAML. reglex now takes such runs in every lexer, as "Runs of one character" says.

JSON makes as many tokens as hueview, and 62% of its time goes to the matchers, mostly the string rule `"(\\\\|\\"|[^"])*"`. It captures its group at each character, which writes three registers and notes each on the trail. The rule gives one token, so nothing reads the group. Without those writes JSON took 0.354 µs a line, 23% less, and 2.3 times hueview. Each character of a string still costs three tests of one set and two step counts. Of the generated rules that give one token, 2,687 of 9,856 capture a group that no backreference reads; a rule that several states include counts once for each. reglex now leaves such groups out, as "Groups nothing reads" says.

HTML makes 1.9 times hueview's tokens, and 38% of its tokens are empty: groups such as `(\s*)` in its bygroups rules give a token even when they match nothing. `emit` walks the emitter's tree for each group, at 14% of the time. Dropping empty tokens and merging neighbours of one type in `Tokenise`, before it hands them over, took HTML from 0.806 to 0.653 µs a line, 2.8 times hueview. The same merge took Markdown from 1.66 to 0.93 and JSON from 0.462 to 0.476. reglex now gives each bygroups rule Go of its own that drops empty tokens, without the merge, as "Bygroups as Go" says.

### Where Rust's time goes

Rust is the second slowest against hueview, after HTML: 1.99 times its time in a run of 2026-12-20, at reglex 11a8a65. A CPU profile of drained runs was taken there, pinned the same way, over 10 s. Drained, Rust takes 0.237 µs a line, and collected 0.373; hueview takes 0.187 with its list. It makes 4,062 tokens, against 3,459 merged, and none is empty.

| Part | µs a line |
|---|---|
| `slices.Collect` of the tokens | 0.137 |
| The automaton, `DFA.RunEnd` | 0.12 |
| The loop, `Lexer.lex` | 0.07 |
| Plain loops, hand-over and the rest | 0.05 |

The matchers take about 1% of the samples: the automaton follows nearly every token to its end. Each byte it reads costs six lookups in separate tables: whether the state settles, its loop of bytes, the byte's class, the template's next state, the row's own classes and the accept flag. That is about 17 ns a token, at 4.9 bytes a token, and the loop about 14 ns. A list made to size, `Tokens`, takes the collected time to 0.307.

### What the C lacked

None of this had reached `reglex c`. Five of the steps would carry over to `crt`. The automata are tables, so the C lexers can share them as generated data and run them with a loop of the same shape. Rules by next character, the emitter kinds and runs of one character are changes to the loop alone. Plain loops and word lists are found in the instructions, in `possessive.go` and `words.go`, before Go is written, so the C writer could use them as they are. Doing them in the instructions themselves, as new operations, would also speed the instructions run in Go.

### The size of the generated Go

With each step the 320 lexers grew:

| Date | Step | Lines | Bytes | Test binary |
|---|---|---|---|---|
| | Before the automata | 2,263,307 | | |
| | Automata as tables | 3,013,621 | 136 MB | |
| 2026-12-19 | Automata that follow whole matches | 3,112,480 | 215 MB | 229 MB |
| 2026-12-20 | Automata of up to 1,000 states as functions | 7,240,732 | 279,683,651 | 302 MB |
| 2026-12-20 | Up to 2,500 states | 9,853,996 | 322,355,814 | 348 MB |
| 2026-12-22 | Up to 6,000 states | 12,942,091 | 373,644,261 | 405 MB |

Before the automata they built in 27 s, 6 packages at a time, in under 3.5 GB, on a Core Ultra 5 125H. With the automata as tables, writing them took 38 s, and writing, building 8 packages at a time and linking the test 67 s.

Compressed on 2026-12-20, the test binary, which also holds the VM and the tests, took 116 MB with `gzip -9`, 96 MB with `zstd -19` and 90 MB with `xz -9`, 3.0 to 3.9 times less. The source in a tar of 323 MB took 32 MB, 8.9 MB and 9.3 MB, 10 to 36 times less.

## The C catches up, 2026-12-22

### C against the generated Go, 2026-12-22

With the tags `gen` and `c`, `BenchmarkFiles` times the C lexers beside chroma and the generated Go in two ways. `c-cgo` is what a Go caller pays: the text goes to C as code points and the tokens come back as Go strings. `c` times the lexing in C alone, on text already in C, with the tokens left in C.

At reglex eb02379 the C lexers lack the speed work the Go lexers got after e041898. On a Core Ultra 5 125H, pinned to its 8 performance threads, as medians of five runs on `testdata/bench`, `c` took a median 2.34 times the generated Go's time, from 1.18 for HTML to 8.25 for Markdown, and `c-cgo` 3.25 times. Markdown, CSS and Ruby took the longest, at 7.7 to 8.3 times.

```sh
REGLEX_GO=$PWD/lexers go test -count=1 -run TestWriteGo .
REGLEX_C=$PWD/clexers go test -count=1 -run '^TestWriteC$' -timeout 1800s .
REGLEX_BENCH=testdata/bench go test -tags 'gen c' -run '^$' -bench Files .
```

The four checks passed under the tag `c` at eb02379 in 1,507 s on a Core Ultra 5 125H, where TestWriteC built the C lexers in 80 s.

### The speed work of the Go target in C, 2026-12-22

From 325b58e to 8b8e3c3 the C lexers took the Go target's speed work step by step, except chunks. Each step was timed on a Core Ultra 5 125H against the generated Go of 79e42fc: 10 rounds, each round timing every step's `c` side in turn, pinned to the 8 performance threads, once the load was below 1. The figures are medians of the C's time over the generated Go's on `testdata/bench`; the median spread of a language's 10 rounds was 4.4 to 6.5%.

| Step | Commit | C over Go | Least | Most |
|---|---|---|---|---|
| Before, at 79e42fc | | 2.30 | 1.17 HTML | 8.24 Markdown |
| Lists of rules by first character, runs of one character, emit kinds | 325b58e | 1.54 | 1.12 PHP | 7.40 CSS |
| Plain loops, inline cuts, word tries | 6b8623f, automaton off | 1.14 | 0.86 XML | 4.48 Markdown |
| The automaton | 6b8623f | 0.58 | 0.47 TOML | 1.25 Markdown |
| Bygroups tokens as code | 8b8e3c3, automata as tables | 0.57 | 0.48 Bash | 1.29 Markdown |
| Automata of at most 1,000 states as code | 8b8e3c3 | 0.46 | 0.37 TOML | 1.02 Markdown |

The C now takes a median 0.46 times the generated Go's time, and less than it on every bench language but Markdown, where the two are level. The automaton gives the most: it halves the time of every language, and takes Python from 2.97 to 0.58 times Go and Ruby from 4.10 to 0.58. Bygroups tokens as code change only HTML, from 0.62 to 0.50; elsewhere they are within the spread.

The automata as code cost in the build. gcc 12 with `-O2` took 38 min for `css.c` with automata of up to 6,000 states as code, Go's cap, against 10 s at 1,000, so the C keeps its own cap, 1,000 then and 1,250 since 2026-12-23, which `--code-states` sets. At 1,000 the C is 7.8 M lines, and TestWriteC writes and builds it on a Core Ultra 5 125H in 230 s, against 82 s with the automata as tables.

At 1,000, 71 of the 2,084 automata stay tables, in 48 lexers, among them CSS, SCSS and Stylus with four each. What they would gain as code is unmeasured.

### SIMD, 2026-12-22

This scan was dropped on 2026-12-23, so the figures of this section and the next are trials. The code was in the repository from 281aa20 to d999de9, but its scripts are not.

`RX_SIMD` and its three parts, `RX_SIMD_RUN`, `RX_SIMD_TAKE` and `RX_SIMD_DFA`, were timed on a Core Ultra 5 125H like the steps above: 10 rounds of six builds, against the generated Go. Every build passed the four checks under the tag c, the plain one and the one with `RX_SIMD` on in full; a build with one part alone runs a subset of that code.

| Build | C over Go | Least | Most |
|---|---|---|---|
| 8b8e3c3 | 0.45 | 0.36 TOML | 1.04 Markdown |
| Plain, without `RX_SIMD` | 0.46 | 0.33 TOML | 1.02 Markdown |
| `RX_SIMD_RUN` | 0.47 | 0.34 TOML | 1.07 Lua |
| `RX_SIMD_TAKE` | 0.46 | 0.34 TOML | 1.04 Markdown |
| `RX_SIMD_DFA` | 0.42 | 0.28 TOML | 1.01 Markdown |
| `RX_SIMD` | 0.42 | 0.29 TOML | 1.06 Markdown |

The gain is the automaton's: its loop over a state's characters takes XML from 0.44 to 0.30 times Go and JSON from 0.42 to 0.32. A run of one character and a loop that need not give back gain nothing beyond the spread, since the runs they take on these texts are short.

The part switches and the compile-time choice timed here are gone: `RX_SIMD` is the one switch and picks the scan at run time, as the next section tells.

Lua took 1.00 times Go in the plain build against 0.43 at 8b8e3c3, where nothing in its code changed. It did not show outside the Go test binary: built alone on the same machine, the Lua lexer took 55.8 µs a run against 54.3. The plain build with `-falign-loops=32` took Lua back to 0.46. A change in where the code of a 9.4 M-line library lands can move a language that far, so one language's figure in one build is not evidence of a change in its code.

### SIMD picked at run time, 2026-12-22

gcc does not inline a function built for SSSE3 into code that is not, so the run-time choice costs a call per scan. It was timed on one performance thread of a Core Ultra 5 125H, in C alone with `perf stat`. The figures are cycles over the plain build's, medians over the languages; wall time agreed.

| Text | SSSE3 at compile time | Picked at run time |
|---|---|---|
| The 25 files of `testdata/bench`, repeated, 10 rounds | 0.928 | 0.934 |
| 4 MB of different files for each of ten texts, 3 rounds | 0.909 | 0.928 |

On 4 MB, picked at run time, the least is 0.83 for JSON and the most 1.01 for one of two YAML texts. C takes 0.95, XML 0.87 and CSS 0.99.

On the YAML file of `testdata/bench` SIMD is slower, 1.40 times plain. That comes from the repeats: the CPU's branch predictor learns a 12 kB file lexed thousands of times, so the plain build misses 209 of 99,826 branches a run and its branch on every character looks free. On 4 MB of YAML the plain build misses 98 branches per kB and SIMD 59.

The same holds for every lexer timed on `testdata/bench`: its figures are for texts the CPU has learned, and a file read once takes longer.

Since 2404862, on 2026-12-23, the plain scan looks up a byte per character, and `RX_SIMD` gains nothing over it at the median. On the 25 languages of [bench.md](bench.md), in three rounds with a spread of 0.5%, it takes 1.010 of the plain build's time. The least is 0.885 for Makefile and the most 1.170 for MySQL; XML takes 0.992 and JSON 1.102. It still mispredicts 35% fewer branches, but each scan costs a call and what follows waits for its result. The tables above are from before.

So the switch and its scan were removed the same day, which leaves one scan to test and fuzz.

An AVX2 scan, 32 characters at a time, is not written. From the lengths of the runs on `testdata/bench` it would save an estimated median 0.3% of cycles, and 3% at most.

## Fewer states and a straighter loop, 2026-12-22

These steps change the automaton and the loop of the Go and the C alike, so this section has the figures of both. They are times over those of reglex a3161ab, on the texts of [bench.md](bench.md), at least 1 MB of different files for most of the 25 languages.

Each figure is a median over the languages, of three rounds on a Core Ultra 5 125H, the C on one performance thread and Go on eight. Each round links the functions in another order, so that where code lands does not pass for a gain. The median spread of a language's three rounds was 0.8% for the C and 1.4% for Go. Every step gave the tokens of a3161ab on every text.

The steps of this section up to 0672754 together, over a3161ab, take the C to a median 0.613 of the time, from 0.474 for MySQL to 0.895 for CSS. Go takes 0.831, from 0.752 for Nix to 0.974 for HTML. The program text of the C with the 25 languages and those they call shrinks from 20.6 MB to 16.0 MB. The table has the first four; the sections after it give the figures of the later ones.

The last two steps, groups and look aheads, came after 0672754. In `BenchmarkCorpus` with four rounds, b1aa760 over 0672754, the C takes a median 0.963 of the time, from 0.44 for HTML to 1.01 for Lua and TOML. Go takes 0.961, from 0.66 for HTML to 1.01 for JavaScript and Nix.

| Step, on top of those above it | C | Least | Most | Go | Least | Most |
|---|---|---|---|---|---|---|
| Alike states merged | 0.985 | 0.753 Java | 1.010 C# | 0.998 | 0.964 Bash | 1.015 JavaScript |
| States that settle a character early | 0.974 | 0.750 Java | 0.997 C# | 0.998 | 0.955 Bash | 1.019 C# |
| A start without a table | 0.948 | 0.748 Java | 0.983 CSS | 0.976 | 0.959 JSON | 1.003 Markdown |
| Straight from a match to the next | 0.771 | 0.629 MySQL | 0.907 YAML | 0.866 | 0.831 Lua | 0.964 Markdown |

### Alike states merged

The builders make a state for each set of threads, and many sets do the same from there on. `minimize.go` now makes one state of all that give the same from every text, by Moore's refinement: states start in one block when they settle, name and note alike, and a block splits while its states move to different blocks. Characters that every state then moves alike on share a class.

Before that it drops the note of a match's end where every way on notes a later one first. An identifier's states after its first letter and after the next differ in nothing else.

On the 25 languages 57,567 states become 34,388. Fewer automata pass the C's cap of 1,000 states: Python has one in place of five, and Ruby's three, Java's one and MySQL's one are gone, while CSS keeps its four. Those languages gain the most, since their automata now run as code.

### States that settle early

After the one character of a rule for a bracket, the automaton read the next character before it gave the match, though nothing the character could be changed the answer. A state that every class leads to the same settled state from now settles itself. Its flag `Past` says that the match ends after the character that led to it.

### A start without a table

An automaton begins in a state that depends on the character before the position, eg for `\b`. The code read that state from a table and went through a `switch` over all the starts. Now it tests the character before only where the automaton has more than one start, and goes straight to the start's label.

### Straight from a match to the next

A round of the loop looks for trouble, a full batch, a match of nothing and the rule's kind before it comes to the next character. Most matches need none of that: the automaton gives the match whole, and the rule gives one token or none and pushes or pops one state at most.

For such a match the loop now appends the token, moves the stack and asks the next state's automaton at once. Each state holds what each of its rules does as a small table, `steps`. Anything else takes the round as before, eg a match of nothing, a rule of groups or a pop of the last state. `TestSteps` compares the loop with chroma on 5,000 random texts of a lexer that has each kind.

### The end alone tells an exact match

An automaton gave a rule, an end and whether the end is exact. Now the end is -1 where it is not, and in C the two numbers come back in registers and not through pointers.

The C also tests an ASCII character's class, and whether it is a word character, in place, with the search past ASCII in a function of its own. A row's template marks the classes the row lists, so a step through the tables searches the list for those alone.

This was timed against the step before it, in three rounds with a median spread of 0.9% for the C and 1.5% for Go. The C took 0.924 of the time, from 0.845 for Lua to 0.997 for CSS. Go took 0.997, within its spread.

### An automaton that goes on by itself

After each match the automaton returned to the loop, which added the token and called the automaton again, in the same state wherever the rule moves no stack. Now an automaton as code adds the token of such a match itself and starts on the next one with a jump. It returns at a match that moves the stack or gives more than one token, at the end of the text and, in Go, at a full batch. Where it has a single start and has read the character after the match, it goes on with that character's class in hand.

A rule that takes one character gives one token for its matches in a row. The code runs over the ASCII characters that only this rule can take, and joins a match to the last token where that is of the same rule and ends there. The first form in Go left that out, and Markdown, with one token for each character of plain text, took 2.40 times the time. In the C the joining is new for some rules, so Markdown gives 60,673 tokens in place of 542,908.

In the C the first form returned three 32-bit numbers in a struct, which gcc 12 writes to memory in parts and reads back whole. The processor waits for that, and five languages took up to 1.105 times the time. Two 64-bit fields come back in registers.

This was timed against the step before it. The C took 0.932 of the time, from 0.793 for Markdown to 0.982 for CSS, in three rounds with a median spread of 0.9%. Go took 0.959, from 0.875 for Markdown to 1.042 for HTML, in six rounds with a median spread of 3.0%.

### The likely branch first

Each state that reads on tests for the end of the text and for a character past ASCII. Neither is common, but gcc does not know that and may lay out the rare way in the middle of the common one. The C now marks both tests with `__builtin_expect`.

This was timed against the step before it, in three rounds with a median spread of 0.9%. The C took 0.973 of the time, from 0.919 for C# to 1.004 for CSS, with 0.996 of the instructions. Go has no such mark.

### Groups of bygroups rules from the automaton

An automaton written as code now also notes where the groups of a bygroups rule lie and adds their tokens itself, so the rule needs no matcher. Each edge of a group has one slot, a variable set to the position when a thread passes the edge, as the end of a match has. The threads of a rule share its slots, and nothing is copied. A rule whose threads could need two values of one slot is not followed.

The form tried on 2026-12-19, under "Groups from the automaton, not kept", copied positions between registers and had 1.57 times the states. This one adds 4%. It follows 1,518 of the 2,648 bygroups rules in the C, which writes automata of at most 1,000 states as code, and 1,729 in Go.

This was timed against the code before it, in three rounds. The C took 0.966 of the time, from 0.455 for HTML to 1.01 for JavaScript and Python, at a spread of 0.8%; YAML took 0.742. Go took 0.974, from 0.681 for HTML to 1.01 for XML, at a spread of 1.7%. The C's program text grew by 1% and the Go binary by 3%.

### Matches that end in a look ahead

chroma's rule for a C function name, `\b[A-Za-z_]\w*(?=\s*\()`, ends in a look of more than one character, which the automaton could not follow. Now its threads run on through the body of such a look, with the end of the match noted where the look begins. The runtime keeps one end, so a rule where two ends could wait for their looks at once is only named, as before.

Only rules that give one token or none are followed so; a bygroups rule with such a look keeps its matcher. An automaton that would pass its cap of states is built again without the looks.

This was timed on top of 0672754, in three rounds. It gains nothing at the median, 0.998 in the C and 1.000 in Go, but the language C took 0.726 of the time in the C and 0.796 in Go, and the language Go 0.947 and 0.960. No language took more than 1.014 in the C or 1.025 in Go, at spreads of 0.8% and 1.7%. It is kept since C is a common language and nothing gets slower beyond the spread.

### Spans, and tokens made from them

The loop, the automata and the emitters of the Go work in spans, three 32-bit numbers each, and `Tokenise` and `Tokens` make chroma's tokens from them. `Spans` hands them out as they are; [go.md](go.md) describes it. A chroma token takes 24 bytes with a pointer in it, a span 12 without one, so the collector has nothing to follow.

This was timed on 2026-12-23 against fd22357, in three rounds on the corpus of [bench.md](bench.md), with cycles summed over all threads. The figures are medians over the 25 languages, against the tokens of fd22357 collected as chroma's callers do.

| | Cycles | Wall time | Cycles, `GOGC=off` | Wall time, `GOGC=off` |
|---|---|---|---|---|
| Collected from `Tokenise`, before | 1 | 1 | 1 | 1 |
| Collected from `Tokenise` | 0.918 | 0.930 | 0.966 | 0.902 |
| `Tokens`, before | 0.693 | 0.682 | 0.768 | 0.658 |
| `Tokens` | 0.743 | 0.728 | 0.808 | 0.717 |
| `Spans` | 0.377 | 0.503 | 0.617 | 0.528 |

The spread of the rounds was 2% to 6%. `Spans` gains most on TOML, 0.18 of the cycles and 0.29 of the time, and least on YAML in cycles, 0.60, and on Makefile in time, 0.62. `Tokens` got 7% slower, since it now makes its list from batches of spans.

In a trial of 2026-12-23 on fd22357, spans of 24 bytes, with positions of 64 bits, took 0.64 of the cycles and 0.63 of the time, no better than the list of tokens. So the size counts for more than the pointer. The 32 bits limit a text to 1 GiB.

### Rules that call lexers, optional groups and ends of their own

In Makefile and Docker the matchers took a third of the time, nearly all for rules that hand a part of the line to Bash. The automata now follow a rule whose groups go to other lexers, or that gives its whole match to one, and call those lexers with the parts they found.

Four changes let them follow more rules:

- The slot of a group's edge is set as late as every thread allows, less the characters read since, so fewer threads need two values of a slot at once.
- An edge that lies a fixed way from the start or the end of the match needs no slot.
- A group a match may leave out has a slot that says whether it took part.
- A rule that ends in a look ahead can have a slot for its own end, where the shared one would clash.

Threads that do the same from here on count as one, and a thread behind one that matches for sure is dropped. YAML's rule for comments needed that.

The C's runtime also keeps the memory of its loop at each depth of calls until the run ends, and looks up a called lexer's name once. Makefile and Docker call Bash for each command, and each call took and freed that memory.

This was timed together on the C against fd22357 on 2026-12-23, in one round. The C took 0.945 of the time at the median, 0.475 for Makefile, 0.567 for Docker, 0.812 for HTML and 0.85 to 0.92 for Go, PHP, C, Java, JavaScript and MySQL. The most was 1.014, for Lua. Its program text grew by 2%.

### Groups from the tables

The C writes automata over its cap of states as tables, and those did not note groups. So CSS, whose four largest automata are over the cap, ran a matcher at each property. The tables now list the slots to set on the way into a state, and a function per automaton gives the tokens. Where an automaton under the cap would leave rules to matchers that a larger one follows, the larger one is written as tables: that is CSS' state content and one state of Batchfile in all 320 lexers.

The cap went from 1,000 to 1,250 states, since eight automata had passed 1,000 through their groups and were built without them, Python's root among them. gcc 12 takes 44 s for `css.c` with a cap of 1,600 on a Core i7-10510U, and 871 s with 2,600.

CSS looks ahead at each property to tell it from a selector, and YAML's block scalar has a backreference. Both rules are rewritten, see [departures.md](departures.md), and the automaton follows the one of CSS. In YAML a character past ASCII was found by a search through 1,846 ranges; an index by its high bits now leaves a few of them to search.

This was timed together against the step before it, in three rounds with a median spread of 0.7%. YAML took 0.781 of the time, CSS 0.827, Python 0.922 and Lua 0.952. The median is 1.000 and the most 1.016, for Go.

Go took part in this step and the one before it, as it shares the automata, the rewrites and nothing of the tables. Timed together against c05822d in three rounds with `GOGC=off`, its spans took 0.930 of the wall time, from 0.51 for CSS to 1.03 for XML, at a spread of 1.8%. With the collector on, the tokens of `Tokenise` took 0.960.

### Scans with a table of bytes

An automaton stays in many of its states over a run of characters, eg the text between two tags or the letters of a name. The C tested each character's bit in a 128-bit map and counted and tested for the end of the text each time. Now it looks up a byte per character and tests one bit of it, so eight sets share a table of 128 bytes, and it counts once in four characters.

The C runs some four instructions a cycle on these texts, so fewer instructions are what a scan can gain. They fell to 0.80 at the median and to 0.70 for XML, while the branch misses rose by 3%.

This was timed in three rounds with a median spread of 0.8%. The C took 0.944 of the time of the step before, from 0.847 for XML to 0.997 for Markdown. A table for each loop, a trial of 2026-12-23 on 862fb49, took 0.937, but it added 1.2 MB of program text; the shared ones add 0.3 MB to the 17.1 MB of the 28 lexers timed.

### Rows for the automata over the cap

An automaton in tables takes three loads for each character that wait for each other: where the state's template starts, the next state and that state's flags. The C now writes an automaton over the cap as rows. A cell holds the flags of the state it leads to and where that state's row starts, so a character takes one. The run also tests all flags at once, since most states on the way through a word have none.

CSS is the only one of the 25 languages with automata over the cap. It took 0.781 of the time of the step before, in three rounds with a median spread of 1.1%. The others took a median 1.000 and at most 1.012, for PHP. The test of the flags alone took CSS to 0.947.

15 more languages with such automata were timed against tables read by the same loop, in three rounds with a median spread of 0.8%. Rows took a median 0.853 of the time, from 0.713 for COBOL and 0.744 for HLSL to 0.991 for Batchfile and 1.004 for reStructuredText.

A cell takes four bytes where a table's takes two. Over all 320 lexers 51 automata are over the cap, and their data grows from 10.5 MB to 24.2 MB. With `--code-states=0` every automaton stays in tables, since rows would take 69.9 MB there against 31.6 MB. That build takes a median 1.021 of its time before, up to 1.042, as the loop over tables now shares its source with the one over rows.

### Tried and not kept

These are trials of 2026-12-22 on edc0ae5. Each was timed on the C, in three rounds with a median spread of 0.7% to 0.9%, against the code before the automaton went on by itself.

| Attempt | Median | Least | Most |
|---|---|---|---|
| A full row of next states for every state of an automaton in tables | 1.302 | 0.954 CSS | 1.688 JSON |
| The same only for automata above the C's cap of 1,000 states | 1.000 | 0.878 CSS | 1.010 Kotlin |
| Matches of nothing on the short way, with matches through a look ahead | 1.010 | 0.735 C | 1.041 JSON |

The first ran every automaton from its tables, so its figure is what code saves over full tables. The second gained only for CSS and added 1.2 MB to the 15.9 MB of program text. It was taken up again with the flags in the cells, see the section above. The third was timed together with the look ahead of the section above, which alone took 1.002 there.

Building with gcc's profile feedback took 0.937, from 0.894 for HTML to 0.972 for XML. That is a bound and not a result, since gcc trained on the same texts it was timed on. It shows about how much a better order of the same code can give.

Three more trials of 2026-12-22 were timed on the C on top of the steps up to 0672754:

- A match that pushes a fixed state or pops one jumped straight into the next state's automaton, without a return to the loop. It took 1.008 of the time, from 0.989 for JSON to 1.150 for XML, where the branch misses doubled.
- Positions of 64 bits, which save a sign extension at each character, took 1.020, from 0.991 to 1.060 for Python, with 1.013 times the instructions. On the code of 2026-12-25 they gain, see [below](#positions-of-64-bits).
- A test for a space before the `switch` of a state that begins a match, on the guess that a space is common there, took 0.993, from 0.959 for Lua to 1.034 for HTML. That was in nine rounds with a median spread of 1.2%. The branch misses stayed the same.

In another trial of that day, the C moved on with `pos += pos < n`, which stays in place at the end of the text. Every state settles there, so a plain `pos++` gives the same. It saved 0.9% of the instructions and took 1.009 times the time, from 0.976 to 1.047 for MySQL, at a spread of 0.9%.

In a trial of 2026-12-23 on the way to 2404862, a scan over a run of characters that tests four at once and finds the end among them without a branch took 1.182 of the time, from 1.078 for Markdown to 1.412 for XML, though 12% fewer branches were mispredicted. What follows the scan waits for its result, where the CPU else goes on with a guess that is mostly right.

## The C in rounds, 2026-12-25

Each change of this section was tried alone against the code before it, on eight of the 25 languages: Go, JSON, TypeScript, C++, Markdown, TOML, CSS and Python. It was kept if their median fell by 1% or more and none rose by over 2%, or if it rescued a language outside the 25. What was kept was then compared with chroma by `bench/check.sh` and timed on all 25.

### Positions of 64 bits

The automata written as C held positions in `int32_t` and indexed the text with them, so the compiler extended the sign at many reads. e7ba27d holds them in `int64_t` inside an automaton and in the scan over a run. Tokens and the interface keep their 32 bits.

`bench/compare.sh` timed this against 49e36a6 on the 25 languages in four rounds, with gcc 14.2 on a Core Ultra 5 125H. The C took a median 0.988 of the time, from 0.931 for Python to 1.016 for Docker, and 0.990 of the cycles. The median spread of a language's rounds was 2.5%. Only Python, YAML with 0.949 and Bash with 0.959 gained clearly more than that. The eight languages took 0.982 of the time.

Nine languages outside the 25 gained less, a median 0.997 of the time: Astro, Elixir, GDScript, Haskell, Julia, Perl, Racket, SCSS and Swift. Swift took 0.945 and GDScript the most, 1.023.

A trial of 2026-12-22 on 0672754 had found the same change slower, 1.020. Since then the automata add tokens, note groups and scan runs themselves. That may be why it gains now; it was not looked into.

### Word lists before a loop or a choice

A rule of more than 2,000 instructions has its word lists written as tries, see [above](#word-lists). The search for a list gave up where a loop or a choice follows the words, since the split that starts it counted as a part of the list. OpenEdge ABL's rule of reserved words ends in `\s*($|(?=[^\w\-]))`, so its 34,508 instructions ran one by one.

In b7bc0f1 the search tries again where that fails, and ends the list where the jumps of its words meet. This makes tries of lists in ArangoDB AQL, COBOL, Janet, LilyPond and OpenEdge ABL. The code of the other 315 lexers in C stays the same, that of the 25 languages among them.

`bench/compare.sh` timed this against e7ba27d in four rounds, with a median spread of 1.6% for the C and 1.2% for Go. The corpus has no files in ArangoDB AQL.

| Language | C | Go | Go, spans |
|---|---|---|---|
| OpenEdge ABL | 0.019 | 0.024 | 0.021 |
| LilyPond | 0.730 | 0.769 | 0.752 |
| Janet | 1.004 | 0.987 | 0.983 |
| COBOL | 1.009 | 0.969 | 0.991 |

OpenEdge ABL went from 2,749 cycles a byte to 51 in the C, on the 51 kB the corpus has of it. LilyPond has 19 kB there. The change gains nothing on the 25 languages and was kept for these two.

### Tried and not kept in these rounds

A rule is passed over where the next character cannot start it. The search for the characters that can start it stops after 256 instructions, so a rule with a long word list is always tried. In trials of 2026-12-25 on 49e36a6 with the two changes above, that search went through whole rules of any length and through atomic groups. The table has the cycles over those of the C with 64-bit positions alone.

| Attempt, the C's cycles | Median of the eight | Least | Most | OpenEdge ABL |
|---|---|---|---|---|
| The word lists alone | 0.999 | 0.997 TOML | 1.001 CSS | 0.018 |
| With the characters of whole rules | 0.998 | 0.992 Python | 1.009 Go | 0.016 |

The same search at each split of a rule, timed against 49e36a6 with the word lists but not the 64 bits, took 0.997 at the median and 1.019 for Go, with 1.036 of Go's instructions. Neither form gains 1%, and OpenEdge ABL has most of its gain from the lists, so both were dropped.

## The generated Go, 2026-12-26

Each step was timed with `bench/compare.sh` on the 25 languages in three rounds, with Go 1.27.1 on a Core Ultra 5 125H. The tables have the cycles over those of the commit before the step. "A used list" is `SpansAppend` with a list that the program uses again, and "a new list" is `Spans`. The cycles are those of all threads, the garbage collector's among them.

### A table of bytes for the scans in Go

The generated Go scanned a run of characters with two masks of 64 bits, picked by the size of the character. 0554799 looks each byte up in a table of 256 bytes and tests one bit, as the C does since [2404862](#scans-with-a-table-of-bytes). Eight sets share a table.

| Against 7465a6f | Median | Least | Most |
|---|---|---|---|
| Spans in a used list | 0.948 | 0.854 XML | 1.015 C++ |
| Spans in a new list | 0.972 | 0.898 XML | 1.007 JavaScript |
| Tokens | 0.987 | 0.959 PHP | 1.006 Lua |

The median spread of a language's rounds was 2.0% or less. C++ took 0.947 of the wall time with a used list, so its 1.015 is no loss on the thread that lexes.

### Runs before a rule that starts with a cut, and one matcher for all calls

A rule that takes one character goes on over a run of those that no earlier rule can start with. The generator knew no first characters for a rule that begins with a cut, a part that is never tried again, such as the `\s*` of `\s*[*-]`. So Markdown's text went through the automaton a letter at a time. 904dd34 takes the first characters from the cut's body, and from what follows it where the body may be empty.

Each call of another lexer made a matcher, a list for its spans and a stack. A Makefile calls Bash for each recipe and each value, so it made thousands. d5e71ae keeps those that are done with for the next call in the same text.

The two were timed together, d5e71ae against 0554799. The median of the 25 languages stays the same, 1.004 with a used list, and six languages gain over 10% there:

| Language | A used list, cycles | A used list, wall time | A new list, cycles |
|---|---|---|---|
| TOML | 0.610 | 0.848 | 0.830 |
| Makefile | 0.672 | 0.860 | 0.764 |
| Docker | 0.686 | 0.855 | 0.782 |
| C | 0.719 | 0.850 | 0.855 |
| Markdown | 0.749 | 0.811 | 0.812 |
| C++ | 0.824 | 0.931 | 0.933 |

The cycles fall by more than the wall time because the collector, which runs on other threads, has less to do. The median spread was 1.3% with a used list. XML took 1.083 of the cycles and 0.987 of the wall time, Nix 1.053 and 0.967, and Ruby 1.048 and 1.050. Why Ruby is slower was not looked into.

### Memory used again, and quicker calls

Four commits, timed together, a7e5d86 against d5e71ae:

- aad3658 keeps the working memory of one text for the next, so a text with a list used again needs no new memory
- 8b17163 remembers the last lexer that a text called, in place of a search by its name each time
- 8c057d4 goes on over a space inside plain text by the byte after it, in Gherkin, Markdown and PowerShell
- a7e5d86 does not check a text for bad UTF-8 again when one lexer passes it to another

| Against d5e71ae | Median | Least | Most |
|---|---|---|---|
| Spans in a used list | 0.958 | 0.569 Docker | 0.996 Python |
| Spans in a new list | 0.972 | 0.687 Docker | 1.006 Go |
| Tokens | 0.868 | 0.570 Docker | 0.974 C |

With a used list Makefile took 0.737 of the cycles, TOML 0.838, YAML 0.849 and Markdown 0.881. The median spread was 1.0% there, 2.6% with a new list and 2.2% for tokens. By the wall time the medians are 0.954, 0.981 and 0.923. The C, whose code did not change, came out at 1.002, from 0.937 for Docker to 1.020 for TOML.

### A jump over a loop's characters

The block of code in Markdown ends at a line that starts with three backticks. The matcher of its rule took one character at a time and looked at each for the way out, though only a backtick can be one. Where a single ASCII character can end such a loop, or fail in it, the generated Go now searches for that character and goes on there. It counts each character it skips as a step, so a match runs out of steps where it did before. 98 lexers have such loops, eg for block comments.

Timed as a trial against 6822b99:

| Against 6822b99 | Median | Least | Most |
|---|---|---|---|
| Spans in a used list | 0.992 | 0.866 Markdown | 1.037 Ruby |
| Spans in a new list | 0.998 | 0.877 Markdown | 1.023 Docker |
| Tokens | 1.002 | 0.908 Markdown | 1.022 JSON |

Lua took 0.894 with a used list, and Nix, next, 0.967. The median spread was 1.2% there. The C, whose code did not change, moved between 0.980 and 1.040, so a change of that size says nothing about a language.

## The JavaScript, 2026-12-27

The repository has no benchmark of the JavaScript yet, so the figures of this section are trials, of 2026-12-27 on 6822b99, and on 69c1bdc for the jump. They time `spans` on the texts of [bench.md](bench.md), 25 languages in three rounds, each language in a Node 20.19 of its own that has run it for a second before, on a Core Ultra 5 125H. The figures are cycles over those of the form before. A change in the runtime moves a language by up to 5% even where it does nothing for it, since V8 then compiles the loop another way.

| Step | Median | Least | Most |
|---|---|---|---|
| Runs of text, and the memory of one text used for the next | 0.842 | 0.586 Nix | 0.868 YAML |
| The engine encodes a text of ASCII characters | 0.946 | 0.862 JSON | 1.012 HTML |
| A jump over a loop's characters | 1.001 | 0.421 Markdown | 1.023 CSS |

### Runs of text

A rule that takes one character went through the automaton for each. The runtime now goes on over the characters that no earlier rule can start with, and over a space by the character after it, as the generated Go does. With this for every such rule, 256 lexers had runs, and the median stayed at 1.002, with 1.035 for CSS. A run is now looked for only where it takes at least half the letters. That leaves 31 lexers, Markdown and Nix among the 25.

### Memory used again

Each call of `spans` made a list for the characters of the text and one for its spans, which grew by copies. Both are now kept for the next call, up to 262,144 entries. The stack of states is cut by `pop`, not by setting its length. Alone, timed with runs in every lexer, this took a median 0.830.

### The engine's encoder

A text's characters were copied one at a time into a list of numbers. `TextEncoder` does it faster for a text of ASCII characters alone, which is seen from the count of bytes it writes. Another text, and an engine without it, takes the loop as before.

### The loop's jump

A profile of Markdown showed 61% of its time in the matcher, and 93% of the matcher's steps in one rule, the one for a block of code. The matcher took five steps at nearly each character of a block to see whether it ends there. It now goes on at the next character that can end the loop, as the generated Go does. reglex finds these loops when it writes a lexer and puts the character into the lexer's data, which grows all 320 lexers by 0.3%.

Lua took 0.850 and Rust 0.929. The other languages stayed within 2.3%, at a median spread of 1.5%.

### Tried and not kept

The engine's `indexOf` for the jump took the same time as a plain loop on Markdown, Lua and C#.

One test in place of two in the loop over the automaton, and cells with a sign, gained nothing.

## The JavaScript around the automaton, 2026-12-28

In a profile of TOML, JSON and XML, 9 to 11% of the time was in `spans` itself and 2 to 4% in the search for carriage returns:

- `spans` went over all spans to leave out those of texts that a lexer made, though most texts have none. It now does so only when there is one
- The search for a carriage return went over the array of characters. It now goes over the string, which the engine searches faster

These figures are trials, timed as in [the section on the JavaScript](#the-javascript-2026-12-27), over 8b53ce4: a median 0.929 of the cycles on the 25 languages, all between 0.862 for C and 0.970 for Docker, at a median spread of 1.9%. C and Docker move by more than that between runs: a run before gave them 1.008 and 0.863.

### Tried and not kept

- The loop over the automaton kept its row while a character led back to the same state, so that a step need not wait for the load before it. Six languages took a median 1.039
- A table for each state of the rules that give one plain token took 0.995 on the same six, from 0.964 for Python to 1.025 for Markdown

## The loop over rows, 2026-12-28

CSS was the language with the largest gap between the C and the Go: 22.0 cycles a byte against 14.9 with spans in a used list. Two of its automata have 1,592 and 1,677 states, over the C's cap of 1,250, so they run from rows, where Go has them as code.

Two thirds of the time went to the loop over rows, at 3.3 instructions a cycle, so the count of instructions was what to cut:

- The loop tested each position against the end twice, and three flags at each character. It now tests the position once and looks at the flags after it has left the characters that need nothing
- At the end of each match it called the function that gives the tokens of groups, though most rules have none. A flag now marks the states whose rule has some
- A row holds the number of its state's loop, which took two loads to find

Timed with `bench/compare.sh` on the 25 languages, four rounds, as a commit with the same code over 18f072e: CSS took 0.970 of the cycles and HTML, which calls it, 0.982. The others took from 0.991 to 1.013 at a median spread of 1.9%. No other language of the 25 has rows. In a trial the same day, automata in tables alone, as `--code-states=0` writes them, took 0.98 of the time on CSS and Rust.

In that run the C took a median of 170.1 times fewer cycles than chroma over the 25 languages, against 165.1 before. CSS is the language in the middle.

### Tried and not kept

- A cap of 2,000 states writes both automata as code. CSS then took 0.69 of the time, but gcc took 57 s for `css.c` in place of 3 s and Clang 44 s, which everyone who builds HTML would pay. `--code-states=2000` gives it to those who want it
- A run of one character's loop skipped only once a state had repeated took CSS to 1.04, and never skipped to 1.17
- Positions of 64 bits in this loop gained nothing
- In the Go, a token of one byte as a piece of a fixed table of all bytes, so that the collector would have fewer pointers into the source to follow. The Go lexer took 1.07 of the time and Bash 1.15, and with `GOGC=off` the Go lexer took 1.06. The test for one byte costs more than the collector saves

A profile of the Go lexer as chroma's callers use it, with the tokens collected in a list, has 18% of the cycles in the automaton, with no hot spot, and 3% in making chroma's tokens. Most of the rest is Go's collector and the growth of the caller's list. `Tokens` and `Spans` avoid much of that.

## The build time of the generated Go, 2026-12-28

A first build of all 320 languages took 455 s on 24 cores. The largest functions take most of it: an automaton is one function, and some of the compiler's passes take more than twice as long for twice the code.

### Switches as tests

Go's compiler turns a `switch` over the class of a character into a binary search, and first copies the class to a variable of its own. An automaton has a switch in each state, so the compiler followed thousands of such variables through the whole function. The generator now writes the same tests itself, each with a `goto`. A switch the compiler makes a jump table of stays a switch.

| | Before | After |
|---|---|---|
| all 320, time | 455 s | 372 s |
| all 320, CPU time | 8,574 s | 6,932 s |
| all 320, program | 332 MB | 334 MB |
| the 25 languages of [bench.md](bench.md), time | 49.8 s | 32.7 s |
| CSS, time | 38.6 s | 23.6 s |

These are clean builds as a commit with the same code over c63e030. All 320 were built 40 packages at a time on two Xeon E5-2650 v4, the others on a Core Ultra 5 125H. Go's standard library was built before.

The lexers are as fast as before. Timed with `bench/compare.sh` on the 25 languages, three rounds, the Go took a median 1.006 of the wall time, from 0.992 for YAML to 1.026 for Ruby. The C, which did not change, went from 0.978 to 1.027 in the same run.
