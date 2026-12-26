package main

import (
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
// REGLEX_PAGE names. Of the languages' archives only JSON's are filled.
var thePage, theCommand string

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
		if thePage = os.Getenv("REGLEX_PAGE"); thePage == "" {
			thePage = filepath.Join(tmp, "page")
			if err := build(options{reglex: theCommand, out: thePage, fonts: "site/fonts", time: time.Unix(0, 0), only: []string{"json"}}); err != nil {
				panic(err)
			}
		}
		return m.Run()
	}())
}

func index(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(thePage, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Every link inside the page leads to a file, or to a place in it.
func TestLinks(t *testing.T) {
	text := index(t)
	ids := map[string]bool{}
	for _, m := range regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(text, -1) {
		if ids[m[1]] {
			t.Errorf("two elements have the id %s", m[1])
		}
		ids[m[1]] = true
	}
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(` (?:href|src)="([^"]*)"`).FindAllStringSubmatch(text, -1) {
		link := html.UnescapeString(m[1])
		if seen[link] {
			continue
		}
		seen[link] = true
		u, err := url.Parse(link)
		switch {
		case err != nil:
			t.Error(err)
		case u.Host != "":
		case strings.HasPrefix(link, "#lang="):
			if _, err := os.Stat(filepath.Join(thePage, "js", link[len("#lang="):]+".js")); err != nil {
				t.Error(err)
			}
		case u.Path == "":
			if !ids[u.Fragment] {
				t.Errorf("no element has the id of %s", link)
			}
		default:
			if _, err := os.Stat(filepath.Join(thePage, filepath.FromSlash(u.Path))); err != nil {
				t.Error(err)
			}
		}
	}
	if len(seen) < 960 {
		t.Errorf("only %d links are found", len(seen))
	}
}

// The page asks no other host for anything: only links name one.
func TestNoOtherHost(t *testing.T) {
	for _, name := range []string{"index.html", "style.css", "page.js", "icon.svg"} {
		b, err := os.ReadFile(filepath.Join(thePage, name))
		if err != nil {
			t.Fatal(err)
		}
		text := regexp.MustCompile(`<a href="https://[^"]*">`).ReplaceAllString(string(b), "")
		text = strings.ReplaceAll(text, "http://www.w3.org/2000/svg", "")
		text = regexp.MustCompile(`(?s)<pre.*?</pre>|<textarea.*?</textarea>|<p>This page and.*?</p>`).ReplaceAllString(text, "")
		if i := strings.Index(text, "//"); i >= 0 && name != "page.js" {
			t.Errorf("%s: %.60q", name, text[i:])
		}
		if i := strings.Index(text, "://"); i >= 0 {
			t.Errorf("%s: %.60q", name, text[i:])
		}
	}
}

// Each example under "Get started" runs as the page shows it.
func TestExamplesRun(t *testing.T) {
	blocks := regexp.MustCompile(`(?s)<pre class="plate code(?: shell)?" data-lang="(\w+)"(?: data-name="([^"]+)")?>(.*?)</pre>`).FindAllStringSubmatch(index(t), -1)
	if len(blocks) != 6 {
		t.Fatalf("%d blocks of code, not three programs, each with its commands", len(blocks))
	}
	want := map[string]string{
		"main.mjs": "Punctuation {\nNameTag \"tea\"\nPunctuation :\nText  \nLiteralNumberFloat 2.5\n",
		"main.c":   "5000 0 to 1\n2014 1 to 6\n",
		"main.go":  "5000 {\n2014 \"tea\"\n",
	}
	repo, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(blocks); i += 2 {
		name, program := blocks[i][2], html.UnescapeString(blocks[i][3])
		commands := html.UnescapeString(blocks[i+1][3])
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, name), []byte(program), 0o644); err != nil {
				t.Fatal(err)
			}
			tool := map[string]string{"main.mjs": "node", "main.c": "cc", "main.go": "go"}[name]
			if _, err := exec.LookPath(tool); err != nil {
				t.Skip(err)
			}
			for _, a := range regexp.MustCompile(`\S+\.tar\.gz`).FindAllString(commands, -1) {
				if err := copyFile(filepath.Join(thePage, "dl", a), filepath.Join(dir, a)); err != nil {
					t.Fatal(err)
				}
			}
			if name == "main.go" {
				// The command and package rt are those of this tree, which
				// no server has.
				install, rest, _ := strings.Cut(commands, "\n")
				if install != "go install github.com/unixfile/reglex@latest" {
					t.Errorf("the first command is %q", install)
				}
				commands = strings.Replace(rest, "go mod tidy", "go mod edit -replace=github.com/unixfile/reglex="+repo+"\ngo mod tidy", 1)
			}
			cmd := exec.Command("sh", "-e", "-c", commands)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(theCommand)+":"+os.Getenv("PATH"), "GOFLAGS=-mod=mod")
			var errs strings.Builder
			cmd.Stderr = &errs
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("%v\n%s%s", err, out, errs.String())
			}
			if !strings.HasPrefix(string(out), want[name]) {
				t.Errorf("it prints %q, not first %q", out, want[name])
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
	for (const li of d.querySelectorAll("#index li")) {
		const file = li.dataset.file;
		$("said").value = "";
		li.querySelector("a").click();
		if (!(await until(file, () => $("said").value !== ""))) break;
		if (!/ [1-9][\d,]* tokens?$/.test($("said").value)) wrong.push(file + ": " + $("said").value);
		if ($("text").value !== examples[file]) wrong.push(file + " does not show its example");
		if ($("shown").textContent !== examples[file] + "\n") wrong.push(file + ": the coloured text is not the typed one");
		if (w.location.hash !== "#lang=" + file) wrong.push(file + ": the address is " + w.location.hash);
		if (w.CSS.highlights.size === 0 && file !== "plaintext") wrong.push(file + " has no colour");
		shown++;
	}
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

	const theme = d.querySelector('[data-theme="dracula"]');
	theme.click();
	await until("a theme", () => w.getComputedStyle($("plate")).backgroundColor === "rgb(40, 42, 54)");
	if (!w.location.hash.endsWith("theme=dracula")) wrong.push("the address lacks the theme");
	theme.click();

	$("find").value = ".tsx";
	$("find").dispatchEvent(new w.Event("input"));
	const found = [...d.querySelectorAll("#index li:not([hidden])")].map((li) => li.dataset.file);
	if (!found.includes("typescript") || found.length > 5) wrong.push("the search for .tsx finds " + found);
	$("find").value = "";
	$("find").dispatchEvent(new w.Event("input"));

	for (const pre of d.querySelectorAll("pre[data-lang]")) pre.scrollIntoView();

	// Column view shows whole columns, moves by them and goes away again.
	const strip = $("strip"), key = (key) => d.body.dispatchEvent(new w.KeyboardEvent("keydown", { key, bubbles: true, cancelable: true }));
	const left = (el) => el.getBoundingClientRect().left - strip.getBoundingClientRect().left;
	$("columns").click();
	if (d.documentElement.scrollHeight > w.innerHeight) wrong.push("column view scrolls down");
	key("Home");
	await until("the first column", () => strip.scrollLeft === 0);
	const boxes = [$("demo"), ...d.querySelectorAll(".keep")];
	for (const el of boxes) if (el.getClientRects().length > 1) wrong.push("a column's end breaks " + el.textContent.trim().slice(0, 20));
	const at = left($("demo"));
	key("ArrowRight");
	await until("the next column", () => Math.abs(left($("demo"))) < 2);
	if (at < 100) wrong.push("the demo has no column of its own");
	d.querySelector('nav a[href="#languages"]').click();
	await until("the languages' column", () => Math.abs(left(d.querySelector("#languages h2"))) < 2);
	strip.dispatchEvent(new w.WheelEvent("wheel", { deltaY: -100, bubbles: true, cancelable: true }));
	await until("a turn of the wheel", () => left(d.querySelector("#languages h2")) > 100);
	$("columns").click();
	if (strip.scrollWidth > strip.clientWidth) wrong.push("column view stays");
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

// The page's figures are those of doc/bench.md.
func TestFigures(t *testing.T) {
	var p page
	if err := p.readFigures("doc/bench.md"); err != nil {
		t.Fatal(err)
	}
	text := index(t)
	for _, s := range []string{" " + p.CTimes + " times fewer CPU cycles", " " + p.GoTimes + " times fewer in Go", "over " + p.Over + " common"} {
		if !strings.Contains(text, s) {
			t.Errorf("the page lacks %q", s)
		}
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
	if err := run(theCommand, args...); err != nil {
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
