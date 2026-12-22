# A new chroma release

`update-chroma.sh` takes reglex to a chroma release and reports what changed:

```
./update-chroma.sh            # the latest stable release
./update-chroma.sh v3.1.1     # a named one, also an older one
```

It stops at the first failure and commits nothing. It works in this order:

1. Write the instructions of every lexer of the chroma in `go.mod`, with `reglex dump`.
2. Update chroma, and regexp2 with it, in `go.mod` and `go.sum`.
3. Write the instructions again. A file that does not translate stops the script.
4. Report the XML files added and removed, and the lexers whose instructions changed.
5. Check that each rewrite of `departures.go` still finds its rule and matches what chroma's matches.
6. Run the four checks of [checks.md](checks.md) on the instructions, the generated Go and the C.

The report is `update/report.txt`, beside the two dumps, their diff and the log of each check. `.gitignore` keeps `update/` out of git. The script refuses to start while `update/` exists, so that no report is lost.

After it passes, put the new version and figures from the report in `doc/checks.md` and commit that with `go.mod` and `go.sum`. After it fails, `git checkout go.mod go.sum` goes back.

A new major version is another Go module, eg `chroma/v4`, so the script stops there and the imports change by hand first.

The script needs the network, a C compiler and a Go module cache it can write to. `--no-suites` leaves out step 6, which takes most of the time.
