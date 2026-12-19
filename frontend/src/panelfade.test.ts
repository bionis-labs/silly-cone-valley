import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

const read = (path: string): string => readFileSync(new URL(path, import.meta.url), "utf8");

test("the desktop panel fades in over 90ms and out over 60ms, and is hidden between summons only while the shell says away", () => {
  const sheet = read("../public/panel-fade.css");
  assert.match(sheet, /:root\[data-panel\] body \{\s*transition: opacity 90ms /);
  assert.match(sheet, /:root\[data-panel="leaving"\] body \{\s*opacity: 0;\s*transition-duration: 60ms;/);
  assert.match(sheet, /:root\[data-panel="away"\] body \{\s*opacity: 0;\s*transition: none;/);
});

test("the fade stays off for the system's reduced motion unless the owner chose full motion", () => {
  assert.match(read("../public/panel-fade.css"), /prefers-reduced-motion: reduce\) \{\s*:root:not\(\[data-motion="full"\]\)\[data-panel\] body \{\s*transition: none;/);
});

test("the main page links the fade after the stylesheet", () => {
  const html = read("../index.html");
  assert.ok(html.indexOf('href="/panel-fade.css"') > html.indexOf('href="/style.css"'));
});
