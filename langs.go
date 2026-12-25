package main

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// langIndex finds XML files by the names their lexers go by, and where it
// has none, asks next, if there is one.
type langIndex struct {
	byName, byAlias map[string]string
	next            *langIndex
}

// indexLangs reads the names in every one of files, where a later file wins
// a name. It passes over a file that is no XML or names no lexer.
func indexLangs(files []string) (*langIndex, error) {
	x := &langIndex{byName: map[string]string{}, byAlias: map[string]string{}}
	for _, f := range files {
		b, err := readInput(f)
		if err != nil {
			return nil, err
		}
		var head struct {
			Name    string   `xml:"config>name"`
			Aliases []string `xml:"config>alias"`
		}
		if xml.Unmarshal(b, &head) != nil || head.Name == "" {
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
	if x.next != nil {
		return x.next.called(name)
	}
	return ""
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

// withCalls gives files and then every file of x that they delegate to or
// call by a fixed name. It prints a call that no file answers, which is no
// trouble, since a host may answer it.
func withCalls(files []string, x *langIndex, imp importer) []string {
	out := slices.Clone(files)
	have := map[string]bool{}
	for _, f := range files {
		have[f] = true
	}
	for done := 0; done < len(out); {
		round := out[done:]
		calls := make([][]string, len(round))
		var wg sync.WaitGroup
		free := make(chan bool, runtime.NumCPU())
		for i, f := range round {
			free <- true
			wg.Go(func() {
				// Trouble is reported when the file is written.
				if l, _, err := readLexerFile(f, imp); err == nil {
					calls[i] = l.calls()
				}
				<-free
			})
		}
		wg.Wait()
		done = len(out)
		for i, f := range round {
			for _, n := range calls[i] {
				g := x.called(n)
				if g == "" {
					fmt.Fprintf(os.Stderr, "%s calls %q, which no XML file here gives\n", filepath.Base(f), n)
				} else if !have[g] {
					have[g] = true
					out = append(out, g)
				}
			}
		}
	}
	return out
}
