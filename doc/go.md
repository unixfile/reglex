# Lexers as Go

`reglex gen` writes one XML file's lexer as a Go file. The file registers an `rt.Lexer` under the lexer's name, and `rt.Registered` gives it back. `rt` is this module's runtime package: chroma's loop of states, its delegation and emitters, and the state a matcher works in. An `rt.Lexer` is a `chroma.Lexer`, so it takes chroma's options, styles and formatters.

Each rule becomes a Go function that does what the instructions do, in the same order, so it gives the same groups and tries its ways in the same order. Every instruction a run can come to becomes a few lines with a label, and a `split` pushes its second branch and goes to its first. The body of each `look` and `cut` is a function of its own.

Three things make the code shorter or faster without changing what it matches:

- A run of character tests is one test, eg `m.Lit(pos, "false")`.
- A `split` becomes an `if` on the next character. For each branch reglex works out which characters the branch can take first. A branch that cannot take the next character is not tried, since it would fail at that character. A rule whose first character cannot be the next one is skipped before it starts.
- Each character class is a set of exact ranges. reglex finds them by asking regexp2 about every character, since regexp2 mixes ranges with Unicode categories.

Each state also gets an automaton, described in [speed.md](speed.md), written as tables of numbers. An automaton of at most 2,500 states is also written as one Go function, with a label for each state that reads on and a `switch` on the class of the next character that goes to the next state's label; the loop runs that function in place of the tables. 2,042 of the 2,097 automata are written so.

A rule of more than 2,000 instructions is written as its instructions, which `rt` runs as the VM does. Go's compiler took 63 s and 13 GB for Racket's largest rule, 34,514 instructions written as code. 54 rules are past the bound, nearly all long lists of words, eg keywords and built-in names.

Written this way, with their automata, the 320 lexers were 3,013,621 lines of Go, 136 MB. Since their automata follow whole matches, on 2026-12-19, they are 3,112,480 lines, 215 MB; the times that follow are from before. On a Core Ultra 5 125H reglex writes them in 38 s, most of it building the automata, and writing, building 8 packages at a time and linking the test take 67 s. Before the automata they were 2,263,307 lines, which built in 27 s, 6 packages at a time, in under 3.5 GB. With automata of up to 1,000 states as functions, on 2026-12-20, they were 7,240,732 lines, 279,683,651 bytes, and the test binary grew from 229 to 302 MB. With up to 2,500 states they are 9,853,996 lines, 322,355,814 bytes, and the test binary is 348 MB. Compressed on 2026-12-20, the test binary, which also holds the VM and the tests, takes 116 MB with `gzip -9`, 96 MB with `zstd -19` and 90 MB with `xz -9`, 3.0 to 3.9 times less. The source in a tar of 323 MB takes 32 MB, 8.9 MB and 9.3 MB, 10 to 36 times less: the code for each state repeats a few shapes.

With `rt.ChunkMin` set, a text of at least that many bytes that is not nested is cut at line starts into one chunk per processor, and each chunk after the first is lexed on a goroutine of its own from the first state while the loop lexes the first. Each chunk notes a mark after each line start: its position, the tokens before it and the stack. The loop takes a chunk's tokens from the first mark where it stands at the same position with the same stack, since from there it would lex as the chunk did, and lexes the text before that mark itself. `Tokenise` gives a kept chunk's tokens without copying them. `ChunkMin` is 0 by default, which keeps chunks off; [speed.md](speed.md) says why. `TestChunks` checks that 16 chunks give the whole text's tokens on every sample.

The files that `TestWriteGo` writes into `lexers/` start with `//go:build gen`, so they build only with the tag `gen`. On 2026-12-20 gopls, run as a server for Claude Code, loaded all of `lexers/` and ran a computer with 15 GB out of memory. `reglex gen` writes no tag.
