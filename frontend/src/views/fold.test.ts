import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

const css = readFileSync(new URL("../../public/style.css", import.meta.url), "utf8");
const rule = (selector: string) => css.split("\n").find((line) => line.startsWith(`${selector} {`)) ?? "";

test("a pill is joined to its own card and stands clear of the decision before it", () => {
  assert.doesNotMatch(rule(".fold"), /gap:/);
  assert.match(rule(".fold-body"), /margin-top: calc\(var\(--step\) \* -2 - var\(--face\)\)/);
  assert.match(rule(".ask-panel > .suggestions"), /margin-block: 1rem 0/);
  for (const list of [".ask-list, .request-list", ".suggestions", ".dock-asks", ".dock-asks-list", ".dock-cards"]) assert.match(rule(list), /gap: 1rem/, list);
});

test("Show all and Show less stand in the middle under the text", () => {
  assert.match(rule(".long-text > button"), /display: block; margin: 0\.5rem auto 0;/);
  assert.match(rule(":is(.goal, .task) .long-text > p"), /max-width: none;/, "the text is as wide as its panel, so the middle of one is the middle of the other");
});
