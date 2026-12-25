# Themes

chroma v3.1.1 has 80 themes, eg `github`, `monokai` and `dracula`, which [chroma/styles](../chroma/styles) lists. reglex writes each as a style sheet. Every command takes them, beside lexers or alone:

```sh
reglex js OUT styles/dracula
```

This writes `OUT/dracula.css`, and `OUT/LICENSE.reglex` with the licenses to pass on. The prefix `styles/` tells a theme from a lexer, since some names, eg `abap`, are both. An XML file of your own in chroma's form works too, eg `mine.xml`. A Go program needs no style sheet for chroma's formatters, which take the themes as they are.

## What a style sheet holds

A style sheet has the same colours in two forms, both by chroma's class names, eg `kt` for `KeywordType`:

- `.chroma .kt` for a page whose code is in elements with those classes, as chroma's HTML has. The text is chroma's own
- `::highlight(kt)` for a page that uses the browser's custom highlights under those names, as in [js.md](js.md)

Both need the class `chroma` on the element around the code. It gives the background and the colour of plain text.

A browser takes only colours, backgrounds and lines such as underlines from a highlight. So bold and italic are in the first form alone.

A page that follows the reader's choice of light or dark links two style sheets:

```html
<link rel="stylesheet" href="out/github.css" media="(prefers-color-scheme: light)">
<link rel="stylesheet" href="out/github-dark.css" media="(prefers-color-scheme: dark)">
```

`TestThemes` writes every theme and compares the colour of each highlight with chroma's.
