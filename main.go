// Reglex turns chroma's XML lexers into Go, C or JavaScript, or a package for
// Python or Ruby, and its themes into CSS. See README.md.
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
  reglex (go | compact | js | python | ruby | dump) [--all] [--] OUT [NAME...]
  reglex c [--all] [--code-states=N] [--] OUT [NAME...]
  reglex [-C DIR] < FILE
  reglex -h | --help
  reglex -V | --version

Writes chroma's lexers and themes as code into the directory OUT. NAME is
a lexer, eg json, or a theme, eg styles/github. A NAME that ends in .xml
is a file of your own in chroma's form. Give a NAME, --all or both.

A lexer becomes:
  go       the Go package OUT/NAME
  compact  part of the Go package OUT, for a small program
  c        OUT/NAME.c, with the runtime, so that OUT builds alone
  js       the JavaScript module OUT/NAME.js, with the runtime
  python   part of one Python package: uv add ./OUT
  ruby     part of one Ruby gem: gem build, in OUT, then gem install
  dump     OUT/NAME.rlx, a listing of its instructions

The lexers it calls by name, eg CSS from HTML, are written too. A theme
becomes the style sheet OUT/NAME.css; the Python package and the gem hold
all themes, and take a C compiler to install. OUT/LICENSE.reglex holds
the licenses to pass on with the code.

Without a command, reads a lexer on stdin and prints its instructions.

Options:
  --all            Write every lexer of chroma's; a file of your own takes
                   the place of the one of its name.
  --code-states=N  Write automata of at most N states as C code, 0 none
                   and max all; the more, the longer the C code takes to
                   build [default: 1250].
  -C DIR           Find the lexers that the one on stdin imports among the
                   XML files in DIR [default: .].
  -h --help        Show this screen.
  -V --version     Show where and from which commit reglex was built.
`

// args is a command line, parsed.
type args struct {
	cmd, dir, out string
	names         []string
	all           bool
	codeStates    int
	help, version bool
}

// commands are the commands, each of which writes into a directory.
var commands = []string{"go", "compact", "c", "js", "python", "ruby", "dump"}

// parseArgs parses a command line after the program's name, as usage
// describes it, or gives the trouble.
func parseArgs(argv []string) (args, error) {
	a := args{dir: ".", codeStates: cCodeStates}
	var words []string
	dirSet, statesSet := false, false
	for i := 0; i < len(argv); i++ {
		w := argv[i]
		name, value, eq := strings.Cut(w, "=")
		switch {
		case w == "--":
			words = append(words, argv[i+1:]...)
			i = len(argv)
		case w == "-C" || name == "--code-states":
			if !eq {
				if i+1 == len(argv) {
					return a, fmt.Errorf("%s needs a value", name)
				}
				i++
				value = argv[i]
			}
			if w == "-C" {
				a.dir, dirSet = value, true
				continue
			}
			n, err := parseCodeStates(value)
			if err != nil {
				return a, err
			}
			a.codeStates, statesSet = n, true
		case strings.HasPrefix(w, "-C"):
			a.dir, dirSet = w[2:], true
		case w == "--all":
			a.all = true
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
	if len(words) > 0 {
		if !slices.Contains(commands, words[0]) {
			return a, fmt.Errorf("unknown command: %s", words[0])
		}
		a.cmd, words = words[0], words[1:]
		switch {
		case len(words) == 0:
			return a, errors.New("no directory to write to")
		case len(words) == 1 && !a.all:
			return a, fmt.Errorf("no lexer or theme to write into %s", words[0])
		}
		a.out, a.names = words[0], words[1:]
	}
	switch {
	case a.all && a.cmd == "":
		return a, errors.New("--all needs a command, eg reglex js --all OUT")
	case statesSet && a.cmd != "c":
		return a, errors.New("--code-states goes with c alone")
	case dirSet && a.cmd != "":
		return a, fmt.Errorf("-C goes with a lexer on stdin; %s finds lexers beside those named", a.cmd)
	case a.dir == "":
		return a, errors.New("-C needs a directory")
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

// pushed is no in a release built with --force from a commit that origin
// lacks; release.sh sets it.
var pushed string

// described is the version of a release, from git describe; release.sh sets
// it. Without it the version is the one that go build derives.
var described string

// chromaPath is chroma's module without its major version.
const chromaPath = "github.com/alecthomas/chroma/"

// origin is where and from which commit reglex was built, and the version of
// the chroma it holds.
type origin struct{ url, rev, version, chroma string }

var built = sync.OnceValue(func() origin {
	o := origin{"unknown", "unknown", "unknown", "unknown"}
	if info, ok := debug.ReadBuildInfo(); ok {
		if info.Main.Path != "" {
			o.url = "https://" + info.Main.Path
		}
		if info.Main.Version != "" {
			o.version = info.Main.Version
		}
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				o.rev = s.Value
			}
		}
		for _, d := range info.Deps {
			if strings.HasPrefix(d.Path, chromaPath) {
				o.chroma = d.Version
			}
		}
	}
	if described != "" {
		o.version = described
	}
	return o
})

// header is the first line of a generated file, without the marks of a
// comment. It names the versions, so that a copy tells where it is from.
// The form is the one by which Go's tools know a generated file.
func header(from string) string {
	return "Code generated by reglex " + built().version + " from " + from + " of chroma " + built().chroma + ". DO NOT EDIT."
}

// runtimeHeader is the same for a file of the runtime, which is copied.
func runtimeHeader(name string) string {
	return name + " of reglex " + built().version + ", https://github.com/unixfile/reglex"
}

// versionText gives the origin in keyval.
func versionText() string {
	o := built()
	text := "url=" + o.url + "\nrev=" + o.rev + "\nversion=" + o.version + "\nchroma=" + o.chroma + "\n"
	if pushed != "" {
		text += "pushed=" + pushed + "\n"
	}
	return text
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
	if a.cmd != "" {
		if code := writeAll(a); code != 0 {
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
	if err := writeDump(os.Stdout, l); err != nil {
		fatal(errnoOf(err), "%v", err)
	}
}

// writeAll writes what a command line names into its directory. A name
// that is missing or of the wrong kind keeps all from being written; one
// that does not translate is reported and the rest are written.
func writeAll(a args) syscall.Errno {
	in, code := readInputs(a.names, a.all)
	form, isPackage := packageForms[a.cmd]
	if code == 0 && isPackage && len(in.lexers) == 0 {
		report(syscall.EINVAL, "no lexer for the package, which has the themes already")
		code = syscall.EINVAL
	}
	if code == 0 {
		code = makeDir(a.out)
	}
	if code != 0 {
		return code
	}
	if isPackage {
		code = packageAll(form, in, a.out)
		if c := writeNotice(a.out); c != 0 {
			code = c
		}
		return code
	}
	if len(in.lexers) > 0 {
		switch a.cmd {
		case "go":
			code = goAll(in, a.out)
		case "compact":
			code = compactAll(in, a.all, a.out)
		case "c":
			code = cAll(in, a.out, a.codeStates)
		case "js":
			code = jsAll(in, a.out)
		case "dump":
			code = dumpAll(in, a.out)
		}
	}
	if c := cssAll(in.themes, a.out); c != 0 {
		code = c
	}
	if c := writeNotice(a.out); c != 0 {
		code = c
	}
	return code
}

// dumpAll writes the listing of every lexer of in under out.
func dumpAll(in *inputs, out string) syscall.Errno {
	files, code := admit(in.lexers, baseName, nil)
	if c := eachFile(files, func(file string) (syscall.Errno, error) {
		return dumpOne(file, out, in.imp)
	}); c != 0 {
		code = c
	}
	return code
}

// goAll writes every lexer of in as Go, each a package in a directory of
// its own under out, since the files share names.
func goAll(in *inputs, out string) syscall.Errno {
	dirOf := func(file string) string { return cName(baseName(file)) }
	files, code := admit(in.lexers, dirOf, nil)
	if c := eachFile(files, func(file string) (syscall.Errno, error) {
		l, errno, err := readLexerFile(file, in.imp)
		if err != nil {
			return errno, err
		}
		src, err := writeGo(l, goPackage(dirOf(file)))
		if err != nil {
			return syscall.EINVAL, err
		}
		dir := filepath.Join(out, dirOf(file))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return errnoOf(err), err
		}
		if err := os.WriteFile(filepath.Join(dir, "lexer.go"), src, 0o644); err != nil {
			return errnoOf(err), err
		}
		return 0, nil
	}); c != 0 {
		code = c
	}
	return code
}

// cAll writes every lexer of in as C under out, with the runtime, its
// tables and the registry of the lexers written. Two files of one C name,
// or of the name of a runtime file, are trouble, and the first in order is
// written. Automata of at most codeStates states are written as code.
func cAll(in *inputs, out string, codeStates int) syscall.Errno {
	files, code := admit(in.lexers, func(f string) string { return cName(baseName(f)) }, cReserved)
	var mu sync.Mutex
	var written []cEntry
	if c := eachFile(files, func(file string) (syscall.Errno, error) {
		l, errno, err := readLexerFile(file, in.imp)
		if err != nil {
			return errno, err
		}
		e, err := writeCLexer(out, baseName(file), l, codeStates)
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
	r, err := openInput(file)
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
	w, err := os.Create(filepath.Join(out, baseName(file)+".rlx"))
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
