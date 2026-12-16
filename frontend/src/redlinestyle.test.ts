import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { contrast, tokensOf } from "./testing/colours.ts";

const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
const rules = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((match) => ({ selector: match[1].trim().replace(/\s+/g, " "), body: match[2].trim().replace(/\s+/g, " ") }));
const body = (selector: string) => {
  const found = rules.find((rule) => rule.selector === selector);
  assert.ok(found, `${selector} is defined`);
  return found.body;
};

const palettes = { daylight: tokensOf(body(":root")), night: tokensOf(body(':root:not([data-theme="light"])')) };

test("added words are green on a pale green and removed words red on a pale red, and both pairs read at 4.5 to 1 in daylight and at night", () => {
  assert.match(body(".rl ins"), /color: var\(--success\); background: var\(--success-subtle\)/);
  assert.match(body(".rl del"), /color: var\(--danger\); background: var\(--danger-subtle\)/);
  for (const [name, palette] of Object.entries(palettes)) {
    assert.ok(contrast(palette["--success"], palette["--success-subtle"]) >= 4.5, `${name} added`);
    assert.ok(contrast(palette["--danger"], palette["--danger-subtle"]) >= 4.5, `${name} removed`);
  }
});

test("colour is never the only cue: added words are underlined, removed words are struck through and changed lines have a bar", () => {
  assert.match(body(".rl ins"), /text-decoration: underline/);
  assert.match(body(".rl del"), /text-decoration: line-through/);
  assert.match(body(".rl"), /border-inline-start: 0\.1875rem solid transparent/);
  assert.match(body('.rl[data-change="added"], .rl[data-change="removed"], .rl[data-change="changed"]'), /border-inline-start-color: var\(--accent\)/);
});

test("the bar reads at 3 to 1 against every surface in both palettes", () => {
  for (const [name, palette] of Object.entries(palettes)) for (const surface of ["--bg", "--surface", "--raised"]) assert.ok(contrast(palette["--accent"], palette[surface]) >= 3, `${name} on ${surface}`);
});

test("long lines wrap inside the page, so the redline never scrolls it sideways", () => {
  assert.match(body(".rl"), /white-space: pre-wrap/);
  assert.match(body(".rl"), /overflow-wrap: anywhere/);
  assert.match(body(".redline-file"), /min-width: 0/);
});
