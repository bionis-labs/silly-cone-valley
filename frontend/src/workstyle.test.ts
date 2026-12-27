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

test("the board stays in the centered page: Planning and Done are full-width grids around a row of the working stages", () => {
  assert.match(bodyOf(".board"), /repeat\(auto-fill/, "below the wide layout the columns still wrap");
  const working = stages.filter((stage) => stage.id !== "plan" && stage.id !== "done");
  const wide = rules.filter((candidate) => candidate.selector === ".board" && candidate.body.includes(`repeat(${working.length}, `));
  assert.equal(wide.length, 1, `one rule has ${working.length} columns, one per working stage`);
  assert.equal(declaration(wide[0].body, "overflow-x"), undefined, "the board never scrolls sideways");
  assert.equal(rules.find((candidate) => candidate.selector === '.app:has(#page[data-page="board"]) main'), undefined, "the board page keeps the page width");
  const spanning = bodyOf('.board > .column:is([data-stage="plan"], [data-stage="done"])');
  assert.equal(declaration(spanning, "grid-column"), "1 / -1");
  assert.match(bodyOf('.board > .column:is([data-stage="plan"], [data-stage="done"]) > .task-list'), /grid-template-columns: repeat\(auto-fill/);
  const aligned = rules.filter((candidate) => candidate.selector === '.board > .column:is([data-stage="plan"], [data-stage="done"]) > .task-list' && candidate.body.includes(`repeat(${working.length}, `));
  assert.equal(aligned.length, 1, "at the wide width the Planning and Done cards sit on the same five tracks as the columns");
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

test("a wide table scrolls in its own box: no message is wider than its chat, and no plan card lets a table out", () => {
  const messages = rules.filter(({ selector, body }) => /\.msg(?=,|$)/.test(selector) && declaration(body, "max-width") !== undefined);
  assert.ok(messages.length >= 3, "the chat, the phone chat and the phone run page set a message's width");
  for (const { selector, body } of messages) assert.match(declaration(body, "max-width") ?? "", /100%/, selector);
  assert.equal(declaration(bodyOf(".md-table"), "overflow"), "auto");
  assert.deepEqual(rules.filter(({ selector, body }) => selector.includes(".ask-plan .md-table") && declaration(body, "overflow") !== undefined), []);
});
