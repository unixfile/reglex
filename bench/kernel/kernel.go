// kernel [-check] ENGINE DIR: write every file under DIR as HTML in memory,
// on all processors, with ENGINE, chroma or reglex. A file is read, its lexer
// chosen by its name, and its HTML written with classes. A file without a
// lexer is escaped as plain text. The time covers all of it, the list of files
// included. A file that an engine gives an error for is written as plain text and
// counted. With -check it compares the HTML of the two engines instead, where
// chroma's tokens of one type beside each other are merged as reglex does.
// The engine drop writes nothing: it takes the files out of the page cache.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"html"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/alecthomas/chroma/v3"
	chromahtml "github.com/alecthomas/chroma/v3/formatters/html"
	"github.com/alecthomas/chroma/v3/lexers"
	"github.com/alecthomas/chroma/v3/styles"

	ludicrous "github.com/unixfile/reglex-ludicrous"
	"github.com/unixfile/reglex/rt"
	reglexhtml "github.com/unixfile/reglex/rt/html"
)

type file struct {
	path string
	size int64
}

type room struct {
	spans []ludicrous.Span
	out   []byte
	buf   bytes.Buffer
}

var formatter = chromahtml.New(chromahtml.WithClasses(true))

func plain(r *room, text []byte) []byte {
	r.buf.Reset()
	r.buf.WriteString(html.EscapeString(string(text)))
	return r.buf.Bytes()
}

// merged is chroma.Coalesce, which starts a new token after 8 kB, without that.
func merged(it iter.Seq[chroma.Token]) iter.Seq[chroma.Token] {
	return func(yield func(chroma.Token) bool) {
		var b strings.Builder
		var typ chroma.TokenType
		for t := range it {
			if t.Value == "" {
				continue
			}
			if b.Len() > 0 && t.Type != typ {
				if !yield(chroma.Token{Type: typ, Value: b.String()}) {
					return
				}
				b.Reset()
			}
			typ = t.Type
			b.WriteString(t.Value)
		}
		if b.Len() > 0 {
			yield(chroma.Token{Type: typ, Value: b.String()})
		}
	}
}

func withChroma(r *room, name string, text []byte, merge bool) ([]byte, bool, error) {
	l := lexers.Match(name)
	if l == nil {
		return plain(r, text), false, nil
	}
	it, err := l.Tokenise(string(text))
	if err != nil {
		return plain(r, text), false, err
	}
	if merge {
		it = merged(it)
	}
	r.buf.Reset()
	if err := formatter.Format(&r.buf, styles.Fallback, it); err != nil {
		return plain(r, text), false, err
	}
	return r.buf.Bytes(), true, nil
}

func withReglex(r *room, name string, text []byte, merge bool) ([]byte, bool, error) {
	c := ludicrous.Match(name)
	if c == nil {
		return plain(r, text), false, nil
	}
	l, ok := c.(*ludicrous.Lexer)
	if !ok {
		return withChroma(r, name, text, merge)
	}
	src, spans, err := l.SpansAppend(r.spans[:0], unsafe.String(unsafe.SliceData(text), len(text)))
	if err != nil {
		return plain(r, text), false, err
	}
	r.spans = spans
	var s []rt.Span
	if len(spans) > 0 {
		s = unsafe.Slice((*rt.Span)(unsafe.Pointer(&spans[0])), len(spans))
	}
	r.out = reglexhtml.AppendSpans(r.out[:0], src, s)
	return r.out, true, nil
}

// drop asks the system to take a file out of the page cache.
func drop(path string) error {
	const dontNeed = 4 // POSIX_FADV_DONTNEED
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, _, e := syscall.Syscall6(syscall.SYS_FADVISE64, f.Fd(), 0, 0, dontNeed, 0, 0); e != 0 {
		return e
	}
	return nil
}

func main() {
	check := flag.Bool("check", false, "compare the engines")
	flag.Parse()
	engine, dir := flag.Arg(0), flag.Arg(1)
	begin := time.Now()
	var files []file
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			i, err := d.Info()
			if err != nil {
				return err
			}
			files = append(files, file{path, i.Size()})
		}
		return err
	})
	if err != nil {
		panic(err)
	}
	if engine == "drop" {
		for _, f := range files {
			if err := drop(f.path); err != nil {
				panic(err)
			}
		}
		return
	}
	slices.SortFunc(files, func(a, b file) int { return int(b.size - a.size) })
	var next, read, written, coloured, colouredBytes, failed, compared, differ atomic.Int64
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			var r, r2 room
			for i := next.Add(1) - 1; i < int64(len(files)); i = next.Add(1) - 1 {
				text, err := os.ReadFile(files[i].path)
				if err != nil {
					panic(err)
				}
				name := filepath.Base(files[i].path)
				var out []byte
				var ok bool
				begin := time.Now()
				if engine == "chroma" {
					out, ok, err = withChroma(&r, name, text, *check)
				} else {
					out, ok, err = withReglex(&r, name, text, *check)
				}
				read.Add(int64(len(text)))
				written.Add(int64(len(out)))
				if ok {
					coloured.Add(1)
					colouredBytes.Add(int64(len(text)))
				}
				fail := func(engine string, err error) {
					failed.Add(1)
					fmt.Printf("%s fails: %s: %.150s\n", engine, files[i].path, strings.SplitN(err.Error(), "\n", 2)[0])
				}
				if err != nil {
					fail(engine, err)
				}
				if d := time.Since(begin); d > 5*time.Second {
					fmt.Printf("%s took %.1f s: %s\n", engine, d.Seconds(), files[i].path)
				}
				if *check {
					want, _, err2 := withChroma(&r2, name, text, true)
					if err2 != nil {
						fail("chroma", err2)
					}
					if err != nil || err2 != nil {
						continue
					}
					compared.Add(1)
					if !bytes.Equal(out, want) {
						if differ.Add(1) <= 20 {
							fmt.Println("differs:", files[i].path)
						}
					}
				}
			}
		})
	}
	wg.Wait()
	d := time.Since(begin).Seconds()
	fmt.Printf("%s: %.2f s, %d files, %.0f MB, %d coloured, %.0f MB, %.0f MB of HTML, %d threads, %d failed", engine, d, len(files), float64(read.Load())/1e6, coloured.Load(), float64(colouredBytes.Load())/1e6, float64(written.Load())/1e6, runtime.GOMAXPROCS(0), failed.Load())
	if *check {
		fmt.Printf(", %d compared, %d differ", compared.Load(), differ.Load())
	}
	fmt.Println()
	if differ.Load() > 0 {
		os.Exit(5)
	}
}
