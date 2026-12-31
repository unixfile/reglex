# Release

`release.sh` writes the files of a release: the command for people without Go, and every lexer as C, as JavaScript, as WebAssembly and as Python and Ruby packages for people who want no command at all.

```sh
./release.sh
```

It writes them into `release/`, which git ignores:

```
reglex-VERSION-OS-ARCH.tar.gz  the command, for Linux and Windows on amd64 and arm64
reglex-VERSION-c.tar.xz        all 320 lexers as C, with the runtime
reglex-VERSION-js.tar.gz       all 320 lexers as JavaScript, with the runtime
reglex-VERSION-npm.tgz         the JavaScript version again, as an npm package with types
reglex-VERSION-wasm-npm.tgz    the C version again, built as WebAssembly, as the npm package reglex-wasm
reglex-NUMBER-py3-none-*.whl   the C version again, built as Python packages for Linux on amd64 and arm64 and Windows on amd64
reglex-NUMBER-*-linux-gnu.gem  the Python packages for Linux as Ruby gems
site/                          the page that offers all of these, and each lexer alone
SHA256SUMS                     the sums of the files this run wrote
```

`VERSION` is the tag, eg `v0.3.0`, and `NUMBER` the same without its `v`, as Python and Ruby have it.

Name what to build to leave out the rest, eg `./release.sh linux/arm64 js`. `./release.sh -h` has the options. `site` brings the others along. The C archive takes three minutes on eight threads, most of it for `xz`, and the page six. [site.md](site.md) describes the page, and how `deploy.sh` puts it on the web.

No file may pass 25 MiB, the most that [Cloudflare Pages](https://developers.cloudflare.com/pages/platform/limits/) serves, and the script fails on a larger one. The C archive is 260 MB unpacked, 24 MB with gzip and 6.7 MB with xz, so it alone is a `.tar.xz`.

## In a container

[ci/Dockerfile](../ci/Dockerfile) holds the tools, with the Go image pinned by its digest. So this needs podman and a network, and docker takes the same arguments:

```sh
podman build --target release --output release -f ci/Dockerfile .
```

Two builds of one commit give the same `SHA256SUMS`. `--build-arg FORCE=1` passes `--force` on.

`.github/workflows/release.yml` runs this build on GitHub when a version is tagged, or when started by hand, and keeps the files with the run for a week. It makes no GitHub release. Its `SHA256SUMS` should be that of the published files, which are built in the same image. As of 2026-12-29 it has not run, neither there nor under `act`: on 2026-12-26 the socket of podman 4.3.1 on Debian 12 started none of the containers that `act` asked for.

## The archives

The command's tarball holds:

```
reglex/reglex         the command, reglex.exe for Windows
reglex/VERSION        the commit it was built from, as reglex -V prints it
reglex/LICENSE        reglex's license
reglex/licenses/*     those of chroma, Pygments, regexp2 and Go
```

The binary contains code of chroma, regexp2 and Go, and chroma's XML files, many of them converted from Pygments. Their licenses require their notices in copies. `regexp2-attrib` names what regexp2 took from others, eg from .NET.

Writing C, JavaScript or CSS needs neither Go nor chroma, since the command holds chroma's lexers and themes. Go code that reglex writes still needs the `rt` package of this module. In the unpacked directory this writes HTML, the lexers it calls and one theme:

```sh
./reglex c out html styles/github
```

The archives of the lexers unpack to `reglex-c` and `reglex-js`. Each holds what `reglex c --all` or `reglex js --all` writes, with `LICENSE.reglex`, and `VERSION`. [c.md](c.md) and [js.md](js.md) have their use.

The npm package holds what `reglex js --all` writes, with the files of [npm/](../npm): `package.json`, a README and types for TypeScript. `import json from "reglex/json"` takes one language. Its version is the tag without the `v`, and a commit without a tag gets `0.0.0-gCOMMIT`. For a tag, the workflow publishes it on npm. npm lets it do so without a token, since the settings of the package on npmjs.com name this repository and `release.yml` as the [trusted publisher](https://docs.npmjs.com/trusted-publishers). The first version of a package takes a person, and so does a version that the workflow failed to publish. npm then asks for a login and a second factor:

```sh
npm publish --access=public ./release/reglex-VERSION-npm.tgz
```

The Python packages come from [python/wheel.py](../python/wheel.py), which compiles what `reglex python --all` writes. The gems hold the same library. For a tag, the workflow puts the Python packages on PyPI, whose settings name this repository and `release.yml` as the [trusted publisher](https://docs.pypi.org/trusted-publishers/). The gems are not on RubyGems, only among the files of a release.

The package `reglex-wasm` comes from [wasm/](../wasm) in the same way. It is not on npm, only among the files of a release, and [c.md](c.md) says how its modules are built. It is 18.5 MB, and takes 6 minutes on 48 threads of a Xeon E5-2650 v4.

## The Go modules

Three Go modules hold finished lexers. Each has a git repository of its own, with one commit and one tag for each version. All need `rt` of the same version, so reglex's tag must be public before `go mod tidy` can write their `go.sum`.

`./release.sh go` writes `reglex-go`, every lexer as Go code, into `release/reglex-go`. `./release.sh compact` writes `reglex-compact`, every lexer as packed rules, into `release/reglex-compact`. The other files of a release include neither.

`reglex-ludicrous`, every lexer as machine code, takes gcc over an hour. [ludicrous.md](ludicrous.md) has the commands.

`VERSION` in each names the commit of reglex it was made from. For a commit without a tag their `go.mod` points at this directory instead.

## Before a version

[bench/all.sh](../bench/all.sh) checks and times the commit before it is tagged. It takes some two hours, so it runs before a release and not on each commit. [checks.md](checks.md) describes it.

## The commit

A version is an annotated git tag in semver, eg `v0.1.0`. Its number covers reglex's commands, package `rt`, the interfaces of the C and JavaScript versions and the form of the tokens. chroma's version is no part of it: a new chroma changes tokens, so it raises the minor version, and `reglex -V` prints it on the line `chroma=`.

A release can be traced to its commit: `VERSION` in each archive names it. The first line of each generated file names the versions of reglex and chroma, so a file copied into a project still tells where it came from. The runtimes do too, and a program can ask: `VERSION` in JavaScript, `rx_version` in C and `rt.Version()` in Go.

The git tag is the only place where the version is set. The command takes it from git and writes it into the files, and `rt.Version()` reads what Go recorded of the module. `release.sh` refuses a tagged commit whose `CHANGELOG.md` does not start with that version.

The script refuses a tree with uncommitted changes and a commit that origin lacks. It builds from a fresh clone of the commit, which leaves out untracked files.

`--force` builds all the same and marks the result. The version ends in `-dirty` for uncommitted changes, and `VERSION` and `reglex -V` say `pushed=no` for a commit that origin lacks. A tagged commit is refused even then.
