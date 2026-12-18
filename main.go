// Reglex turns one of chroma's XML lexers, on stdin, into a list of
// about a dozen instructions and prints it. See README.md.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
)

var atNames = []string{"line-start", "line-end", "text-start", "text-end", "last-line-end", "rule-start", "word-edge", "no-word-edge"}

const usage = `Usage:
  reglex [-C DIR] < FILE
  reglex gen [-C DIR] [--package=NAME] < FILE
  reglex dump [-C DIR] OUT
  reglex c [-C DIR] OUT
  reglex -h | --help

Reads one of chroma's XML lexer files and prints its instructions, or
with gen, a Go file of the lexer for package NAME [default: lexers].
With dump, writes the instructions of every XML file in DIR to
OUT/NAME.rlx, where NAME.xml is the XML file. With c, writes every XML
file in DIR as C to OUT/NAME.c, with the runtime, so that OUT builds
alone.

Options:
  -C DIR          Find XML files in DIR [default: .].
  --package=NAME  Name the Go package.
  -h --help       Show this screen.
`

func fatal(code syscall.Errno, format string, a ...any) {
	report(code, format, a...)
	os.Exit(int(code))
}

func errnoOf(err error) syscall.Errno {
	var e syscall.Errno
	if errors.As(err, &e) {
		return e
	}
	return syscall.EIO
}

func main() {
	args := os.Args[1:]
	cmd := ""
	if len(args) > 0 && (args[0] == "gen" || args[0] == "dump" || args[0] == "c") {
		cmd, args = args[0], args[1:]
	}
	dir, pkg, out := ".", "lexers", ""
	for len(args) > 0 {
		switch a := args[0]; {
		case a == "-C" && len(args) > 1:
			dir, args = args[1], args[1:]
		case cmd == "gen" && strings.HasPrefix(a, "--package="):
			pkg = strings.TrimPrefix(a, "--package=")
		case a == "-h" || a == "--help":
			fmt.Print(usage)
			return
		case (cmd == "dump" || cmd == "c") && out == "" && !strings.HasPrefix(a, "-"):
			out = a
		default:
			fmt.Fprint(os.Stderr, usage)
			fatal(syscall.EINVAL, "unknown argument: %s", a)
		}
		args = args[1:]
	}
	if cmd == "dump" || cmd == "c" {
		if out == "" {
			fmt.Fprint(os.Stderr, usage)
			fatal(syscall.EINVAL, "no directory to write to")
		}
		all := dumpAll
		if cmd == "c" {
			all = cAll
		}
		if code := all(dir, out); code != 0 {
			os.Exit(int(code))
		}
		return
	}
	l, err := readLexer(os.Stdin, dirImporter(dir))
	if err != nil {
		fatal(syscall.EINVAL, "%v", err)
	}
	if cmd == "gen" {
		src, err := writeGo(l, pkg)
		if err != nil {
			fatal(syscall.EINVAL, "%v", err)
		}
		os.Stdout.Write(src)
		return
	}
	if err := writeDump(os.Stdout, l); err != nil {
		fatal(errnoOf(err), "%v", err)
	}
}

// dumpAll writes the listing of every XML file in dir under out.
func dumpAll(dir, out string) syscall.Errno {
	files, code := xmlFiles(dir, out)
	if code != 0 {
		return code
	}
	imp := dirImporter(dir)
	return eachFile(files, func(file string) (syscall.Errno, error) {
		return dumpOne(file, out, imp)
	})
}

// cAll writes every XML file in dir as C under out, with the runtime,
// its tables and the registry of the lexers written. Two files of one C
// name, or of the name of a runtime file, are trouble, and the first in
// order is written.
func cAll(dir, out string) syscall.Errno {
	files, code := xmlFiles(dir, out)
	if code != 0 {
		return code
	}
	var admitted []string
	taken := map[string]string{}
	for _, f := range files {
		name := cName(strings.TrimSuffix(filepath.Base(f), ".xml"))
		switch other, ok := taken[name]; {
		case cReserved[name]:
			report(syscall.EEXIST, "%s: C name %s is a runtime file's", filepath.Base(f), name)
			code = syscall.EEXIST
		case ok:
			report(syscall.EEXIST, "%s: C name %s is %s's too", filepath.Base(f), name, other)
			code = syscall.EEXIST
		default:
			taken[name] = filepath.Base(f)
			admitted = append(admitted, f)
		}
	}
	imp := dirImporter(dir)
	var mu sync.Mutex
	var idents []string
	if c := eachFile(admitted, func(file string) (syscall.Errno, error) {
		l, errno, err := readLexerFile(file, imp)
		if err != nil {
			return errno, err
		}
		id, err := writeCLexer(out, strings.TrimSuffix(filepath.Base(file), ".xml"), l)
		if err != nil {
			return errnoOf(err), err
		}
		mu.Lock()
		idents = append(idents, id)
		mu.Unlock()
		return 0, nil
	}); c != 0 {
		code = c
	}
	if err := writeCRuntime(out, idents); err != nil {
		report(errnoOf(err), "%v", err)
		return errnoOf(err)
	}
	return code
}

func report(errno syscall.Errno, format string, a ...any) {
	fmt.Fprintf(os.Stderr, "E%d: %s\n", errno, fmt.Sprintf(format, a...))
}

// xmlFiles gives the XML files in dir, in order, after it makes out. It
// reports trouble and gives its errno.
func xmlFiles(dir, out string) ([]string, syscall.Errno) {
	files, err := filepath.Glob(filepath.Join(dir, "*.xml"))
	if err != nil {
		report(syscall.EINVAL, "%v", err)
		return nil, syscall.EINVAL
	}
	if len(files) == 0 {
		report(syscall.ENOENT, "no XML files in %s", dir)
		return nil, syscall.ENOENT
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		report(errnoOf(err), "%v", err)
		return nil, errnoOf(err)
	}
	return files, 0
}

// eachFile runs one on every file, on all threads. A file one fails on is
// reported and the rest run. It gives the errno of the last trouble, or 0.
func eachFile(files []string, one func(file string) (syscall.Errno, error)) syscall.Errno {
	var mu sync.Mutex
	var code syscall.Errno
	c := make(chan string)
	var wg sync.WaitGroup
	for range runtime.NumCPU() {
		wg.Go(func() {
			for f := range c {
				if errno, err := one(f); err != nil {
					mu.Lock()
					report(errno, "%s: %v", filepath.Base(f), err)
					code = errno
					mu.Unlock()
				}
			}
		})
	}
	for _, f := range files {
		c <- f
	}
	close(c)
	wg.Wait()
	return code
}

// readLexerFile reads the XML file named file, with the errno of its
// trouble.
func readLexerFile(file string, imp importer) (*lexer, syscall.Errno, error) {
	r, err := os.Open(file)
	if err != nil {
		return nil, errnoOf(err), err
	}
	defer r.Close()
	l, err := readLexer(r, imp)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, syscall.ENOENT, err
		}
		return nil, syscall.EINVAL, err
	}
	return l, 0, nil
}

func dumpOne(file, out string, imp importer) (syscall.Errno, error) {
	l, errno, err := readLexerFile(file, imp)
	if err != nil {
		return errno, err
	}
	w, err := os.Create(filepath.Join(out, strings.TrimSuffix(filepath.Base(file), ".xml")+".rlx"))
	if err != nil {
		return errnoOf(err), err
	}
	if err := writeDump(w, l); err != nil {
		w.Close()
		return errnoOf(err), err
	}
	if err := w.Close(); err != nil {
		return errnoOf(err), err
	}
	return 0, nil
}
