# A new chroma release

`update-chroma.sh` takes reglex to a chroma release and reports what changed:

```sh
./update-chroma.sh            # the latest stable release
./update-chroma.sh v3.1.1     # a named one, also an older one
```

It stops at the first failure and commits nothing. It works in this order:

1. Write the instructions of every lexer of the chroma in `go.mod`, with `reglex dump`.
2. Update chroma, and regexp2 with it, in `go.mod` and `go.sum`, and copy its XML files to `chroma/`.
3. Write the instructions again. A file that does not translate stops the script.
4. Report the XML files added and removed, and the lexers whose instructions changed.
5. Check that each rewrite of `departures.go` still finds its rule and matches what chroma's matches.
6. Run the tests of [checks.md](checks.md) on the instructions, the generated Go and C. The JavaScript version is left to `bench/check.sh`, below.

The report is `update/report.txt`, beside the two dumps, their diff and the log of each check. `.gitignore` keeps `update/` out of git. The script refuses to start while `update/` exists, so that no report is lost.

After it passes, commit `go.mod`, `go.sum` and `chroma/`. After it fails, `git restore go.mod go.sum chroma` goes back, but for the files that the report lists as added: delete those from `chroma/`.

chroma decides which files of the corpus belong to a language, so a new release can change the files a run takes. Write their sums again, with the corpus in `DIR`, and commit them too:

```sh
REGLEX_CORPUS=DIR REGLEX_CORPUS_SUMS=$PWD/testdata/corpus/SUMS go test -count=1 -run '^TestCorpusSums$' .
```

Then run `bench/check.sh` and `bench/run.sh` as [checks.md](checks.md) and [bench.md](bench.md) describe, and put their records and tables in place of the old ones.

A new major version is another Go module, eg `chroma/v4`, so the script stops there and the imports change by hand first.

The script needs the network, a C compiler and a Go module cache it can write to. `--no-suites` leaves out step 6, which takes most of the time.
