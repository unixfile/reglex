package main

import (
	_ "embed"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// smallLexers is the Go of the package that brings the packed rules.
//
//go:embed small/lexers.go.txt
var smallLexers string

// smallByHand are chroma's lexers in Go that go with those of its XML files.
const smallByHand = "small.Haxe(), small.HTTP(), small.Plan9RC(), small.Raku()"

// smallAll writes the lexers of in as a Go package under out, their rules
// packed in one file. With all, the lexers that chroma writes in Go come too.
func smallAll(in *inputs, all bool, out string) syscall.Errno {
	lexers := make([]*packedLexer, len(in.lexers))
	at := map[string]int{}
	for i, file := range in.lexers {
		at[file] = i
	}
	code := eachFile(in.lexers, func(file string) (syscall.Errno, error) {
		l, errno, err := readLexerFile(file, in.imp)
		if err != nil {
			return errno, err
		}
		b, err := readInput(file)
		if err != nil {
			return errnoOf(err), err
		}
		conf, err := readConfigOf(b)
		if err != nil {
			return syscall.EINVAL, err
		}
		if lexers[at[file]], err = packLexer(l, conf); err != nil {
			return syscall.EINVAL, err
		}
		return 0, nil
	})
	// Trouble with one is reported, and the rest are written.
	lexers = slices.DeleteFunc(lexers, func(l *packedLexer) bool { return l == nil })
	src := "// " + header("the XML files") + "\n\n" + smallLexers
	if all {
		src = strings.Replace(src, "small.Open(rules)", "small.Open(rules, "+smallByHand+")", 1)
	}
	for name, b := range map[string][]byte{"lexers.go": []byte(src), "rules.bin": packLexers(lexers)} {
		if err := os.WriteFile(filepath.Join(out, name), b, 0o644); err != nil {
			report(errnoOf(err), "%v", err)
			code = errnoOf(err)
		}
	}
	return code
}
