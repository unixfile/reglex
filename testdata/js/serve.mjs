// serve.mjs DIR: run the lexers in DIR for the Go tests. Each line on stdin
// is a request in JSON, and each line on stdout an answer. A call to a
// lexer that chroma writes in Go is a request the other way, before the
// answer.
import { readSync, writeSync } from "node:fs";
import { pathToFileURL } from "node:url";
import { resolve as path } from "node:path";

const load = (name) => import(pathToFileURL(path(process.argv[2], name)));
const { find, setResolver } = await load("all.js");
const { matchAt } = await load("reglex.js");

let kept = Buffer.alloc(0);
const chunk = Buffer.alloc(1 << 20);
function read() {
	const parts = [];
	for (;;) {
		const i = kept.indexOf(10);
		if (i >= 0) {
			parts.push(kept.subarray(0, i));
			kept = kept.subarray(i + 1);
			return JSON.parse(Buffer.concat(parts).toString());
		}
		parts.push(kept);
		const n = readSync(0, chunk);
		if (n === 0) process.exit(0);
		kept = Buffer.from(chunk.subarray(0, n));
	}
}
function write(v) {
	const b = Buffer.from(JSON.stringify(v) + "\n");
	for (let at = 0; at < b.length; ) at += writeSync(1, b, at);
}
function ask(v) {
	write(v);
	return read();
}

const known = new Map();
setResolver((name) => {
	if (!known.has(name)) {
		const a = ask({ find: name });
		known.set(name, a.lexer ? find(a.lexer) : a.host ? (text, nested) => {
			const r = ask({ host: name, text, nested });
			if (r.panic) throw new Error("host: " + r.panic);
			return r.tokens || [];
		} : null);
	}
	return known.get(name);
});

for (;;) {
	const q = read();
	try {
		const l = find(q.lexer);
		if (q.op === "rule") {
			const t = new Uint16Array(q.text.length);
			for (let i = 0; i < t.length; i++) t[i] = q.text.charCodeAt(i);
			write({ all: q.at.map((pos) => matchAt(l, q.state, q.rule, t, pos, q.steps)) });
			continue;
		}
		if (q.op === "spans") {
			// The spans against the tokens: the same types and texts, with the
			// text's own line ends, but for a newline the lexer added.
			const a = l.spans(q.text), b = l.tokens(q.text);
			let bad = "", k = 0;
			for (const [type, value] of b) {
				const at = 3 * k;
				const got = at < a.length ? q.text.slice(a[at + 1], a[at + 2]).replace(/\r\n?/g, "\n") : null;
				if (got === value && a[at] === type) k++;
				else if (value !== "\n" || at < a.length) {
					bad = `token ${k}: ${type} ${JSON.stringify(value)}, span ${a[at]} ${JSON.stringify(got)}`;
					break;
				}
			}
			if (!bad && 3 * k < a.length) bad = "more spans than tokens";
			write({ trouble: bad });
			continue;
		}
		if (q.op === "time") {
			let best = Infinity, n = 0;
			for (let i = 0; i < q.rounds; i++) {
				const s = performance.now();
				n = l.spans(q.text).length / 3;
				best = Math.min(best, performance.now() - s);
			}
			write({ ms: best, n });
			continue;
		}
		const o = { nested: q.nested, steps: q.steps };
		if (q.state) o.state = q.state;
		const tokens = l.tokens(q.text, o);
		write({ tokens, slow: o.slow.map((s) => ({ lexer: s.lexer, state: s.state, rule: s.rule })) });
	} catch (e) {
		write({ trouble: e instanceof RangeError ? "stack: " + e.message : e.message, stack: e.stack });
	}
}
