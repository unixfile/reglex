// main FILE: print a Go file in colour.
package main

import (
	"fmt"
	"os"

	"github.com/alecthomas/chroma/v3/formatters"
	"github.com/alecthomas/chroma/v3/styles"
	golexer "github.com/unixfile/reglex-go/go"
	"github.com/unixfile/reglex/rt/tty"
)

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: main FILE")
	}
	text, err := os.ReadFile(os.Args[1])
	if err != nil {
		return err
	}
	w, err := tty.New(formatters.TTY256, styles.Get("monokai"))
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(w.Append(nil, golexer.Lexer, string(text)))
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
