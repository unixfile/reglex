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
  reglex -h | --help

Reads one of chroma's XML lexer files and prints its instructions, or
with gen, a Go file of the lexer for package NAME [default: lexers].
With dump, writes the instructions of every XML file in DIR to
OUT/NAME.rlx, where NAME.xml is the XML file.

Options:
  -C DIR          Find XML files in DIR [default: .].
  --package=NAME  Name the Go package.
  -h --help       Show this screen.
`

func fatal(code syscall.Errno, format string, a ...any) {
	fmt.Fprintf(os.Stderr, "E%d: %s\n", code, fmt.Sprintf(format, a...))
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
	if len(args) > 0 && (args[0] == "gen" || args[0] == "dump") {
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
		case cmd == "dump" && out == "" && !strings.HasPrefix(a, "-"):
			out = a
		default:
			fmt.Fprint(os.Stderr, usage)
			fatal(syscall.EINVAL, "unknown argument: %s", a)
		}
		args = args[1:]
	}
	if cmd == "dump" {
		if out == "" {
			fmt.Fprint(os.Stderr, usage)
			fatal(syscall.EINVAL, "no directory to write to")
		}
		dumpAll(dir, out)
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

// dumpAll writes the listing of every XML file in dir under out. A file
// that does not translate is reported and the rest are written.
func dumpAll(dir, out string) {
	files, err := filepath.Glob(filepath.Join(dir, "*.xml"))
	if err != nil {
		fatal(syscall.EINVAL, "%v", err)
	}
	if len(files) == 0 {
		fatal(syscall.ENOENT, "no XML files in %s", dir)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		fatal(errnoOf(err), "%v", err)
	}
	imp := dirImporter(dir)
	var mu sync.Mutex
	var code syscall.Errno
	c := make(chan string)
	var wg sync.WaitGroup
	for range runtime.NumCPU() {
		wg.Go(func() {
			for f := range c {
				if errno, err := dumpOne(f, out, imp); err != nil {
					mu.Lock()
					fmt.Fprintf(os.Stderr, "E%d: %s: %v\n", errno, filepath.Base(f), err)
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
	if code != 0 {
		os.Exit(int(code))
	}
}

func dumpOne(file, out string, imp importer) (syscall.Errno, error) {
	r, err := os.Open(file)
	if err != nil {
		return errnoOf(err), err
	}
	defer r.Close()
	l, err := readLexer(r, imp)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return syscall.ENOENT, err
		}
		return syscall.EINVAL, err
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
