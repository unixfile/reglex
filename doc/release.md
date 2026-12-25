# Release

`release.sh` packs reglex with chroma's XML files, so that writing C, JavaScript or CSS needs neither Go nor chroma. The Go that reglex writes still needs the `rt` package of this module.

```
./release.sh
```

It writes a tarball for Linux, macOS and Windows, each on amd64 and arm64, into `release/`, which git ignores. Name platforms to build only those, eg `./release.sh linux/arm64`. `./release.sh -h` has the options.

## The tarball

```
reglex/reglex         the command, reglex.exe for Windows
reglex/LICENSE        reglex's license
reglex/licenses/*     those of chroma, Pygments, regexp2 and Go
reglex/lexers/*.xml   chroma's lexers
reglex/styles/*.xml   chroma's themes
```

The binary contains code of chroma, regexp2 and Go, and many of the XML files were converted from Pygments. Their licenses require their notices in copies. `regexp2-attrib` names what regexp2 took from others, eg from .NET.

The XML files are those of the chroma release in `go.mod`. Lexers and themes have a directory each, because some names, eg `abap.xml`, exist as both.

reglex finds the lexers that another one calls beside it, so a lexer of your own goes into `lexers/`. In the unpacked directory this writes HTML, the lexers it calls and one theme:

```
./reglex c out lexers/html.xml styles/github.xml
```

## The commit

A release can be traced to its commit: `reglex -V` prints it. So the script refuses a tree with uncommitted changes and a commit that origin lacks. It builds from a fresh clone of the commit, which leaves out untracked files.

`--force` builds all the same and marks the result. The version ends in `-dirty` for uncommitted changes, and `reglex -V` prints `pushed=no` for a commit that origin lacks. A tagged commit is refused even then.
