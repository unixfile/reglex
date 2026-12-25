package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// inputs are the XML files of a command line, sorted into lexers and
// themes.
type inputs struct {
	lexers []string // with those they call
	themes []string
	index  *langIndex // of the lexers, the XML files beside them and chroma's
	imp    importer
}

// readInputs finds what the arguments name, as findInput does, and sorts it
// into lexers and themes by the root element. With all it adds every lexer
// of chroma's, but for one that a file named has the name of. It adds the
// lexers that those delegate to or call by a fixed name, from the XML files
// beside them, or else chroma's. An argument it cannot place is trouble,
// which it reports with its errno.
func readInputs(names []string, all bool) (*inputs, syscall.Errno) {
	in := &inputs{}
	var code syscall.Errno
	seen := map[string]bool{}
	for _, name := range names {
		f, trouble := findInput(name)
		if trouble != "" {
			report(syscall.ENOENT, "%s", trouble)
			code = syscall.ENOENT
			continue
		}
		if seen[f] {
			continue
		}
		seen[f] = true
		root, err := rootElement(f)
		var errno syscall.Errno
		switch {
		case errors.As(err, &errno):
			report(errno, "%v", err)
			code = errno
		case root == "lexer":
			in.lexers = append(in.lexers, f)
		case root == "style":
			in.themes = append(in.themes, f)
		default:
			report(syscall.EINVAL, "%s: neither a lexer nor a theme of chroma's", f)
			code = syscall.EINVAL
		}
	}
	if code != 0 || len(in.lexers) == 0 && !all {
		return in, code
	}
	// chroma's lexers, but for those that a file on disk replaces.
	var chromas []string
	replaced := map[string]bool{}
	for _, f := range in.lexers {
		if !isBuiltin(f) {
			replaced[filepath.Base(f)] = true
		}
	}
	for _, f := range builtins("lexers") {
		if replaced[filepath.Base(f)] {
			continue
		}
		chromas = append(chromas, f)
		if all && !seen[f] {
			in.lexers = append(in.lexers, f)
		}
	}
	beside, err := withSiblings(in.lexers)
	if err == nil {
		in.index, err = indexLangs(beside)
	}
	if err == nil {
		in.index.next, err = indexLangs(chromas)
	}
	if err != nil {
		report(errnoOf(err), "%v", err)
		return in, errnoOf(err)
	}
	in.imp = fileImporter(func() ([]string, error) { return append(chromas, beside...), nil })
	named := in.lexers
	in.lexers = withCalls(named, in.index, in.imp)
	if added := in.lexers[len(named):]; len(added) > 0 {
		var names []string
		for _, f := range added {
			names = append(names, baseName(f))
		}
		fmt.Fprintf(os.Stderr, "also written, since the lexers named call them: %s\n", strings.Join(names, ", "))
	}
	return in, 0
}

// rootElement gives the name of the root element of an XML file, or "".
// Its error is one of reading the file.
func rootElement(file string) (string, error) {
	r, err := openInput(file)
	if err != nil {
		return "", err
	}
	defer r.Close()
	d := xml.NewDecoder(r)
	for {
		tok, err := d.Token()
		var errno syscall.Errno
		switch {
		case errors.As(err, &errno):
			return "", err
		case err != nil: // the end, or no XML
			return "", nil
		}
		if e, ok := tok.(xml.StartElement); ok {
			return e.Name.Local, nil
		}
	}
}

// withSiblings gives the files on disk and the XML files beside them, for indexLangs,
// where a later file wins a name: the directory of the first file comes
// last. A file of the name of one of files is left out, so that a lexer
// named wins over another directory's.
func withSiblings(files []string) ([]string, error) {
	var dirs []string
	byDir := map[string][]string{}
	taken := map[string]bool{}
	for _, f := range files {
		taken[filepath.Base(f)] = true
		if isBuiltin(f) {
			continue
		}
		d := filepath.Dir(f)
		if _, ok := byDir[d]; !ok {
			dirs = append(dirs, d)
		}
		byDir[d] = append(byDir[d], f)
	}
	slices.Reverse(dirs)
	var out []string
	for _, d := range dirs {
		in := byDir[d]
		ents, err := os.ReadDir(d)
		if err != nil {
			return nil, err
		}
		for _, e := range ents {
			if n := e.Name(); strings.HasSuffix(n, ".xml") && !e.IsDir() && !taken[n] {
				in = append(in, filepath.Join(d, n))
			}
		}
		slices.Sort(in)
		out = append(out, in...)
	}
	return out, nil
}

// baseName is the name of an XML file without its directory and .xml.
func baseName(file string) string { return strings.TrimSuffix(filepath.Base(file), ".xml") }

// admit gives the files whose names, made by nameOf, are free: neither
// reserved for a runtime file nor an earlier file's. It reports the rest
// as EEXIST.
func admit(files []string, nameOf func(string) string, reserved map[string]bool) ([]string, syscall.Errno) {
	var out []string
	var code syscall.Errno
	taken := map[string]string{}
	for _, f := range files {
		name := nameOf(f)
		switch other, ok := taken[name]; {
		case reserved[name]:
			report(syscall.EEXIST, "%s: the name %s is a runtime file's", f, name)
			code = syscall.EEXIST
		case ok:
			report(syscall.EEXIST, "%s: the name %s is %s's too", f, name, other)
			code = syscall.EEXIST
		default:
			taken[name] = f
			out = append(out, f)
		}
	}
	return out, code
}
