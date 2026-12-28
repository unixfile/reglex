package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// node runs a script beside the modules in dir and gives what it prints.
func node(t *testing.T, dir, script string) string {
	t.Helper()
	bin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	name := filepath.Join(dir, "test.mjs")
	if err := os.WriteFile(name, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bin, name).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	return string(out)
}

// TestJSCommand checks that reglex js writes the lexers named and those
// they call, and that one module alone brings all it needs.
func TestJSCommand(t *testing.T) {
	out := t.TempDir()
	if code := jsAll(inputsOf(t, filepath.Join(chromaXML(t), "html.xml")), out); code != 0 {
		t.Fatalf("errno %d", code)
	}
	want := []string{"all.js", "css.js", "html.js", "javascript.js", "page.js", "reglex.js", "tables.js"}
	if got := names(t, out); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	os.WriteFile(filepath.Join(out, "package.json"), []byte(`{"type": "module"}`), 0o644)
	if got := node(t, out, `import * as all from "./all.js"; console.log(Object.keys(all).join(" "));`); got != "CLASSES NAMES VERSION find matchFilename setResolver\n" {
		t.Errorf("all.js exports %s", got)
	}
	got := node(t, out, `import html from "./html.js";
import { find, NAMES, CLASSES } from "./reglex.js";
const text = "<b>é😀</b>\r\n<style>a{}</style>";
const spans = html.spans(text);
for (let i = 0; i < spans.length; i += 3)
	console.log(NAMES[spans[i]], CLASSES[spans[i]], JSON.stringify(text.slice(spans[i + 1], spans[i + 2])));
console.log(find("HTML") === html, find("htm") === null, find("JS").name);
`)
	if !strings.Contains(got, "NameTag nt \"b\"\n") || !strings.Contains(got, "Text  \"é😀\"\n") || !strings.HasSuffix(got, "true true JavaScript\n") {
		t.Errorf("node prints\n%s", got)
	}
}

// TestJSNames checks what jsAll does with files whose modules would take
// one name, or a runtime file's.
func TestJSNames(t *testing.T) {
	dir := xmlDir(t, map[string]string{"c#.xml": "abnf.xml", "c+.xml": "abnf.xml", "all.xml": "abnf.xml"})
	out := t.TempDir()
	if code := jsAll(inputsIn(t, dir), out); code != syscall.EEXIST {
		t.Errorf("errno %d, want %d", code, syscall.EEXIST)
	}
	if got, want := names(t, out), []string{"all.js", "c_.js", "page.js", "reglex.js", "tables.js"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestJSRules checks the JavaScript on rules that no XML file of chroma's
// has: moves to a state the file lacks, a pop of an empty stack and a rule
// of one character that calls the lexer.
func TestJSRules(t *testing.T) {
	for _, c := range []struct{ name, xml, text, want string }{
		{"unknown state", `<rule pattern="a"><usingself state="no"/></rule>`, "ab", "Error: unknown state"},
		{"pop of all", `<rule pattern="a"><token type="Text"/><pop depth="3"/></rule>`, "ab", `[[8000,"a"],[-11,"b"]]`},
		{"backreference", `<rule pattern="(?i)(['aé])\1"><token type="Name"/></rule>`, "aAéÉa", `[[2000,"aA"],[2000,"éÉ"],[-11,"a"]]`},
		{"backreference by simple folding", `<rule pattern="(?i)([sİ])\1"><token type="Name"/></rule>`, "sſİi", `[[2000,"sſ"],[-11,"İ"],[-11,"i"]]`},
		{"jump over a loop", `<rule pattern="/\*[\w\W]*?\*/"><token type="Name"/></rule><rule pattern="(&lt;)([\w\W]*)(&gt;)"><bygroups><token type="Text"/><token type="Name"/><token type="Text"/></bygroups></rule>`, "/*é*😀**/<a>é><a/*", `[[2000,"/*é*😀**/"],[8000,"<"],[2000,"a>é"],[8000,">"],[-11,"<"],[-11,"a"],[-11,"/"],[-11,"*"]]`},
		{"look behind", `<rule pattern="(?&lt;=😀)b"><token type="Name"/></rule><rule pattern="😀"><token type="Text"/></rule>`, "b😀b", `[[-11,"b"],[8000,"😀"],[2000,"b"]]`},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := xmlDir(t, map[string]string{"t.xml": `<lexer><config><name>T</name></config><rules><state name="root">` + c.xml + `</state></rules></lexer>`})
			out := t.TempDir()
			if code := jsAll(inputsIn(t, dir), out); code != 0 {
				t.Fatalf("errno %d", code)
			}
			os.WriteFile(filepath.Join(out, "package.json"), []byte(`{"type": "module"}`), 0o644)
			got := node(t, out, `import l from "./t.js";
try { console.log(JSON.stringify(l.tokens(`+jsString(c.text)+`))); } catch (e) { console.log(String(e)); }
`)
			if strings.TrimSpace(got) != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

// TestJSLineEnds checks that a text's line ends become \n, and that those of
// a nested text stay, as in chroma.
func TestJSLineEnds(t *testing.T) {
	dir := xmlDir(t, map[string]string{"t.xml": `<lexer><config><name>T</name></config><rules><state name="root"><rule pattern="[^x]+"><token type="Text"/></rule></state></rules></lexer>`})
	out := t.TempDir()
	if code := jsAll(inputsIn(t, dir), out); code != 0 {
		t.Fatalf("errno %d", code)
	}
	if err := os.WriteFile(filepath.Join(out, "package.json"), []byte(`{"type": "module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got := node(t, out, `import l from "./t.js";
const text = "a\r\nb\rc";
console.log(JSON.stringify([l.tokens(text), l.tokens(text, { nested: true }), Array.from(l.spans(text))]));
`)
	if want := `[[[8000,"a\nb\nc"]],[[8000,"a\r\nb\rc"]],[8000,0,6]]`; strings.TrimSpace(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// fakePage is what page.js uses of a browser's document: elements that hold
// texts and elements, with a class and data. Loading page.js colours it.
const fakePage = `class El {
	constructor(name, cls = "", ...kids) { Object.assign(this, { name, className: cls, kids: [], dataset: {}, parentElement: null }); this.append(...kids); this.ownerDocument = globalThis.document; }
	append(...ks) { for (const k of ks) { if (k instanceof El && k.name === "#") { this.append(...k.kids); continue; } if (k instanceof El) k.parentElement = this; if (k !== "") this.kids.push(k); } }
	replaceChildren(...ks) { this.kids = []; this.append(...ks); }
	get childElementCount() { return this.kids.filter((k) => k instanceof El).length; }
	get textContent() { return this.kids.map((k) => (k instanceof El ? k.textContent : k)).join(""); }
	set textContent(t) { this.kids = [t]; }
	get classList() { return { add: (c) => (this.className = (this.className + " " + c).trim()) }; }
	get html() { return this.name + (this.className && "." + this.className) + "[" + this.kids.map((k) => k.html ?? JSON.stringify(k)).join("") + "]"; }
}
globalThis.document = { createElement: (n) => new El(n), createDocumentFragment: () => new El("#"), querySelectorAll: () => codes };
const codes = [];
const block = (cls, text, on = "") => { const c = new El("code", cls, ...[text].flat()); new El("pre", on, c); codes.push(c); return c; };
`

// TestJSPage checks page.js: which blocks it colours, that their text stays,
// and that it loads the lexers a text names and no others.
func TestJSPage(t *testing.T) {
	x := chromaXML(t)
	out := t.TempDir()
	var files []string
	for _, f := range []string{"json", "markdown", "css", "c++", "go"} {
		files = append(files, filepath.Join(x, f+".xml"))
	}
	if code := jsAll(inputsOf(t, files...), out); code != 0 {
		t.Fatalf("errno %d", code)
	}
	if err := os.WriteFile(filepath.Join(out, "package.json"), []byte(`{"type": "module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got := node(t, out, fakePage+`
block("language-json", "[1, <b>]\n");
block("", "{}", "x lang-JSON");
block("language-nosuch", "a"); block("", "a"); block("language-constructor", "a");
block("language-json", ["[", new El("b", "", "1"), "]"]);
block("language-md", "~~~~\n# é😀\n\n~~~css\na{}\n~~~\n");
block("language-md", "# A\n\n`+"```css\\na{}\\n```\\n\\n```nosuch\\nb\\n```"+`\n");
block("language-c++", "int a;");
const before = codes.map((c) => c.textContent);
const { highlight } = await import("./page.js");
await highlight();
const once = codes.map((c) => c.html).join();
await highlight();
for (const c of codes.slice(0, 6)) console.log(c.parentElement.html);
const { find } = await import("./reglex.js");
console.log("text kept", codes.every((c, i) => c.textContent === before[i]), "once", once === codes.map((c) => c.html).join());
console.log("css in markdown", codes[7].html.includes('span.nt["a"]'), "c++", codes[8].html.includes('span.kt["int"]'));
console.log("css", find("css") !== null, "go", find("go") !== null);
`)
	want := `pre.chroma[code.language-json[span.p["["]span.mi["1"]span.p[","]" "span.err["<"]span.err["b"]span.err[">"]span.p["]"]"\n"]]
pre.x lang-JSON chroma[code[span.p["{"]span.p["}"]]]
pre[code.language-nosuch["a"]]
pre[code["a"]]
pre[code.language-constructor["a"]]
pre[code.language-json["["b["1"]"]"]]
text kept true once true
css in markdown true c++ true
css true go false
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// TestJSPageNames checks that page.js finds the module of the lexer that find
// gives, for every name and alias.
func TestJSPageNames(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("chroma", "lexers", "*.xml"))
	if len(files) == 0 {
		t.Fatal("no lexers")
	}
	imp := inputsOf(t, files...).imp
	var written []jsModule
	var js strings.Builder
	js.WriteString("import { find, lexer } from \"./reglex.js\";\n")
	for _, f := range files {
		l, _, err := readLexerFile(f, imp)
		if err != nil {
			t.Fatal(err)
		}
		m := jsModule{cName(baseName(f)), l.config}
		written = append(written, m)
		js.WriteString("lexer(" + jsConfig(baseName(f), l.config) + ", [], \"\").file = " + jsString(m.name) + ";\n")
	}
	out := t.TempDir()
	if err := writeJSRuntime(out, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "package.json"), []byte(`{"type": "module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	js.Write(jsPageNames(written))
	js.WriteString(`for (const [n, f] of Object.entries(FILES)) if (find(n)?.file !== f) console.log(n, f, find(n)?.file);
console.log(Object.keys(FILES).length > 320);`)
	if got := node(t, out, js.String()); got != "true\n" {
		t.Errorf("page.js and find differ:\n%s", got)
	}
}
