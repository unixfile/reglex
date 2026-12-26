# The page

`site/` is the source of reglex's page: a demo of every language, the archives to download, the themes and how to get started. `release.sh site` writes it into `release/site/`, a directory of files for any plain file server. [release.md](release.md) describes the files beside it.

It has no framework, cookie or tracker, and asks no other host for anything. The demo runs the JavaScript lexers. A lexer is fetched when a text needs it, also one that a code block in Markdown names.

## Serving it

Cloudflare Pages takes 25 MiB a file and 20,000 files on its free plan, and 1,000 files when they are dragged onto its dashboard, as [its docs](https://developers.cloudflare.com/pages/platform/limits/) said on 2026-12-26. The build fails over 25 MiB or 1,000 files. The page has 986 files, two archives for each language among them, so the examples come as one module, and so do the themes. More than some 330 languages need another way.

Every link inside the page is relative, so it works in a subdirectory too.

## Working on it

The archives of the languages take most of the build, half an hour of CPU time. So write the page once, and take them from there after a change to the look:

```sh
go build
go run ./site ./reglex out/first
go run ./site --from=out/first ./reglex out/second
python3 -m http.server --bind 127.0.0.1 --directory out/second
```

`go run ./site -h` has the options. Without `--archives` the page leaves out the archives of all lexers and of the command.

The look follows dirview's documents: one column, no accent colour, STIX Two Text for prose, and Iosevka for code, controls and lists of names.

`columns` at the top turns column view on and off, as in dirview. The text then flows down columns one window high, and the page scrolls sideways, whole columns at a time. The wheel, the arrow keys, Space, PageUp, PageDown, Home and End move it. The type scales with half the window, so two columns fit where the page fits one. A window under 1028 px keeps one column and has no button. The browser keeps the choice in its local storage, not in a cookie. In `index.html` a `keep` holds what must not break across columns, eg a heading and its text, since Firefox ignores `break-after`.

`index.html` is a template that `build.go` fills. The languages, their names and the version come from the command that it runs, so they are those of the commit. The speeds come from the first paragraph of [bench.md](bench.md).

- `examples/` has a text for each language, by the name of its files, eg `c_.txt` for C#. They were written for the page. `TestExamples` lexes each and compares the tokens with chroma's. It fails on an error token and on fewer than three types of token, apart from the exceptions it lists with their reason.
- `snippets/` has the programs under "Get started" and their commands. `TestExamplesRun` takes them from the built page and runs them.
- `fonts.sums` names the fonts, where they come from and their hashes. The build fetches them once into `site/fonts/`, which git ignores. Both are under the Open Font License, whose text the page carries.

## Checks

```sh
go test ./site
```

This builds a page and checks its links, its examples, its figures and its themes. With Firefox installed it also tries column view, and chooses each of the 320 languages in a headless browser and checks that its example is there, coloured and without an error. It skips that without Firefox, as in the container of `ci/Dockerfile`. `REGLEX_PAGE=DIR` checks a page that is there already.

The same script ran by hand in headless Brave, which is Chromium, on 2026-12-26: every language was coloured and column view worked. Chromium stops a page's address from changing after 200 changes in 30 seconds, so the script's checks of the address fail there from the 201st language on. Safari was not tried. Chromium and Safari have had the custom highlights that colour the code since versions 105 and 17.2. A browser without them gets an element for each token.
