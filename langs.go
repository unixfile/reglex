package main

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// langIndex finds the XML files of a directory by the names a lexer goes
// by.
type langIndex struct {
	byName, byFile, byAlias map[string]string
}

// indexLangs reads the names in every one of files. A file that is no XML
// has the name of the file alone.
func indexLangs(files []string) (*langIndex, error) {
	x := &langIndex{map[string]string{}, map[string]string{}, map[string]string{}}
	for _, f := range files {
		x.byFile[strings.TrimSuffix(filepath.Base(f), ".xml")] = f
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var head struct {
			Name    string   `xml:"config>name"`
			Aliases []string `xml:"config>alias"`
		}
		if xml.Unmarshal(b, &head) != nil {
			continue
		}
		for _, n := range []string{head.Name, strings.ToLower(head.Name)} {
			x.byName[n] = f
		}
		for _, a := range head.Aliases {
			x.byAlias[a] = f
			x.byAlias[strings.ToLower(a)] = f
		}
	}
	return x, nil
}

// called gives the file of the lexer a call names, found by name and
// alias as chroma's registry does, or "".
func (x *langIndex) called(name string) string {
	low := strings.ToLower(name)
	for _, f := range []string{x.byName[name], x.byAlias[name], x.byName[low], x.byAlias[low]} {
		if f != "" {
			return f
		}
	}
	return ""
}

// named gives the file a --lang names: by the lexer's name, the name of
// its XML file, or as a call does.
func (x *langIndex) named(name string) string {
	if f := x.byName[name]; f != "" {
		return f
	}
	if f := x.byFile[strings.TrimSuffix(name, ".xml")]; f != "" {
		return f
	}
	return x.called(name)
}

// calls gives the lexers that l delegates to or calls by a fixed name, in
// order. A name that comes from the text, eg a code block's in Markdown,
// is not among them.
func (l *lexer) calls() []string {
	names := map[string]bool{}
	if l.delegate != "" {
		names[l.delegate] = true
	}
	var walk func(e *emitter)
	walk = func(e *emitter) {
		if e.kind == "using" {
			names[e.name] = true
		}
		for _, k := range e.kids {
			walk(k)
		}
	}
	for _, rules := range l.states {
		for _, ru := range rules {
			if ru.emit != nil {
				walk(ru.emit)
			}
		}
	}
	var out []string
	for n := range names {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// withCalls gives the files of langs among files, with every file they
// delegate to or call by a fixed name, in the order of files. It reports
// a lang that names no file, and a call that no file answers, which is no
// trouble, since a host may answer it.
func withCalls(files, langs []string, imp importer) ([]string, syscall.Errno) {
	x, err := indexLangs(files)
	if err != nil {
		report(errnoOf(err), "%v", err)
		return nil, errnoOf(err)
	}
	var code syscall.Errno
	want := map[string]bool{}
	var queue []string
	add := func(f string) {
		if !want[f] {
			want[f] = true
			queue = append(queue, f)
		}
	}
	for _, n := range langs {
		if f := x.named(n); f != "" {
			add(f)
			continue
		}
		report(syscall.ENOENT, "no lexer %q among the XML files", n)
		code = syscall.ENOENT
	}
	if code != 0 {
		return nil, code
	}
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		l, _, err := readLexerFile(f, imp)
		if err != nil {
			continue // reported when it is written
		}
		for _, n := range l.calls() {
			if g := x.called(n); g != "" {
				add(g)
			} else {
				fmt.Fprintf(os.Stderr, "%s calls %q, which no XML file here gives\n", filepath.Base(f), n)
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(files), func(f string) bool { return !want[f] }), 0
}
