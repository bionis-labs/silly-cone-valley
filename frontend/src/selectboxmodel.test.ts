import assert from "node:assert/strict";
import { test } from "node:test";
import { edge, match, place, step, type Entry } from "./selectboxmodel.ts";

const entry = (index: number, label: string, disabled = false): Entry => ({ index, label, disabled, group: null });
const roles = [entry(0, "Architect"), entry(1, "Builder", true), entry(2, "Reviewer"), entry(3, "Researcher"), entry(4, "PM")];

test("stepping skips disabled entries and stops at the ends", () => {
  assert.equal(step(roles, 0, 1), 2);
  assert.equal(step(roles, 2, -1), 0);
  assert.equal(step(roles, 4, 1), 4);
  assert.equal(step(roles, 0, -1), 0);
});

test("home and end land on the first and last enabled entry", () => {
  assert.equal(edge(roles, false), 0);
  assert.equal(edge(roles, true), 4);
  assert.equal(edge([entry(0, "A", true)], false), -1);
});

test("typing finds the next entry that starts with the letters", () => {
  assert.equal(match(roles, "r", 0), 2);
  assert.equal(match(roles, "r", 2), 3);
  assert.equal(match(roles, "re", 3), 3);
  assert.equal(match(roles, "rev", 3), 2);
  assert.equal(match(roles, "b", 0), -1);
  assert.equal(match(roles, "rr", 2), 3);
});

test("the list opens below the field when there is room", () => {
  const spot = place({ top: 100, bottom: 140, left: 50, width: 200 }, 300, { width: 1000, height: 800 });
  assert.deepEqual(spot, { top: 142, left: 50, minWidth: 200, maxHeight: 650, above: false });
});

test("the list flips above when the room below is short and the room above is larger", () => {
  const spot = place({ top: 600, bottom: 640, left: 50, width: 200 }, 400, { width: 1000, height: 700 });
  assert.equal(spot.above, true);
  assert.equal(spot.top + 400 <= 598, true);
});

test("a tall list is capped to the room instead of running off screen", () => {
  const spot = place({ top: 100, bottom: 140, left: 50, width: 200 }, 2000, { width: 1000, height: 800 });
  assert.equal(spot.maxHeight, 650);
});

test("the list stays inside the right edge", () => {
  const spot = place({ top: 100, bottom: 140, left: 900, width: 200 }, 100, { width: 1000, height: 800 });
  assert.equal(spot.left, 792);
});
