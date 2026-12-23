# Lexers as Go

`reglex gen` writes one XML file's lexer as a Go file. The file registers an `rt.Lexer` under the lexer's name, and `rt.Registered` gives it back. `rt` is this module's runtime package: chroma's loop of states, its delegation and emitters, and the state a matcher works in. An `rt.Lexer` is a `chroma.Lexer`, so it takes chroma's options, styles and formatters.

A chroma token holds its text as a string, so the garbage collector follows a pointer for every token of a list. `Spans` gives the same tokens without strings:

```go
src, spans := l.Spans(text)
for _, s := range spans {
	use(chroma.TokenType(s.Type), src[s.Start:s.End])
}
```

A span is three 32-bit numbers: the type, and where the token starts and ends in `src`, in bytes. `src` is the text as the lexer reads it, with `\n` as its line ends and U+FFFD for each byte of bad UTF-8. A text that a lexer made follows it, eg the newline some lexers add to a text without one. `Spans` panics where chroma does and on a text of 1 GiB or more, for which `Tokenise` gives an error.

The lexers work in spans inside. `Tokenise` and `Tokens` make chroma's tokens from them. A lexer that calls another asks `FindLexer` for it, where that is set, before `Find`, whose lexers give tokens. `TestSpans` checks the spans against `Tokens` on every sample.

Each rule becomes a Go function that does what the instructions do, in the same order, so it gives the same groups and tries its ways in the same order. Every instruction a run can come to becomes a few lines with a label, and a `split` pushes its second branch and goes to its first. The body of each `look` and `cut` is a function of its own.

Three things make the code shorter or faster without changing what it matches:

- A run of character tests is one test, eg `m.Lit(pos, "false")`.
- A `split` becomes an `if` on the next character. For each branch reglex works out which characters the branch can take first. A branch that cannot take the next character is not tried, since it would fail at that character. A rule whose first character cannot be the next one is skipped before it starts.
- Each character class is a set of exact ranges. reglex finds them by asking regexp2 about every character, since regexp2 mixes ranges with Unicode categories.

Each state also gets an automaton, described in [speed.md](speed.md), written as tables of numbers. An automaton of at most 6,000 states is also written as one Go function, with a label for each state that reads on and a `switch` on the class of the next character that goes to the next state's label; the loop runs that function in place of the tables. All 2,084 automata are written so; at 2,500 states, 2,042 were.

A rule of more than 2,000 instructions is written as its instructions, which `rt` runs as the VM does. Go's compiler took 63 s and 13 GB for Racket's largest rule, 34,514 instructions written as code. 54 rules are past the bound, nearly all long lists of words, eg keywords and built-in names.

Written this way, with their automata, the 320 lexers were 3,013,621 lines of Go, 136 MB. Since their automata follow whole matches, on 2026-12-19, they are 3,112,480 lines, 215 MB; the times that follow are from before. On a Core Ultra 5 125H reglex writes them in 38 s, most of it building the automata, and writing, building 8 packages at a time and linking the test take 67 s. Before the automata they were 2,263,307 lines, which built in 27 s, 6 packages at a time, in under 3.5 GB. With automata of up to 1,000 states as functions, on 2026-12-20, they were 7,240,732 lines, 279,683,651 bytes, and the test binary grew from 229 to 302 MB. With up to 2,500 states they were 9,853,996 lines, 322,355,814 bytes, and the test binary 348 MB. With up to 6,000 states, on 2026-12-22, they are 12,942,091 lines, 373,644,261 bytes, and the test binary is 405 MB; [speed.md](speed.md) says how little of that a running program holds in memory. Compressed on 2026-12-20, the test binary, which also holds the VM and the tests, takes 116 MB with `gzip -9`, 96 MB with `zstd -19` and 90 MB with `xz -9`, 3.0 to 3.9 times less. The source in a tar of 323 MB takes 32 MB, 8.9 MB and 9.3 MB, 10 to 36 times less: the code for each state repeats a few shapes.

With `rt.ChunkMin` set, a text of at least that many bytes that is not nested is cut at line starts into one chunk per processor. The loop lexes the first 32 KiB line by line and counts the stacks it stands in at line starts. Then each chunk after the first is lexed on a goroutine of its own from the commonest of those stacks, with the first state below it to a depth of 16, while the loop lexes on through the first chunk. Each chunk notes a mark after each line start: its position, the tokens before it, the stack's depth, the least depth since the mark before and the 16 states on top. The loop reads only the state on top of its stack, so where it stands at a mark with the same states on top as the chunk, it would lex as the chunk did until the chunk pops below them. It takes the chunk's tokens up to that point, adds the states the chunk pushed to its own stack, and lexes on itself to the next mark, where it tries again. `Tokenise` gives a chunk's tokens without copying them. `ChunkMin` is 4 MiB by default, and 0 keeps chunks off; [speed.md](speed.md) says why.

`TestChunks` checks that 16 chunks give the whole text's tokens on every sample, and `TestChunksLarge` does the same with eight chunks of each bench file repeated four times. Two small lexers check a push of an unknown state and a switch between two states at one depth.

The files that `TestWriteGo` writes into `lexers/` start with `//go:build gen`, so they build only with the tag `gen`. On 2026-12-20 gopls, run as a server for Claude Code, loaded all of `lexers/` and ran a computer with 15 GB out of memory. `reglex gen` writes no tag.
