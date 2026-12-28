// test.mjs JS: check the package reglex-wasm, found from this file's
// directory, against the JavaScript lexers in the directory JS. Both hold at
// least html, json, markdown and ruby.
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { find, languages, NAMES, CLASSES, VERSION } from "reglex-wasm";
const js = await import(pathToFileURL(path.resolve(process.argv[2], "all.js")));

// one gives spans with neighbours of one type as one.
const one = (a) => {
	const o = [];
	for (let i = 0; i < a.length; i += 3) {
		const n = o.length;
		if (n > 0 && o[n - 3] === a[i] && o[n - 1] === a[i + 1]) o[n - 1] = a[i + 2];
		else o.push(a[i], a[i + 1], a[i + 2]);
	}
	return o;
};
const same = async (name, text) => assert.deepEqual(one(await find(name).spans(text)), one(js.find(name).spans(text)), `${name}: ${JSON.stringify(text.slice(0, 80))}`);

// for bundlers: no import of Node's own, and an address written out for each module
const dir = path.dirname(fileURLToPath(import.meta.resolve("reglex-wasm")));
assert.doesNotMatch(fs.readFileSync(path.join(dir, "reglex.js"), "utf8"), /(import\(|from )\s*["']node:/);
const table = fs.readFileSync(path.join(dir, "lexers.js"), "utf8");
for (const f of fs.readdirSync(dir)) if (f.endsWith(".wasm")) assert.ok(table.includes(`new URL("./${f}", import.meta.url)`), f);

// find: names, aliases, any case, and none
assert.equal(find("JSON"), find("json"));
assert.equal(find("MD"), find("markdown"));
assert.equal(find("json").name, "JSON");
assert.equal(find("no such language"), null);
assert.ok(languages().includes("markdown"));
assert.equal(VERSION, js.VERSION);
assert.equal(CLASSES[NAMES ? 5000 : 0], "p");

// a text for each lexer, with each kind of line end, and characters of one,
// two, three and four bytes of UTF-8
const page = '<p title="é">€ 😀</p>\n<script>\nlet a = "x" // y\n</script>\n<style>\np { color: red }\n</style>';
const texts = {
	json: '{"a": [1, true, "é😀"],\n "b": null}',
	html: page,
	ruby: 'def a(b)\n  puts "#{b} é"\nend',
	markdown: `# é 😀\n\n\`\`\`json\n{"a": 1}\n\`\`\`\n\n\`\`\`\`md\n\`\`\`html\n${page}\n\`\`\`\n\`\`\`\`\n\n\`\`\`nosuch\nx\n\`\`\`\n`,
};
for (const [name, text] of Object.entries(texts))
	for (const t of [text, text + "\n", text.replaceAll("\n", "\r\n"), text.replaceAll("\n", "\r"), "", "\n", "\r\n"]) await same(name, t);

// many at once, while the lexers load
await Promise.all(Object.entries(texts).flatMap(([name, t]) => Array.from({ length: 20 }, (_, i) => same(name, t.slice(i)))));

// half a pair counts as U+FFFD
assert.deepEqual([...(await find("json").spans('"\ud800"'))], [...(await find("json").spans('"\ufffd"'))]);

// a delegate: ERB gives its text to HTML and its code to Ruby
if (find("erb")) for (const t of ["<p><%= a %></p>\r\n<b", "<a b='<% c %>'>\n"]) await same("erb", t);

// calls inside each other past the bound give an error, and the lexer works on
if (find("rpmspec")) {
	await same("rpmspec", "Name: ".repeat(20));
	await assert.rejects(find("rpmspec").spans("Name:".repeat(20000)), /gave up|stack/);
	await same("rpmspec", "Name: a\n");
}
console.log("ok");
