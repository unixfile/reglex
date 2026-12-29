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

func corpusSources(t testing.TB) []corpusSource {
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

// corpusFile is a file of a project, for a language.
type corpusFile struct {
	path string
	hash uint64
}

// corpusFiles gives each language's files in dir, which
// testdata/corpus/fetch.sh fetches the projects into, in the order of a
// hash of their paths, so every run takes the same and they are spread
// over the projects. It counts the files longer than corpusMaxBytes,
// which it leaves out.
func corpusFiles(t testing.TB, dir string, pairs []*pair) (files map[*pair][]corpusFile, large int) {
	byName := map[string]*pair{}
	for _, p := range pairs {
		byName[p.mine.name] = p
	}
	files = map[*pair][]corpusFile{}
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
			files[p] = append(files[p], corpusFile{path, h.Sum64()})
			return nil
		})
		if err != nil {
			t.Fatalf("%s: %v", s.repo, err)
		}
	}
	for _, fs := range files {
		slices.SortFunc(fs, func(a, b corpusFile) int {
			return cmp.Or(cmp.Compare(a.hash, b.hash), cmp.Compare(a.path, b.path))
		})
	}
	return files, large
}

// corpusTexts gives the texts of files, in order, without those that are
// not UTF-8 or that came before, until enough holds of the texts so far.
// It counts the files that are not UTF-8.
func corpusTexts(t testing.TB, dir string, files []corpusFile, enough func([]sample) bool) (out []sample, notText int) {
	seen := map[string]bool{}
	for _, f := range files {
		if enough(out) {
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
		if seen[string(b)] {
			continue
		}
		seen[string(b)] = true
		rel, _ := filepath.Rel(dir, f.path)
		out = append(out, sample{rel, string(b)})
	}
	return out, notText
}

// envCount gives the number the environment variable name holds, or def.
func envCount(t testing.TB, name string, def int) int {
	v := os.Getenv(name)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		t.Fatalf("%s: %q is no positive number", name, v)
	}
	return n
}

// TestWriteTexts writes texts of each language into REGLEX_TEXTS/LANGUAGE, at
// least REGLEX_TEXTS_BYTES of each where the corpus has as much. gcc records a
// profile on them for ludicrous/package.py.
func TestWriteTexts(t *testing.T) {
	out, dir := os.Getenv("REGLEX_TEXTS"), os.Getenv("REGLEX_CORPUS")
	if out == "" || dir == "" {
		t.Skip("REGLEX_TEXTS or REGLEX_CORPUS names no directory")
	}
	least := envCount(t, "REGLEX_TEXTS_BYTES", 2_500_000)
	pairs, _ := load()
	files, _ := corpusFiles(t, dir, pairs)
	for _, p := range pairs {
		size, seen := 0, 0
		texts, _ := corpusTexts(t, dir, files[p], func(s []sample) bool {
			for ; seen < len(s); seen++ {
				size += len(s[seen].text)
			}
			return size >= least
		})
		checkCorpusSum(t, fmt.Sprintf("bytes=%d", least), p.file, texts)
		if len(texts) == 0 {
			continue
		}
		to := filepath.Join(out, p.file)
		if err := os.MkdirAll(to, 0o755); err != nil {
			t.Fatal(err)
		}
		for i, x := range texts {
			if err := os.WriteFile(filepath.Join(to, fmt.Sprintf("%05d", i)), []byte(x.text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// TestCorpus compares each language with chroma on files of real
// projects, which testdata/corpus/fetch.sh fetches into the directory
// REGLEX_CORPUS names. It takes at most REGLEX_CORPUS_FILES files of a
// language, by default 40.
func TestCorpus(t *testing.T) {
	dir := os.Getenv("REGLEX_CORPUS")
	if dir == "" {
		t.Skip("REGLEX_CORPUS names no directory")
	}
	limit := envCount(t, "REGLEX_CORPUS_FILES", 40)
	pairs, _ := load()
	files, large := corpusFiles(t, dir, pairs)
	var jobs []job
	var none []string
	notText := 0
	for _, p := range pairs {
		texts, bad := corpusTexts(t, dir, files[p], func(s []sample) bool { return len(s) == limit })
		notText += bad
		checkCorpusSum(t, fmt.Sprintf("files=%d", limit), p.file, texts)
		for _, s := range texts {
			jobs = append(jobs, job{p, s})
		}
		if len(texts) == 0 {
			none = append(none, p.file)
		}
	}
	t.Logf("%d of %d languages have files; %d files over %d bytes and %d not UTF-8 left out; none for %v",
		len(pairs)-len(none), len(pairs), large, corpusMaxBytes, notText, none)
	record(t, "files_of_a_language", limit)
	record(t, "languages", len(pairs)-len(none))
	record(t, "no_files", strings.Join(none, " "))
	noSample := 0
	for _, p := range pairs {
		if p.texts == nil && len(files[p]) > 0 {
			noSample++
		}
	}
	record(t, "languages_without_a_sample", noSample)
	if t.Failed() {
		return
	}
	compareAll(t, jobs)
}
