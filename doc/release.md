# Release

`release.sh` packs reglex for people without Go. The command holds chroma's lexers and themes, so writing C, JavaScript or CSS needs neither Go nor chroma. The Go that reglex writes still needs the `rt` package of this module.

```sh
./release.sh
```

It writes a tarball for Linux, macOS and Windows, each on amd64 and arm64, into `release/`, which git ignores. Name platforms to build only those, eg `./release.sh linux/arm64`. `./release.sh -h` has the options.

## The tarball

```
reglex/reglex         the command, reglex.exe for Windows
reglex/LICENSE        reglex's license
reglex/licenses/*     those of chroma, Pygments, regexp2 and Go
```

The binary contains code of chroma, regexp2 and Go, and chroma's XML files, many of them converted from Pygments. Their licenses require their notices in copies. `regexp2-attrib` names what regexp2 took from others, eg from .NET.

In the unpacked directory this writes HTML, the lexers it calls and one theme:

```sh
./reglex c out html styles/github
```

## Before a version

[bench/all.sh](../bench/all.sh) checks and times the commit before it is tagged. It takes some two hours, so it runs before a release and not on each commit. [checks.md](checks.md) describes it.

## The commit

A version is an annotated git tag in semver, eg `v0.1.0`. Its number covers reglex's commands, package `rt`, the interfaces of the C and the JavaScript and the form of the tokens. chroma's version is no part of it: a new chroma changes tokens, so it raises the minor version, and `reglex -V` prints it on the line `chroma=`.

A release can be traced to its commit: `reglex -V` prints it. So the script refuses a tree with uncommitted changes and a commit that origin lacks. It builds from a fresh clone of the commit, which leaves out untracked files.

`--force` builds all the same and marks the result. The version ends in `-dirty` for uncommitted changes, and `reglex -V` prints `pushed=no` for a commit that origin lacks. A tagged commit is refused even then.
