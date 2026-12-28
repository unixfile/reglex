# reglex

The lexers of [chroma](https://github.com/alecthomas/chroma) for 320 languages, as JavaScript modules. They give the same tokens as chroma, in a browser or in Node, with no dependencies and no `eval`.

```sh
npm install reglex
```

Import the languages you need, so a bundler takes no others:

```js
import json from "reglex/json";
import { NAMES } from "reglex";

for (const [type, value] of json.tokens('{"a": 1}'))
	console.log(NAMES[type], JSON.stringify(value));
```

- `spans(text)` gives an `Int32Array` with three numbers for each token: its type, and where it starts and ends in `text`
- `tokens(text)` gives each token as a pair of type and text
- `CLASSES` has the CSS class of each type, so style sheets made for chroma or Pygments fit
- `find(name)` and `matchFilename(name)` give the lexer of a language or a file among the modules imported
- `import "reglex/all"` loads every language

On a page without a bundler, one script colours every `<pre><code class="language-python">` and loads only the lexers that the page needs. Put the package's files on your server, eg in `reglex/`, and a theme from [the downloads](https://reglex.frans.sh/downloads.html), eg `github.css`:

```html
<link rel="stylesheet" href="reglex/github.css">
<script type="module" src="reglex/page.js"></script>
```

A module is named as chroma's XML file, eg `reglex/typescript`. Where that name has an underscore, chroma's aliases work too, eg `reglex/cpp`, `reglex/csharp` and `reglex/nginx`. A language brings those it calls by a fixed name, eg HTML brings CSS and JavaScript. For code blocks in Markdown, import the languages the blocks are in.

[The documentation](https://github.com/unixfile/reglex/blob/master/doc/js.md) has the rest, eg how to colour a page with custom highlights. [reglex.frans.sh](https://reglex.frans.sh) has a demo.

The package's version is that of reglex. `LICENSE.reglex` holds the licenses of reglex, chroma and Pygments.
