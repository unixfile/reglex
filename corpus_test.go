package main

import (
	"bufio"
	"cmp"
	"fmt"
	"hash/fnv"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
)

// corpusMaxBytes is the longest file TestCorpus takes: chroma takes
// minutes on some larger ones.
const corpusMaxBytes = 100_000

// corpusSource is a line of testdata/corpus/SOURCES.
type corpusSource struct {
	repo  string
	names string // the directory whose subdirectories name languages, or ""
}

func corpusSources(t *testing.T) []corpusSource {
	f, err := os.Open("testdata/corpus/SOURCES")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []corpusSource
	for sc := bufio.NewScanner(f); sc.Scan(); {
		w := strings.Fields(sc.Text())
		if len(w) == 0 || w[0] == "#" {
			continue
		}
		if len(w) != 3 {
			t.Fatalf("SOURCES: %q has %d fields, want 3", sc.Text(), len(w))
		}
		s := corpusSource{repo: w[0], names: w[2]}
		if s.names == "-" {
			s.names = ""
		}
		out = append(out, s)
	}
	return out
}

// corpusLexer gives chroma's lexer for the file at rel in a project: the
// one its directory names where the project sorts files by language, else
// the one for its name.
func corpusLexer(s corpusSource, rel string) chroma.Lexer {
	if s.names == "" {
		return lexers.Match(filepath.Base(rel))
	}
	in, ok := strings.CutPrefix(rel, s.names+"/")
	if !ok {
		return nil
	}
	lang, _, ok := strings.Cut(in, "/")
	if !ok {
		return nil
	}
	return lexers.Get(lang)
}

// TestCorpus compares each language with chroma on files of real
// projects, which testdata/corpus/fetch.sh fetches into the directory
// REGLEX_CORPUS names. It takes at most REGLEX_CORPUS_FILES files of a
// language, by default 40, spread over the projects by a hash of their
// paths, so every run takes the same.
func TestCorpus(t *testing.T) {
	dir := os.Getenv("REGLEX_CORPUS")
	if dir == "" {
		t.Skip("REGLEX_CORPUS names no directory")
	}
	limit := 40
	if v := os.Getenv("REGLEX_CORPUS_FILES"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			t.Fatalf("REGLEX_CORPUS_FILES: %q is no positive number", v)
		}
		limit = n
	}
	pairs, _ := load()
	byName := map[string]*pair{}
	for _, p := range pairs {
		byName[p.mine.name] = p
	}
	type file struct {
		path string
		hash uint64
	}
	files := map[*pair][]file{}
	large := 0
	for _, s := range corpusSources(t) {
		root := filepath.Join(dir, strings.ReplaceAll(s.repo, "/", "_"))
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			l := corpusLexer(s, rel)
			if l == nil {
				return nil
			}
			p := byName[l.Config().Name]
			if p == nil {
				return nil
			}
			if info, err := d.Info(); err != nil {
				return err
			} else if info.Size() > corpusMaxBytes {
				large++
				return nil
			}
			h := fnv.New64a()
			fmt.Fprintf(h, "%s/%s", s.repo, rel)
			files[p] = append(files[p], file{path, h.Sum64()})
			return nil
		})
		if err != nil {
			t.Fatalf("%s: %v", s.repo, err)
		}
	}
	var jobs []job
	var none []string
	seen := map[string]bool{}
	notText := 0
	for _, p := range pairs {
		fs := files[p]
		slices.SortFunc(fs, func(a, b file) int {
			return cmp.Or(cmp.Compare(a.hash, b.hash), cmp.Compare(a.path, b.path))
		})
		n := 0
		for _, f := range fs {
			if n == limit {
				break
			}
			b, err := os.ReadFile(f.path)
			if err != nil {
				t.Fatal(err)
			}
			if !utf8.Valid(b) {
				notText++
				continue
			}
			key := p.file + "\x00" + string(b)
			if seen[key] {
				continue
			}
			seen[key] = true
			rel, _ := filepath.Rel(dir, f.path)
			jobs = append(jobs, job{p, sample{rel, string(b)}})
			n++
		}
		if n == 0 {
			none = append(none, p.file)
		}
	}
	t.Logf("%d of %d languages have files; %d files over %d bytes and %d not UTF-8 left out; none for %v",
		len(pairs)-len(none), len(pairs), large, corpusMaxBytes, notText, none)
	compareAll(t, jobs)
}
