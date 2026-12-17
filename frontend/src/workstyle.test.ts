import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { stages } from "./board.ts";

const css = readFileSync(new URL("../public/style.css", import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
const rules = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((match) => ({ selector: match[1].trim().replace(/\s+/g, " "), body: match[2].trim().replace(/\s+/g, " ") }));
const bodyOf = (selector: string): string => {
  const found = rules.find((candidate) => candidate.selector === selector);
  assert.ok(found, `${selector} is defined`);
  return found.body;
};
const declaration = (body: string, property: string) => body.match(new RegExp(`(?:^|;| )${property}: ([^;]+)`))?.[1];

test("on a wide screen the board lays every stage out in one row, and the page lets it use the full width", () => {
  assert.match(bodyOf(".board"), /repeat\(auto-fill/, "below the wide layout the columns still wrap");
  const wide = rules.filter((candidate) => candidate.selector === ".board" && candidate.body.includes(`repeat(${stages.length}, `));
  assert.equal(wide.length, 1, `one rule has ${stages.length} columns, one per stage`);
  assert.equal(declaration(wide[0].body, "overflow-x"), "auto", "only the board scrolls sideways, and only when it cannot fit");
  assert.equal(declaration(bodyOf('.app:has(#page[data-page="board"]) main'), "max-width"), "none");
});

test("the Inbox detail pane follows the selection at the two-column width, with its own height and one scroller", () => {
  const pane = bodyOf(".panes > .detail");
  assert.equal(declaration(pane, "position"), "sticky");
  assert.equal(declaration(pane, "overflow-y"), "auto");
  assert.match(declaration(pane, "max-height") ?? "", /^calc\(100dvh - /);
  assert.equal(declaration(bodyOf(".panes > .detail .command"), "overflow"), "visible", "the command is not a second scroller inside the pane");
});

test("the war room and the question page use the record layout: a side rail that sticks, in one column below the wide width", () => {
  assert.equal(declaration(bodyOf(".record-side"), "position"), "sticky");
  assert.match(bodyOf(".record:has(> .record-side)"), /grid-template-columns: minmax\(0, 1fr\) 17rem/);
  assert.equal(declaration(bodyOf(".ask-page"), "max-width"), "none");
});
