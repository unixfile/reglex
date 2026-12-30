# Lexers as machine code for Go

[reglex-ludicrous](https://github.com/unixfile/reglex-ludicrous) is a Go module with every lexer as ready machine code for Linux on amd64. A program that imports it needs no C compiler and no cgo, and its first build takes seconds. The module's README has its use and its price. This page says how it is made and how to check it.

## How it works

The lexers are those that `reglex c` writes, with every automaton as code. gcc compiles them twice: first to record a profile on real files, then with it.

[ludicrous/c/shim.c](../ludicrous/c/shim.c) holds the few functions of the C library that the lexers call, and the entry from Go. So the code needs no library, and the linker makes one image for each language. [ludicrous/pack.go](../ludicrous/pack.go) writes the images as files that Go embeds.

When a text first needs a language, [the loader](../ludicrous/module/internal/lud) copies its image into memory, mends the addresses in it and lets the processor run it. A few lines of assembly then call the C code on a stack of its own.

## Making it

This takes gcc, GNU ld, Python and Go, over an hour on 24 threads and 7.5 GB for the corpus. The first command fetches the files of real projects, at the commits that `testdata/corpus/SOURCES` names. The second takes up to 2.5 MB of them for each language:

```sh
testdata/corpus/fetch.sh corpus
REGLEX_CORPUS=$PWD/corpus REGLEX_TEXTS=$PWD/texts go test -count=1 -run '^TestWriteTexts$' .
go build .
ludicrous/package.py --build=objects ./reglex texts reglex-ludicrous v0.3.0
```

`--build` keeps the objects, and a later run takes them when the C code, the texts and gcc are the same. `VERSION` in the module names the commit of reglex it came from. `--reglex-dir=.` makes a module that takes reglex from this directory, for a commit without a tag.

## Checking it

In the module, this compares the tokens of every text with chroma's, whole and cut short:

```sh
go mod tidy
TEXTS=$PWD/../texts go test -count=1 -timeout 3h -v .
```

[bench/kernel.sh](../bench/kernel.sh) with `--check` compares the HTML of whole source trees, those of Linux 7.4, LLVM 21.1.0 and Go 1.27.1:

```sh
bench/kernel.sh --check --source=llvm work llvm.txt
```

It takes the published module. `--module=DIR` and `--reglex=DIR` take others.

## The Linux kernel as HTML

Without `--check` it times both engines on the kernel, with the files in memory and from the disk, five rounds of each in turn:

```sh
bench/kernel.sh work kernel.txt
```

The time covers the list of files, reading them, choosing each lexer by the file's name, lexing and writing HTML with classes in memory, on all processors. The recorded run is [bench/results/kernel.txt](../bench/results/kernel.txt). On the same CPU model the same result means medians within 10%.
