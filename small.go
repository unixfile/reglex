package main

import (
	"bytes"
	"embed"
	"errors"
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

// smallFiles are chroma's lexers for Haxe and HTTP, which it writes in Go, in
// the form of its XML files. A test of the package small writes them.
//
//go:embed small/haxe.xml small/http.xml
var smallFiles embed.FS

// smallInputs gives the paths of smallFiles, in the order in which chroma
// registers the lexers.
func smallInputs() []string {
	return []string{builtin + "small/haxe.xml", builtin + "small/http.xml"}
}

// smallInGo are the lexers that stay chroma's own code.
const smallInGo = "small.Plan9RC(), small.Raku()"

// smallAll writes the lexers of in as a Go package under out, their rules
// packed in one file. With all, the lexers that chroma writes in Go come too.
func smallAll(in *inputs, all bool, out string) syscall.Errno {
	files := in.lexers
	if all {
		files = slices.Concat(files, smallInputs())
	}
	lexers := make([]*packedLexer, len(files))
	at := map[string]int{}
	for i, file := range files {
		at[file] = i
	}
	code := eachFile(files, func(file string) (syscall.Errno, error) {
		l, err := packFile(file, in.imp)
		if errno := syscall.EINVAL; err != nil {
			errors.As(err, &errno)
			return errno, err
		}
		lexers[at[file]] = l
		return 0, nil
	})
	// Trouble with one is reported, and the rest are written.
	lexers = slices.DeleteFunc(lexers, func(l *packedLexer) bool { return l == nil })
	src := "// " + header("the XML files") + "\n\n" + smallLexers
	if all {
		src = strings.Replace(src, "small.Open(rules)", "small.Open(rules, "+smallInGo+")", 1)
	}
	for name, b := range map[string][]byte{"lexers.go": []byte(src), "rules.bin": packLexers(lexers)} {
		if err := os.WriteFile(filepath.Join(out, name), b, 0o644); err != nil {
			report(errnoOf(err), "%v", err)
			code = errnoOf(err)
		}
	}
	return code
}

// packFile packs the lexer of an XML file.
func packFile(file string, imp importer) (*packedLexer, error) {
	b, err := readInput(file)
	if err != nil {
		return nil, err
	}
	l, err := readSaving(bytes.NewReader(b), imp)
	if err != nil {
		return nil, err
	}
	conf, err := readConfigOf(b)
	if err != nil {
		return nil, err
	}
	return packLexer(l, conf)
}
