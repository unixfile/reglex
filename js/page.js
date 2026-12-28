// The script for a page: it colours each code block whose class names a
// language, as in <pre><code class="language-python">, and loads only the
// lexers that the blocks need.
import { CLASSES, missing } from "./reglex.js";

// highlight colours the blocks in root, by default the whole page. A block
// is left as it is where it is coloured already, holds elements of its own,
// or names no language that FILES has.
export async function highlight(root = document) {
	await Promise.all(Array.from(root.querySelectorAll("pre > code"), (code) => colour(code).catch((e) => console.error("reglex:", e))));
}

const has = (name) => Object.hasOwn(FILES, name);
const load = (name) => import(`./${FILES[name]}.js`);

// languageOf gives the name in the class of the block or else of its pre.
function languageOf(code) {
	for (const e of [code, code.parentElement]) {
		const m = /(?:^|\s)lang(?:uage)?-(\S+)/.exec(e.className);
		if (m) return m[1].toLowerCase();
	}
	return "";
}

async function colour(code) {
	const name = languageOf(code);
	if (!has(name) || code.dataset.highlighted || code.childElementCount > 0) return;
	const { default: lexer } = await load(name);
	const text = code.textContent, doc = code.ownerDocument;
	let spans;
	// The text may name languages itself, eg Markdown for its code blocks.
	// Those that are not loaded yet are, and the text is lexed again.
	for (const tried = new Set(); ; ) {
		const more = Array.from(missing(() => (spans = lexer.spans(text))), (n) => n.toLowerCase()).filter((n) => has(n) && !tried.has(n));
		if (more.length === 0) break;
		for (const n of more) tried.add(n);
		await Promise.allSettled(more.map(load));
	}
	if (code.dataset.highlighted || code.childElementCount > 0 || code.textContent !== text) return;
	const out = doc.createDocumentFragment();
	let plain = 0; // where the text that is not in out yet starts
	for (let i = 0; i < spans.length; i += 3) {
		const kind = CLASSES[spans[i]];
		if (!kind) continue;
		if (spans[i + 1] > plain) out.append(text.slice(plain, spans[i + 1]));
		const e = doc.createElement("span");
		e.className = kind;
		e.textContent = text.slice(spans[i + 1], spans[i + 2]);
		out.append(e);
		plain = spans[i + 2];
	}
	if (plain < text.length) out.append(text.slice(plain));
	code.replaceChildren(out);
	code.dataset.highlighted = "yes";
	code.parentElement.classList.add("chroma");
}

// A module runs once the page is read.
if (typeof document !== "undefined") highlight();
