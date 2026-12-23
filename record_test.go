package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var recordMu sync.Mutex

// record appends "TEST.KEY: VALUE" to the file REGLEX_RECORD names, so that
// the figures of the docs come from the tests and not from copies made by
// hand. bench/check.sh sets it and bench/table.py reads it.
func record(t testing.TB, key string, value any) {
	file := os.Getenv("REGLEX_RECORD")
	if file == "" {
		return
	}
	recordMu.Lock()
	defer recordMu.Unlock()
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, err = fmt.Fprintf(f, "%s.%s: %s\n", t.Name(), key, strings.ReplaceAll(fmt.Sprint(value), "\n", " "))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		t.Fatal(err)
	}
}

// keepText writes a text on which lang differs from chroma whole to the
// directory REGLEX_RECORD names with .texts added, and gives the file's
// name there, or "" when REGLEX_RECORD is not set.
func keepText(t testing.TB, lang, text string) string {
	file := os.Getenv("REGLEX_RECORD")
	if file == "" {
		return ""
	}
	name := fmt.Sprintf("%s-%x", lang, sha256.Sum256([]byte(text)))[:len(lang)+13]
	if err := os.MkdirAll(file+".texts", 0o755); err != nil {
		t.Error(err)
		return ""
	}
	if err := os.WriteFile(filepath.Join(file+".texts", name), []byte(text), 0o644); err != nil {
		t.Error(err)
		return ""
	}
	return name
}
