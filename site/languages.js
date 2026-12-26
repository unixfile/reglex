// The search of the list of languages, over names, aliases and the names of
// files.
const $ = (id) => document.getElementById(id);
const search = $("find"), entries = [...document.querySelectorAll("#index li")];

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
if (search.value) filter();
