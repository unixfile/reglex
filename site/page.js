// The demo, the search and the choice of a theme. Each lexer is fetched when
// a text needs it.
import { CLASSES, NAMES, find, setResolver } from "./js/reglex.js";

const $ = (id) => document.getElementById(id);
const plate = $("plate"), shown = $("shown"), area = $("text");
const entries = [...document.querySelectorAll("#index li")];
const titles = new Map(entries.map((li) => [li.dataset.file, li.firstChild.textContent]));

// The file of each name or alias, for a text that names a language, eg a
// code block in Markdown. A name comes before another's alias.
const fileOf = new Map();
for (const li of entries) for (const n of li.dataset.names.split("|").slice(1)) fileOf.set(n, li.dataset.file);
for (const li of entries) fileOf.set(li.dataset.names.split("|")[0], li.dataset.file);

const loads = new Map();
const load = (file) => {
	if (!loads.has(file)) loads.set(file, import(`./js/${file}.js`).then((m) => m.default));
	return loads.get(file);
};
const once = (get) => {
	let p;
	return () => (p ??= get());
};
const examples = once(() => import("./examples.js").then((m) => m.default));
const themes = once(() => import("./themes.js").then((m) => m.default));

// lex gives the tokens of text, after the lexers it names are there too.
async function lex(file, text) {
	const lexer = await load(file);
	for (;;) {
		const wanted = new Set();
		setResolver((name) => {
			const f = fileOf.get(name.toLowerCase());
			if (f && !find(name)) wanted.add(f);
			return find(name);
		});
		const spans = lexer.spans(text);
		if (wanted.size === 0) return spans;
		await Promise.all([...wanted].map(load));
	}
}

// A browser without custom highlights gets a span for each token.
const canHighlight = typeof Highlight === "function" && !!CSS.highlights;

// highlight gives the Highlight of a name, which holds the ranges of every
// element that shows it.
function highlight(name) {
	let h = CSS.highlights.get(name);
	if (!h) CSS.highlights.set(name, (h = new Highlight()));
	return h;
}

// show puts text in the element pre, coloured by its spans. It forgets the
// ranges of what pre showed before.
const rangesOf = new Map();
function show(pre, text, spans) {
	for (const [name, ranges] of rangesOf.get(pre) ?? []) for (const r of ranges) highlight(name).delete(r);
	rangesOf.delete(pre);
	if (!canHighlight) {
		const parts = [];
		let at = 0;
		for (let i = 0; i < spans.length; i += 3) {
			const name = CLASSES[spans[i]];
			if (!name) continue;
			const el = document.createElement("span");
			el.className = `t-${name}`;
			el.textContent = text.slice(spans[i + 1], spans[i + 2]);
			parts.push(text.slice(at, spans[i + 1]), el);
			at = spans[i + 2];
		}
		pre.replaceChildren(...parts, text.slice(at), "\n");
		return;
	}
	// A text node for each line: Firefox paints the highlights of a long
	// node slowly.
	const lines = text.split(/(?<=\n)/).map((l) => document.createTextNode(l));
	// A pre does not show an empty last line without a newline after it.
	pre.replaceChildren(...lines, "\n");
	const place = placer(lines);
	const ranges = new Map();
	for (let i = 0; i < spans.length; i += 3) {
		const name = CLASSES[spans[i]];
		if (!name) continue;
		if (!ranges.has(name)) ranges.set(name, []);
		ranges.get(name).push(place(spans[i + 1], spans[i + 2]));
	}
	for (const [name, rs] of ranges) for (const r of rs) highlight(name).add(r);
	rangesOf.set(pre, ranges);
}

// placer gives a function from a start and an end to their range in lines.
// The spans come in order, so it only moves on.
function placer(lines) {
	let line = 0, from = 0;
	const place = (at, end) => {
		while (line < lines.length - 1 && at + (end ? 0 : 1) > from + lines[line].length) from += lines[line++].length;
		return [lines[line], at - from];
	};
	return (start, end) => {
		const [startContainer, startOffset] = place(start, false);
		const [endContainer, endOffset] = place(end, true);
		// A browser updates each live Range when the text changes, but no
		// StaticRange.
		return new StaticRange({ startContainer, startOffset, endContainer, endOffset });
	};
}

// The demo.

let file = $("lang").value; // the language shown
let example = area.defaultValue; // its example, as the visitor finds it
let now = { text: "", spans: new Int32Array(0) }; // what the plate shows

let turn = 0;
async function paint() {
	const mine = ++turn, text = area.value;
	$("reset").hidden = text === example;
	$("clear").hidden = !$("reset").hidden;
	try {
		const spans = await lex(file, text);
		if (mine !== turn) return;
		show(shown, text, spans);
		now = { text, spans };
		const count = (n, what) => `${n.toLocaleString("en")} ${what}${n === 1 ? "" : "s"}`;
		$("said").value = text ? `${count(text.length, "character")}, ${count(spans.length / 3, "token")}` : "";
	} catch (e) {
		if (mine !== turn) return;
		show(shown, text, []);
		now = { text, spans: [] };
		$("said").value = `${titles.get(file)}: ${e.message}`;
	}
	tell(null);
}

// mark tells the page's controls which language the demo shows.
function mark(name) {
	file = name;
	$("lang").value = name;
	for (const li of entries) {
		if (li.dataset.file !== name) {
			li.removeAttribute("aria-current");
			continue;
		}
		li.setAttribute("aria-current", "true");
		const [, js, c] = li.querySelectorAll("a");
		$("take").replaceChildren(`Get ${titles.get(name)} as `, js.cloneNode(true), " or ", c.cloneNode(true));
	}
}

// choose shows a language in the demo, with its example or the text there.
async function choose(name, keep) {
	if (!titles.has(name)) return;
	mark(name);
	const own = keep && area.value !== example && area.value.trim() !== "";
	const text = (await examples())[name];
	if (file !== name) return;
	example = text;
	if (!own) {
		area.value = text;
		plate.scrollTo(0, 0);
	}
	await paint();
}

// tell names the token at a position of the text, or takes the name away.
function tell(at) {
	const { text, spans } = now;
	let lo = 0, hi = spans.length / 3;
	while (at !== null && lo < hi) {
		const mid = (lo + hi) >> 1;
		if (spans[3 * mid + 2] <= at) lo = mid + 1;
		else hi = mid;
	}
	CSS.highlights?.delete("here");
	if (at === null || 3 * lo >= spans.length || spans[3 * lo + 1] > at) return;
	const [type, start, end] = spans.subarray(3 * lo, 3 * lo + 3);
	const value = text.slice(start, end);
	if (value.trim() === "") return;
	const name = document.createElement("b"), code = document.createElement("code");
	name.textContent = NAMES[type] ?? type;
	const line = value.trim().split("\n")[0];
	code.textContent = line.length > 40 || line !== value.trim() ? `${line.slice(0, 40)}…` : line;
	$("token").replaceChildren(name, " ", code);
	if (canHighlight) {
		const lines = [...shown.childNodes];
		CSS.highlights.set("here", new Highlight(placer(lines)(start, end)));
	}
}

area.addEventListener("input", paint);
area.addEventListener("keyup", () => tell(area.selectionStart));
area.addEventListener("pointermove", (e) => {
	const at = document.caretPositionFromPoint?.(e.clientX, e.clientY);
	if (at && (at.offsetNode === area || area.contains(at.offsetNode))) tell(at.offset);
});
area.addEventListener("click", () => tell(area.selectionStart));
$("lang").addEventListener("change", () => {
	choose($("lang").value, true);
	remember();
});
$("reset").addEventListener("click", () => {
	area.value = example;
	paint();
});
$("clear").addEventListener("click", () => {
	area.value = "";
	area.focus({ preventScroll: true });
	paint();
});

// Themes.

// The themes of a page whose visitor has chosen none.
const { light: LIGHT, dark: DARK } = $("theme").dataset;
const dark = matchMedia("(prefers-color-scheme: dark)");
const swatches = document.querySelectorAll("#themes button");
const sheet = document.head.appendChild(document.createElement("style"));

async function dress() {
	const all = await themes();
	const name = $("theme").value || (dark.matches ? DARK : LIGHT);
	const { rules } = all[name];
	// The page's own ground lies under the code until a theme is chosen.
	const { back, on } = $("theme").value ? all[name] : { back: "var(--ground)", on: "var(--ink)" };
	const pick = canHighlight ? (c) => `::highlight(${c})` : (c) => `.code .t-${c}`;
	sheet.textContent = `:root { --back: ${back}; --on: ${on} }\n` +
		Object.entries(rules).map(([rule, classes]) => `${classes.split(" ").map(pick).join(", ")} { ${rule} }`).join("\n");
	for (const b of swatches) b.setAttribute("aria-pressed", b.dataset.theme === $("theme").value);
}
dark.addEventListener("change", dress);
$("theme").addEventListener("change", () => {
	dress();
	remember();
});
for (const b of swatches)
	b.addEventListener("click", () => {
		// A second click goes back to the page's own.
		$("theme").value = $("theme").value === b.dataset.theme ? "" : b.dataset.theme;
		dress();
		remember();
	});

// The address keeps the choices, so that a link shows them again.

function remember() {
	const q = new URLSearchParams({ lang: file });
	if ($("theme").value) q.set("theme", $("theme").value);
	history.replaceState(null, "", `#${q}`);
}

// follow does what the address says, and tells whether it names a language.
function follow() {
	const q = new URLSearchParams(location.hash.slice(1));
	if (q.has("theme")) $("theme").value = q.get("theme");
	if ($("theme").selectedIndex < 0) $("theme").value = "";
	dress();
	if (titles.has(q.get("lang"))) choose(q.get("lang"), false);
	return titles.has(q.get("lang"));
}
$("index").addEventListener("click", (e) => {
	const a = e.target.closest("li > a:first-child");
	if (!a || e.ctrlKey || e.metaKey || e.shiftKey) return;
	e.preventDefault();
	choose(a.parentNode.dataset.file, false);
	remember();
	$("demo").scrollIntoView();
});
addEventListener("hashchange", follow);

// The search, over names, aliases and the names of files.

const search = $("find");
function filter() {
	const q = search.value.trim().toLowerCase();
	let n = 0;
	for (const li of entries) {
		li.hidden = !li.dataset.find.includes(q);
		if (!li.hidden) n++;
	}
	$("none").hidden = n > 0;
	$("found").value = q ? `${n} of ${entries.length}` : `${n} languages`;
}
search.addEventListener("input", filter);
search.addEventListener("keydown", (e) => {
	if (e.key === "Enter") $("index").querySelector("li:not([hidden]) > a")?.click();
});

// The programs under "Get started" get their colours when they come near.

const near = new IntersectionObserver((seen) => {
	for (const { isIntersecting, target } of seen) {
		if (!isIntersecting) continue;
		near.unobserve(target);
		const text = target.textContent;
		lex(target.dataset.lang, text.trimEnd()).then((spans) => show(target, text.trimEnd(), spans));
	}
}, { rootMargin: "600px" });
for (const pre of document.querySelectorAll("pre[data-lang]")) near.observe(pre);

area.readOnly = false;
if (!follow()) {
	// The page came with this example.
	mark(file);
	area.value = example;
	paint();
}
if (search.value) filter();
