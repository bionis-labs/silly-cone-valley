import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { maskedIcons, maskSheet } from "./pixelmasks.ts";

const read = (path: string): string => readFileSync(new URL(path, import.meta.url), "utf8");

test("the mask file is generated from the icon set and holds every icon the stylesheet masks with", () => {
  assert.equal(read("../public/pixel-masks.css"), maskSheet(), "run node scripts/pixel-masks.mjs --write");
  const used = [...read("../public/style.css").matchAll(/var\(--px-([a-z-]+)\)/g)].map((match) => match[1]);
  const defined = new Set(maskedIcons.map((name) => name.replace(/[A-Z]/g, (letter) => `-${letter.toLowerCase()}`)));
  for (const name of used) assert.equal(defined.has(name), true, `--px-${name} is generated`);
});

test("every page links the mask file before the stylesheet", () => {
  for (const page of ["../index.html", "../mini.html", "../mobile.html"]) {
    const html = read(page);
    assert.ok(html.indexOf('href="/pixel-masks.css"') > 0 && html.indexOf('href="/pixel-masks.css"') < html.indexOf('href="/style.css"'), page);
  }
});
