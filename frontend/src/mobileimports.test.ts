import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { dirname, relative, resolve } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const src = dirname(fileURLToPath(import.meta.url));
const forbidden = ["floorpopup", "floorpopover", "floormap", "floorstage", "deskactions", "personadrop", "dockmodel", "views/dock", "pagehand", "notifications", "launchintro", "hologram", "drag", "palette"];

const unresolved: string[] = [];

const importsOf = (file: string): string[] => {
  const text = readFileSync(file, "utf8");
  const found: string[] = [];
  const statements = /(?:^|\n)\s*(import|export)\b([^;]*?)\bfrom\s+"(\.[^"]+)"|(?:^|\n)\s*import\s+"(\.[^"]+)"|\bimport\(\s*"(\.[^"]+)"\s*\)/g;
  for (const match of text.matchAll(statements)) {
    const typeOnly = match[1] === "import" && /^\s*type\b/.test(match[2] ?? "");
    const target = match[3] ?? match[4] ?? match[5];
    if (!typeOnly && target !== undefined) found.push(resolve(dirname(file), target));
  }
  for (const path of found) if (!existsSync(path)) unresolved.push(`${relative(src, file)} -> ${relative(src, path)}`);
  return found.filter((path) => existsSync(path));
};

const closureOf = (entry: string): Map<string, string> => {
  const parent = new Map<string, string>();
  const queue = [entry];
  const seen = new Set(queue);
  while (queue.length > 0) {
    const file = queue.shift()!;
    for (const next of importsOf(file)) {
      if (seen.has(next)) continue;
      seen.add(next);
      parent.set(next, file);
      queue.push(next);
    }
  }
  return parent;
};

const chainOf = (parent: Map<string, string>, file: string): string => {
  const chain = [file];
  for (let at = parent.get(file); at !== undefined; at = parent.get(at)) chain.unshift(at);
  return chain.map((part) => relative(src, part)).join(" -> ");
};

test("the phone page's modules reach nothing of the Floor, drag and drop, holograms, popovers, the palette or the dock shell", () => {
  const parent = closureOf(resolve(src, "mobile.ts"));
  assert.ok(parent.has(resolve(src, "views/mobile.ts")));
  assert.ok(parent.size > 10);
  const hits = [...parent.keys()].filter((file) => forbidden.some((name) => relative(src, file).includes(name)));
  assert.deepEqual(hits.map((file) => chainOf(parent, file)), []);
});

test("the import walk sees through a re-export and a plain import, so a forbidden module would be found", () => {
  const parent = closureOf(resolve(src, "views/floor.ts"));
  assert.ok([...parent.keys()].some((file) => file.endsWith("floormap.ts")));
});

test("every relative import in the phone page's walk resolved to a file", () => {
  unresolved.length = 0;
  closureOf(resolve(src, "mobile.ts"));
  assert.deepEqual(unresolved, []);
});
