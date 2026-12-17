# reglex

reglex builds lexers from chroma's deterministically. It reads one of chroma's XML lexer files, turns every regex in it into a list of simple instructions, and runs that list in a small loop. Writing Go from the same list is not built yet.

The form is Ken Thompson's, "Regular Expression Search Algorithm", 1968, in the spelling of Rob Pike's and Russ Cox's virtual machine. Four instructions are his: `char`, `split`, `jmp` and `match`. Seven more cover what chroma's regexes add:

- `save` notes the position in a register, and `group` makes a group from a register to here
- `look` runs a list without moving, for lookahead and lookbehind
- `cut` runs a list and drops its untried branches, for atomic groups
- `same` matches the text of an earlier group again
- `at` checks a place, eg the start of a line or the edge of a word
- `moved` ends a loop whose last round matched nothing

Around the rules stand `emit`, `call`, `push` and `pop`: give a group its token type, hand it to a lexer, and change the state.

## Run

```
go run . < json.xml
go test -count=1 -v -timeout 600s .
go test -run '^$' -bench Samples .
```

The first prints a lexer's instructions. The second compares with chroma and takes about three minutes. The XML files are in the module cache, under `github.com/alecthomas/chroma/v2@v2.27.0/lexers/embedded`.

## Result, 2026-12-17

chroma v2.27.0 and regexp2 v2.2.1. All 279 XML files translate, 9,737 rules into 676,689 instructions, and no output differs from chroma.

| Check | Comparisons | Differ | Left out |
|---|---|---|---|
| each language on its own samples | 325 | 0 | 0 |
| each language on every language's samples, 177 MB | 95,976 | 0 | 463 |
| each language on texts generated from its own rules | 41,850 | 0 | 270 |
| each rule at each position of a text, with its groups | 5,695,187 | 0 | 0 |

121 languages have no sample in chroma, so for them the last three checks are the evidence. With `split` trying its second branch first, 214 of the 325 samples and 2,615 rules differ, so the checks do see an error.

Run one at a time, the 325 samples take 0.65 s here and 1.80 s in chroma.

A lexer that chroma writes in Go, eg Markdown, is not translated. A call to one goes to chroma.

## Left out

Three kinds of input have no output to compare. Each language below is one to leave out of "identical" for those inputs.

Slow: a match over 5,000,000 steps, where chroma gives up after 250 ms and its answer depends on the machine. 21 texts, all foreign to the language, and all from one rule each in two languages, which repeats a group that can match nothing inside another repeat:

- Devicetree, states statement and node: `[a-zA-Z_][\w-]*(?=(?:\s*,\s*[a-zA-Z_][\w-]*|(?:\s*(?:/[*][^*/]*?[*]/\s*)*))*\s*[=;])`
- Luau, states base, expression and closing_parenthesis_base: `[a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)*(?=(?:(?:--\[(?<level>=*)\[[\w\W]*?\](?=level)\])|(?:--.*$)|\s+)*[({"\'])`

Endless: a rule matches nothing and leads back to itself, so chroma never ends. 658 texts, from five rules in four languages. chroma was asked up to three times for each rule and hung each time:

- Jungle, state var, the empty rule, and state instruction, `(?=\S)`
- JSONata, state root, `[a-zA-Z0-9_]*`
- Standard ML, state main, `(?=\b(exception)\b(?!\'))`
- SquidConf, state root, the rule for an IP address

chroma v3.1.1 ends on all of them. Its loop moves on one character when a match takes nothing and leaves the state as it was. v2.27.0, which hueview pins, has no such check: on the shortest text found for each rule, cut down from a test text, it gave a million tokens or ran past 5 s. `TestDumpEndless` writes those texts to the directory `HUEVIEW_ENDLESS` names.

Panic: 54 texts make chroma panic, eg by popping an empty stack, and the loop here stops on them too.

Not a difference but slow: fish on a 155 KB file takes 10 s in chroma and 8 s here, since some rules read far ahead from every position.
