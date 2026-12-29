// Build writes reglex's page: a directory of files for any plain file
// server. doc/site.md describes it.
package main

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const usage = `Usage:
  site [--archives=DIR] [--from=PAGE] [--fonts=DIR] [--time=EPOCH]
       [--figures=FILE] [--commit=REV] [--] REGLEX OUT
  site -h | --help

Writes the page into the new directory OUT, with the lexers and themes that
the command REGLEX writes. It runs from the root of reglex's repository. The
archives of the languages take half an hour of CPU time.

Options:
  --archives=DIR  Take the archives that release.sh wrote into DIR along,
                  for the page to link to.
  --from=PAGE     Take the lexers and their archives from PAGE, a page
                  written before. For work on the look of the page.
  --fonts=DIR     Keep the fonts in DIR, and fetch those it lacks
                  [default: site/fonts].
  --time=EPOCH    Date the files in the archives so [default: 0].
  --figures=FILE  Take the speeds from FILE [default: doc/bench.md].
  --commit=REV    Name REV as the commit of the page itself, where REGLEX
                  is of another.
  -h --help       Show this screen.
`

// Cloudflare Pages takes at most this for a file, and this many files on its
// free plan.
const (
	maxBytes = 25 << 20
	maxFiles = 20000
)

// fail is an error with the errno to exit with.
type fail struct {
	code syscall.Errno
	msg  string
}

func (f fail) Error() string { return f.msg }

func failf(code syscall.Errno, format string, a ...any) error {
	return fail{code, fmt.Sprintf(format, a...)}
}

type options struct {
	reglex, out, archives, from, fonts string
	figures, commit                    string
	time                               time.Time
	help                               bool
	// The languages whose archives a test wants filled, or all of them. The
	// others hold their VERSION alone.
	only []string
}

func parse(argv []string) (options, error) {
	o := options{fonts: "site/fonts", figures: "doc/bench.md", time: time.Unix(0, 0)}
	var words []string
	for i := 0; i < len(argv); i++ {
		name, value, eq := strings.Cut(argv[i], "=")
		switch name {
		case "-h", "--help":
			return options{help: true}, nil
		case "--archives", "--from", "--fonts", "--time", "--figures", "--commit":
			if !eq {
				if i++; i == len(argv) {
					return o, failf(syscall.EINVAL, "%s needs a value", name)
				}
				value = argv[i]
			}
			switch name {
			case "--archives":
				o.archives = value
			case "--from":
				o.from = value
			case "--fonts":
				o.fonts = value
			case "--figures":
				o.figures = value
			case "--commit":
				o.commit = value
			case "--time":
				n, err := strconv.ParseInt(value, 10, 64)
				if err != nil {
					return o, failf(syscall.EINVAL, "--time takes seconds, not %q", value)
				}
				o.time = time.Unix(n, 0)
			}
		case "--":
			words = append(words, argv[i+1:]...)
			i = len(argv)
		default:
			if strings.HasPrefix(argv[i], "-") {
				return o, failf(syscall.EINVAL, "unknown flag: %s", argv[i])
			}
			words = append(words, argv[i])
		}
	}
	if len(words) != 2 {
		return o, failf(syscall.EINVAL, "give REGLEX and OUT")
	}
	o.reglex, o.out = words[0], words[1]
	return o, nil
}

func main() {
	o, err := parse(os.Args[1:])
	if err == nil && o.help {
		fmt.Print(usage)
		return
	}
	bad := err != nil
	if err == nil {
		err = build(o)
	}
	if err != nil {
		code := syscall.EIO
		var f fail
		if errors.As(err, &f) {
			code = f.code
		} else {
			errors.As(err, &code)
		}
		fmt.Fprintf(os.Stderr, "E%d: %v\n", code, err)
		if bad {
			fmt.Fprint(os.Stderr, usage)
		}
		os.Exit(int(code))
	}
}

// language is one lexer of the page.
type language struct {
	File    string // the name of its files, eg c_ for C#
	XML     string // chroma's name of it, eg c#, which reglex takes
	Name    string
	Aliases []string
	Globs   []string
	JS, C   int // the bytes of its archives
}

// Find is what the page's search looks through.
func (l language) Find() string {
	return strings.ToLower(strings.Join(append(append([]string{l.Name, l.XML}, l.Aliases...), l.Globs...), " "))
}

// Names are the names that a call to it may use, for the page's resolver.
func (l language) Names() string {
	return strings.ToLower(strings.Join(append([]string{l.Name}, l.Aliases...), "|"))
}

// theme is one of chroma's themes.
type theme struct {
	Name     string
	Dark     bool
	Unfit    bool              // left out of the menu
	Back, On string            // the background, and the colour of plain text
	Rules    map[string]string // the classes of each declaration
}

// archive is a file of a release.
type archive struct {
	File, Label string
	Bytes       int
}

type page struct {
	URL, Rev, Short, Version, Chroma string
	Pushed                           bool
	Commit, CommitShort              string // of the page, if REGLEX is of another
	GoTimes, CTimes, Over            string // in CPU cycles
	GoFaster, CFaster                string // by wall time
	SpansTimes                       string // in CPU cycles, of SpansAppend
	Speed                            map[string]speed
	Letters                          []letter
	Languages                        int
	Themes                           []theme
	Commands                         []archive
	AllJS, AllC, AllThemes           archive
	Text, Lang                       string // of the example shown first
	Light, Dark                      theme
	Snippets                         map[string]string
}

// speed is of one way to use reglex, by wall time.
type speed struct{ MB, Times string }

type letter struct {
	Letter string
	Langs  []language
}

const (
	firstLang  = "rust"
	lightTheme = "modus-operandi"
	darkTheme  = "modus-vivendi"
)

func build(o options) error {
	if _, err := os.Stat("site/index.html"); err != nil {
		return failf(syscall.ENOENT, "not at the root of reglex's repository: %v", err)
	}
	reglex, err := filepath.Abs(o.reglex)
	if err != nil {
		return err
	}
	if err := os.Mkdir(o.out, 0o755); err != nil {
		return err
	}
	for _, dir := range []string{"js", "dl", "fonts"} {
		if err := os.Mkdir(filepath.Join(o.out, dir), 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.MkdirTemp("", "reglex-site-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	version, err := exec.Command(reglex, "-V").Output()
	if err != nil {
		return fmt.Errorf("%s -V: %w", reglex, err)
	}
	p := page{Snippets: map[string]string{}}
	p.readVersion(string(version))
	if o.commit != p.Rev {
		p.Commit, p.CommitShort = o.commit, o.commit[:min(7, len(o.commit))]
	}
	if err := p.readFigures(o.figures); err != nil {
		return err
	}
	if err := p.readSnippets("site/snippets"); err != nil {
		return err
	}

	langs, err := writeLexers(reglex, tmp, o)
	if err != nil {
		return err
	}
	if o.from != "" {
		err = takeFrom(filepath.Join(o.from, "dl"), filepath.Join(o.out, "dl"), p.Version, langs)
	} else {
		err = writeArchives(reglex, tmp, o, &p, version, langs)
	}
	if err != nil {
		return err
	}
	p.Languages = len(langs)
	p.Letters = byLetter(langs)
	if p.Themes, err = writeThemes(filepath.Join(tmp, "all"), o.out); err != nil {
		return err
	}
	if p.AllThemes, err = packThemes(tmp, o, &p, version); err != nil {
		return err
	}
	for _, t := range p.Themes {
		switch t.Name {
		case lightTheme:
			p.Light = t
		case darkTheme:
			p.Dark = t
		}
	}
	examples, err := writeExamples(langs, o.out)
	if err != nil {
		return err
	}
	p.Lang, p.Text = firstLang, examples[firstLang]
	if o.archives != "" {
		if err := p.takeArchives(o.archives, filepath.Join(o.out, "dl")); err != nil {
			return err
		}
	}

	if err := fetchFonts(o.fonts, filepath.Join(o.out, "fonts")); err != nil {
		return err
	}
	for _, name := range []string{"style.css", "page.js", "downloads.js", "icon.svg", "404.html"} {
		if err := copyFile(filepath.Join("site", name), filepath.Join(o.out, name)); err != nil {
			return err
		}
	}
	if err := copyFile(filepath.Join(tmp, "all", "LICENSE.reglex"), filepath.Join(o.out, "LICENSE.reglex")); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(o.out, "VERSION"), version, 0o644); err != nil {
		return err
	}
	for _, name := range []string{"index.html", "downloads.html"} {
		if err := p.write(name, o.out); err != nil {
			return err
		}
	}
	return check(o.out)
}

// aRelease is what git describe says of a commit with a tag.
var aRelease = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// VersionURL is the release on GitHub, or the commit where there is none.
func (p page) VersionURL() string {
	if aRelease.MatchString(p.Version) {
		return p.URL + "/releases/tag/" + p.Version
	}
	return p.URL + "/tree/" + p.Rev
}

// readVersion takes the lines of reglex -V apart.
func (p *page) readVersion(text string) {
	p.Pushed = true
	for line := range strings.Lines(text) {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch k {
		case "url":
			p.URL = v
		case "rev":
			p.Rev, p.Short = v, v[:min(7, len(v))]
		case "version":
			p.Version = v
		case "chroma":
			p.Chroma = v
		case "pushed":
			p.Pushed = v != "no"
		}
	}
}

var figures = regexp.MustCompile(`Over (\d+) languages the generated Go takes a median (\d+) times fewer CPU cycles than chroma \S+ and the C (\d+) times fewer\. By wall time they are (\d+) and (\d+) times faster`)

var (
	spansTimes = regexp.MustCompile("`SpansAppend` takes (\\d+) times fewer than chroma")
	speedRow   = regexp.MustCompile(`(?m)^\| ([^|]+) \| (?:tokens|spans|HTML) \| (\d+) \| (\d+) \|`)
)

// ways are the rows of the doc's table of speeds that the page shows.
var ways = map[string]string{
	"go":             "reglex-go, `Tokenise`",
	"goSpans":        "reglex-go, `SpansAppend`",
	"ludicrous":      "reglex-ludicrous, `Tokenise`",
	"ludicrousSpans": "reglex-ludicrous, `SpansAppend`",
	"js":             "JavaScript, `spans`",
	"c":              "C",
}

// readFigures takes the speeds from the doc that presents them, so that the
// page never says another.
func (p *page) readFigures(doc string) error {
	b, err := os.ReadFile(doc)
	if err != nil {
		return err
	}
	m := figures.FindSubmatch(b)
	if m == nil {
		return failf(syscall.EINVAL, "%s does not give the median speeds in the words the page reads", doc)
	}
	p.Over, p.GoTimes, p.CTimes = string(m[1]), string(m[2]), string(m[3])
	p.GoFaster, p.CFaster = string(m[4]), string(m[5])
	if m = spansTimes.FindSubmatch(b); m == nil {
		return failf(syscall.EINVAL, "%s does not say how many times fewer cycles SpansAppend takes", doc)
	}
	p.SpansTimes = string(m[1])
	rows := map[string]speed{}
	for _, m := range speedRow.FindAllSubmatch(b, -1) {
		rows[string(m[1])] = speed{string(m[2]), string(m[3])}
	}
	p.Speed = map[string]speed{}
	for k, row := range ways {
		s, ok := rows[row]
		if !ok {
			return failf(syscall.EINVAL, "%s has no speed of %s", doc, row)
		}
		p.Speed[k] = s
	}
	return nil
}

// readSnippets reads the programs that the page shows under "Get started",
// with the version for the word VERSION.
func (p *page) readSnippets(dir string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return err
		}
		p.Snippets[strings.NewReplacer(".", "_", "-", "_").Replace(e.Name())] = strings.ReplaceAll(string(b), "VERSION", p.Version)
	}
	return nil
}

// Lines gives the lines of a snippet that holds commands.
func (p *page) Lines(name string) []string {
	return strings.Split(strings.TrimSpace(p.Snippets[name]), "\n")
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return failf(syscall.EIO, "%s %s: %v\n%s", filepath.Base(name), strings.Join(args, " "), err, out)
	}
	return nil
}

var (
	fromXML = regexp.MustCompile(`^// Code generated by reglex .*from (?:chroma's|the) XML file (.*)\.xml\b`)
	called  = regexp.MustCompile(`(?m)^export default lexer\("(?:[^"\\]|\\.)*", ("(?:[^"\\]|\\.)*"), (\[.*?\]), \{filenames: (\[.*?\]), aliasFilenames: (\[.*?\])`)
)

// writeLexers writes every lexer and theme into TMP/all, copies the lexers
// to OUT/js and gives the languages, sorted by name.
func writeLexers(reglex, tmp string, o options) ([]language, error) {
	styles, err := filepath.Glob("chroma/styles/*.xml")
	if err != nil {
		return nil, err
	}
	all := filepath.Join(tmp, "all")
	args, from := []string{"js", "--all", all}, all
	if o.from != "" {
		args, from = []string{"js", all}, filepath.Join(o.from, "js")
	}
	for _, s := range styles {
		args = append(args, "styles/"+strings.TrimSuffix(filepath.Base(s), ".xml"))
	}
	if err := run(reglex, args...); err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(from, "*.js"))
	if err != nil {
		return nil, err
	}
	var langs []language
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		base := filepath.Base(f)
		if base == "all.js" || base == "page.js" {
			continue // the page loads one lexer at a time, with a script of its own
		}
		if err := os.WriteFile(filepath.Join(o.out, "js", base), b, 0o644); err != nil {
			return nil, err
		}
		if base == "reglex.js" || base == "tables.js" {
			continue
		}
		xml, call := fromXML.FindSubmatch(b), called.FindSubmatch(b)
		if xml == nil || call == nil {
			return nil, failf(syscall.EINVAL, "%s: no lexer is found in it", base)
		}
		l := language{File: strings.TrimSuffix(base, ".js"), XML: string(xml[1])}
		var more []string
		for i, v := range []any{&l.Name, &l.Aliases, &l.Globs, &more} {
			if err := json.Unmarshal(call[i+1], v); err != nil {
				return nil, failf(syscall.EINVAL, "%s: %v", base, err)
			}
		}
		l.Globs = append(l.Globs, more...)
		langs = append(langs, l)
	}
	slices.SortFunc(langs, func(a, b language) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.File, b.File))
	})
	return langs, nil
}

func byLetter(langs []language) []letter {
	var out []letter
	for _, l := range langs {
		first := strings.ToUpper(l.Name[:1])
		if first < "A" || first > "Z" {
			first = "1"
		}
		if n := len(out); n == 0 || out[n-1].Letter != first {
			out = append(out, letter{Letter: first})
		}
		out[len(out)-1].Langs = append(out[len(out)-1].Langs, l)
	}
	return out
}

// takeFrom copies the archives of the languages from an earlier page of the
// same version.
func takeFrom(from, to, version string, langs []language) error {
	for i := range langs {
		l := &langs[i]
		for suffix, size := range map[string]*int{"js": &l.JS, "c": &l.C} {
			name := archiveName(l.File, version, suffix)
			b, err := os.ReadFile(filepath.Join(from, name))
			if err != nil {
				return err
			}
			*size = len(b)
			if err := os.WriteFile(filepath.Join(to, name), b, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// archiveName names the archive of one language, as release.sh names those
// of all.
func archiveName(file, version, target string) string {
	return file + "-" + version + "-" + target + ".tar.gz"
}

// writeArchives writes dl/FILE-VERSION-js.tar.gz and its C beside it of every
// language: what reglex writes for it alone, with VERSION.
func writeArchives(reglex, tmp string, o options, p *page, version []byte, langs []language) error {
	type job struct {
		l      *language
		target string
	}
	jobs := make(chan job)
	var mu sync.Mutex
	var first error
	var wg sync.WaitGroup
	for range max(2, runtime.NumCPU()/2) {
		wg.Go(func() {
			for j := range jobs {
				name := j.l.File + "-" + j.target
				dir := filepath.Join(tmp, name)
				n := 0
				var err error
				if o.only != nil && !slices.Contains(o.only, j.l.File) {
					err = os.Mkdir(dir, 0o755)
				} else {
					err = run(reglex, j.target, dir, j.l.XML)
				}
				if err == nil {
					n, err = pack(dir, name, version, filepath.Join(o.out, "dl", archiveName(j.l.File, p.Version, j.target)), o.time)
				}
				os.RemoveAll(dir)
				mu.Lock()
				if j.target == "js" {
					j.l.JS = n
				} else {
					j.l.C = n
				}
				if first == nil {
					first = err
				}
				mu.Unlock()
			}
		})
	}
	for i := range langs {
		jobs <- job{&langs[i], "js"}
		jobs <- job{&langs[i], "c"}
	}
	close(jobs)
	wg.Wait()
	return first
}

// pack writes the files of dir and VERSION as the .tar.gz file, under the
// directory name, and gives its size.
func pack(dir, name string, version []byte, file string, at time.Time) (int, error) {
	if err := os.WriteFile(filepath.Join(dir, "VERSION"), version, 0o644); err != nil {
		return 0, err
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	var buf bytes.Buffer
	z, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return 0, err
	}
	t := tar.NewWriter(z)
	if err := t.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: name + "/", Mode: 0o755, ModTime: at}); err != nil {
		return 0, err
	}
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return 0, err
		}
		if err := t.WriteHeader(&tar.Header{Name: name + "/" + e.Name(), Mode: 0o644, Size: int64(len(b)), ModTime: at}); err != nil {
			return 0, err
		}
		if _, err := t.Write(b); err != nil {
			return 0, err
		}
	}
	if err := errors.Join(t.Close(), z.Close()); err != nil {
		return 0, err
	}
	return buf.Len(), os.WriteFile(file, buf.Bytes(), 0o644)
}

var (
	backRule  = regexp.MustCompile(`(?m)^/\* PreWrapper \*/ \.chroma \{ (.*) \}$`)
	lightRule = regexp.MustCompile(`(?m)^/\* \w+ \*/ ::highlight\((\w+)\) \{ (.*) \}$`)
	colour    = regexp.MustCompile(`(?:^|[; ])color: (#[0-9a-f]+)`)
	backing   = regexp.MustCompile(`background-color: (#[0-9a-f]+)`)
)

// noGround are the dark themes whose file in chroma gives the background as
// the colour of the text, without "bg:", so that they show on white.
var noGround = []string{"hr_high_contrast", "hrdark"}

// writeThemes reads the style sheets of chroma's themes in dir and writes
// their highlights into one module, OUT/themes.js.
func writeThemes(dir, out string) ([]theme, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.css"))
	if err != nil {
		return nil, err
	}
	var themes []theme
	type data struct {
		Back  string            `json:"back"`
		On    string            `json:"on"`
		Dark  bool              `json:"dark"`
		Rules map[string]string `json:"rules"`
	}
	module := map[string]data{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		t := theme{Name: strings.TrimSuffix(filepath.Base(f), ".css"), Rules: map[string]string{}}
		wrap := backRule.FindSubmatch(b)
		if wrap == nil {
			return nil, failf(syscall.EINVAL, "%s: no background is found in it", f)
		}
		t.Back = "#ffffff"
		if m := backing.FindSubmatch(wrap[1]); m != nil {
			t.Back = string(m[1])
		}
		t.Dark = luminance(t.Back) < 0.4
		t.On = "#000000"
		if t.Dark {
			t.On = "#ffffff"
		}
		if m := colour.FindSubmatch(wrap[1]); m != nil {
			t.On = string(m[1])
		}
		for _, m := range lightRule.FindAllSubmatch(b, -1) {
			class, rule := string(m[1]), string(m[2])
			t.Rules[rule] = strings.TrimSpace(t.Rules[rule] + " " + class)
		}
		t.Unfit = slices.Contains(noGround, t.Name)
		themes = append(themes, t)
		module[t.Name] = data{t.Back, t.On, t.Dark, t.Rules}
	}
	b, err := json.Marshal(module)
	if err != nil {
		return nil, err
	}
	return themes, os.WriteFile(filepath.Join(out, "themes.js"), slices.Concat([]byte("export default "), b, []byte(";\n")), 0o644)
}

// luminance is roughly how light a colour such as #fff or #282a36 is, from
// 0 to 1.
func luminance(hex string) float64 {
	h := strings.TrimPrefix(hex, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 1
	}
	return (0.3*float64(n>>16&255) + 0.59*float64(n>>8&255) + 0.11*float64(n&255)) / 255
}

// packThemes writes the style sheet of every theme into one archive.
func packThemes(tmp string, o options, p *page, version []byte) (archive, error) {
	dir := filepath.Join(tmp, "themes")
	files, err := filepath.Glob(filepath.Join(tmp, "all", "*.css"))
	if err != nil {
		return archive{}, err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return archive{}, err
	}
	for _, f := range append(files, filepath.Join(tmp, "all", "LICENSE.reglex")) {
		if err := copyFile(f, filepath.Join(dir, filepath.Base(f))); err != nil {
			return archive{}, err
		}
	}
	a := archive{File: "themes-" + p.Version + ".tar.gz", Label: "themes"}
	a.Bytes, err = pack(dir, "themes", version, filepath.Join(o.out, "dl", a.File), o.time)
	return a, err
}

// writeExamples writes the text of each language that the page shows into
// one module, OUT/examples.js.
func writeExamples(langs []language, out string) (map[string]string, error) {
	examples := map[string]string{}
	var missing []string
	for _, l := range langs {
		b, err := os.ReadFile(filepath.Join("site/examples", l.File+".txt"))
		if errors.Is(err, fs.ErrNotExist) {
			missing = append(missing, l.File)
			continue
		}
		if err != nil {
			return nil, err
		}
		examples[l.File] = string(b)
	}
	if len(missing) > 0 {
		return nil, failf(syscall.ENOENT, "site/examples lacks %s", strings.Join(missing, ", "))
	}
	b, err := json.Marshal(examples)
	if err != nil {
		return nil, err
	}
	return examples, os.WriteFile(filepath.Join(out, "examples.js"), slices.Concat([]byte("export default "), b, []byte(";\n")), 0o644)
}

var platforms = []struct{ suffix, label string }{
	{"linux-amd64", "Linux, amd64"},
	{"linux-arm64", "Linux, arm64"},
	{"windows-amd64", "Windows, amd64"},
	{"windows-arm64", "Windows, arm64"},
}

// takeArchives copies the archives of this version from the directory of a
// release.
func (p *page) takeArchives(from, to string) error {
	take := func(suffix, label string) (archive, error) {
		a := archive{File: "reglex-" + p.Version + "-" + suffix, Label: label}
		b, err := os.ReadFile(filepath.Join(from, a.File))
		if err != nil {
			return a, err
		}
		a.Bytes = len(b)
		return a, os.WriteFile(filepath.Join(to, a.File), b, 0o644)
	}
	var err error
	for _, f := range platforms {
		a, e := take(f.suffix+".tar.gz", f.label)
		err = errors.Join(err, e)
		p.Commands = append(p.Commands, a)
	}
	var e error
	p.AllJS, e = take("js.tar.gz", "JavaScript")
	err = errors.Join(err, e)
	p.AllC, e = take("c.tar.xz", "C")
	return errors.Join(err, e)
}

// A line of site/fonts.sums is a hash as sha256sum prints it, the name of a
// file on the page and the URL it comes from.
func fetchFonts(cache, out string) error {
	b, err := os.ReadFile("site/fonts.sums")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return err
	}
	for line := range strings.Lines(string(b)) {
		f := strings.Fields(line)
		if len(f) != 3 {
			return failf(syscall.EINVAL, "site/fonts.sums: not a hash, a name and a URL: %s", line)
		}
		sum, name, url := f[0], f[1], f[2]
		file := filepath.Join(cache, name)
		b, err := os.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			if b, err = fetch(url); err == nil && hash(b) == sum {
				err = os.WriteFile(file, b, 0o644)
			}
		}
		if err != nil {
			return err
		}
		if hash(b) != sum {
			return failf(syscall.EINVAL, "%s has the hash %s, not %s", name, hash(b), sum)
		}
		if err := os.WriteFile(filepath.Join(out, name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func hash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func fetch(url string) ([]byte, error) {
	c := http.Client{Timeout: time.Minute}
	r, err := c.Get(url)
	if err != nil {
		return nil, failf(syscall.EIO, "%v", err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, failf(syscall.EIO, "%s: %s", url, r.Status)
	}
	return io.ReadAll(io.LimitReader(r.Body, maxBytes))
}

// write fills the template site/NAME into DIR/NAME.
func (p *page) write(name, dir string) error {
	t, err := template.New(name).Funcs(template.FuncMap{
		"size": size,
	}).ParseFiles(filepath.Join("site", name), "site/parts.html")
	if err != nil {
		return err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, p); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0o644)
}

// size writes a count of bytes for a reader, eg 24 kB or 6.7 MB.
func size(n int) string {
	switch {
	case n < 10_000_000 && n >= 999_500:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	case n >= 10_000_000:
		return fmt.Sprintf("%.0f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%d kB", max(1, (n+500)/1000))
}

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o644)
}

// check fails on a page that Cloudflare Pages would not take, and writes the
// sums of its files into dl/SHA256SUMS.
func check(out string) error {
	n := 0
	var sums strings.Builder
	err := filepath.WalkDir(out, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		n++
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if len(b) > maxBytes {
			return failf(syscall.EFBIG, "%s has %d bytes, over the %d that Cloudflare Pages takes", path, len(b), maxBytes)
		}
		if filepath.Base(filepath.Dir(path)) == "dl" {
			fmt.Fprintf(&sums, "%s  %s\n", hash(b), filepath.Base(path))
		}
		return nil
	})
	if err != nil {
		return err
	}
	if n++; n > maxFiles {
		return failf(syscall.EFBIG, "the page has %d files, over the %d that Cloudflare's dashboard takes", n, maxFiles)
	}
	fmt.Printf("%s: %d files\n", out, n)
	return os.WriteFile(filepath.Join(out, "dl", "SHA256SUMS"), []byte(sums.String()), 0o644)
}
