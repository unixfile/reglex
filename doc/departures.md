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
reglex  [a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)*(?=(?:(?:--\[(=*)\[[\w\W]*?\]\1\])|(?:--.*$)|\s)*[({"\'])
```

chroma's star repeats `\s+`, so a run of blanks can be cut in any number of ways. reglex takes one blank a round. That finishes the texts chroma gave up on, but it is not linear. The body of a long comment may end at any later `]]`, so a run of long comments that no `(` follows still takes exponential time: 25 take over 5 s.

## Checks

`TestDepartures` compares each departure with chroma's rule in regexp2 at every position of the 720 samples, of the lexer's generated texts and of 3,000 short texts made from the rule's own parts, eg `/*`, `,` and `=` for Devicetree. On 2026-12-18 none differed, at about 2.7 million positions. `TestDepartureTime` gives Devicetree and Caddyfile a text of 2,000 parts that takes chroma's rule exponential time. Each finishes it in under 100 ms.

With the departures, reglex finishes all 18 texts that chroma gives up on.
