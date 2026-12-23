// Reglex turns one of chroma's XML lexers, on stdin, into a list of
// about a dozen instructions and prints it. See README.md.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

var atNames = []string{"line-start", "line-end", "text-start", "text-end", "last-line-end", "rule-start", "word-edge", "no-word-edge"}

const usage = `Usage:
  reglex [-C DIR] < FILE
  reglex gen [-C DIR] [--package=NAME] < FILE
  reglex dump [-C DIR] [--] OUT
  reglex c [-C DIR] [--code-states=N] [--lang=NAME]... [--] OUT
  reglex js [-C DIR] [--lang=NAME]... [--] OUT
  reglex -h | --help
  reglex -V | --version

Reads one of chroma's XML lexer files on stdin and prints its
instructions, or with gen, the lexer as Go. With dump, writes the
instructions of every XML file in DIR to OUT/NAME.rlx, where NAME.xml is
the XML file. With c, writes every XML file in DIR as C to OUT/NAME.c,
with the runtime, so that OUT builds alone. With js, writes each as a
JavaScript module, OUT/NAME.js, with the runtime. An import in an XML
file names another lexer, which reglex finds in DIR.

Options:
  -C DIR           Find XML files in DIR [default: .].
  --package=NAME   Name the Go package that gen writes [default: lexers].
  --code-states=N  Write automata of at most N states as C code, 0 none
                   and max all; the more, the longer the C takes to
                   build [default: 1250].
  --lang=NAME      Write only this lexer, by its name, alias or XML file,
                   and the lexers it calls by name; repeat for more.
  -h --help        Show this screen.
  -V --version     Show where and from which commit reglex was built.
`

// args is a command line, parsed.
type args struct {
	cmd, dir, pkg, out string
	codeStates         int
	langs              []string
	help, version      bool
}

// toDir are the commands that write into a directory.
var toDir = []string{"dump", "c", "js"}

// parseArgs parses a command line after the program's name, as usage
// describes it, or gives the trouble.
func parseArgs(argv []string) (args, error) {
	a := args{dir: ".", pkg: "lexers", codeStates: cCodeStates}
	var words []string
	pkgSet, statesSet := false, false
	for i := 0; i < len(argv); i++ {
		w := argv[i]
		name, value, eq := strings.Cut(w, "=")
		switch {
		case w == "--":
			words = append(words, argv[i+1:]...)
			i = len(argv)
		case w == "-C" || name == "--package" || name == "--code-states" || name == "--lang":
			if !eq {
				if i+1 == len(argv) {
					return a, fmt.Errorf("%s needs a value", name)
				}
				i++
				value = argv[i]
			}
			switch name {
			case "-C":
				a.dir = value
			case "--package":
				a.pkg, pkgSet = value, true
			case "--lang":
				if value == "" {
					return a, errors.New("--lang needs a name")
				}
				a.langs = append(a.langs, value)
			default:
				n, err := parseCodeStates(value)
				if err != nil {
					return a, err
				}
				a.codeStates, statesSet = n, true
			}
		case strings.HasPrefix(w, "-C"):
			a.dir = w[2:]
		case w == "-h" || w == "--help":
			a.help = true
		case w == "-V" || w == "--version":
			a.version = true
		case strings.HasPrefix(w, "-") && w != "-":
			return a, fmt.Errorf("unknown flag: %s", w)
		default:
			words = append(words, w)
		}
	}
	if a.help || a.version {
		return a, nil
	}
	if len(words) > 0 && slices.Contains([]string{"gen", "dump", "c", "js"}, words[0]) {
		a.cmd, words = words[0], words[1:]
	}
	if slices.Contains(toDir, a.cmd) {
		if len(words) == 0 {
			return a, errors.New("no directory to write to")
		}
		a.out, words = words[0], words[1:]
	}
	switch {
	case len(words) > 0:
		return a, fmt.Errorf("unknown argument: %s", words[0])
	case pkgSet && a.cmd != "gen":
		return a, errors.New("--package names the Go package, which only gen writes")
	case statesSet && a.cmd != "c":
		return a, errors.New("--code-states caps the C, which only c writes")
	case a.langs != nil && a.cmd != "c" && a.cmd != "js":
		return a, errors.New("--lang names a lexer for c or js, the only commands that take it")
	case a.dir == "":
		return a, errors.New("-C needs a directory")
	case a.pkg == "":
		return a, errors.New("--package needs a name")
	}
	return a, nil
}

// parseCodeStates reads the value of --code-states: a count of states,
// or max for every automaton.
func parseCodeStates(v string) (int, error) {
	if v == "max" {
		return math.MaxInt, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("--code-states takes a count of states or max, not %q", v)
	}
	return n, nil
}

// versionText gives where and from which commit reglex was built, in
// keyval.
func versionText() string {
	url, rev, version := "unknown", "unknown", "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		if info.Main.Path != "" {
			url = "https://" + info.Main.Path
		}
		if info.Main.Version != "" {
			version = info.Main.Version
		}
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				rev = s.Value
			}
		}
	}
	return "url=" + url + "\nrev=" + rev + "\nversion=" + version + "\n"
}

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
	a, err := parseArgs(os.Args[1:])
	if err != nil {
		usageError(err.Error())
	}
	switch {
	case a.help:
		fmt.Print(usage)
		return
	case a.version:
		fmt.Print(versionText())
		return
	}
	if slices.Contains(toDir, a.cmd) {
		all := dumpAll
		switch a.cmd {
		case "c":
			all = func(dir, out string) syscall.Errno { return cAll(dir, out, a.codeStates, a.langs...) }
		case "js":
			all = func(dir, out string) syscall.Errno { return jsAll(dir, out, a.langs...) }
		}
		if code := all(a.dir, a.out); code != 0 {
			os.Exit(int(code))
		}
		return
	}
	// reglex would wait on a terminal for input never meant for it.
	if isTerminal(os.Stdin) {
		usageError("no XML file on stdin: pipe one in, eg reglex < go.xml")
	}
	l, err := readLexer(os.Stdin, dirImporter(a.dir))
	if err != nil {
		fatal(syscall.EINVAL, "%v", err)
	}
	if a.cmd == "gen" {
		src, err := writeGo(l, a.pkg)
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
	files, code := xmlFiles(dir)
	if code == 0 {
		code = makeDir(out)
	}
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
// order is written. Automata of at most codeStates states are written as
// code. With langs, only their files are written and those they call.
func cAll(dir, out string, codeStates int, langs ...string) syscall.Errno {
	imp := dirImporter(dir)
	files, code := xmlFiles(dir)
	if code == 0 && len(langs) > 0 {
		files, code = withCalls(files, langs, imp)
	}
	if code == 0 {
		code = makeDir(out)
	}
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
	var mu sync.Mutex
	var written []cEntry
	if c := eachFile(admitted, func(file string) (syscall.Errno, error) {
		l, errno, err := readLexerFile(file, imp)
		if err != nil {
			return errno, err
		}
		e, err := writeCLexer(out, strings.TrimSuffix(filepath.Base(file), ".xml"), l, codeStates)
		if err != nil {
			return errnoOf(err), err
		}
		mu.Lock()
		written = append(written, e)
		mu.Unlock()
		return 0, nil
	}); c != 0 {
		code = c
	}
	if err := writeCRuntime(out, written); err != nil {
		report(errnoOf(err), "%v", err)
		return errnoOf(err)
	}
	return code
}

// usageError reports msg as E22, prints the usage text and exits.
func usageError(msg string) {
	report(syscall.EINVAL, "%s", msg)
	fmt.Fprint(os.Stderr, usage)
	os.Exit(int(syscall.EINVAL))
}

// isTerminal reports whether f is a character device other than
// /dev/null, eg a terminal.
func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(fi, null)
}

func report(errno syscall.Errno, format string, a ...any) {
	fmt.Fprintf(os.Stderr, "E%d: %s\n", errno, fmt.Sprintf(format, a...))
}

// xmlFiles gives the XML files in dir, in order. It reports trouble and
// gives its errno.
func xmlFiles(dir string) ([]string, syscall.Errno) {
	files, err := filepath.Glob(filepath.Join(dir, "*.xml"))
	if err != nil {
		report(syscall.EINVAL, "%v", err)
		return nil, syscall.EINVAL
	}
	if len(files) == 0 {
		report(syscall.ENOENT, "no XML files in %s", dir)
		return nil, syscall.ENOENT
	}
	return files, 0
}

// makeDir makes the directory out, and reports trouble and gives its
// errno.
func makeDir(out string) syscall.Errno {
	if err := os.MkdirAll(out, 0o755); err != nil {
		report(errnoOf(err), "%v", err)
		return errnoOf(err)
	}
	return 0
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
