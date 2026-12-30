# Lexers as JavaScript

The lexers are JavaScript modules, for a browser, Node or another engine. The npm package has every language:

```sh
npm install reglex
```

```js
import json from "reglex/json";
import { NAMES } from "reglex";

for (const [type, value] of json.tokens('{"a": 1}'))
	console.log(NAMES[type], JSON.stringify(value));
```

[npm/README.md](../npm/README.md) has more on the package. [The downloads](https://reglex.frans.sh/downloads.html) have the same modules without npm, one language at a time or all.

## Writing them yourself

The command writes the modules too, eg only those you need, or some from rules of your own:

```sh
reglex js --all OUT
reglex js OUT typescript css
```

It writes each lexer as `OUT/NAME.js`, where `NAME` is made a plain name, eg `c_.js` for `c#`. Beside them it writes the runtime, `reglex.js`, the token types and Unicode tables it reads, `tables.js`, `page.js`, [the script for a page](#a-page-with-code-blocks), and `all.js`, which imports every lexer written and exports `find`, `matchFilename`, `setResolver`, `NAMES`, `CLASSES` and `VERSION`, the version of reglex that wrote them. `LICENSE.reglex` holds the licenses of reglex, chroma and Pygments: pass it on with the code.

The lexers that one calls by a fixed name are written with it, as for [the C version](c.md).

The files are ES modules and import each other by relative paths, so they need no build step. They hold no code made from the rules: a lexer is a string of numbers that the runtime reads at its first use. So they run where a page's security policy forbids `eval`.

## A page with code blocks

This writes some lexers and a theme:

```sh
reglex js out python html css markdown styles/github
```

With `out` on the server, two lines colour the code blocks of a page:

```html
<link rel="stylesheet" href="out/github.css">
<script type="module" src="out/page.js"></script>

<pre><code class="language-python">print("hello")</code></pre>
```

The script colours each `code` in a `pre` where the class of either is `language-NAME` or `lang-NAME`, the form that Markdown programs write. `NAME` is a name or an alias that chroma has for the language, in any case. The script loads only the lexers that the page needs. Those are also the languages that a text names itself, eg in the code blocks of Markdown. With `--all` in place of the names, the server has every language and a page still loads only its own.

A block stays as it is where it has no such class, where the language is not among the lexers written, and where it holds elements already. The text of a block does not change. Each token becomes a `span` with chroma's class, and the `pre` gets the class `chroma`, which the themes use.

For blocks that come later, `highlight(root)` colours those in an element, or in the whole page without one:

```js
import { highlight } from "./out/page.js";

await highlight(document.querySelector("article"));
```

## Calling

This colours an element's text through the browser's custom highlights, which leave the page's elements as they are:

```js
import html from "reglex/html";
import { CLASSES } from "reglex";

const node = document.querySelector("code").firstChild;
const spans = html.spans(node.data);
for (let i = 0; i < spans.length; i += 3) {
	const name = CLASSES[spans[i]];
	if (!name) continue;
	if (!CSS.highlights.has(name)) CSS.highlights.set(name, new Highlight());
	const range = new Range();
	range.setStart(node, spans[i + 1]);
	range.setEnd(node, spans[i + 2]);
	CSS.highlights.get(name).add(range);
}
```

In files that the command wrote to `out`, or in a download, `reglex/html` is `./out/html.js` and `reglex` is `./out/reglex.js`.

A module's default export is its lexer. It has two methods:

- `spans(text)` gives an `Int32Array` with three numbers for each token: its type, and where it starts and ends in `text`. The positions count UTF-16 units, as those of a JavaScript string and of `Range` do. A text may have any line ends. A newline that a lexer adds to a text without one is left out.
- `tokens(text)` gives chroma's tokens, each a pair of type and value. The line ends are `\n`, and a newline that the lexer adds is there.

A type is chroma's `TokenType` number. `NAMES` gives its name, eg `KeywordType`, and `CLASSES` the CSS class that chroma's HTML gives it, eg `kt`, so that style sheets made for chroma fit. [themes.md](themes.md) has chroma's own themes for custom highlights.

`find(name)` gives the lexer of a name or an alias among the modules loaded, or null.

`matchFilename("src/main.go")` gives the lexer for a file by its name, or null. It follows chroma's `lexers.Match`, as in [the C version](c.md). It too looks among the modules loaded, so import `all.js` for the answer over every language.

## A page to try them

`demo/index.html` colours code as you type or paste it, in any of the languages, and shows how long the lexer took. It needs no server of its own, only one that serves files:

```sh
demo/build.sh
python3 -m http.server --bind 127.0.0.1 --directory demo
```

## Lexers that call others

A module imports the lexers it calls by a fixed name, eg HTML those of CSS and JavaScript, so one import brings them all. A name that comes from the text, eg of a code block in Markdown, is looked up among the modules loaded. Import those that such texts need, or the block is lexed as chroma lexes one of an unknown language.

Three languages of chroma are missing: Haxe, HTTP and Raku, which chroma writes in Go. A block of one in Markdown is lexed as one of an unknown language, unless `setResolver` supplies a lexer. [departures.md](departures.md) lists every difference from chroma.

`setResolver(f)` sets a function to use in place of `find`: it gets a name and gives a lexer, null, or a function of a text that gives pairs of type and value.

Where chroma panics, eg on a call by a fixed name to a lexer that does not exist, the methods throw an `Error`. They throw one too where calls go more than 1,024 deep, as in [the C version](c.md).

## The runtime

Each state's automaton becomes an array of 32-bit cells, one for each state of the automaton and class of characters. It notes where the groups of a rule lie, as in [design.md](design.md). A rule that the automaton cannot follow runs from its instructions. No rule is written as JavaScript code: the instructions run in a loop, as in the virtual machine that reglex's own tests use.

## Checks

With the tag `node`, every check of [checks.md](checks.md) compares the JavaScript version with chroma. Node runs the modules in `jslexers/`, or in the directory `REGLEX_JS` names:

```sh
go build && ./reglex js --all jslexers
go test -tags node -count=1 -v -timeout 7200s .
```

`TestJSSpans`, also under that tag, checks the positions of `spans` against `tokens` on chroma's samples, with each kind of line end.
