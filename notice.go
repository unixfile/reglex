package main

import (
	_ "embed"
	"os"
	"path/filepath"
	"syscall"
)

//go:embed LICENSE
var licenseText string

// chromaLicense is COPYING of the chroma that go.mod names.
//
//go:embed licenses/chroma
var chromaLicense string

// pygmentsLicense goes along because chroma converted many of its lexers
// and themes from Pygments, whose license chroma's COPYING does not name.
//
//go:embed licenses/pygments
var pygmentsLicense string

// noticeFile is not LICENSE, which may be the caller's own in the
// directory.
const noticeFile = "LICENSE.reglex"

// writeNotice writes the licenses of what reglex put into out: its own for
// the runtime, and chroma's and Pygments's for the lexers and themes, which
// are made from chroma's XML files.
func writeNotice(out string) syscall.Errno {
	text := "The runtime here is part of reglex, https://github.com/unixfile/reglex,\n" +
		"under this license:\n\n" + licenseText +
		"\nThe lexers and themes are made by reglex from the XML files of chroma,\n" +
		"https://github.com/alecthomas/chroma, under this license:\n\n" + chromaLicense +
		"\nchroma converted many of them from Pygments, https://pygments.org, under this\n" +
		"license:\n\n" + pygmentsLicense
	if err := os.WriteFile(filepath.Join(out, noticeFile), []byte(text), 0o644); err != nil {
		report(errnoOf(err), "%v", err)
		return errnoOf(err)
	}
	return 0
}
