import assert from "node:assert/strict";
import { test } from "node:test";
import { capped, moreLabel, newestFirst, overLimit, RECENT_SHOWN } from "./boardcap.ts";

const numbers = (count: number) => Array.from({ length: count }, (_, index) => index);

test("a list within the limit is shown whole", () => {
  assert.deepEqual(capped(numbers(RECENT_SHOWN), false), { shown: numbers(RECENT_SHOWN), hidden: 0 });
  assert.equal(overLimit(RECENT_SHOWN), false);
});

test("a longer list shows the first items and counts the rest, until it is expanded", () => {
  const folded = capped(numbers(30), false);
  assert.equal(folded.shown.length, RECENT_SHOWN);
  assert.equal(folded.hidden, 30 - RECENT_SHOWN);
  assert.deepEqual(capped(numbers(30), true), { shown: numbers(30), hidden: 0 });
  assert.equal(overLimit(30), true);
});

test("the control says how many more it shows, and how to fold back", () => {
  assert.equal(moreLabel(18, false), "Show 18 more");
  assert.equal(moreLabel(0, true), "Show fewer");
});

test("tasks are ordered with the one that changed state last first, and the input is left alone", () => {
  const tasks = [{ id: "a", state_since: "2026-12-01T10:00:00Z" }, { id: "b", state_since: "2026-12-03T10:00:00Z" }, { id: "c", state_since: "2026-12-02T10:00:00Z" }];
  assert.deepEqual(newestFirst(tasks).map((task) => task.id), ["b", "c", "a"]);
  assert.deepEqual(tasks.map((task) => task.id), ["a", "b", "c"]);
});
