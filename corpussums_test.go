package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// corpusSum is a line of testdata/corpus/SUMS: the texts a run takes for a
// language.
type corpusSum struct {
	texts, bytes int
	sha256       string
}

// sumTexts sums texts and their paths, in order.
func sumTexts(texts []sample) corpusSum {
	h := sha256.New()
	s := corpusSum{texts: len(texts)}
	for _, x := range texts {
		fmt.Fprintf(h, "%s\x00%d\x00%s", x.file, len(x.text), x.text)
		s.bytes += len(x.text)
	}
	s.sha256 = fmt.Sprintf("%x", h.Sum(nil))
	return s
}

// corpusSums reads testdata/corpus/SUMS: the sums by selection, eg files=40,
// and XML file.
var corpusSums = sync.OnceValues(func() (map[string]map[string]corpusSum, error) {
	f, err := os.Open("testdata/corpus/SUMS")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]map[string]corpusSum{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if line := sc.Text(); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var sel, lang string
		var s corpusSum
		if _, err := fmt.Sscanf(sc.Text(), "%s %d %d %s %s", &sel, &s.texts, &s.bytes, &s.sha256, &lang); err != nil {
			return nil, fmt.Errorf("SUMS: %q: %w", sc.Text(), err)
		}
		if out[sel] == nil {
			out[sel] = map[string]corpusSum{}
		}
		out[sel][lang] = s
	}
	return out, sc.Err()
})

// notSummed are the languages that SUMS leaves out, since only some builds
// have them. bench/run.sh copies this file into older commits, so it uses
// nothing of the other tests that those may lack.
var notSummed []string

// checkCorpusSum fails when the texts a run takes for the language of the
// XML file lang are not those testdata/corpus/SUMS has for the selection,
// eg files=40. A selection SUMS does not have is not checked, and it says
// so.
func checkCorpusSum(t testing.TB, selection, lang string, texts []sample) {
	t.Helper()
	if slices.Contains(notSummed, lang) {
		return
	}
	sums, err := corpusSums()
	if err != nil {
		t.Fatal(err)
	}
	if sums[selection] == nil {
		t.Logf("SUMS has no %s: the files of %s are not checked", selection, lang)
		return
	}
	if err := compareSum(sums[selection], lang, texts); err != nil {
		t.Errorf("the corpus is not the one of testdata/corpus/SUMS, fetch it again into an empty directory: %s, %v", selection, err)
	}
}

// compareSum gives an error when texts are not those sums has for lang.
func compareSum(sums map[string]corpusSum, lang string, texts []sample) error {
	want, ok := sums[lang]
	if !ok && len(texts) == 0 {
		return nil
	}
	if got := sumTexts(texts); got != want {
		return fmt.Errorf("%s: %d texts of %d bytes with sum %.12s, want %d of %d with %.12s",
			lang, got.texts, got.bytes, got.sha256, want.texts, want.bytes, want.sha256)
	}
	return nil
}

// TestCompareSum checks that a corpus with one text changed, renamed,
// missing or added is told from the one summed.
func TestCompareSum(t *testing.T) {
	texts := []sample{{"o_p/a.go", "package a\n"}, {"o_p/b.go", "package b\n"}}
	sums := map[string]corpusSum{"go": sumTexts(texts)}
	for _, c := range []struct {
		name, lang string
		texts      []sample
		same       bool
	}{
		{"same", "go", []sample{{"o_p/a.go", "package a\n"}, {"o_p/b.go", "package b\n"}}, true},
		{"changed", "go", []sample{texts[0], {"o_p/b.go", "package c\n"}}, false},
		{"renamed", "go", []sample{texts[0], {"o_p/c.go", "package b\n"}}, false},
		{"moved bytes", "go", []sample{{"o_p/a.go", "package a\np"}, {"o_p/b.go", "ackage b\n"}}, false},
		{"missing", "go", texts[:1], false},
		{"none", "go", nil, false},
		{"new language", "c", texts, false},
		{"no language", "c", nil, true},
	} {
		if err := compareSum(sums, c.lang, c.texts); (err == nil) != c.same {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// corpusBytes gives the texts of files that hold at least the given number
// of bytes, or all there are, and their size.
func corpusBytes(t testing.TB, dir string, files []corpusFile, least int) (texts []sample, size int) {
	sizeOf := func(s []sample) (n int) {
		for _, x := range s {
			n += len(x.text)
		}
		return n
	}
	texts, _ = corpusTexts(t, dir, files, func(s []sample) bool { return sizeOf(s) >= least })
	return texts, sizeOf(texts)
}

// TestCorpusBytes checks that the size takes in the last file, whether the
// files run out or are enough.
func TestCorpusBytes(t *testing.T) {
	dir := t.TempDir()
	var files []corpusFile
	for _, text := range []string{"one", "three", "seven77"} {
		path := filepath.Join(dir, text)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, corpusFile{path: path})
	}
	for _, c := range []struct{ least, texts, size int }{{1, 1, 3}, {4, 2, 8}, {15, 3, 15}, {100, 3, 15}} {
		if texts, size := corpusBytes(t, dir, files, c.least); len(texts) != c.texts || size != c.size {
			t.Errorf("at least %d: %d texts of %d bytes, want %d of %d", c.least, len(texts), size, c.texts, c.size)
		}
	}
}

// TestCorpusSums checks the files in REGLEX_CORPUS that BenchmarkCorpus and
// TestCorpus take, with 40 and with 600 files a language, against
// testdata/corpus/SUMS. With REGLEX_CORPUS_SUMS it writes the sums to the
// file that names instead, for a new SOURCES or chroma.
func TestCorpusSums(t *testing.T) {
	dir := os.Getenv("REGLEX_CORPUS")
	if dir == "" {
		t.Skip("REGLEX_CORPUS names no directory")
	}
	out := os.Getenv("REGLEX_CORPUS_SUMS")
	pairs, _ := load()
	files, _ := corpusFiles(t, dir, pairs)
	var lines []string
	add := func(selection, lang string, texts []sample) {
		if out == "" {
			checkCorpusSum(t, selection, lang, texts)
		} else if len(texts) > 0 {
			s := sumTexts(texts)
			lines = append(lines, fmt.Sprintf("%s %d %d %s %s\n", selection, s.texts, s.bytes, s.sha256, lang))
		}
	}
	for _, p := range pairs {
		texts, _ := corpusBytes(t, dir, files[p], 1_000_000)
		add("bytes=1000000", p.file, texts)
		for _, n := range []int{40, 600} {
			texts, _ := corpusTexts(t, dir, files[p], func(s []sample) bool { return len(s) == n })
			add(fmt.Sprintf("files=%d", n), p.file, texts)
		}
	}
	if out == "" {
		return
	}
	slices.Sort(lines)
	head := "# The files a run takes from the projects of SOURCES, checked before it uses\n" +
		"# them: how it picks them, texts, bytes, the sha256 of their paths and texts,\n" +
		"# and the XML file of the language. TestCorpusSums writes this file.\n"
	if err := os.WriteFile(out, []byte(head+strings.Join(lines, "")), 0o644); err != nil {
		t.Fatal(err)
	}
}
