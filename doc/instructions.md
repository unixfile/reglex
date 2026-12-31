# The instructions

reglex turns each regex of a lexer into a list of simple instructions. This page defines them, sorted into instruction sets. A runtime in another language can read from it what it must support for a lexer.

A run starts at instruction 0 at the position where chroma tries the rule. It goes on to the next instruction unless the table says otherwise. When an instruction fails, the run goes back to the last `split` with a way left and puts back the registers set since. With no way left, the run fails. A run that succeeds has the groups in the registers.

[dump.md](dump.md) describes the file these instructions are listed in, and how it writes characters and sets of characters. Operands are numbers, registers `rN` and instruction numbers.

## The instruction sets

Each instruction set holds all those before it.

| Instruction set | Adds | Gives |
|---|---|---|
| Thompson | `char`, `split`, `jmp`, `match` | whether a text matches, and where the match ends |
| Pike | `save`, `group` | the groups |
| Places | `at`, `moved` | `^`, `$`, `\b`, and loops whose round may match nothing |
| Look and cut | `look`, `cut`, `back` on `char` | lookahead, lookbehind and atomic groups |
| Backreferences | `same` | the text of an earlier group again |

reglex uses all five. The first two are the machine that Russ Cox describes in "Regular Expression Matching: the Virtual Machine Approach", 2009: Ken Thompson's from 1968, and Rob Pike's, which adds `save` to follow the groups. `group` is reglex's own. The other three sets are what chroma's regexes need beyond that machine.

The first four can run in time linear in the length of the text. For backreferences no such way is known: matching with them is NP-hard.

The name says which instructions there are, not how they run. Pike's machine follows all ways through the text at once. reglex's matcher takes one way and goes back when it fails, and most rules run as an [automaton](design.md#automata) instead.

## Thompson

| Instruction | Does |
|---|---|
| `char C` | the next character is C: move past it |
| `char not C` | the next character is any but C |
| `char none` | fail |
| `char SET` | the next character is in the set of characters named SET |
| `split X, Y` | try X, then Y if X fails |
| `jmp X` | go to X |
| `match` | succeed; inside `look` or `cut`, end the body |

`split` may carry the flag `memo`. It means that the position alone decides whether the rest of the run matches. A run that comes back to this split at a position it has failed from therefore fails at once. A runtime may ignore the flag and still find the same matches. The flag only bounds the time.

## Pike

| Instruction | Does |
|---|---|
| `save rN` | note the position in register N |
| `group N from rR` | group N runs from register R to here, the lower of the two first |

Pike's machine notes both ends of a group with `save`. reglex sets both with one `group`, so a group is there only when it is whole.

## Places

| Instruction | Does |
|---|---|
| `at PLACE` | the position is at PLACE |
| `moved rN, Y` | go to Y if the position is not register N, else go on |

PLACE is one of `line-start`, `line-end`, `text-start`, `text-end`, `last-line-end`, `rule-start`, `word-edge` and `no-word-edge`, which are regexp2's `^`, `$`, `\A`, `\z`, `\Z`, `\G`, `\b` and `\B` under the rule's flags.

`moved` ends a loop whose last round matched nothing.

## Look and cut

| Instruction | Does |
|---|---|
| `look X, Y` | run X without moving, then go on at Y if it matched |
| `look X, Y not` | the same, but X must fail, and its groups are dropped |
| `cut X, Y` | run X, drop its untried branches, go on at Y from where it ended |

The flag `back` on `char` moves left, for lookbehind.

## Backreferences

| Instruction | Does |
|---|---|
| `same N` | the text of group N again |

`back` moves left here too. `fold` ignores case, by Unicode's simple folding: `s` and `ſ` are the same, `i` and `İ` are not.

## What chroma's lexers need

These are the rules and the lexers of chroma v3.1.1 by the smallest instruction set that holds what they need, as `go test -v -run TestInstructionSets .` counts them.

| Instruction set | Rules | Lexers |
|---|---|---|
| Thompson | 0 | 0 |
| Pike | 8,695 | 19 |
| Places | 1,824 | 119 |
| Look and cut | 895 | 134 |
| Backreferences | 109 | 48 |

The count passes over two things. chroma puts a `\G` before every rule, which is `at rule-start`. A runtime that starts each run at the rule's position gets it for free. regexp2 also makes many loops atomic by itself, so `cut` stands in many rules that need none. Only a pattern with a written `(?>` counts as one that needs it.

The listing holds both all the same. So a runtime that reads it needs `at rule-start` and `cut` for nearly every lexer.

## Around the regexes

What a rule does after its match is not part of any instruction set: `emit` gives a group its token type or hands it to a lexer, and `push` and `pop` change the state. [dump.md](dump.md#moves) defines them.
