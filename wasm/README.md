# reglex-wasm

The lexers of [chroma](https://github.com/alecthomas/chroma) for 320 languages, as WebAssembly. They give the same tokens as chroma, in a browser or in Node from 20.16, with no dependencies.

The package is not on npm. Take `reglex-VERSION-wasm-npm.tgz` from [a release](https://github.com/unixfile/reglex/releases), from v0.3.0 on:

```sh
npm install ./reglex-VERSION-wasm-npm.tgz
```

Each language is a module of its own, which loads when a text first needs it:

```js
import { find, NAMES } from "reglex-wasm";

const text = '{"a": 1}';
const spans = await find("json").spans(text);
for (let i = 0; i < spans.length; i += 3)
	console.log(NAMES[spans[i]], JSON.stringify(text.slice(spans[i + 1], spans[i + 2])));
```

- `find(name)` gives the lexer of a language by its name or an alias, or null
- `spans(text)` gives a promise of an `Int32Array` with three numbers for each token: its type, and where it starts and ends in `text`
- `load()` loads a lexer ahead of its first text
- `languages()` gives the names of the languages
- `CLASSES` has the CSS class of each type, so style sheets made for chroma or Pygments fit

A lexer that calls others, eg HTML for its scripts or Markdown for its code blocks, loads those that the text needs.

The package [reglex](https://www.npmjs.com/package/reglex) has the same lexers as JavaScript. It is a quarter of the size, needs no `await`, and colours the code blocks of a page with one script. Take this one where speed counts more.

## Bundlers

- webpack and Vite take the `.wasm` files along by themselves. All 320 land in the output, and a page still loads only those it needs
- Vite's development server needs `optimizeDeps: { exclude: ["reglex-wasm"] }` in its config
- esbuild and Rollup leave the files out: copy `node_modules/reglex-wasm/*.wasm` beside the bundle

Without a bundler, keep the `.wasm` files beside `reglex.js`. A page whose security policy limits scripts has to allow `'wasm-unsafe-eval'`.

## More

Three languages of chroma are missing: Haxe, HTTP and Raku.

The package's version is that of reglex. `LICENSE.reglex` holds the licenses of reglex, chroma and Pygments.
