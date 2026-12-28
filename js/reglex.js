// reglex's JavaScript runtime: chroma's loop of states, its delegation and
// emitters, and the matcher of a rule's instructions. It does what package
// rt does in Go. A text is an array of UTF-16 units, so positions are those
// of a JavaScript string.
import { WORD, FOLDS, ERROR, OTHER, IGNORE } from "./tables.js";

export { NAMES, CLASSES, VERSION } from "./tables.js";

// The steps of one match, where chroma allows 2 s, and those added for each
// character of the text, so that a long literal has the steps to reach its end.
const MAX_STEPS = 5_000_000, STEPS_PER_CHAR = 64;
const MEMO_AFTER = 10_000; // steps a match takes before it notes where it was
const MAX_STUCK = 1000; // rounds at one position before chroma moves on
const MAX_DEPTH = 1024; // calls to a lexer inside each other
const MADE = 2 ** 30; // where the positions of texts that lexers made start

// The instructions.
const CHAR = 0, SPLIT = 1, JMP = 2, MATCH = 3, SAVE = 4, CAP = 5, MOVED = 6, LOOK = 7, CUT = 8, SAME = 9, AT = 10;
// Flags of an instruction.
const BACK = 16, NOT = 32, FOLD = 64, MEMO = 128, SKIP = 256;
// Flags of an automaton's state: a match ends before the character that led
// to it; it settles on a rule whose end is known; that end is past the
// character; slots are set on the way in; it reads no further.
const ACCEPT = 1, EXACT = 2, PAST = 4, NOTES = 8, SETTLED = 16;
// Emitters.
const TOKEN = 0, BYGROUPS = 1, USING = 2, USINGSELF = 3, USINGBYGROUP = 4;

// numbers reads the numbers of a string that reglex wrote: five bits in
// each character, the least first, and a sixth where more follow.
const DIGIT = new Uint8Array(128);
for (let i = 0; i < 64; i++) DIGIT["ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/".charCodeAt(i)] = i;

class Numbers {
	constructor(s) {
		this.s = s;
		this.at = 0;
	}
	// n is a number from 0 up.
	n() {
		const s = this.s;
		let d = DIGIT[s.charCodeAt(this.at++)];
		let v = d & 31;
		for (let shift = 5; d & 32; shift += 5) {
			d = DIGIT[s.charCodeAt(this.at++)];
			v |= (d & 31) << shift;
		}
		return v;
	}
	// i is a number of either sign.
	i() {
		const v = this.n();
		return v & 1 ? -(v >>> 1) - 1 : v >>> 1;
	}
	list(one) {
		const out = [];
		for (let n = this.n(); n > 0; n--) out.push(one());
		return out;
	}
	ints() {
		return Int32Array.from(this.list(() => this.n()));
	}
	// ranges are pairs of first and last, sorted, as steps from one to the
	// next.
	ranges() {
		let at = 0;
		return Int32Array.from(this.list(() => (at += this.n())));
	}
}

function inRanges(c, ranges) {
	let lo = 0, hi = ranges.length >> 1;
	while (lo < hi) {
		const mid = (lo + hi) >> 1;
		if (ranges[2 * mid] <= c) lo = mid + 1;
		else hi = mid;
	}
	return lo > 0 && c <= ranges[2 * lo - 1];
}

const word = new Numbers(WORD).ranges();
const foldNumbers = new Numbers(FOLDS);
const folds = foldNumbers.list(() => [foldNumbers.n(), foldNumbers.n(), foldNumbers.i()]);

function isWord(c) {
	if (c < 128) return (c >= 97 && c <= 122) || (c >= 65 && c <= 90) || (c >= 48 && c <= 57) || c === 95;
	return inRanges(c, word);
}

// foldOf is one character for all that are c but for case.
function foldOf(c) {
	let lo = 0, hi = folds.length;
	while (lo < hi) {
		const mid = (lo + hi) >> 1, r = folds[mid];
		if (c < r[0]) hi = mid;
		else if (c > r[1]) lo = mid + 1;
		else return c + r[2];
	}
	return c;
}

// wideAt is the character at pos, one past ASCII. Half of a surrogate pair
// is U+FFFD.
function wideAt(t, n, pos) {
	const c = t[pos];
	if (c < 0xd800 || c > 0xdfff) return c;
	if (c < 0xdc00 && pos + 1 < n) {
		const d = t[pos + 1];
		if (d >= 0xdc00 && d <= 0xdfff) return ((c - 0xd800) << 10) + d - 0xdc00 + 0x10000;
	}
	return 0xfffd;
}

function charBefore(t, pos) {
	const c = t[pos - 1];
	if (c < 0xd800 || c > 0xdfff) return c;
	return pos > 1 && c >= 0xdc00 ? (wideAt(t, pos, pos - 2) > 0xffff ? wideAt(t, pos, pos - 2) : 0xfffd) : 0xfffd;
}

function units(c) {
	return c > 0xffff ? 2 : 1;
}

// A set of characters: a byte for each ASCII one, and pairs past them.
function readSet(d) {
	const all = d.ranges();
	const ascii = new Uint8Array(128);
	const wide = [];
	for (let i = 0; i < all.length; i += 2) {
		for (let c = all[i]; c <= all[i + 1] && c < 128; c++) ascii[c] = 1;
		if (all[i + 1] >= 128) wide.push(Math.max(all[i], 128), all[i + 1]);
	}
	return { ascii, wide: Int32Array.from(wide) };
}

// The matcher. Its state is shared by all matches, since none runs inside
// another.
let regs = new Int32Array(64);
let stack = new Int32Array(3 * 256), nstack = 0; // pc, position and trail
let trail = new Int32Array(2 * 256), ntrail = 0; // a register and what it held
let start = 0, steps = 0, maxSteps = MAX_STEPS, slow = false;
const seen = new Set();
const noted = [];

function grow(a) {
	const b = new Int32Array(2 * a.length);
	b.set(a);
	return b;
}

function setReg(r, v) {
	if (ntrail + 2 > trail.length) trail = grow(trail);
	trail[ntrail++] = r;
	trail[ntrail++] = regs[r];
	regs[r] = v;
}

function undo(to) {
	while (ntrail > to) {
		ntrail -= 2;
		regs[trail[ntrail]] = trail[ntrail + 1];
	}
}

function leave(mark) {
	while (noted.length > mark) seen.delete(noted.pop());
}

// same matches the text of group g again at pos and gives where it ends,
// or -1.
function same(t, n, g, flags, pos) {
	const from = regs[2 * g], to = regs[2 * g + 1];
	if (from < 0) return -1;
	const k = to - from;
	if (!(flags & FOLD)) {
		const at = flags & BACK ? pos - k : pos;
		if (at < 0 || at + k > n) return -1;
		for (let i = 0; i < k; i++) if (t[from + i] !== t[at + i]) return -1;
		return flags & BACK ? at : at + k;
	}
	let at = pos;
	if (flags & BACK)
		for (let i = from; i < to; i += units(wideAt(t, to, i))) {
			if (at === 0) return -1;
			at -= units(charBefore(t, at));
		}
	let i = at;
	for (let j = from; j < to; ) {
		if (i >= n) return -1;
		const a = wideAt(t, to, j), b = wideAt(t, n, i);
		if (a !== b && foldOf(a) !== foldOf(b)) return -1;
		i += units(b);
		j += units(a);
	}
	return flags & BACK ? at : i;
}

// isAt reports whether pos is at a place: the start or end of a line, of
// the text, the last line's end, where the rule starts, or an edge of a
// word or none.
function isAt(t, n, where, pos) {
	switch (where) {
		case 0: return pos === 0 || t[pos - 1] === 10;
		case 1: return pos === n || t[pos] === 10;
		case 2: return pos === 0;
		case 3: return pos === n;
		case 4: return pos === n || (pos === n - 1 && t[pos] === 10);
		case 5: return pos === start;
	}
	const before = pos > 0 && isWord(charBefore(t, pos));
	const after = pos < n && isWord(wideAt(t, n, pos));
	return (before !== after) === (where === 6);
}

// run runs code from pc at pos and gives where the match ends, or -1.
function run(code, sets, t, n, pc, pos) {
	const base = nstack, mark = ntrail, notes = noted.length;
	for (;;) {
		if (++steps > maxSteps) {
			slow = true;
			nstack = base;
			undo(mark);
			leave(notes);
			return -1;
		}
		const at = 4 * pc, op = code[at], x = code[at + 1];
		let ok = false;
		switch (op & 15) {
			case CHAR: {
				const s = sets[x];
				if (op & BACK) {
					if (pos > 0) {
						const c = charBefore(t, pos);
						if (c < 128 ? s.ascii[c] === 1 : inRanges(c, s.wide)) {
							pos -= units(c);
							ok = true;
						}
					}
				} else if (pos < n) {
					const c = t[pos];
					if (c < 128) {
						if (s.ascii[c] === 1) {
							pos++;
							ok = true;
						}
					} else {
						const w = wideAt(t, n, pos);
						if (inRanges(w, s.wide)) {
							pos += units(w);
							ok = true;
						}
					}
				}
				pc++;
				break;
			}
			case SPLIT:
				if (op & SKIP) {
					// One character alone can end the loop, so it goes on there.
					// Each character on the way counts as a step.
					const stop = code[at + 3], from = pos;
					while (pos < n && t[pos] !== stop) pos++;
					steps += pos - from;
				}
				if (op & MEMO && steps >= MEMO_AFTER) {
					const k = pc * 2 ** 31 + pos;
					if (seen.has(k)) break;
					seen.add(k);
					noted.push(k);
				}
				if (nstack + 3 > stack.length) stack = grow(stack);
				stack[nstack] = code[at + 2];
				stack[nstack + 1] = pos;
				stack[nstack + 2] = ntrail;
				nstack += 3;
				pc = x;
				ok = true;
				break;
			case JMP:
				pc = x;
				ok = true;
				break;
			case MATCH:
				nstack = base;
				leave(notes);
				return pos;
			case SAVE:
				setReg(x, pos);
				pc++;
				ok = true;
				break;
			case CAP: {
				const from = regs[code[at + 2]];
				setReg(2 * x, Math.min(from, pos));
				setReg(2 * x + 1, Math.max(from, pos));
				pc++;
				ok = true;
				break;
			}
			case MOVED:
				pc = pos !== regs[x] ? code[at + 2] : pc + 1;
				ok = true;
				break;
			case LOOK: {
				const before = ntrail;
				const found = run(code, sets, t, n, x, pos) >= 0;
				const not = (op & NOT) !== 0;
				if (found && not) undo(before);
				pc = code[at + 2];
				ok = found !== not;
				break;
			}
			case CUT: {
				const to = run(code, sets, t, n, x, pos);
				if (to >= 0) {
					pc = code[at + 2];
					pos = to;
					ok = true;
				}
				break;
			}
			case SAME: {
				const to = same(t, n, x, op, pos);
				if (to >= 0) {
					pos = to;
					ok = true;
				}
				pc++;
				break;
			}
			case AT:
				ok = isAt(t, n, x, pos);
				pc++;
				break;
		}
		if (ok) continue;
		if (nstack === base || slow) {
			nstack = base;
			undo(mark);
			leave(notes);
			return -1;
		}
		nstack -= 3;
		pc = stack[nstack];
		pos = stack[nstack + 1];
		undo(stack[nstack + 2]);
	}
}

// match runs rule at pos and leaves its groups in regs.
function match(rule, sets, t, n, pos) {
	if (rule.regs > regs.length) regs = new Int32Array(2 * rule.regs);
	regs.fill(-1, 0, rule.regs);
	start = pos;
	steps = 0;
	slow = false;
	nstack = ntrail = 0;
	return run(rule.code, sets, t, n, 0, pos) >= 0;
}

// The automata. A cell holds the flags of a state, and above them where
// the state's row starts or, for one that settles, the state.
let slots = new Int32Array(16);
let ends = -1; // where the match that follow gives ends, or -1

function wideClass(d, c) {
	const ranges = d.ranges;
	let lo = 0, hi = ranges.length >> 1;
	while (lo < hi) {
		const mid = (lo + hi) >> 1;
		if (ranges[2 * mid] <= c) lo = mid + 1;
		else hi = mid;
	}
	return lo > 0 && c <= ranges[2 * lo - 1] ? d.classes[lo - 1] : d.other;
}

function note(list, pos) {
	for (let i = 0; i < list.length; i++) slots[list[i]] = pos;
}

// follow gives the first rule that may match at pos, or -1, and sets ends
// where it follows that rule's match to its end.
function follow(d, t, n, pos) {
	const cells = d.cells, ascii = d.ascii;
	let cell, end = -1;
	if (pos === 0) cell = d.first[d.first.length - 1];
	else {
		const c = t[pos - 1];
		cell = d.first[c < 128 ? ascii[c] : wideClass(d, charBefore(t, pos))];
	}
	if (d.unset !== null) note(d.unset, -1);
	while (!(cell & SETTLED)) {
		const at = pos;
		let c = d.end;
		if (pos < n) {
			c = t[pos];
			if (c < 128) {
				c = ascii[c];
				pos++;
			} else {
				c = wideAt(t, n, pos);
				pos += units(c);
				c = wideClass(d, c);
			}
		}
		cell = cells[(cell >>> 5) + c];
		if (cell & (ACCEPT | NOTES)) {
			if (cell & ACCEPT) end = at;
			if (cell & NOTES) note(d.saves[cell & SETTLED ? cell >>> 5 : cells[(cell >>> 5) + d.width - 1]], at);
		}
	}
	const s = cell >>> 5;
	if (!(cell & EXACT)) ends = -1;
	else {
		if (cell & PAST) end = pos;
		if (cell & NOTES) note(d.late[s], pos);
		ends = end;
	}
	return d.win[s];
}

// Spans are triples of numbers: a type, a start and an end.
class Spans {
	constructor() {
		this.a = new Int32Array(3 * 256);
		this.n = 0;
	}
	add(type, from, to) {
		if (from === to) return;
		if (this.n + 3 > this.a.length) this.a = grow(this.a);
		const a = this.a, n = this.n;
		a[n] = type;
		a[n + 1] = from;
		a[n + 2] = to;
		this.n = n + 3;
	}
	// join adds to the last span past from where the new one goes on from
	// there in the same type.
	join(from, type, a, b) {
		const n = this.n;
		if (n > from && this.a[n - 3] === type && this.a[n - 1] === a) this.a[n - 1] = b;
		else this.add(type, a, b);
	}
}

// Job is one text's lexing: the texts that lexers made, the depth of
// calls, and the matches that ran out of steps.
class Job {
	constructor(options) {
		this.made = [];
		this.size = 0;
		this.depth = 0;
		this.slow = [];
		this.steps = (options && options.steps) || 0;
	}
	make(t) {
		const at = MADE + this.size;
		this.made.push({ at, t });
		this.size += t.length;
		return at;
	}
	// text gives the units of a span whose positions are in t from base on
	// or in a text made.
	text(t, base, from, to) {
		if (from < MADE) return t.subarray(from - base, to - base);
		let i = this.made.length - 1;
		while (this.made[i].at > from) i--;
		const m = this.made[i];
		return m.t.subarray(from - m.at, to - m.at);
	}
}

// encoder writes a long text of ASCII characters alone faster than a loop
// does. An engine may lack it.
const encoder = typeof TextEncoder === "undefined" ? null : new TextEncoder();
let bytes = new Uint8Array(0);

function encode(s, to) {
	const n = s.length;
	const t = to === undefined ? new Uint16Array(n) : to.subarray(0, n);
	if (encoder !== null && n >= 256 && n <= MAX_SPARE) {
		if (bytes.length < n) bytes = new Uint8Array(Math.min(2 * n, MAX_SPARE));
		// As many bytes as characters, and all read: each is ASCII.
		const { read, written } = encoder.encodeInto(s, bytes);
		if (read === n && written === n) {
			t.set(n === bytes.length ? bytes : bytes.subarray(0, n));
			return t;
		}
	}
	for (let i = 0; i < n; i++) t[i] = s.charCodeAt(i);
	return t;
}

function decode(t) {
	let s = "";
	for (let i = 0; i < t.length; i += 8192) s += String.fromCharCode.apply(null, t.subarray(i, i + 8192));
	return s;
}

// lineEnds gives t with \r\n and \r as \n, and t itself where it has none.
function lineEnds(t) {
	if (t.indexOf(13) < 0) return t;
	const out = new Uint16Array(t.length);
	let n = 0;
	for (let i = 0; i < t.length; i++) {
		if (t[i] === 13 && t[i + 1] === 10) continue;
		out[n++] = t[i] === 13 ? 10 : t[i];
	}
	return out.subarray(0, n);
}

const byName = new Map();
let resolver = null;

// find gives the lexer of a name or alias, as it is or else in lower case,
// among the modules loaded, or null.
export function find(name) {
	const e = byName.get(name) || byName.get(name.toLowerCase());
	return e ? e.lexer : null;
}

// setResolver sets the function that gives the lexer a rule calls by name, in
// place of find: a Lexer, a function of a text and whether it is nested
// that gives pairs of a type and a value, or null.
export function setResolver(f) {
	resolver = f;
}

// The names that no lexer had, while missing runs.
let missed = null;

function callee(name) {
	const c = resolver ? resolver(name) : find(name);
	if (!c && missed !== null) missed.add(name);
	return c;
}

// missing runs f and gives the names that lexers called in it and that no
// lexer had. page.js loads those.
export function missing(f) {
	const names = (missed = new Set());
	try {
		f();
	} finally {
		missed = null;
	}
	return names;
}

function register(lexer, file, globs) {
	// A lexer's name comes before another's alias, and then the last file,
	// whatever the order the modules load in.
	const put = (name, own) => {
		for (const k of [name, name.toLowerCase()]) {
			const e = byName.get(k);
			if (!e || (own && !e.own) || (own === e.own && file > e.file)) byName.set(k, { lexer, own, file });
		}
	};
	for (const a of lexer.aliases) put(a, false);
	put(lexer.name, true);
	files.push({ lexer, file: file + ".xml", ...globs });
	sorted = false;
}

// The lexers loaded with their patterns of file names, and whether they are
// in order: the higher priority first, then the XML file that comes first,
// the order in which chroma registers them.
const files = [];
let sorted = true;

// The suffixes chroma's registry passes over.
const PASSED = ["~", ".bak", ".old", ".orig", ".dpkg-dist", ".dpkg-old", ".ucf-dist", ".ucf-new", ".ucf-old", ".rpmnew", ".rpmorig", ".rpmsave", ".in"];

// matchFilename gives the lexer for a file by its name among the modules
// loaded, or null. It takes the name after the last slash, and tries it as
// it is and without a suffix of a backup such as .orig.
export function matchFilename(filename) {
	if (!sorted) files.sort((a, b) => b.priority - a.priority || (a.file < b.file ? -1 : 1));
	sorted = true;
	const base = filename === "" ? "." : filename.replace(/\/+$/, "").replace(/^.*\//s, "");
	if (base === "") return null;
	const tries = [base, ...PASSED.filter((s) => base.endsWith(s)).map((s) => base.slice(0, -s.length))].map((s) => Array.from(s));
	for (const list of ["filenames", "aliasFilenames"])
		for (const f of files)
			if (f[list].some((g) => tries.some((s) => globMatch(Array.from(g), s)))) return f.lexer;
	return null;
}

// globMatch tells whether the pattern g, in the form of Go's filepath.Match,
// matches all of s, which holds no slash. Both are arrays of characters.
function globMatch(g, s) {
	let i = 0, at = 0, star = -1, from = 0;
	while (i < s.length) {
		let next = -1;
		if (g[at] === "*") {
			star = ++at;
			from = i;
			continue;
		}
		if (at < g.length) next = globOne(g, at, s[i]);
		if (next >= 0) {
			at = next;
			i++;
		} else if (star >= 0) {
			at = star;
			i = ++from;
		} else return false;
	}
	while (g[at] === "*") at++;
	return at === g.length;
}

// globOne gives where the pattern g goes on after its element at at, which
// is not a star, when that matches the character c, and else -1.
function globOne(g, at, c) {
	if (g[at] === "?") return at + 1;
	if (g[at] !== "[") {
		if (g[at] === "\\") at++;
		return g[at] === c ? at + 1 : -1;
	}
	const not = g[++at] === "^";
	if (not) at++;
	const end = () => {
		if (g[at] === "\\") at++;
		return g[at++].codePointAt(0);
	};
	const r = c.codePointAt(0);
	let any = false;
	do {
		const lo = end();
		let hi = lo;
		if (g[at] === "-") {
			at++;
			hi = end();
		}
		if (lo <= r && r <= hi) any = true;
	} while (g[at] !== "]");
	return any === not ? -1 : at + 1;
}

// call lexes the text t, at base, as another lexer.
function call(job, c, t, base, nested, out) {
	if (typeof c !== "function") {
		if (!nested) {
			const u = lineEnds(t);
			if (u !== t) {
				t = u;
				base = job.make(t);
			}
		}
		c.all(job, t, base, nested, out);
		return;
	}
	const text = decode(t);
	let at = 0;
	for (const [type, value] of c(text, nested)) {
		const i = text.indexOf(value, at);
		if (i >= 0) {
			at = i + value.length;
			out.add(type, base + i, base + at);
		} else {
			const p = job.make(encode(value));
			out.add(type, p, p + value.length);
		}
	}
}

// What spans used for one text, for the next: null while a call uses it.
const MAX_SPARE = 1 << 18;
let spareText = null, spareSpans = null;

export class Lexer {
	constructor(name, aliases, strings, data) {
		this.name = name;
		this.aliases = aliases;
		this.strings = strings;
		this.data = data;
		this.states = null;
	}

	// load reads the lexer's data, at its first use.
	load() {
		const d = new Numbers(this.data), strings = this.strings;
		this.data = "";
		this.ensureNL = d.n() === 1;
		const delegate = d.n();
		this.delegate = delegate ? strings[delegate - 1] : null;
		this.root = d.n();
		this.sets = d.list(() => readSet(d));
		const emitter = () => {
			const e = { kind: d.n(), type: 0, name: "", state: 0, lexer: 0, code: 0, remap: null, kids: null };
			switch (e.kind) {
				case TOKEN: e.type = d.i(); break;
				case USING:
					e.name = strings[d.n()];
					e.remap = new Map();
					// The first of two for one type holds.
					for (const [a, b] of d.list(() => [d.i(), d.i()])) if (!e.remap.has(a)) e.remap.set(a, b);
					break;
				case USINGSELF: e.state = d.n(); break;
				case USINGBYGROUP:
					e.lexer = d.n();
					e.code = d.n();
				// falls through
				case BYGROUPS: e.kids = d.list(emitter);
			}
			return e;
		};
		const rules = d.list(() => {
			const r = { groups: d.n(), regs: d.n(), one: d.n() === 1, code: null, moves: null, emit: null };
			const code = new Int32Array(4 * d.n());
			for (let i = 0; i < code.length; i += 4) {
				const op = (code[i] = d.n());
				switch (op & 15) {
					case CHAR: case JMP: case SAVE: case SAME: case AT: code[i + 1] = d.n(); break;
					case SPLIT: case CAP: case MOVED: case LOOK: case CUT:
						code[i + 1] = d.n();
						code[i + 2] = d.n();
				}
				if (op & SKIP) code[i + 3] = d.n();
			}
			r.code = code;
			// A move pushes state, or the state it is in at -1, or pops.
			r.moves = d.list(() => ({ state: d.i(), pop: d.n(), check: d.n() === 1 }));
			if (r.moves.length === 0) r.moves = null;
			if (d.n()) r.emit = emitter();
			return r;
		});
		const autos = d.list(() => readAutomaton(d));
		this.states = d.list(() => {
			// scans has, by rule, what a match of the rule goes on over, or null.
			const s = { name: strings[d.n()], rules: null, auto: null, scans: null };
			if (d.n()) {
				s.rules = d.list(() => rules[d.n()]);
				const a = d.n();
				if (a) s.auto = autos[a - 1];
				for (let k = d.n(); k > 0; k--) {
					if (s.scans === null) s.scans = new Array(s.rules.length).fill(null);
					s.scans[d.n()] = readScan(d, this.sets);
				}
			}
			return s;
		});
	}

	// all lexes t, at base, from the root state, through the delegate where
	// the lexer names one.
	all(job, t, base, nested, out) {
		if (this.states === null) this.load();
		if (this.delegate === null) {
			this.lex(job, t, base, this.root, nested, out);
			return;
		}
		const root = callee(this.delegate);
		if (!root) throw new Error("no such lexer");
		const lang = new Spans();
		this.lex(job, t, base, this.root, nested, lang);
		const a = lang.a, n = lang.n;
		let size = 0, mixed = false;
		for (let i = 0; i < n; i += 3) {
			if (a[i] === OTHER) size += a[i + 2] - a[i + 1];
			else mixed = true;
		}
		if (!mixed) {
			call(job, root, t, base, nested, out);
			return;
		}
		// Each Other span takes its types from the root lexer's spans of the
		// Other text, cut to its length.
		const other = new Uint16Array(size);
		for (let i = 0, at = 0; i < n; i += 3)
			if (a[i] === OTHER) {
				other.set(job.text(t, base, a[i + 1], a[i + 2]), at);
				at += a[i + 2] - a[i + 1];
			}
		const rest = new Spans();
		call(job, root, other, 0, nested, rest);
		const from = out.n, b = rest.a;
		let next = 0, type = 0, at = 0, to = 0;
		// Where in the Other text the span at k of lang starts.
		let k = 0, kAt = 0;
		for (let i = 0; i < n; i += 3) {
			if (a[i] !== OTHER) {
				out.join(from, a[i], a[i + 1], a[i + 2]);
				continue;
			}
			for (let left = a[i + 2] - a[i + 1]; left > 0; ) {
				if (at === to) {
					if (next === rest.n) break;
					type = b[next];
					at = b[next + 1];
					to = b[next + 2];
					next += 3;
					continue;
				}
				const end = Math.min(to, at + left);
				left -= end - at;
				if (at >= MADE) {
					out.join(from, type, at, end);
					at = end;
				}
				while (at < end) {
					if (at < kAt) k = kAt = 0;
					const len = a[k] === OTHER ? a[k + 2] - a[k + 1] : 0;
					if (at >= kAt + len) {
						kAt += len;
						k += 3;
						continue;
					}
					const stop = Math.min(end, kAt + len), p = a[k + 1] + at - kAt;
					out.join(from, type, p, p + stop - at);
					at = stop;
				}
			}
		}
	}

	// lex lexes t, at base, from the state first and adds its spans to out.
	lex(job, t, base, first, nested, out) {
		if (job.depth >= MAX_DEPTH) throw new Error("calls too deep");
		job.depth++;
		const end = t.length, from = out.n;
		if (nested || !this.ensureNL || (end > 0 && t[end - 1] === 10)) {
			this.loop(job, t, end, base, first, out);
		} else {
			const u = new Uint16Array(end + 1);
			u.set(t);
			u[end] = 10;
			if (base >= MADE) this.loop(job, u, end, job.make(u), first, out);
			else {
				this.loop(job, u, end, base, first, out);
				splitNewline(job, out, from, base + end);
			}
		}
		job.depth--;
	}

	// loop is chroma's loop over the units of t up to end.
	loop(job, t, end, base, first, out) {
		const states = this.states, sets = this.sets, n = t.length;
		const depths = [first];
		let pos = 0, last = -1, stuck = 0;
		// The rule of one character that gave the last span, whose next match
		// makes the span longer.
		let ran = null;
		while (pos < end && depths.length > 0) {
			if (pos !== last) {
				last = pos;
				stuck = 0;
			} else if (++stuck >= MAX_STUCK) {
				const k = units(wideAt(t, n, pos));
				out.add(ERROR, base + pos, base + pos + k);
				pos += k;
				stuck = 0;
				continue;
			}
			const state = depths[depths.length - 1], st = states[state], rules = st.rules;
			if (rules === null) throw new Error("unknown state");
			const auto = st.auto;
			let w = 0, to = -1, rule = null;
			if (auto !== null) {
				w = follow(auto, t, n, pos);
				if (w < 0) w = rules.length;
				else if (ends > pos) {
					rule = rules[w];
					const g = auto.groups === null ? null : auto.groups[w];
					if (g !== null) {
						to = this.give(job, g, rule.emit, t, pos, ends, base, out);
						if (to < 0) rule = null;
						ran = null;
					} else if (rule.emit === null || rule.emit.kind === TOKEN) {
						to = ends;
						if (rule.one && st.scans !== null && st.scans[w] !== null) to = scanFrom(st.scans[w], t, to, end);
						const e = rule.emit;
						if (e !== null && e.type !== IGNORE) {
							if (rule === ran && out.a[out.n - 1] === base + pos) out.a[out.n - 1] = base + to;
							else out.add(e.type, base + pos, base + to);
						}
						ran = rule.one ? rule : null;
					} else {
						to = ends;
						ran = null;
						this.emit(job, rule.emit, t, pos, to, base, out);
					}
					if (rule !== null) {
						pos = to;
						if (rule.moves !== null) move(depths, rule.moves, state);
						continue;
					}
				} else if (ends === pos && (auto.groups === null || auto.groups[w] === null)) {
					rule = rules[w];
					regs[0] = regs[1] = pos;
				}
			}
			ran = null;
			for (; rule === null && w < rules.length; w++) {
				maxSteps = job.steps || MAX_STEPS + STEPS_PER_CHAR * n;
				if (match(rules[w], sets, t, n, pos)) rule = rules[w];
				if (slow) job.slow.push({ lexer: this.name, state, rule: w, pos, text: t });
			}
			if (rule === null) {
				if (t[pos] === 10 && state !== first) {
					depths.length = 1;
					depths[0] = first;
					continue;
				}
				const k = units(wideAt(t, n, pos));
				out.add(ERROR, base + pos, base + pos + k);
				pos += k;
				continue;
			}
			const at = regs[0];
			to = pos = regs[1];
			const e = rule.emit;
			// The groups, for a call inside may use the registers.
			const groups = e !== null && e.kids !== null ? regs.slice(0, 2 * rule.groups) : null;
			const depth = depths.length;
			if (rule.moves !== null) move(depths, rule.moves, state);
			// A match of nothing that leaves the state as it was would never
			// move on, so chroma takes one character as an error.
			if (to === at && depths.length === depth && depths[depth - 1] === state) {
				const k = units(wideAt(t, n, pos));
				out.add(ERROR, base + pos, base + pos + k);
				pos += k;
			}
			if (groups !== null) this.emitGroups(job, e, t, groups, base, out);
			else if (e !== null) this.emit(job, e, t, at, to, base, out);
		}
		if (pos < end && depths.length === 0) out.add(ERROR, base + pos, base + end);
	}

	// give adds the spans of a match whose groups an automaton noted, and
	// gives the match's end, or -1 where a matcher must look.
	give(job, g, e, t, at, end, base, out) {
		const edge = (slot, off) => (slot === -1 ? at : slot === -2 ? end : slots[slot]) + off;
		if (g.end >= 0) end = slots[g.end];
		if (end <= at) return -1;
		const parts = g.parts, n = parts.length;
		if (!g.calls) {
			for (let i = 0; i < n; i++) {
				const p = parts[i];
				if (p.opt && edge(p.to, 0) < 0) continue;
				const a = edge(p.from, p.fromOff), b = edge(p.to, p.toOff);
				if (b > a) out.add(p.type, base + a, base + b);
			}
			return end;
		}
		// A call inside may use the slots, so all are read first.
		const edges = new Int32Array(2 * n);
		for (let i = 0; i < n; i++) {
			const p = parts[i];
			let a = edge(p.from, p.fromOff), b = edge(p.to, p.toOff);
			if ((p.opt && edge(p.to, 0) < 0) || b <= a) a = b = at;
			edges[2 * i] = a;
			edges[2 * i + 1] = b;
		}
		for (let i = 0; i < n; i++) {
			const p = parts[i], a = edges[2 * i], b = edges[2 * i + 1];
			if (p.kid >= 0) this.emit(job, e.kids[p.kid], t, a, b, base, out);
			else if (b > a) out.add(p.type, base + a, base + b);
		}
		return end;
	}

	// emit adds the spans e, an emitter of one group, gives for the text
	// from from to to.
	emit(job, e, t, from, to, base, out) {
		switch (e.kind) {
			case TOKEN:
				if (e.type !== IGNORE) out.add(e.type, base + from, base + to);
				return;
			case USINGSELF:
				if (from !== to) this.lex(job, t.subarray(from, to), base + from, e.state, true, out);
				return;
			case USING: {
				const c = callee(e.name);
				if (!c) throw new Error("no such lexer");
				if (from === to) return;
				const n = out.n;
				call(job, c, t.subarray(from, to), base + from, true, out);
				if (e.remap.size === 0 && typeof c !== "function") return;
				const a = out.a;
				let k = n;
				for (let i = n; i < out.n; i += 3) {
					const type = e.remap.has(a[i]) ? e.remap.get(a[i]) : a[i];
					if (type === IGNORE) continue;
					a[k] = type;
					a[k + 1] = a[i + 1];
					a[k + 2] = a[i + 2];
					k += 3;
				}
				out.n = k;
				return;
			}
		}
		// Of a bygroups inside another there is no group left.
		out.add(ERROR, base + from, base + to);
	}

	emitGroups(job, e, t, groups, base, out) {
		const kids = e.kids;
		if (kids.length !== groups.length / 2 - 1) {
			out.add(ERROR, base + groups[0], base + groups[1]);
			return;
		}
		// A group that took no part has an empty text.
		for (let i = 0; i < groups.length; i += 2) if (groups[i] < 0) groups[i] = groups[i + 1] = 0;
		let sub = null;
		if (e.kind === USINGBYGROUP) sub = callee(decode(t.subarray(groups[2 * e.lexer], groups[2 * e.lexer + 1])));
		for (let i = 0; i < kids.length; i++) {
			const a = groups[2 * i + 2], b = groups[2 * i + 3];
			if (sub && i === e.code - 1) call(job, sub, t.subarray(a, b), base + a, false, out);
			else this.emit(job, kids[i], t, a, b, base, out);
		}
	}

	// spans gives the tokens of text as an Int32Array of triples: a type,
	// and where the token starts and ends in text, in UTF-16 units. A
	// newline that the lexer adds to a text without one is left out.
	spans(text, options) {
		// The memory of the last text is used again, unless a call is inside
		// another or options may keep the text.
		let room = spareText, out = spareSpans;
		spareText = spareSpans = null;
		if (room === null || room.length < text.length) room = new Uint16Array(Math.max(2 * text.length, 1024));
		if (out === null) out = new Spans();
		out.n = 0;
		const src = options ? encode(text) : encode(text, room);
		// An engine searches a string faster than an array.
		const t = text.indexOf("\r") < 0 ? src : lineEnds(src);
		const job = new Job(options);
		this.all(job, t, 0, false, out);
		const a = out.a;
		let n = out.n;
		if (job.size > 0) {
			n = 0;
			for (let i = 0; i < out.n; i += 3) {
				if (a[i + 1] >= MADE) continue;
				a[n] = a[i];
				a[n + 1] = a[i + 1];
				a[n + 2] = a[i + 2];
				n += 3;
			}
		}
		if (t !== src) {
			// Back to positions in the text with its own line ends. A token
			// that ends in a line end takes both its characters.
			const at = new Int32Array(t.length + 1);
			let k = 0;
			for (let i = 0; i < src.length; i++) {
				if (src[i] === 13 && src[i + 1] === 10) i++;
				at[++k] = i + 1;
			}
			for (let i = 0; i < n; i += 3) {
				a[i + 1] = at[a[i + 1]];
				a[i + 2] = at[a[i + 2]];
			}
		}
		if (room.length <= MAX_SPARE) spareText = room;
		if (a.length <= MAX_SPARE) spareSpans = out;
		return a.slice(0, n);
	}

	// tokens gives the tokens of text as pairs of a type and a value, as
	// chroma gives them: with \n as the line ends, and with a newline that
	// the lexer adds.
	tokens(text, options) {
		// A nested text has its line ends as they are, as in chroma.
		const units = encode(text), job = new Job(options);
		const t = options && options.nested ? units : lineEnds(units);
		const out = new Spans();
		if (options && options.state !== undefined) {
			if (this.states === null) this.load();
			this.lex(job, t, 0, this.states.findIndex((s) => s.name === options.state), options.nested, out);
		} else this.all(job, t, 0, Boolean(options && options.nested), out);
		if (options) options.slow = job.slow;
		const src = t === units ? text : decode(t);
		const list = [], a = out.a;
		for (let i = 0; i < out.n; i += 3) {
			const from = a[i + 1], to = a[i + 2];
			list.push([a[i], from < MADE ? src.slice(from, to) : decode(job.text(t, 0, from, to))]);
		}
		return list;
	}
}

// move changes the stack of states as a rule in state says.
function move(depths, moves, state) {
	for (let i = 0; i < moves.length; i++) {
		const m = moves[i];
		if (m.check && depths.length === 0) throw new Error("pop of an empty stack");
		if (m.pop > 0) for (let k = m.pop; k > 0 && depths.length > 0; k--) depths.pop();
		else if (!m.check) depths.push(m.state < 0 ? state : m.state);
	}
}

// splitNewline takes the newline a lexer added at end out of the spans past
// from, as a text made.
function splitNewline(job, out, from, end) {
	const a = out.a, n = out.n;
	let i = from;
	while (i < n && !(a[i + 2] > end && a[i + 1] < MADE)) i += 3;
	if (i === n) return;
	const tail = a.slice(i, n);
	out.n = i;
	for (let k = 0; k < tail.length; k += 3) {
		const type = tail[k], at = tail[k + 1], to = tail[k + 2];
		if (to <= end || at >= MADE) {
			out.add(type, at, to);
			continue;
		}
		if (at < end) out.add(type, at, end);
		const p = job.make(Uint16Array.of(10));
		out.add(type, p, p + 1);
	}
}

// readScan reads what a run of one rule goes on over: the characters with 1
// in on and, past a character with 1 in after, one where it and the next
// have a bit in common, the first in x and the second in y.
function readScan(d, sets) {
	const scan = { on: sets[d.n()].ascii, after: null, x: null, y: null };
	if (d.n() === 0) return scan;
	scan.after = sets[d.n()].ascii;
	const table = () => {
		const a = new Uint8Array(128);
		for (let i = 0; i < 128; ) {
			const v = d.n();
			for (let k = d.n(); k >= 0; k--) a[i++] = v;
		}
		return a;
	};
	scan.x = table();
	scan.y = table();
	return scan;
}

// scanFrom gives where the run that a match ending at pos starts ends. The
// match is of one character, so pos is not 0.
function scanFrom(scan, t, pos, end) {
	const on = scan.on, x = scan.x;
	for (;;) {
		let c = 0;
		while (pos < end && (c = t[pos]) < 128 && on[c] === 1) pos++;
		if (x === null || pos + 1 >= end || c >= 128) return pos;
		const next = t[pos + 1], before = t[pos - 1];
		if (next >= 128 || before >= 128 || (x[c] & scan.y[next]) === 0 || scan.after[before] === 0) return pos;
		pos++;
	}
}

function readAutomaton(d) {
	const classes = d.n(), width = classes + 1;
	const ascii = new Uint16Array(128);
	for (let i = 0; i < 128; ) {
		const c = d.n();
		for (let k = d.n(); k >= 0; k--) ascii[i++] = c;
	}
	const ranges = d.ranges(), rclass = d.ints();
	const other = d.n(), end = d.n();
	const start = d.ints();
	// Each state: the rule it settles on, or -2 where it reads on.
	const n = d.n(), win = new Int32Array(n), place = new Uint32Array(n);
	let row = 0;
	for (let s = 0; s < n; s++) {
		const flags = d.n();
		if (flags & SETTLED) {
			win[s] = d.n() - 1;
			place[s] = ((s << 5) | flags) >>> 0;
		} else {
			win[s] = -2;
			place[s] = ((row << 5) | flags) >>> 0;
			row += width;
		}
	}
	// The rows are templates, with the states a row has of its own.
	const templates = d.list(() => {
		const t = new Int32Array(classes);
		for (let c = 0; c < classes; ) {
			const s = d.n() - 1;
			for (let k = d.n(); k >= 0; k--) t[c++] = s;
		}
		return t;
	});
	const cells = new Uint32Array(row);
	row = 0;
	for (let s = 0; s < n; s++) {
		if (win[s] !== -2) continue;
		const t = templates[d.n()];
		for (let c = 0; c < classes; c++) if (t[c] >= 0) cells[row + c] = place[t[c]];
		let key = 0;
		for (let k = d.n(); k > 0; k--) {
			key += d.n();
			cells[row + key] = place[s + d.i()];
		}
		cells[row + classes] = s;
		row += width;
	}
	const a = { width, ascii, ranges, classes: rclass, other, end, win, cells, first: Uint32Array.from(start, (s) => place[s]), unset: null, saves: null, late: null, groups: null };
	if (d.n()) {
		a.unset = d.ints();
		const lists = d.list(() => d.ints());
		a.saves = new Array(n).fill(lists[0]);
		a.late = new Array(n).fill(lists[0]);
		for (let s = 0; s < n; s++)
			if (place[s] & NOTES) {
				a.saves[s] = lists[d.n()];
				a.late[s] = lists[d.n()];
			}
		let most = 0;
		a.groups = d.list(() => {
			if (d.n() === 0) return null;
			const g = { end: d.n() - 1, calls: false, parts: null };
			most = Math.max(most, g.end);
			g.parts = d.list(() => {
				const p = { type: d.i(), kid: d.n() - 1, from: d.n() - 2, fromOff: d.i(), to: d.n() - 2, toOff: d.i(), opt: d.n() === 1 };
				if (p.kid >= 0) g.calls = true;
				most = Math.max(most, p.from, p.to);
				return p;
			});
			return g;
		});
		for (const l of [a.unset, ...lists]) for (const k of l) most = Math.max(most, k);
		if (most >= slots.length) slots = new Int32Array(2 * most + 2);
	}
	return a;
}

// lexer makes the lexer of a module that reglex wrote and registers it.
// file is the name of its XML file, and globs its patterns of file names and
// its priority.
export function lexer(file, name, aliases, globs, strings, data) {
	const l = new Lexer(name, aliases, strings, data);
	register(l, file, globs);
	return l;
}

// matchAt runs one rule of a state at pos, for the checks: it gives the
// registers of the groups, null for no match, or "slow".
export function matchAt(lexer, state, rule, t, pos, limit) {
	if (lexer.states === null) lexer.load();
	const r = lexer.states.find((s) => s.name === state).rules[rule];
	maxSteps = limit || MAX_STEPS + STEPS_PER_CHAR * t.length;
	const ok = match(r, lexer.sets, t, t.length, pos);
	if (slow) return "slow";
	return ok ? Array.from(regs.subarray(0, 2 * r.groups)) : null;
}
