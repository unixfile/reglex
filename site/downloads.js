// The search of the list of languages, over names, aliases and the names of
// files.
const $ = (id) => document.getElementById(id);
const search = $("find"), entries = [...document.querySelectorAll("#index li")];

// matcher gives the expression of the file names that a pattern names.
const matcher = (glob) => new RegExp(`^${glob.replace(/[.+^${}()|\\]/g, "\\$&").replaceAll("*", ".*").replaceAll("?", ".")}$`);
const patterns = new Map(entries.map((li) => [li, li.dataset.globs.split(" ").filter(Boolean).map(matcher)]));

function filter() {
	const q = search.value.trim().toLowerCase();
	let n = 0;
	for (const li of entries) {
		const { find, globs } = li.dataset;
		li.hidden = !(find.includes(q) || globs.includes(q) || patterns.get(li).some((p) => p.test(q)));
		if (!li.hidden) n++;
	}
	$("none").hidden = n > 0;
	$("found").value = q ? `${n} of ${entries.length}` : `${n} languages`;
}
search.addEventListener("input", filter);
search.addEventListener("keydown", (e) => {
	if (e.key === "Enter") $("index").querySelector("li:not([hidden]) > a")?.click();
});
if (search.value) filter();
