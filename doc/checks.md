# Checks against chroma v3.1.1, 2026-12-18

chroma v3.1.1 and regexp2 v2.10.1. All 320 XML files translate, 11,523 rules into 676,319 instructions, and no output differs from chroma.

| Check | Comparisons | Differ | Left out |
|---|---|---|---|
| each language on its own samples | 720 | 0 | 0 |
| each language on every language's samples, 250 MB | 233,280 | 0 | 24 |
| each language on texts generated from its own rules | 48,000 | 0 | 0 |
| each rule at each position of a text, with its groups | 8,580,157 | 0 | 0 |

73 languages have no sample in chroma, so for them the last three checks are the evidence. With `split` trying its second branch first, 532 of the 720 samples and 3,334 rules differ, so the checks do see an error.

Run one at a time on the performance cores of a Core Ultra 5 125H, the 720 samples take 0.42 s in the instructions and 0.89 s in chroma.

v3 adds four things to the XML files, and reglex follows each:

- A word list, eg `words="if else for"`, which chroma matches with a trie: the longest word whose prefix and suffix hold. reglex writes it as the pattern chroma would. Where case is ignored, chroma compares lower case by Go's `unicode.ToLower`, which differs from regexp2's rule for some characters, eg `İ`, so each character becomes the class of all characters with that lower case.
- An import, which takes another lexer's states, eg Blade's from PHP.
- A delegate, eg HTML for ERB, which lexes the text the lexer gives as `Other`.
- A remap of token types in a call to another lexer.

v3's loop ends on every text. A match of nothing that leaves the state as it was gives one character as an error, and so do 1,000 rounds at one position. A pop of more states than the stack holds empties it. reglex does the same.

A lexer that chroma writes in Go, eg Haxe, HTTP or Raku, is not translated. A call to one goes to chroma. Plan 9 rc has both: its XML file is translated and compared, but chroma's registry gives its Go lexer.

## Left out

A text is left out when a match runs past 5,000,000 steps here and chroma gives up on it too, after its 2 s per match. Then neither has an answer, and chroma's depends on the machine. Where chroma answers, reglex runs again without a bound and is compared.

33 texts run past the bound, all foreign to the language. Asked one at a time, chroma answered on 15, eg INI on a line of 4,000 spaces, and reglex gave the same tokens on all 15. It gave up on 18, from one rule each in three languages. Each rule repeats a group that can match in many ways inside another repeat:

- Devicetree, states statement and node, 11 texts: `[a-zA-Z_][\w-]*(?=(?:\s*,\s*[a-zA-Z_][\w-]*|(?:\s*(?:/[*][^*/]*?[*]/\s*)*))*\s*[=;])`
- Luau, states base, expression and closing_parenthesis_base, 5 texts: `[a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)*(?=(?:(?:--\[(=*)\[[\w\W]*?\]\1\])|(?:--.*$)|\s+)*[({"\'])`
- Caddyfile and Caddyfile Directives, states directive and subdirective, 2 texts: `(<<([a-zA-Z0-9_-]+))(\n(.*|\n)*)(\s*)(\2)`

In the full run, 8 jobs at a time on an i7-10510U, chroma gave up on 24: two more from Devicetree, one more from Luau, and three that take it over 2 s only under load, from V's and V shell's `(?<=module\s+\w[^\n]*\s+)(//[^\n]+\n)+(?=\n)` and JSONata's `'(\\|\\'|[^'])*'`.

## The generated Go

The same four checks run on the generated lexers with the tag `gen`, on 2026-12-18. No output differs from chroma.

| Check | Comparisons | Differ | Left out |
|---|---|---|---|
| each language on its own samples | 720 | 0 | 0 |
| each language on every language's samples, 250 MB | 233,280 | 0 | 18 |
| each language on texts generated from its own rules | 48,000 | 0 | 0 |
| each rule at each position of a text, with its groups | 8,580,157 | 0 | 0 |

The 18 left out are the texts chroma gives up on when asked one at a time, listed above. Run one at a time on the performance cores of a Core Ultra 5 125H, the 720 samples take 0.33 s in the generated lexers, 0.42 s in the instructions and 0.89 s in chroma. Half the generated lexers' time goes to the 54 rules written as instructions.
