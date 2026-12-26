import json from "./json-js/json.js";
import { NAMES } from "./json-js/reglex.js";

const text = '{"tea": 2.5, "cake": null}';
const spans = json.spans(text);
for (let i = 0; i < spans.length; i += 3)
	console.log(NAMES[spans[i]], text.slice(spans[i + 1], spans[i + 2]));
