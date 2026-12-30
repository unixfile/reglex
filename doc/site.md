# The page

`site/` is the source of [reglex.frans.sh](https://reglex.frans.sh/), reglex's page: a demo of every language and theme, and how to get started. A second page, `downloads.html`, has the archives of everything and a list of the languages, each with its own, and a search. `release.sh site` writes it into `release/site/`, a directory of files for any plain file server. [release.md](release.md) describes the files beside it.

It has no framework, cookie or tracker, and asks no other host for anything. The demo runs the JavaScript lexers. A lexer is fetched when a text needs it, also one that a code block in Markdown names.

## Deploying it

`deploy.sh` builds the page, runs its tests and uploads it to Cloudflare Pages:

```sh
./deploy.sh --dry-run
./deploy.sh
```

The page offers one release: the command, the lexers, the archives and the speeds are those of the latest tag, or of `--release=VERSION`. `release.sh` has to have built that version into `release/`. The look, the text and the examples are those of the commit that is deployed, and the footer names both. So a change to the look goes out without a new release and without packing the archives again.

The script refuses uncommitted changes and a commit that origin lacks. It takes the token from `CLOUDFLARE_API_TOKEN` in its environment and gives it to the upload alone. Wrangler, Cloudflare's command, does the upload through `npx`, at a version that the script names. It sends only the files that Cloudflare does not have yet.

## Serving it

Any plain file server will do. Cloudflare Pages takes 25 MiB a file and 20,000 files on its free plan, as [its docs](https://developers.cloudflare.com/pages/platform/limits/) said on 2026-12-26, and the build fails over either. The page has 989 files, two archives for each language among them. The examples come as one module, and so do the themes.

Every link inside the page is relative, so it works in a subdirectory too. Only `404.html`, which Cloudflare Pages shows for a path that is not there, expects the root of a site.

The site answers at an address of Cloudflare's as well, so each page names the one at reglex.frans.sh as canonical, for search engines. Change it in both templates when the site moves.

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

`index.html` and `downloads.html` are templates that `build.go` fills, and `parts.html` has what they share. The languages, their names and the version come from the command that it runs, so they are those of the commit. The page gives two speeds, those of Go and C, which come from the first paragraph of [bench.md](bench.md).

- `examples/` has a text for each language, by the name of its files, eg `c_.txt` for C#. They were written for the page. `TestExamples` lexes each and compares the tokens with chroma's. It fails on an error token and on fewer than three types of token, apart from the exceptions it lists with their reason.
- `snippets/` has the programs under "Get started" and their commands. `TestExamplesRun` takes them from the built page and runs them.
- `fonts.sums` names the fonts, where they come from and their hashes. The build fetches them once into `site/fonts/`, which git ignores. Both are under the Open Font License, whose text the page carries.

## Checks

```sh
go test ./site
```

This builds a page and checks its links, its examples, its figures and its themes. With Firefox installed it also chooses each of the 320 languages in a headless browser and checks that its example is there, coloured and without an error. It skips that without Firefox, as in the container of `ci/Dockerfile`. `REGLEX_PAGE=DIR` checks a page that is there already.

The same script ran by hand in headless Brave, which is Chromium, on 2026-12-26: every language was coloured. Chromium stops a page's address from changing after 200 changes in 30 seconds, so the script's checks of the address fail there from the 201st language on. Safari was not tried. Chromium and Safari have had the custom highlights that colour the code since versions 105 and 17.2. A browser without them gets an element for each token.
