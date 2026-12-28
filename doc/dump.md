# The listing

`reglex < FILE` prints the instructions of the lexer in an XML file, and `reglex dump OUT NAME...` writes those of each lexer to `OUT/NAME.rlx`. Both use the format below, the reglex listing, whose files end in `.rlx`. A program can read a lexer from it without reglex, so the listing can feed a runtime other than Go. `readDump` in `dump.go` reads it back into the program reglex built.

A change in chroma or in reglex shows as a `diff -r` of two dumps. All 320 lexers take 8 s and 31 MB; `.gitignore` keeps a directory `dump/` out of git.

```
reglex listing 1
lexer `INI`

state `root`
  rule groups 1 regs 3 `\G(?m)(?:\s+)`
     0  save r2
     1  at rule-start
     2  cut 3, 6
     3  char `[\s]`
     4  split 3, 5 memo
     5  match
     6  group 0 from r2
     7  match
    emit token Text

set `[\s]` U+0009-U+000D ' ' U+0085 U+00A0 U+1680 U+2000-U+200A U+2028-U+2029 U+202F U+205F U+3000
```

## Lines

The file is UTF-8, one item per line. The first word of a line says what it is, and indentation means nothing. Blank lines are skipped. Words are split by spaces, tabs, commas and parentheses.

The first line is `reglex listing 1`. A reader refuses any other, since the number is the format's version.

The head follows: `lexer NAME`, then `delegate NAME` when the lexer gives its `Other` text to another lexer, then `ensure-nl` when a lexer adds a newline to a text that lacks one.

Each state follows in name order: `state NAME`, then its rules in the order chroma tries them. Includes are already in place, so a rule that two states share is written under each.

A rule starts with `rule groups G regs R PATTERN`. G counts the groups, group 0 the whole match among them. R counts the registers. Registers 2n and 2n+1 hold the start and end of group n, and the registers after the groups belong to `save`. A group that neither a backreference nor the emit reads keeps its number, but no instruction sets it. PATTERN is the regex as regexp2 compiles it, with chroma's flags and its `\G` in front. A runtime does not need it. Then come the instructions, numbered from 0, then the moves and the emit.

The sets close the file, in name order: `set NAME ITEM...`.

## Strings and characters

A string is in backquotes, eg `` `root` ``, unless it contains a backquote, a control character other than tab, or U+FEFF. Such a string is a JSON string, eg `"a\nb"`. Names of lexers, states and sets and the patterns are strings.

A character is `'c'` when it is printable ASCII other than `'` and `\`, else `U+` and four to six capital hex digits, eg `U+000A`. A character carries no escapes.

## Instructions

Each line has the instruction's number, its name, its operands and its flags, eg `4  split 3, 5 memo`. The flags come last: `back`, `fold`, `not` and `memo`. [instructions.md](instructions.md) says what each instruction does.

## Moves

- `push NAME`: push state NAME
- `push`: push the state the rule is in again
- `pop N`: drop N states, as many as there are
- `pop N check`: the same from chroma's `pop` element, which fails with a panic on an empty stack, eg `pop 0 check` checks only

## Emit

`emit E` gives the groups their tokens. Without an emit the match gives none. E is one of:

- `token TYPE`: the text is one token of chroma's type TYPE, eg `Keyword`
- `using NAME`: the text goes to lexer NAME, with `remap (FROM TO, ...)` when token types change on the way back
- `usingself NAME`: the text goes to this lexer, starting in state NAME
- `bygroups (E, ...)`: the Nth emitter takes group N
- `usingbygroup L C (E, ...)`: as bygroups, but group C goes to the lexer that group L names, when there is one

## Sets

A set line lists characters and ranges, eg `'0'-'9'`, in rising order. Its name is regexp2's for the class, eg `` `[\s]` ``, which says where it came from. A reader takes the name as a key only. A set holds exactly the characters listed, which reglex finds by asking regexp2 about every character, so a runtime needs no Unicode tables.
