// calls.mjs MODULES LANGUAGE DIR WARM MEASURE: as calls.go, for the spans that
// the JavaScript lexers in the directory MODULES give.
import fs from "node:fs";
import path from "node:path";

const [modules, language, dir, warm, measure] = process.argv.slice(2);
const { find } = await import(path.resolve(modules, "all.js"));
const lexer = find(language);
if (!lexer) throw new Error(`no lexer for ${language}`);
const texts = fs.readdirSync(dir).sort().map((f) => fs.readFileSync(path.join(dir, f), "utf8"));
const size = texts.reduce((n, t) => n + Buffer.byteLength(t), 0);
let sink = 0;
const run = (seconds) => {
	const cpu = process.cpuUsage(), start = process.hrtime.bigint();
	let rounds = 0, wall = 0;
	while (wall < seconds * 1e9 || rounds === 0) {
		for (const t of texts) sink += lexer.spans(t).length;
		rounds++;
		wall = Number(process.hrtime.bigint() - start);
	}
	const used = process.cpuUsage(cpu);
	return [rounds, wall, 1000 * (used.user + used.system)];
};
run(Number(warm));
const [rounds, wall, used] = run(Number(measure));
if (!sink) throw new Error("no output");
const per = rounds * size;
console.log(`${size} bytes ${texts.length} files ${rounds} rounds ${(wall / per).toPrecision(4)} ns/B ${(used / per).toPrecision(4)} cpu-ns/B`);
