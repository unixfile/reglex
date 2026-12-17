// Reglex turns one of chroma's XML lexers, on stdin, into a list of
// about a dozen instructions and prints it. See README.md.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"syscall"
)

var atNames = []string{"line-start", "line-end", "text-start", "text-end", "last-line-end", "rule-start", "word-edge", "no-word-edge"}

func (c *class) String() string {
	switch {
	case c.set != nil:
		return c.set.String()
	case c.other:
		return fmt.Sprintf("not %q", c.ch)
	case c.ch < 0:
		return "none"
	}
	return fmt.Sprintf("%q", c.ch)
}

func (in *inst) String() string {
	s := ""
	switch in.op {
	case opChar:
		s = "char " + in.class.String()
	case opSplit:
		s = fmt.Sprintf("split %d, %d", in.x, in.y)
	case opJmp:
		s = fmt.Sprintf("jmp %d", in.x)
	case opMatch:
		s = "match"
	case opSave:
		s = fmt.Sprintf("save r%d", in.x)
	case opCap:
		s = fmt.Sprintf("group %d from r%d", in.x, in.y)
	case opMoved:
		s = fmt.Sprintf("moved r%d, %d", in.x, in.y)
	case opLook:
		s = fmt.Sprintf("look %d, %d", in.x, in.y)
		if in.not {
			s = fmt.Sprintf("look-not %d, %d", in.x, in.y)
		}
	case opCut:
		s = fmt.Sprintf("cut %d, %d", in.x, in.y)
	case opSame:
		s = fmt.Sprintf("same %d", in.x)
	case opAt:
		s = "at " + atNames[in.x]
	}
	if in.back {
		s += " back"
	}
	if in.fold {
		s += " fold"
	}
	return s
}

func (e *emitter) print(group int) {
	switch e.kind {
	case "token":
		fmt.Printf("    emit %d %s\n", group, e.typ)
	case "usingself":
		fmt.Printf("    call %d self %s\n", group, e.name)
	case "using":
		fmt.Printf("    call %d %s\n", group, e.name)
	default:
		for i, k := range e.kids {
			if e.kind == "usingbygroup" && i == e.code-1 {
				fmt.Printf("    call %d named-by %d, else\n", i+1, e.lexer)
			}
			k.print(i + 1)
		}
	}
}

const usage = `Usage:
  reglex [-C DIR] < FILE
  reglex gen [-C DIR] [--package=NAME] < FILE

Reads one of chroma's XML lexer files and prints its instructions, or
with gen, a Go file of the lexer for package NAME [default: lexers].

Options:
  -C DIR          Find imported lexers among the XML files in DIR.
  --package=NAME  Name the Go package.
`

func main() {
	args := os.Args[1:]
	gen := len(args) > 0 && args[0] == "gen"
	if gen {
		args = args[1:]
	}
	dir, pkg := ".", "lexers"
	for len(args) > 0 {
		switch a := args[0]; {
		case a == "-C" && len(args) > 1:
			dir, args = args[1], args[1:]
		case gen && strings.HasPrefix(a, "--package="):
			pkg = strings.TrimPrefix(a, "--package=")
		case a == "-h" || a == "--help":
			fmt.Print(usage)
			return
		default:
			fmt.Fprintf(os.Stderr, "E%d: unknown argument: %s\n%s", syscall.EINVAL, a, usage)
			os.Exit(int(syscall.EINVAL))
		}
		args = args[1:]
	}
	l, err := readLexer(os.Stdin, dirImporter(dir))
	if err != nil {
		fmt.Fprintf(os.Stderr, "E%d: %v\n", syscall.EINVAL, err)
		os.Exit(int(syscall.EINVAL))
	}
	if gen {
		src, err := writeGo(l, pkg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "E%d: %v\n", syscall.EINVAL, err)
			os.Exit(int(syscall.EINVAL))
		}
		os.Stdout.Write(src)
		return
	}
	names := []string{}
	for s := range l.states {
		names = append(names, s)
	}
	slices.Sort(names)
	for _, s := range names {
		fmt.Printf("state %s\n", s)
		for _, ru := range l.states[s] {
			fmt.Printf("  rule %s\n", strings.ReplaceAll(ru.pattern, "\n", `\n`))
			for i := range ru.prog.code {
				fmt.Printf("%4d  %s\n", i, &ru.prog.code[i])
			}
			for _, mv := range ru.moves {
				if mv.pop > 0 {
					fmt.Printf("    pop %d\n", mv.pop)
				} else if mv.state == "" {
					fmt.Printf("    push %s\n", s)
				} else {
					fmt.Printf("    push %s\n", mv.state)
				}
			}
			if ru.emit != nil {
				ru.emit.print(0)
			}
		}
	}
}
