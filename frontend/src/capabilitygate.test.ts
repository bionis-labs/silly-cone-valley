import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

const sourceFolder = new URL("./", import.meta.url);

const engineCapabilities = () => {
  const folder = new URL("../../drivers/httpapi/", import.meta.url);
  const names = new Set<string>();
  for (const file of readdirSync(folder).filter((name) => name.endsWith(".go") && !name.endsWith("_test.go"))) {
    const source = readFileSync(new URL(file, folder), "utf8");
    for (const match of source.matchAll(/^\t"([a-z_.]+)": +spec\(/gm)) names.add(match[1]);
  }
  const table = readFileSync(new URL("commandtable.go", folder), "utf8");
  for (const list of ["var protocolCapabilities = []string{", "var snapshotCapabilities = []string{"]) {
    const start = table.indexOf(list);
    for (const match of table.slice(start, table.indexOf("}\n", start)).matchAll(/"([a-z_.]+)"/g)) names.add(match[1]);
  }
  return names;
};

const pageSources = () =>
  readdirSync(sourceFolder, { recursive: true, encoding: "utf8" })
    .filter((name) => name.endsWith(".ts") && !name.endsWith(".test.ts") && !name.endsWith(".d.ts"))
    .map((name) => ({ name, text: readFileSync(new URL(name, sourceFolder), "utf8") }));

test("every capability the page asks the engine about is a name the engine lists", () => {
  const listed = engineCapabilities();
  assert.ok(listed.size > 50 && listed.has("persona.rename"), "the Go list was read");
  const asked = pageSources().flatMap(({ name, text }) => [...text.matchAll(/\.can\("([a-z_.]+)"\)/g)].map((match) => ({ name, capability: match[1] })));

  assert.ok(asked.length > 20);
  for (const { name, capability } of asked) assert.ok(listed.has(capability), `${name} asks for ${capability}, which the engine does not list`);
});

test("the Team list's rename switch in main.ts follows persona.rename", () => {
  const main = readFileSync(new URL("main.ts", sourceFolder), "utf8");

  assert.match(main, /listEl\.dataset\.rename = store\.can\("persona\.rename"\) \? "on" : "off";/);
});
