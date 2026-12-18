# Departures

reglex writes three of chroma's rules differently, so that they finish on text chroma gives up on. Each matches what chroma's rule matches, with the groups its emitter uses, wherever chroma's rule finishes. `departures.go` holds them, keyed by chroma's pattern, and reglex puts its own pattern in place of chroma's as it reads the XML file.

Each of chroma's rules repeats a group that can match the same text in many ways, inside another repeat. A text that almost matches then makes regexp2 try every way before it fails, and the ways grow exponentially with the text.

## Devicetree

States statement and node. A name followed by `=` or `;`, past commas, other names, blanks and comments, is an attribute.

```
chroma  [a-zA-Z_][\w-]*(?=(?:\s*,\s*[a-zA-Z_][\w-]*|(?:\s*(?:/[*][^*/]*?[*]/\s*)*))*\s*[=;])
reglex  [a-zA-Z_][\w-]*(?=(?>(?:\s|/[*][^*/]*[*]/|,\s*[a-zA-Z_][\w-]*)*)[=;])
```

The second branch of chroma's star can match nothing, and its blanks can go to either `\s*`. reglex takes one blank, one comment or one comma and name at a time. Each starts with a different character and ends in one place, so the group is atomic and nothing is tried twice.

## Caddyfile and Caddyfile Directives

States directive and subdirective, a heredoc from `<<MARKER` to the marker.

```
chroma  (<<([a-zA-Z0-9_-]+))(\n(.*|\n)*)(\s*)(\2)
reglex  (<<([a-zA-Z0-9_-]+))(\n(?:(?:.*\n)*?(?>.*)|[\s\S]*))()(\s*)(\2)
```

chroma's star repeats `.*`, which can match nothing, so a line can be cut into rounds in any number of ways. Tried in chroma's order, the body ends at the first line end that blanks and the marker follow, or else at the last place in a line that they follow. reglex writes those two cases out. chroma's group 4 is always empty at the end of a match, so reglex keeps an empty group in its place.

## Luau

States base, expression and closing_parenthesis_base. A dotted name followed by `(`, `{` or a quote, past blanks and comments, is a call.

```
chroma  [a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)*(?=(?:(?:--\[(=*)\[[\w\W]*?\]\1\])|(?:--.*$)|\s+)*[({"\'])
reglex  [a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)*(?=(?:--\[\[[\w\W]*?\]\]|--\[=\[[\w\W]*?\]=\]|--\[==\[[\w\W]*?\]==\]|--\[===\[[\w\W]*?\]===\]|--\[(====+)\[[\w\W]*?\]\1\]|--.*$|\s)*[({"\'])
```

chroma's star repeats `\s+`, so a run of blanks can be cut in any number of ways. reglex takes one blank a round. The body of a long comment may also end at any later close of its level, eg `]]`, so in chroma a run of long comments that no `(` follows takes exponential time: 25 take over 5 s.

reglex writes out the levels from `[[` to `[===[`. Their bodies then read no group, so the VM's memory of failed splits, described in the README, tries each body once at each position. On 2026-12-18, on a Core i7-10510U, 8,000 comments of level 0 took 12 ms, and 8,000 rounds of levels 0, 1 and 3 took 54 ms. A level of four `=` or more still reads its group, so its body is tried once for each comment that opens it. 1,000 such comments run out of steps in about 30 ms, and the rule fails there.

## Checks

`TestDepartures` compares each departure, run as its lexer runs it, with chroma's rule in regexp2 at every position of the 720 samples, of the lexer's generated texts and of 3,000 short texts made from the rule's own parts, eg `/*`, `,` and `=` for Devicetree. On 2026-12-18 none differed, at about 2.7 million positions. `TestDepartureTime` gives each departure a text of 2,000 parts that takes chroma's rule exponential time, and runs the rule as the lexer runs it: by the instructions, or with the tag `gen` by the generated Go. Each finishes it in under 100 ms.

With the departures, reglex finishes all 18 texts that chroma gives up on.
