# Departures

This page lists where reglex departs from chroma: the languages it lacks, the tokens it gives in another form, the bounds it sets and the rules it writes in another way.

## Languages

reglex translates chroma's XML files and nothing else. chroma v3.1.1 writes four lexers in Go:

| Language | Names | In reglex |
|---|---|---|
| Haxe | `haxe`, `hx`, `hxsl` | missing |
| HTTP | `http` | missing |
| Raku | `raku`, `perl6`, `pl6` | missing |
| Plan 9 rc | `plan9rc`, `rc` | from chroma's XML file, which chroma itself does not use |

Without help, a missing language has no lexer, and a block of it in eg Markdown gets the tokens of a block in an unknown language, where chroma would lex it. How a program supplies the lexer depends on the output:

- Go: `SetRegistry` with chroma's registry, and chroma's own lexer does it, [go.md](go.md#chromas-lexers-for-the-rest)
- C: `rx_run.resolve` and `rx_run.hostlex`, with a lexer from the program, [c.md](c.md)
- JavaScript: `setResolver`, with a lexer from the page, [js.md](js.md)

The checks compare the C and JavaScript versions with chroma's own lexers supplied in this way.

The two lexers of Plan 9 rc differ. On chroma's sample of 1,179 characters they give 42 another type, eg the `2` in a redirection. reglex gives the tokens of the XML file.

## Tokens

reglex leaves out empty tokens, and gives some runs of one-character tokens of one type as one token, as [speed.md](speed.md#runs-of-one-character) describes. The text and the type of each character are chroma's.

chroma's `lexers.Get` finds a lexer by name or alias and then tries the name as a file name. The C and JavaScript versions keep the two apart: `rx_find_lexer` and `find` take a name or an alias, `rx_match_filename` and `matchFilename` a file name. None of the lexers guesses a language from the text, as `lexers.Analyse` does: `AnalyseText` of a generated Go lexer gives 0, unless `SetAnalyser` gave it a function. A file name of a missing language gives no lexer, or that of another language with the same pattern.

A lexer of chroma's without a registry panics when it calls another. A generated Go lexer without one looks among the lexers the program imports. If the one called is not there, its text comes out plain: as `Text`, or as `LiteralString` for a raw string of Go. With a registry set, a call that finds nothing panics as in chroma.

## Bounds

chroma gives a match 2 s and then panics. reglex counts steps instead, so that a text gives the same tokens on every machine: 5,000,000 for a match, and 64 more for each byte of the text, or for each character in C and JavaScript. A match that runs out of steps fails, and the lexer goes on with the next rule, without an error.

So reglex can differ from chroma on a match that takes that many steps and that chroma finishes in 2 s. A long literal is not such a match: of the raw strings and heredocs tried in seven languages, those of C++ take the most, some seven steps a byte. `TestLongLiterals` compares two of 4 MB with chroma.

Two more bounds have no like in chroma:

- A text holds less than 1 GiB in Go, and at most 2^30 characters in C. A larger one gives an error
- In C and JavaScript, calls to a lexer go at most 1,024 deep inside each other, and a text that needs more gives an error. [c.md](c.md#bounds) says why

## Rules

reglex writes five of chroma's rules differently: three so that they finish on text chroma gives up on, and two, YAML's and CSS', so that they are faster. Each matches what chroma's rule matches, with the groups its emitter uses, wherever chroma's rule finishes. `departures.go` holds them, keyed by chroma's pattern, and reglex puts its own pattern in place of chroma's as it reads the XML file.

Each of the first three of chroma's rules repeats a group that can match the same text in many ways, inside another repeat. A text that almost matches then makes regexp2 try every way before it fails, and the ways grow exponentially with the text.

### Devicetree

States statement and node. A name followed by `=` or `;`, past commas, other names, blanks and comments, is an attribute.

```
chroma  [a-zA-Z_][\w-]*(?=(?:\s*,\s*[a-zA-Z_][\w-]*|(?:\s*(?:/[*][^*/]*?[*]/\s*)*))*\s*[=;])
reglex  [a-zA-Z_][\w-]*(?=(?>(?:\s|/[*][^*/]*[*]/|,\s*[a-zA-Z_][\w-]*)*)[=;])
```

The second branch of chroma's star can match nothing, and its blanks can go to either `\s*`. reglex takes one blank, one comment or one comma and name at a time. Each starts with a different character and ends in one place, so the group is atomic and nothing is tried twice.

### Caddyfile and Caddyfile Directives

States directive and subdirective, a heredoc from `<<MARKER` to the marker.

```
chroma  (<<([a-zA-Z0-9_-]+))(\n(.*|\n)*)(\s*)(\2)
reglex  (<<([a-zA-Z0-9_-]+))(\n(?:(?:.*\n)*?(?>.*)|[\s\S]*))()(\s*)(\2)
```

chroma's star repeats `.*`, which can match nothing, so a line can be cut into rounds in any number of ways. Tried in chroma's order, the body ends at the first line end that blanks and the marker follow, or else at the last place in a line that they follow. reglex writes those two cases out. chroma's group 4 is always empty at the end of a match, so reglex keeps an empty group in its place.

### Luau

States base, expression and closing_parenthesis_base. A dotted name followed by `(`, `{` or a quote, past blanks and comments, is a call.

```
chroma  [a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)*(?=(?:(?:--\[(=*)\[[\w\W]*?\]\1\])|(?:--.*$)|\s+)*[({"\'])
reglex  [a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)*(?=(?:--\[\[[\w\W]*?\]\]|--\[=\[[\w\W]*?\]=\]|--\[==\[[\w\W]*?\]==\]|--\[===\[[\w\W]*?\]===\]|--\[(====+)\[[\w\W]*?\]\1\]|--.*$|\s)*[({"\'])
```

chroma's star repeats `\s+`, so a run of blanks can be cut in any number of ways. reglex takes one blank a round. The body of a long comment may also end at any later close of its level, eg `]]`, so in chroma a run of long comments that no `(` follows takes exponential time: 25 take over 5 s.

reglex writes out the levels from `[[` to `[===[`. Their bodies then read no group, so the VM's memory of failed splits, described in [design.md](design.md), tries each body once at each position. On 2026-12-18, on a Core i7-10510U, 8,000 comments of level 0 took 12 ms, and 8,000 rounds of levels 0, 1 and 3 took 54 ms. A level of four `=` or more still reads its group, so its body is tried once for each comment that opens it. 1,000 such comments run out of steps in about 30 ms, and the rule fails there.

### YAML

States root and value, a block scalar after `|` or `>`.

```
chroma  ([>|](?:[+-])?)(\n(^ {1,})(?:(?:.*\n*(?:^\3 *).*)+|.*))
reglex  ([>|](?:[+-])?)(\n(^ {1,})(?>.*)(?:\n+\3(?>.*))*)
```

The scalar goes on over each line that starts with the first line's blanks, past empty lines. `.*` takes the rest of a line, and only a line end leads to the next `^`, so nothing is worth trying twice. The backreference keeps the rule out of the automaton.

### CSS

State content, a look ahead that finds out whether a selector starts here: one does where a `{` comes before any `;` or `}` outside a string.

```
chroma  (?!--)(?=(?>[^;{}"']+|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')*\{)
reglex  (?=-?(?:\{|(?:[^-;{}"']|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')(?:[^;{}"']|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')*\{))
```

An automaton follows neither a look that must fail on two characters nor an atomic group. The pieces of the star start with different characters, so a text splits into them in one way and the group need not be atomic. Two leading dashes are ruled out by what may follow the first one. The automaton then reads the look and the properties' names in one pass.

### Checks

`TestDepartures` compares each departure, run as its lexer runs it, with chroma's rule in regexp2 at every position of the 720 samples, of the lexer's generated texts and of 3,000 short texts made from the rule's own parts, eg `/*`, `,` and `=` for Devicetree. On 2026-12-18 none differed, at about 2.7 million positions. `TestDepartureTime` gives each departure a text of 2,000 parts that takes chroma's rule exponential time, and runs the rule as the lexer runs it: by the instructions, or with the tag `gen` by the generated Go. Each finishes it in under 100 ms.

With the departures, reglex finishes all 18 texts that chroma gives up on.
