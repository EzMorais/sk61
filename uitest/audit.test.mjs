// Static checks that catch what `node --check` cannot: names used but never
// imported, and JSON field names that differ between Go and the screen.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const read = p => readFileSync(new URL(p, import.meta.url), "utf8");
const app = read("../assets/app.js");
const logic = read("../assets/logic.js");

test("every logic.js export that app.js calls is imported", () => {
  const exported = [...logic.matchAll(/export (?:const|function) (\w+)/g)].map(m => m[1]);
  const importBlock = app.match(/import \{([^}]*)\} from "\.\/logic\.js"/)?.[1] ?? "";
  const imported = new Set(importBlock.split(",").map(s => s.trim()).filter(Boolean));
  const missing = exported.filter(name => new RegExp(`\\b${name}\\b`).test(app.replace(importBlock, "")) && !imported.has(name));
  assert.deepEqual(missing, [], `used in app.js but not imported: ${missing.join(", ")}`);
});

test("the screen uses the JSON names Go sends for the light", () => {
  const go = read("../internal/profile/profile.go");
  const light = go.match(/type Light struct \{([\s\S]*?)\n\}/)[1];
  const tags = new Set([...light.matchAll(/json:"(\w+)/g)].map(m => m[1]));
  const used = [...(app + logic).matchAll(/\bl\.(\w+)/g)].map(m => m[1]);
  const wrong = [...new Set(used.filter(name => !tags.has(name)))];
  assert.deepEqual(wrong, [], `light fields not sent by Go: ${wrong.join(", ")} (Go sends ${[...tags].join(", ")})`);
});
