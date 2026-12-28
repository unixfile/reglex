// The npm package reglex-wasm: chroma's lexers as wasm modules, one a
// language. A lexer loads when a text first needs it.
import { LEXERS } from "./lexers.js";
export { NAMES, CLASSES, VERSION } from "./tables.js";

// A module calls for nothing of the system, but libc names some of it.
const wasi = new Proxy({}, { get: () => () => 52, has: () => true });
const utf8 = new TextDecoder();

// read gives the bytes of a module. Node's fetch takes no file, and an import
// of node:fs would stop some bundlers.
async function read(url) {
	if (url.protocol === "file:" && globalThis.process?.getBuiltinModule) return process.getBuiltinModule("node:fs").promises.readFile(url);
	const r = await fetch(url);
	if (!r.ok) throw new Error(`${url}: ${r.status}`);
	return r.arrayBuffer();
}

// The lexers that a text called and that are not loaded.
let wanted = new Set();

class Lexer {
	#url;
	#id;
	#loading = null;
	#x = null; // the module's exports, once it is loaded

	constructor(url, id, name, aliases) {
		this.#url = url;
		this.#id = id;
		this.name = name;
		this.aliases = aliases;
	}

	// load loads the lexer ahead of its first text.
	load() {
		return (this.#loading ??= this.#start().catch((e) => {
			this.#loading = null;
			throw e;
		}));
	}

	async #start() {
		const env = { resolve: (p) => this.#resolve(p), call: (...a) => this.#call(...a) };
		const { instance } = await WebAssembly.instantiate(await read(this.#url), { wasi_snapshot_preview1: wasi, env });
		instance.exports._initialize?.();
		this.#x = instance.exports;
	}

	#resolve(p) {
		const m = new Uint8Array(this.#x.memory.buffer);
		const l = find(utf8.decode(m.subarray(p, m.indexOf(0, p))));
		if (l === null) return -1;
		if (l === this) return -2;
		if (l.#x !== null) return l.#id;
		wanted.add(l);
		return -1;
	}

	// call lexes n code points of this module's memory with lexer id.
	#call(id, text, n, nested, depth, spans) {
		const x = lexers[id].#x, p = x.take(4 * n);
		new Int32Array(x.memory.buffer, p, n).set(new Int32Array(this.#x.memory.buffer, text, n));
		const k = x.lex_points(p, n, nested, depth);
		x.drop(p);
		if (k < 0) return -1;
		const from = x.spans(), to = this.#x.take(12 * k);
		new Int32Array(this.#x.memory.buffer, to, 3 * k).set(new Int32Array(x.memory.buffer, from, 3 * k));
		x.drop(from);
		new Int32Array(this.#x.memory.buffer, spans, 1)[0] = to;
		return k;
	}

	// lex gives the spans with the lexers that are loaded, or null.
	#lex(text) {
		const x = this.#x, n = text.length, p = x.take(2 * n);
		const u = new Uint16Array(x.memory.buffer, p, n);
		for (let i = 0; i < n; i++) u[i] = text.charCodeAt(i);
		const k = x.lex(p, n);
		x.drop(p);
		if (k < 0) return null;
		const at = x.spans(), a = new Int32Array(x.memory.buffer, at, 3 * k).slice();
		x.drop(at);
		return a;
	}

	// spans gives three numbers for each token: its type, and where it starts
	// and ends in text, in UTF-16 units.
	async spans(text) {
		text = String(text);
		for (;;) {
			while (this.#x === null) await this.load();
			wanted = new Set();
			let a;
			try {
				a = this.#lex(text);
			} catch (e) {
				// A module that trapped is left in the middle of its work.
				for (const l of lexers) l.#x = l.#loading = null;
				throw e;
			}
			if (wanted.size === 0) {
				if (a === null) throw new Error(`the ${this.name} lexer gave up`);
				return a;
			}
			await Promise.all([...wanted].map((l) => l.load()));
		}
	}
}

const byName = new Map();
const lexers = LEXERS.map(([url, name, ...names], id) => {
	const l = new Lexer(url, id, name, names);
	for (const n of [name, ...names]) byName.set(n, l);
	return l;
});

// find gives the lexer of a name or alias, as it is or else in lower case,
// or null.
export function find(name) {
	return byName.get(name) || byName.get(name.toLowerCase()) || null;
}

// languages gives the names of the languages.
export const languages = () => lexers.map((l) => l.name);
