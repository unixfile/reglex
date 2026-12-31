// reglex's JavaScript runtime: chroma's loop of states, its delegation and
// emitters, and the matcher of a rule's instructions. It does what package
// rt does in Go. A text is an array of UTF-16 units, so positions are those
// of a JavaScript string.
import { WORD, FOLDS, ERROR, OTHER, IGNORE } from "./tables.js";

export { NAMES, CLASSES, VERSION } from "./tables.js";

// The steps of one match, where chroma allows 2 s, and those added for each
// character of the text, so that a long literal has the steps to reach its end.
const MAX_STEPS = 5_000_000, STEPS_PER_CHAR = 64;
// The steps a match takes before it notes where it was, and those it takes more
// for each unit it has come past. A match of a long string never goes back, so
// notes would cost it time for nothing.
const MEMO_AFTER = 1000, MEMO_PER_UNIT = 16;
const FAR = 1024; // units read ahead in vain, or by a loop, that are noted
const MAX_WASTE = 2 ** 20; // units a state's automaton may read in vain
const MAX_TABLES = 2 ** 20, MAX_WORDS = 2 ** 24; // the bitmaps of a rule, and 32-bit words of all
const MAX_STUCK = 1000; // rounds at one position before chroma moves on
const MAX_DEPTH = 1024; // calls to a lexer inside each other
const MADE = 2 ** 30; // where the positions of texts that lexers made start

// The instructions.
const CHAR = 0, SPLIT = 1, JMP = 2, MATCH = 3, SAVE = 4, CAP = 5, MOVED = 6, LOOK = 7, CUT = 8, SAME = 9, AT = 10;
// Flags of an instruction.
const BACK = 16, NOT = 32, FOLD = 64, MEMO = 128, SKIP = 256;
// What the first three say of a split: that it takes all that its loop takes,
// that its outcome depends on the text of groups, and that it is in the body of
// a look of which only counts whether it matches. The last goes for the match
// of such a body too.
const ALL = BACK, DEPENDS = NOT, YES = FOLD;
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
let stack = new Int32Array(4 * 256), nstack = 0; // pc, position, and the lengths of trail and noted
let trail = new Int32Array(2 * 256), ntrail = 0; // a register and what it held
let start = 0, steps = 0, maxSteps = MAX_STEPS, slow = false;
// What the matches of the text have noted, or null, the rule that runs, and
// the splits and positions that its runs have come through. Those that failed
// are taken out as the match goes back.
let memory = null, runs = null, after = MEMO_AFTER;
let noted = new Int32Array(2 * 256), nnoted = 0;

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

// What Memory's been gives: whether a way on from a split leads to a match,
// where that is known.
const NEW = 0, FAILS = 1, HOLDS = 2;

// Memory holds what the matches of one text note, as memory.go of reglex's
// runtime describes it: where the splits of a rule failed or held, which stays so
// for the rest of the text, how far its loops went, and what the automata read in vain.
class Memory {
	constructor(t, n) {
		this.t = t;
		this.n = n;
		this.rules = new Map(); // by rule, its bitmaps and whether it keeps any
		this.size = 0;
		this.words = null; // the texts of groups, by a sum and their length
		this.count = 0;
		this.sums = this.powers = null;
		// The part asked for last, and its word.
		this.oneFrom = this.oneTo = -1;
		this.one = null;
		this.ahead = null;
		this.aheadAt = this.aheadEnd = this.aheadLen = -1;
		// The split asked for last, its group, up to where, and the answer.
		this.need = null;
		this.from = this.to = this.end = this.last = -1;
		// The last part of the text that no way with this stop can pass the end of.
		this.stop0 = null;
		this.reachFrom = this.reachTo = -1;
		this.pres = new Map();
		this.took = null;
		this.wasted = null;
	}

	// sumOf gives the sum of the n units of the text from from on.
	sumOf(from, n) {
		return (this.sums[from + n] - Math.imul(this.sums[from], this.powers[n])) | 0;
	}

	// wordOf gives the word of the text from from to to: a number, where the
	// text comes last, or -1 while that is not known, and where it comes last
	// up to end.
	wordOf(from, to) {
		if (from === this.oneFrom && to === this.oneTo) return this.one;
		const t = this.t, n = to - from;
		this.oneFrom = from;
		this.oneTo = to;
		if (this.words === null) {
			this.words = new Map();
			const s = (this.sums = new Int32Array(this.n + 1)), p = (this.powers = new Int32Array(this.n + 1));
			p[0] = 1;
			for (let i = 0; i < this.n; i++) {
				s[i + 1] = (Math.imul(s[i], 16777619) + t[i] + 1) | 0;
				p[i + 1] = Math.imul(p[i], 16777619);
			}
		}
		const sum = this.sumOf(from, n) >>> 0;
		const key = sum * 2 ** 20 + (n % 2 ** 20);
		let list = this.words.get(key);
		if (list === undefined) this.words.set(key, (list = []));
		for (const w of list) {
			if (w.n !== n) continue;
			let i = w.from === from ? n : 0;
			while (i < n && t[w.from + i] === t[from + i]) i++;
			if (i === n) return (this.one = w);
		}
		const w = { id: ++this.count, from, n, last: -1, end: -1, near: -1 };
		list.push(w);
		return (this.one = w);
	}

	// stopOf gives where the first unit from pos on is that no way to dep's text
	// can take, or the end of the text.
	stopOf(dep, pos) {
		const t = this.t, stop = dep.stop;
		if (stop === null) return this.n;
		// The part before the one that is known has to be read, and no more.
		let to = this.n, end = to;
		if (this.stop0 === stop && pos <= this.reachTo) {
			if (pos >= this.reachFrom) return this.reachTo;
			to = this.reachFrom;
			end = this.reachTo;
		}
		let i = pos;
		while (i < to && (t[i] > 127 || !((stop[t[i] >> 5] >> (t[i] & 31)) & 1))) i++;
		if (i < to) end = i;
		this.stop0 = stop;
		this.reachFrom = pos;
		return (this.reachTo = end);
	}

	// lastWord gives where the text from from to to comes last, if that is at
	// end or before, and else the last place up to end where it comes.
	lastWord(from, to, end) {
		const w = this.wordOf(from, to);
		if (w.last < 0 && (end === this.n || to - from <= 64)) w.last = this.lastOf(from, to - from, this.n);
		if (w.last >= 0 && w.last <= end) return w.last;
		if (w.end !== end) {
			w.end = end;
			w.near = this.lastOf(from, to - from, end);
		}
		return w.near;
	}

	// lastOf gives where the n units at from come last up to end.
	lastOf(from, n, end) {
		const t = this.t;
		if (n <= 64) {
			let at = Math.min(this.n - n, end);
			for (; at > from; at--) {
				let i = 0;
				while (i < n && t[at + i] === t[from + i]) i++;
				if (i === n) break;
			}
			return at;
		}
		// A match asks for a long group again and again, a unit shorter each
		// time. ahead has, for each place past from, how much of what starts
		// there also comes from there on or later, up to end.
		if (this.ahead === null) this.ahead = new Int32Array(this.n + 1);
		const z = this.ahead;
		if (this.aheadAt !== from || this.aheadEnd !== end) {
			const m = this.n - from, l = Math.min(m, end - from + 1);
			z[0] = m;
			for (let i = 1, lo = 0, hi = 0; i < l; i++) {
				let k = i < hi ? Math.min(hi - i, z[i - lo]) : 0;
				while (i + k < m && t[from + k] === t[from + i + k]) k++;
				if (i + k > hi) {
					lo = i;
					hi = i + k;
				}
				z[i] = k;
			}
			for (let i = l - 2; i >= 0; i--) if (z[i] < z[i + 1]) z[i] = z[i + 1];
			this.aheadAt = from;
			this.aheadEnd = end;
			this.aheadLen = l;
		}
		let lo = 0, hi = this.aheadLen;
		while (lo < hi) {
			const mid = (lo + hi) >> 1;
			if (z[mid] >= n) lo = mid + 1;
			else hi = mid;
		}
		return from + lo - 1;
	}

	// holds reports whether the units of s stand at pos.
	holds(s, pos) {
		if (pos + s.length > this.n) return false;
		for (let i = 0; i < s.length; i++) if (this.t[pos + i] !== s.charCodeAt(i)) return false;
		return true;
	}

	// lastNeed gives where the text from from to to comes last between dep's
	// pre and post up to end, or -1.
	lastNeed(dep, from, to, end) {
		let p = this.pres.get(dep);
		if (p === undefined) {
			// at[k] is the last place up to end that the first len units of the
			// text from from on follow, or k is -1.
			p = { at: [], from: -1, end: -1, len: 0, k: -1 };
			for (let i = 0; i < this.n; i++) if (this.holds(dep.pre, i)) p.at.push(i);
			this.pres.set(dep, p);
		}
		const t = this.t, n = to - from, pre = dep.pre.length;
		// A longer text comes only where the shorter one did, so the search goes
		// on from there, and what is known to match is not compared again.
		if (p.from !== from || p.end !== end || p.len > n) {
			p.from = from;
			p.end = end;
			p.len = 0;
			let lo = 0, hi = p.at.length;
			while (lo < hi) {
				const mid = (lo + hi) >> 1;
				if (p.at[mid] <= end) lo = mid + 1;
				else hi = mid;
			}
			p.k = lo - 1;
		}
		const comes = (at, i) => {
			if (at + n > this.n) return false;
			while (i < n && t[at + i] === t[from + i]) i++;
			return i === n;
		};
		for (; p.k >= 0 && !comes(p.at[p.k] + pre, p.len); p.k--) p.len = 0;
		p.len = n;
		for (let k = p.k; k >= 0; k--) {
			const at = p.at[k] + pre;
			if ((k === p.k || comes(at, 0)) && this.holds(dep.post, at + n)) return p.at[k];
		}
		return -1;
	}

	// comes reports whether the group that every way on from a split matches
	// again comes from pos on.
	comes(dep, pos) {
		const open = dep.from > 0;
		const from = regs[open ? dep.from : 2 * dep.group], to = open ? pos : regs[2 * dep.group + 1];
		if (from < 0) return open;
		const end = this.stopOf(dep, pos);
		if (this.need !== dep || this.from !== from || this.to !== to || this.end !== end) {
			this.need = dep;
			this.end = end;
			this.from = from;
			this.to = to;
			if (dep.pre !== "") this.last = this.lastNeed(dep, from, to, end);
			else if (from === to) this.last = this.n;
			else this.last = this.lastWord(from, to, end);
		}
		return this.last >= pos;
	}

	// been tells what came of it when the rule that runs was at the split at
	// pc at pos before, with the same text in the groups of dep, and notes it.
	been(pc, pos, dep) {
		if (after > 0) {
			const most = MEMO_AFTER + MEMO_PER_UNIT * (pos - start);
			if (steps <= most) {
				after = most;
				return NEW;
			}
			after = 0;
		}
		if (dep !== null && dep.group >= 0 && !this.comes(dep, pos)) return FAILS;
		if (dep !== null && dep.from > 0) return NEW;
		let at = pc;
		if (dep !== null) {
			let id = 0;
			for (let i = 0; i < dep.of.length; i++) {
				const from = regs[2 * dep.of[i]], a = id, b = from < 0 ? 0 : this.wordOf(from, regs[2 * dep.of[i] + 1]).id;
				// A pair of numbers as one: no two pairs give the same.
				id = i === 0 ? b : ((a + b) * (a + b + 1)) / 2 + b;
				if (id > MAX_TABLES) return NEW;
			}
			at += (runs.code.length / 4) * id;
		}
		const r = this.bitsOf(runs);
		const bits = this.bitmap(r.seen, at);
		if (bits === undefined) return NEW;
		const w = pos >> 5, bit = 1 << (pos & 31);
		if (bits[w] & bit) {
			const good = r.good[at];
			return good !== undefined && good[w] & bit ? HOLDS : FAILS;
		}
		bits[w] |= bit;
		if (nnoted + 2 > noted.length) noted = grow(noted);
		noted[nnoted++] = at;
		noted[nnoted++] = pos;
		return NEW;
	}

	// bitsOf gives the bitmaps of rule.
	bitsOf(rule) {
		let r = this.rules.get(rule);
		if (r === undefined) this.rules.set(rule, (r = { seen: [], good: [], kept: false }));
		return r;
	}

	// bitmap gives the bitmap at of list, or undefined where there is no room:
	// past a size, matches note nothing new.
	bitmap(list, at) {
		if (at < list.length && list[at] !== undefined) return list[at];
		const size = (this.n >> 5) + 1;
		if (at >= MAX_TABLES || this.size + size > MAX_WORDS + 4 * this.n) return undefined;
		this.size += size;
		while (list.length <= at) list.push(undefined);
		return (list[at] = new Int32Array(size));
	}

	// take gives where the loop at pc of the rule that runs ends, which went
	// from from to to: at the end of the noted run where it stopped at one. It
	// notes a run of more than far.
	take(pc, from, to, far) {
		let r = this.took === null ? undefined : this.took.get(runs);
		const k = r && r.get(pc);
		if (k && k.from <= to && to < k.to) to = k.to;
		if (to - from <= far || (k && k.from <= from && to <= k.to)) return to;
		if (this.took === null) this.took = new Map();
		if (r === undefined) this.took.set(runs, (r = new Map()));
		r.set(pc, { from, to });
		return to;
	}

	// taken gives where the loop at pc has to go on from pos, and sets stop to
	// where it may stop: at the end of a noted run where pos is in it, and else
	// at its start, or where the text ends.
	taken(pc, pos) {
		const r = this.took.get(runs), k = r && r.get(pc);
		this.stop = this.n;
		if (!k || pos >= k.to) return pos;
		this.stop = pos < k.from ? k.from : k.to;
		return pos < k.from ? pos : k.to;
	}

	// waste notes that the automaton of one of so many states read k units in
	// vain, and left says whether the state goes without it for that.
	waste(states, state, k) {
		if (this.wasted === null) this.wasted = new Float64Array(states);
		this.wasted[state] += k;
	}
	left(state) {
		return this.wasted !== null && this.wasted[state] > MAX_WASTE + 8 * this.n;
	}
}

// Each of these takes the splits noted since mark out of the list. keep says
// that no way on from them leads to a match, which holds for the rest of the
// text, hold that each led the body of a look to one, and leave forgets that
// the rule was there.
function leave(mark) {
	const seen = nnoted > mark ? memory.rules.get(runs).seen : null;
	while (nnoted > mark) {
		const pos = noted[--nnoted];
		seen[noted[--nnoted]][pos >> 5] &= ~(1 << (pos & 31));
	}
}

function keep(mark) {
	if (nnoted === mark) return;
	if (slow) {
		leave(mark);
		return;
	}
	memory.rules.get(runs).kept = true;
	nnoted = mark;
}

function hold(mark) {
	if (nnoted === mark) return;
	const r = memory.rules.get(runs);
	for (let i = mark; i < nnoted; i += 2) {
		const at = noted[i], pos = noted[i + 1], good = memory.bitmap(r.good, at);
		if (good === undefined) r.seen[at][pos >> 5] &= ~(1 << (pos & 31));
		else good[pos >> 5] |= 1 << (pos & 31);
	}
	keep(mark);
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
		// Texts of different sums differ, so a long one need not be read.
		if (k > 16 && memory.sums !== null && memory.sumOf(from, k) !== memory.sumOf(at, k)) return -1;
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
	const base = nstack, mark = ntrail, notes = nnoted;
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
				if (op & (SKIP | ALL)) {
					// One character alone can end the loop, so it goes on there, or
					// the loop takes all it can. A long part is read once. Each
					// character that is skipped counts as a step.
					const from = pos;
					let stop = n;
					if (memory.took !== null) {
						pos = memory.taken(pc, pos);
						stop = memory.stop;
					}
					if (op & ALL) pos = takeAll(sets[code[4 * x + 1]], t, stop, pos);
					else {
						const last = code[at + 3], start = pos;
						while (pos < stop && t[pos] !== last) pos++;
						steps += pos - start;
					}
					const far = op & ALL || steps <= after ? FAR : 64;
					if (pos - from > far || memory.took !== null) pos = memory.take(pc, from, pos, far);
					if (op & ALL) {
						pc = code[at + 2];
						ok = true;
						break;
					}
				}
				if (op & MEMO && steps > after) {
					const was = memory.been(pc, pos, op & DEPENDS ? runs.deps.get(pc) : null);
					if (was === FAILS) break;
					if (was === HOLDS && op & YES) {
						nstack = base;
						hold(notes);
						return pos;
					}
				}
				if (nstack + 4 > stack.length) stack = grow(stack);
				stack[nstack] = code[at + 2];
				stack[nstack + 1] = pos;
				stack[nstack + 2] = ntrail;
				stack[nstack + 3] = nnoted;
				nstack += 4;
				pc = x;
				ok = true;
				break;
			case JMP:
				pc = x;
				ok = true;
				break;
			case MATCH:
				nstack = base;
				if (op & YES) hold(notes);
				else leave(notes);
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
			keep(notes);
			return -1;
		}
		nstack -= 4;
		pc = stack[nstack];
		pos = stack[nstack + 1];
		undo(stack[nstack + 2]);
		if (nnoted > stack[nstack + 3]) keep(stack[nstack + 3]);
	}
}

// takeAll gives where the characters of set s that start at pos end.
function takeAll(s, t, n, pos) {
	for (; pos < n; pos++) {
		const c = t[pos];
		if (c < 128) {
			if (s.ascii[c] !== 1) break;
			continue;
		}
		const w = wideAt(t, n, pos);
		if (!inRanges(w, s.wide)) break;
		if (w > 0xffff) pos++;
	}
	return pos;
}

// match runs rule at pos and leaves its groups in regs. memory is that of t.
function match(rule, sets, t, n, pos) {
	if (rule.regs > regs.length) regs = new Int32Array(2 * rule.regs);
	regs.fill(-1, 0, rule.regs);
	start = pos;
	steps = 0;
	slow = false;
	runs = rule;
	const known = memory.rules.size > 0 ? memory.rules.get(rule) : undefined;
	after = known !== undefined && known.kept ? 0 : MEMO_AFTER;
	nstack = ntrail = nnoted = 0;
	const end = run(rule.code, sets, t, n, 0, pos);
	// After a match that took more steps than its length accounts for, the
	// matches of the rule note from their start.
	if (steps > MEMO_AFTER && !slow && steps > MEMO_AFTER + MEMO_PER_UNIT * (end < 0 ? 0 : end - pos)) memory.bitsOf(rule).kept = true;
	return end >= 0;
}

// The automata. A cell holds the flags of a state, and above them where
// the state's row starts or, for one that settles, the state.
let slots = new Int32Array(16);
let ends = -1; // where the match that follow gives ends, or -1
let reach = 0; // how far follow read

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
	reach = pos;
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

// oneOf gives the list in all with the numbers of l, which is l the first time.
function oneOf(all, l) {
	const key = l.join();
	if (!all.has(key)) all.set(key, l);
	return all.get(key);
}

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
		const d = new Numbers(this.data), strings = this.strings, stops = new Map();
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
			const r = { groups: d.n(), regs: d.n(), one: d.n() === 1, code: null, deps: null, moves: null, emit: null };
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
				if ((op & 15) === SPLIT && op & DEPENDS) {
					// The groups that a split depends on, and the one that every
					// way on from it matches again, or -1, between pre and post, with
					// the register of its start where it has not ended yet, and the
					// units below 128 that no way there can take, as bits.
					const dep = { of: d.list(() => d.n()), group: d.n() - 1, pre: "", post: "", from: 0, stop: null };
					if (dep.group >= 0) {
						dep.pre = strings[d.n()];
						dep.post = strings[d.n()];
						dep.from = d.n();
						const stop = [d.n(), d.n(), d.n(), d.n()];
						if (stop.some((w) => w !== 0)) dep.stop = oneOf(stops, stop);
					}
					if (r.deps === null) r.deps = new Map();
					r.deps.set(i / 4, dep);
				}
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
		let pos = 0, last = -1, stuck = 0, low = 0;
		const own = new Memory(t, n), idle = { round: 0, state: 0, depth: 0, out: 0 };
		// The rule of one character that gave the last span, whose next match
		// makes the span longer.
		let ran = null;
		while (pos < end && depths.length > 0) {
			if (pos !== last) {
				last = pos;
				stuck = 0;
			} else if (++stuck >= FIRST_IDLE) {
				stuck = skipRounds(idle, stuck, depths, low, out.n);
				if (idle.round === stuck) low = depths.length;
			}
			if (stuck >= MAX_STUCK) {
				const k = units(wideAt(t, n, pos));
				out.add(ERROR, base + pos, base + pos + k);
				pos += k;
				stuck = 0;
				continue;
			}
			const state = depths[depths.length - 1], st = states[state], rules = st.rules;
			if (rules === null) throw new Error("unknown state");
			const auto = own.wasted !== null && own.left(state) ? null : st.auto;
			let w = 0, to = -1, rule = null;
			if (auto !== null) {
				w = follow(auto, t, n, pos);
				if (reach - pos > FAR && reach - Math.max(pos, ends) > FAR) own.waste(states.length, state, reach - Math.max(pos, ends));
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
						if (rule.moves !== null) low = Math.min(low, move(depths, rule.moves, state));
						continue;
					}
				} else if (ends === pos && (auto.groups === null || auto.groups[w] === null)) {
					rule = rules[w];
					regs[0] = regs[1] = pos;
				}
			}
			ran = null;
			memory = own;
			for (; rule === null && w < rules.length; w++) {
				maxSteps = job.steps || MAX_STEPS + STEPS_PER_CHAR * n;
				if (match(rules[w], sets, t, n, pos)) rule = rules[w];
				if (slow) job.slow.push({ lexer: this.name, state, rule: w, pos, text: t });
			}
			if (rule === null) {
				if (t[pos] === 10 && state !== first) {
					depths.length = 1;
					depths[0] = first;
					low = 0;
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
			if (rule.moves !== null) low = Math.min(low, move(depths, rule.moves, state));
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

// The round at one position from which the loop looks for rounds that repeat.
const FIRST_IDLE = 8;

// skipRounds is called at the start of round stuck at a position, with the
// round, the state on top, the depth of the stack and the spans given that it
// noted in o before. What the loop does there depends on the top of the stack
// alone. So when that state is on top again, the loop has not gone below the
// depth noted, which low tells, and it gave no span, then the rounds since
// repeat and leave what they pushed each time. skipRounds gives the round
// after as many repeats as there is room for.
function skipRounds(o, stuck, depths, low, out) {
	const top = depths[depths.length - 1];
	if (stuck > FIRST_IDLE && stuck > o.round && top === o.state && low >= o.depth && out === o.out) {
		const n = stuck - o.round, times = Math.floor((MAX_STUCK - stuck) / n), pushed = depths.slice(o.depth);
		for (let i = 0; i < times; i++) for (const s of pushed) depths.push(s);
		stuck += times * n;
	}
	// The rounds may take some before they repeat, and what they pop below the
	// depth noted they may push again.
	if ((stuck & (stuck - 1)) === 0 || low < o.depth) {
		o.round = stuck;
		o.state = top;
		o.depth = depths.length;
		o.out = out;
	}
	return stuck;
}

// move changes the stack of states as a rule in state says, and gives its
// least depth on the way.
function move(depths, moves, state) {
	let low = depths.length;
	for (let i = 0; i < moves.length; i++) {
		const m = moves[i];
		if (m.check && depths.length === 0) throw new Error("pop of an empty stack");
		if (m.pop > 0) for (let k = m.pop; k > 0 && depths.length > 0; k--) depths.pop();
		else if (!m.check) depths.push(m.state < 0 ? state : m.state);
		low = Math.min(low, depths.length);
	}
	return low;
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
	if (memory === null || memory.t !== t) memory = new Memory(t, t.length);
	const ok = match(r, lexer.sets, t, t.length, pos);
	if (slow) return "slow";
	return ok ? Array.from(regs.subarray(0, 2 * r.groups)) : null;
}
