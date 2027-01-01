package main

import (
	"cmp"
	"context"
	"encoding/json"
	"html"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// thePage is a page built from the tree as it is, or the one that
// REGLEX_PAGE names. Of the languages' archives only JSON's are filled. A
// page of a release has its command in REGLEX_PAGE_COMMAND and its speeds in
// REGLEX_PAGE_FIGURES.
var (
	thePage, theCommand string
	pageCommand         string
	pageFigures         = cmp.Or(os.Getenv("REGLEX_PAGE_FIGURES"), "doc/bench.md")
)

func TestMain(m *testing.M) {
	os.Exit(func() int {
		if err := os.Chdir(".."); err != nil {
			panic(err)
		}
		tmp, err := os.MkdirTemp("", "reglex-page-test-")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(tmp)
		theCommand = filepath.Join(tmp, "bin", "reglex")
		if out, err := exec.Command("go", "build", "-o", theCommand, ".").CombinedOutput(); err != nil {
			panic(string(out))
		}
		pageCommand = cmp.Or(os.Getenv("REGLEX_PAGE_COMMAND"), theCommand)
		if thePage = os.Getenv("REGLEX_PAGE"); thePage == "" {
			thePage = filepath.Join(tmp, "page")
			if err := build(options{reglex: theCommand, out: thePage, fonts: "site/fonts", figures: "doc/bench.md", time: time.Unix(0, 0), only: []string{"json"}}); err != nil {
				panic(err)
			}
		}
		return m.Run()
	}())
}

func index(t *testing.T) string {
	t.Helper()
	return read(t, "index.html")
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(thePage, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Every link inside the pages leads to a file, or to a place in a page.
func TestLinks(t *testing.T) {
	pages := []string{"index.html", "downloads.html"}
	ids := map[string]map[string]bool{}
	for _, page := range pages {
		ids[page] = map[string]bool{}
		for _, m := range regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(read(t, page), -1) {
			if ids[page][m[1]] {
				t.Errorf("%s: two elements have the id %s", page, m[1])
			}
			ids[page][m[1]] = true
		}
	}
	for page, least := range map[string]int{"index.html": 20, "downloads.html": 960} {
		seen := map[string]bool{}
		for _, m := range regexp.MustCompile(` (?:href|src)="([^"]*)"`).FindAllStringSubmatch(read(t, page), -1) {
			link := html.UnescapeString(m[1])
			if seen[link] {
				continue
			}
			seen[link] = true
			u, err := url.Parse(link)
			if err != nil {
				t.Error(err)
				continue
			}
			if u.Host != "" {
				continue
			}
			to := u.Path
			switch to {
			case "":
				to = page
			case "./":
				to = "index.html"
			}
			if _, err := os.Stat(filepath.Join(thePage, filepath.FromSlash(to))); err != nil {
				t.Errorf("%s: %v", page, err)
			}
			if lang, ok := strings.CutPrefix(u.Fragment, "lang="); ok && to == "index.html" {
				if _, err := os.Stat(filepath.Join(thePage, "js", lang+".js")); err != nil {
					t.Errorf("%s: %v", page, err)
				}
			} else if u.Fragment != "" && !ids[to][u.Fragment] {
				t.Errorf("%s: no element has the id of %s", page, link)
			}
		}
		if len(seen) < least {
			t.Errorf("%s: only %d links are found", page, len(seen))
		}
	}
}

// Each page names its address, since the site answers at Cloudflare's too.
// Cloudflare Pages serves downloads.html without its suffix.
func TestCanonical(t *testing.T) {
	for name, path := range map[string]string{"index.html": "", "downloads.html": "downloads"} {
		if link := `<link rel="canonical" href="https://reglex.frans.sh/` + path + `">`; strings.Count(read(t, name), link) != 1 {
			t.Errorf("%s lacks %s", name, link)
		}
	}
}

// Cloudflare Pages shows 404.html for a path that is not there, at any depth,
// so its links start at the root. Without the file it shows the front page.
func TestNotFound(t *testing.T) {
	links := regexp.MustCompile(` href="([^"]*)"`).FindAllStringSubmatch(read(t, "404.html"), -1)
	if len(links) == 0 {
		t.Error("404.html has no link")
	}
	for _, m := range links {
		if !strings.HasPrefix(m[1], "/") {
			t.Errorf("%s does not start at the root", m[1])
		}
		if _, err := os.Stat(filepath.Join(thePage, filepath.FromSlash(m[1]))); err != nil {
			t.Error(err)
		}
	}
}

// The page asks no other host for anything: only links name one.
func TestNoOtherHost(t *testing.T) {
	for _, name := range []string{"index.html", "downloads.html", "style.css", "page.js", "downloads.js", "icon.svg", "404.html"} {
		b, err := os.ReadFile(filepath.Join(thePage, name))
		if err != nil {
			t.Fatal(err)
		}
		text := regexp.MustCompile(`<(?:a|link rel="canonical") href="https://[^"]*">`).ReplaceAllString(string(b), "")
		text = strings.ReplaceAll(text, "http://www.w3.org/2000/svg", "")
		text = regexp.MustCompile(`(?s)<pre.*?</pre>|<textarea.*?</textarea>|<footer>.*?</footer>`).ReplaceAllString(text, "")
		if i := strings.Index(text, "//"); i >= 0 && !strings.HasSuffix(name, ".js") {
			t.Errorf("%s: %.60q", name, text[i:])
		}
		if i := strings.Index(text, "://"); i >= 0 {
			t.Errorf("%s: %.60q", name, text[i:])
		}
	}
}

// Each example under "Get started" runs as the page shows it.
func TestExamplesRun(t *testing.T) {
	blocks := regexp.MustCompile(`(?s)<pre class="plate (?:code|shell)"(?: data-lang="(\w+)" data-name="([^"]+)")?>(.*?)</pre>`).FindAllStringSubmatch(index(t), -1)
	if len(blocks) != 10 {
		t.Fatalf("%d blocks of code, not five programs, each with its commands", len(blocks))
	}
	want := map[string]string{
		"main.mjs": "Punctuation {\nNameTag \"tea\"\nPunctuation :\nText  \nLiteralNumberFloat 2.5\n",
		"main.c":   "5000 0 to 1\n2014 1 to 6\n",
		"main.go":  "Punctuation {\nNameTag \"tea\"\n",
		"main.py":  `<pre class="chroma">`,
		"main.rb":  `<pre class="chroma">`,
	}
	repo, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(blocks); i += 2 {
		name, program := blocks[i][2], html.UnescapeString(blocks[i][3])
		commands := html.UnescapeString(regexp.MustCompile(`</?kbd>`).ReplaceAllString(blocks[i+1][3], ""))
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, name), []byte(program), 0o644); err != nil {
				t.Fatal(err)
			}
			tool := map[string]string{"main.mjs": "node", "main.c": "cc", "main.go": "go", "main.py": "uv", "main.rb": "gem"}[name]
			if _, err := exec.LookPath(tool); err != nil {
				t.Skip(err)
			}
			for _, a := range regexp.MustCompile(`\S+\.tar\.gz`).FindAllString(commands, -1) {
				if err := copyFile(filepath.Join(thePage, "dl", a), filepath.Join(dir, a)); err != nil {
					t.Fatal(err)
				}
			}
			if name == "main.go" {
				// The lexer and package rt are those of this tree, which no
				// server has.
				module := filepath.Join(t.TempDir(), "reglex-go")
				if out, err := exec.Command(theCommand, "go", module, "json").CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
				if err := os.WriteFile(filepath.Join(module, "go.mod"), []byte("module github.com/unixfile/reglex-go\n\ngo 1.26\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				commands = strings.Replace(commands, "go mod tidy", "go mod edit -replace=github.com/unixfile/reglex="+repo+" -replace=github.com/unixfile/reglex-go="+module+"\ngo mod tidy", 1)
			}
			if name == "main.py" {
				// PyPI has the package of a release, not of this tree.
				if out, err := exec.Command(theCommand, "python", filepath.Join(dir, "out"), "json").CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
				commands = strings.Replace(commands, "--with reglex", "--with ./out", 1)
			}
			commands = strings.Replace(commands, "gem install", "gem install --local", 1)
			cmd := exec.Command("sh", "-e", "-c", commands)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(theCommand)+":"+os.Getenv("PATH"), "GOFLAGS=-mod=mod")
			// What Python and Ruby install stays in the test's directory.
			apart := t.TempDir()
			cmd.Env = append(cmd.Env, "UV_CACHE_DIR="+apart, "GEM_HOME="+apart, "GEM_PATH="+apart)
			var errs strings.Builder
			cmd.Stderr = &errs
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("%v\n%s%s", err, out, errs.String())
			}
			if name == "main.c" {
				// "é", "名" and "🔥" are one character each.
				cmd := exec.Command(filepath.Join(dir, "a.out"))
				cmd.Stdin = strings.NewReader(`["é名🔥", 1]`)
				got, err := cmd.Output()
				if err != nil || !strings.HasSuffix(string(got), "5000 9 to 10\n") {
					t.Errorf("on characters of several bytes: %v\n%s", err, got)
				}
			}
			if !strings.Contains(string(out), want[name]) {
				t.Errorf("it prints %q, not %q", out, want[name])
			}
		})
	}
}

// inBrowser runs in the page's own origin, beside the page in a frame. It
// chooses every language as a visitor does, then a theme and a search.
const inBrowser = `<!DOCTYPE html><meta charset="utf-8"><iframe src="/index.html" style="width:1200px;height:900px"></iframe>
<script type="module">
const wrong = [], frame = document.querySelector("iframe");
const until = async (what, f) => {
	for (let i = 0; i < 2000; i++) {
		if (f()) return true;
		await new Promise((r) => setTimeout(r, 5));
	}
	wrong.push("waited in vain for " + what);
	return false;
};
let shown = 0;
try {
	await new Promise((r) => (frame.onload = r));
	const w = frame.contentWindow, d = w.document, $ = (id) => d.getElementById(id);
	w.addEventListener("error", (e) => wrong.push(String(e.message)));
	w.addEventListener("unhandledrejection", (e) => wrong.push(String(e.reason)));
	await until("the first text", () => /tokens?$/.test($("said").value));
	const { default: examples } = await w.eval('import("/examples.js")');
	for (const { value: file } of $("lang").options) {
		$("said").value = "";
		$("lang").value = file;
		$("lang").dispatchEvent(new w.Event("change"));
		if (!(await until(file, () => $("said").value !== ""))) break;
		if (!/ [1-9][\d,]* tokens?$/.test($("said").value)) wrong.push(file + ": " + $("said").value);
		if ($("text").value !== examples[file]) wrong.push(file + " does not show its example");
		if ($("shown").textContent !== examples[file] + "\n") wrong.push(file + ": the coloured text is not the typed one");
		const [js, c] = [...$("take").querySelectorAll("a")].map((a) => a.getAttribute("href"));
		const dl = "dl/" + file + "-" + $("take").dataset.version;
		if (js !== dl + "-js.tar.gz" || c !== dl + "-c.tar.gz") wrong.push(file + ": its archives are " + js + " and " + c);
		if (w.location.hash !== "#lang=" + file) wrong.push(file + ": the address is " + w.location.hash);
		if ($("text").scrollHeight > $("text").clientHeight) wrong.push(file + ": the cursor can scroll away from the coloured text");
		if (w.CSS.highlights.size === 0 && file !== "plaintext") wrong.push(file + " has no colour");
		shown++;
	}
	// The name of a token goes when its text does.
	const hint = $("token").textContent;
	const point = () => {
		$("text").focus();
		$("text").setSelectionRange(0, 0);
		$("text").dispatchEvent(new w.Event("keyup"));
		if ($("token").textContent === hint) wrong.push("no token is named");
	};
	point();
	$("clear").click();
	await until("the hint after a clear", () => $("token").textContent === hint);
	$("reset").focus();
	$("reset").click();
	await until("the example after a clear", () => $("said").value !== "");
	point();
	$("lang").focus();
	$("lang").value = "go";
	$("lang").dispatchEvent(new w.Event("change"));
	await until("the hint after a choice", () => $("token").textContent === hint);

	// A visitor's own text stays when the language changes.
	const own = "x = 1 # mine\n";
	$("text").value = own;
	$("text").dispatchEvent(new w.Event("input"));
	$("lang").value = "python";
	$("lang").dispatchEvent(new w.Event("change"));
	await until("a text of one's own", () => $("said").value.startsWith("13 characters") && !$("reset").hidden);
	if ($("text").value !== own) wrong.push("the visitor's text is gone");
	$("reset").click();
	await until("the example again", () => $("reset").hidden && $("text").value === examples.python);

	$("theme").value = "dracula";
	$("theme").dispatchEvent(new w.Event("change"));
	await until("a theme", () => w.getComputedStyle($("plate")).backgroundColor === "rgb(40, 42, 54)");
	if (!w.location.hash.endsWith("theme=dracula")) wrong.push("the address lacks the theme");

	for (const pre of d.querySelectorAll("pre[data-lang]")) pre.scrollIntoView();

	// The search of the other page, whose first match opens in the demo.
	const go = (href) => new Promise((r) => {
		frame.onload = r;
		frame.contentWindow.location.href = href;
	});
	await go("/downloads.html");
	const l = frame.contentDocument, box = l.getElementById("find");
	box.value = ".tsx";
	box.dispatchEvent(new frame.contentWindow.Event("input"));
	const found = [...l.querySelectorAll("#index li:not([hidden]) > a")];
	const names = found.map((a) => a.textContent);
	if (!names.includes("TypeScript") || names.length > 5) wrong.push("the search for .tsx finds " + names);
	for (const [file, name] of [["main.rs", "Rust"], ["Dockerfile", "Docker"], ["a.b.py", "Python"]]) {
		box.value = file;
		box.dispatchEvent(new frame.contentWindow.Event("input"));
		const names = [...l.querySelectorAll("#index li:not([hidden]) > a")].map((a) => a.textContent);
		if (!names.includes(name) || names.length > 5) wrong.push("the search for " + file + " finds " + names);
	}
	box.value = ".tsx";
	box.dispatchEvent(new frame.contentWindow.Event("input"));
	const want = new URLSearchParams(found[0].hash.slice(1)).get("lang");
	const opened = new Promise((r) => (frame.onload = r));
	box.dispatchEvent(new frame.contentWindow.KeyboardEvent("keydown", { key: "Enter" }));
	await opened;
	const e = frame.contentDocument;
	await until("the language of the list", () => e.getElementById("text").value === examples[want]);
	if (e.getElementById("lang").value !== want) wrong.push("the menu does not show " + want);
	if (Math.abs(e.getElementById("demo").getBoundingClientRect().top) > 100) wrong.push("the demo is not in view");
} catch (e) {
	wrong.push(String(e) + e.stack);
}
await fetch("/result", { method: "POST", body: JSON.stringify({ shown, wrong }) });
</script>`

// All lexers load in a browser and show their example.
func TestInBrowser(t *testing.T) {
	firefox, err := exec.LookPath("firefox")
	if err != nil {
		if firefox, err = exec.LookPath("firefox-esr"); err != nil {
			t.Skip("no Firefox: ", err)
		}
	}
	type result struct {
		Shown int
		Wrong []string
	}
	done := make(chan result, 1)
	mux := http.NewServeMux()
	files := http.FileServer(http.Dir(thePage))
	missing := make(chan string, 100)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if _, err := os.Stat(filepath.Join(thePage, filepath.FromSlash(r.URL.Path))); err != nil && r.URL.Path != "/favicon.ico" {
			missing <- r.URL.Path
		}
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("/test.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, inBrowser)
	})
	mux.HandleFunc("/result", func(_ http.ResponseWriter, r *http.Request) {
		var got result
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		done <- got
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, stop := context.WithTimeout(t.Context(), 5*time.Minute)
	defer stop()
	home := t.TempDir()
	cmd := exec.CommandContext(ctx, firefox, "--headless", "--no-remote", "--profile", home, srv.URL+"/test.html")
	cmd.Env = append(os.Environ(), "HOME="+home)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stop()
		cmd.Wait()
	}()
	select {
	case got := <-done:
		for _, w := range got.Wrong {
			t.Error(w)
		}
		if got.Shown != 320 {
			t.Errorf("%d languages were shown, not 320", got.Shown)
		}
	case <-ctx.Done():
		t.Fatal("Firefox gave no result")
	}
	close(missing)
	for path := range missing {
		t.Errorf("the page asks for %s, which it lacks", path)
	}
}

// Both pages name the version in the row of links.
func TestVersionShows(t *testing.T) {
	v, err := os.ReadFile(filepath.Join(thePage, "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	var p page
	p.readVersion(string(v))
	want := `<a href="` + p.VersionURL() + `">` + p.Version + "</a>"
	for _, name := range []string{"index.html", "downloads.html"} {
		b, err := os.ReadFile(filepath.Join(thePage, name))
		if err != nil {
			t.Fatal(err)
		}
		nav, _, _ := strings.Cut(string(b), "</nav>")
		if !strings.Contains(html.UnescapeString(nav), want) {
			t.Errorf("the links of %s lack %s", name, want)
		}
	}
	for version, end := range map[string]string{"v0.3.0": "/releases/tag/v0.3.0", "v0.3.0-2-gabc": "/tree/abc", "v0.3.0-dirty": "/tree/abc"} {
		if got := (page{URL: "u", Rev: "abc", Version: version}).VersionURL(); got != "u"+end {
			t.Errorf("%s links to %s", version, got)
		}
	}
}

// The page's three speeds are those of doc/bench.md, and it gives no other.
func TestFigures(t *testing.T) {
	var p page
	if err := p.readFigures(pageFigures); err != nil {
		t.Fatal(err)
	}
	text := index(t)
	for _, s := range []string{
		"the Go version is <strong>" + p.GoFaster + " times faster</strong>",
		"the C version <strong>" + p.CFaster + " times faster</strong>",
		"It is still " + p.CompactFaster + " times faster than chroma",
		"the median over " + p.Over + " languages",
	} {
		if !strings.Contains(text, s) {
			t.Errorf("the page lacks %q", s)
		}
	}
	if all := regexp.MustCompile(`\d+ times (?:faster|fewer)|\d+ MB/s`).FindAllString(text, -1); len(all) != 3 {
		t.Errorf("the page gives the speeds %q, want three", all)
	}
}

// The themes in one module say what the style sheets say.
func TestThemes(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(thePage, "themes.js"))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]struct {
		Back, On string
		Rules    map[string]string
	}
	if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(string(b), "export default "), ";\n")), &got); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "css")
	names := slices.Sorted(maps.Keys(got))
	args := []string{"js", dir}
	for _, n := range names {
		args = append(args, "styles/"+n)
	}
	if err := run(pageCommand, args...); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		css, err := os.ReadFile(filepath.Join(dir, n+".css"))
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for rule, classes := range got[n].Rules {
			for c := range strings.FieldsSeq(classes) {
				count++
				if !strings.Contains(string(css), "::highlight("+c+") { "+rule+" }") {
					t.Errorf("%s: %s is not %s", n, c, rule)
				}
			}
		}
		if all := strings.Count(string(css), "::highlight("); all != count {
			t.Errorf("%s has %d highlights, the page %d", n, all, count)
		}
	}
	if len(names) != 80 {
		t.Errorf("%d themes, not 80", len(names))
	}
}
