# reglex-compact

chroma's lexers, many times faster, in a smaller program. The package has the functions of [chroma](https://github.com/alecthomas/chroma)'s package `lexers`, so in a program that uses chroma you change one import:

```go
import "github.com/unixfile/reglex-compact"
```

```go
lexer := lexers.Get("go")
tokens, err := lexer.Tokenise(text)
```

The package is called `lexers`, as chroma's is. Styles and formatters stay chroma's, and the tokens are those of chroma CHROMA.

## Speed and size

| | Times faster than chroma | Program with every language |
|---|---|---|
| chroma | 1 | 7.9 MB |
| reglex-compact | 23 | 6.5 MB |
| [reglex-go](https://github.com/unixfile/reglex-go) | 44 | 356 MB |

The speed is the median of 25 languages, on about 1 MB of real files for each. A program with reglex-compact builds as fast as one with chroma. The rules are packed in one file, and a lexer is made the first time that a text needs it.

reglex-go has each rule as Go code. It is the faster one for a program that needs only a few languages. Each language adds a few MB.

## Positions instead of strings

Most lexers have the type `*rt.Lexer` from [reglex](https://github.com/unixfile/reglex). `SpansAppend` gives the start and end of each token in a list that you can reuse. It is 38 times faster than chroma's call:

```go
import "github.com/unixfile/reglex/rt"

if l, ok := lexers.Get("json").(*rt.Lexer); ok {
	src, spans, err = l.SpansAppend(spans[:0], text)
}
```

## Versions of chroma

- The lexers are made from those of chroma CHROMA, and their tokens are compared with that version's
- The module needs chroma CHROMA or a later v3. With a later v3, the lexers are still those of CHROMA
- Raku and Plan 9 rc run as chroma's own Go code, at chroma's speed

Two things differ from chroma's tokens: empty tokens are left out, and some runs of single-character tokens of the same type are merged into one token.

## Changes

[reglex](https://github.com/unixfile/reglex) writes every file here, and [checks every lexer against chroma](https://github.com/unixfile/reglex/blob/master/doc/checks.md). Send changes there.
