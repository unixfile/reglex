# How reglex works

A chroma lexer is a set of states, each a list of rules. At each position the lexer tries the rules of the state it is in, in order, and the first regex that matches gives the tokens and may change the state. reglex keeps that behaviour and replaces the regex engine.

It works in three steps. Each regex becomes a list of simple instructions, each state gets an automaton that finds the right rule in one pass, and both are written as Go or C, or as numbers for the JavaScript runtime.

## Instructions

The form is Ken Thompson's, "Regular Expression Search Algorithm", 1968, in the spelling of Rob Pike's and Russ Cox's virtual machine. Five instructions are theirs: `char`, `split`, `jmp`, `match` and `save`, which notes the position in a register. The others cover what chroma's regexes add:

- `group` makes a group from a register to here
- `look` runs a list without moving, for lookahead and lookbehind
- `cut` runs a list and drops its untried branches, for atomic groups
- `same` matches the text of an earlier group again
- `at` checks a place, eg the start of a line or the edge of a word
- `moved` ends a loop whose last round matched nothing

[instructions.md](instructions.md) defines each one and sorts them into instruction sets.

A group that neither a backreference nor the rule's emitter reads is not captured.

Around the rules stand `emit`, `call`, `push` and `pop`: give a group its token type, hand it to a lexer, and change the state. `reglex < chroma/lexers/json.xml` prints all of this for one lexer, and [dump.md](dump.md) defines each line.

A pattern means what regexp2, chroma's regex engine, matches. So reglex takes each pattern as regexp2 compiles it and asks regexp2 which characters a class holds, instead of reading the regex by rules of its own.

## Failed splits

A backtracking matcher can try the same text in exponentially many ways. After 1,000 steps, plus 16 for each character it has passed, a match therefore starts to remember where it has failed. The match of a long string only moves forward, so it remembers nothing.

For most splits the outcome depends on the position alone, or on the position and the text of the groups that a backreference reads later. reglex marks these. A loop whose round can take nothing also notes where the round began. That note counts only at a split that some ways reach with text taken in the round and others without. A run that comes back to such a split at the same position, with the same text in those groups, fails at once.

The text does not change while it is lexed, so what has failed once fails for all later matches of the rule too. The lexer keeps the failed splits of a rule until the text ends. Once a match has reached that number of steps and failed, later matches of its rule remember failed splits from their first step. Without that, a rule that reads to the end of the text and fails there would do so again at each position.

Four more things keep a text from taking time that grows with the square of its length:

- Where every path to a match has to read a group's text again, the split fails at once if that text does not occur later. It also fails if the text occurs only after a character that no path can pass, eg the end of the line
- When a loop takes all it can, it remembers a long run and does not read it again
- An automaton that keeps reading far past the ends of its matches is given up for that text, and the state tries its rules in order
- chroma stops a lexer after 1,000 empty matches in a row. Where those matches repeat, reglex skips them

Three of chroma's rules stay slow even so, and [departures.md](departures.md) gives the form reglex writes instead.

## Automata

Most rules need no backtracking. Each state gets an automaton that runs the instructions of all its rules at once, one character at a time. From a position it reads the text once and gives the first rule that matches and where the match ends.

The automaton may allow more than a rule does, never less. Where it cannot decide exactly, eg at a backreference, it only names the rule. The rule's own matcher then runs, and if that fails, the later rules are tried in order. So the tokens are those of trying every rule in order.

It also notes where the groups of most rules lie, and a rule that gives several tokens then needs no matcher. After a match that leaves the state as it was, it goes straight on to the next one.

An automaton is written as code, with a label for each of its states that reads on. In C that holds up to 1,250 states, or `--code-states`, since C compilers take long over more; a larger one is written as rows of cells, which a loop follows, and with `--code-states=0` all are tables. In JavaScript every automaton is a table. No automaton has more than 6,000 states: a lexer's state that would need more tries its rules in order.

## The loop

The loop of states is shared by all lexers: package `rt` in Go, `crt/` in C and `js/` in JavaScript. It keeps the stack of states, asks the automaton, adds the tokens and hands text to other lexers, eg the CSS in an HTML page.

Tokens are kept as spans, a type and two positions. The strings of chroma's tokens are made last, and only for a caller that wants them.

In Go, a text of 4 MiB or more is cut into chunks that are lexed at the same time. [go.md](go.md) describes how they are joined.

[speed.md](speed.md) tells what each of these gained.
