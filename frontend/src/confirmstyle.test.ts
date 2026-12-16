import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
const rules = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((match) => ({ selector: match[1].trim().replace(/\s+/g, " "), body: match[2].trim().replace(/\s+/g, " ") }));
const body = (selector: string) => {
  const found = rules.find((rule) => rule.selector === selector);
  assert.ok(found, `${selector} is defined`);
  return found.body;
};

test("the request keeps its own line breaks, wraps a long unbroken token inside the box and shows every character as typed", () => {
  const text = body(".confirm-text");
  assert.match(text, /white-space: pre-wrap/);
  assert.match(text, /overflow-wrap: anywhere/);
  assert.match(text, /var\(--mono\)/);
  assert.match(text, /font-variant-ligatures: none/);
  assert.match(text, /padding: /);
});

test("the engine's sentence wraps a long name, and the end marker sits inside the box's padding", () => {
  assert.match(body(".confirm-sentence"), /overflow-wrap: anywhere/);
  assert.match(body(".confirm-end"), /padding: /);
});
