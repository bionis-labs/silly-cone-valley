import assert from "node:assert/strict";
import { test } from "node:test";

import type { Stage } from "./board.ts";
import { boardHelp, boardHelpWithoutLetters, commandOf, edgeFrom, landingAfter, needStep, roveIndex, shiftOutcome, stepFrom, stopsOf, whereIs, type Column, type Mods } from "./boardnav.ts";
import { task } from "./testing/floorkit.ts";

const plain: Mods = { ctrl: false, meta: false, alt: false, shift: false };
const shift: Mods = { ...plain, shift: true };

const column = (stage: Stage, ids: string[], group = ""): Column => ({ group, stage, ids });
const grid = [column("plan", ["a", "b", "c"]), column("ready", []), column("working", ["d"]), column("checking", ["e", "f"])];

test("arrows, Home, End and Enter work with single-key shortcuts off, and the letters do nothing", () => {
  for (const shortcuts of [true, false]) {
    assert.deepEqual(commandOf("ArrowDown", plain, shortcuts), { kind: "step", dir: "down" });
    assert.deepEqual(commandOf("ArrowLeft", plain, shortcuts), { kind: "step", dir: "left" });
    assert.deepEqual(commandOf("Home", plain, shortcuts), { kind: "edge", end: "first" });
    assert.deepEqual(commandOf("End", plain, shortcuts), { kind: "edge", end: "last" });
    assert.deepEqual(commandOf("ArrowRight", shift, shortcuts), { kind: "shift", way: 1 });
    assert.deepEqual(commandOf("ArrowLeft", shift, shortcuts), { kind: "shift", way: -1 });
    assert.equal(commandOf("Enter", plain, shortcuts), null, "Enter is the link's own");
  }
  assert.deepEqual(commandOf("m", plain, true), { kind: "menu" });
  assert.deepEqual(commandOf("M", plain, true), { kind: "menu" });
  assert.deepEqual(commandOf("f", plain, true), { kind: "filter" });
  assert.deepEqual(commandOf("n", plain, true), { kind: "need", way: 1 });
  assert.deepEqual(commandOf("N", shift, true), { kind: "need", way: -1 });
  for (const key of ["m", "M", "f", "n"]) assert.equal(commandOf(key, plain, false), null, `${key} is off`);
  assert.equal(commandOf("N", shift, false), null, "Shift N is off");
});

test("a chord with Ctrl, Meta or Alt is never taken, and Shift with Up, Down, Home or End is left alone", () => {
  for (const mods of [{ ...plain, ctrl: true }, { ...plain, meta: true }, { ...plain, alt: true }]) {
    assert.equal(commandOf("m", mods, true), null);
    assert.equal(commandOf("ArrowRight", mods, true), null);
    assert.equal(commandOf("ArrowDown", mods, true), null);
  }
  assert.equal(commandOf("ArrowDown", shift, true), null);
  assert.equal(commandOf("Home", shift, true), null);
  assert.equal(commandOf("x", plain, true), null);
});

test("up and down stay in a column and stop at its ends", () => {
  assert.equal(stepFrom(grid, "a", "down"), "b");
  assert.equal(stepFrom(grid, "c", "down"), null);
  assert.equal(stepFrom(grid, "a", "up"), null);
  assert.equal(stepFrom(grid, "f", "up"), "e");
});

test("left and right skip empty columns, keep the row where the next column is long enough and use its last card where it is not", () => {
  assert.equal(stepFrom(grid, "b", "right"), "d", "the empty Ready column is skipped and Working has one card");
  assert.equal(stepFrom(grid, "d", "right"), "e");
  assert.equal(stepFrom(grid, "f", "left"), "d");
  assert.equal(stepFrom(grid, "e", "left"), "d");
  assert.equal(stepFrom(grid, "a", "left"), null);
  assert.equal(stepFrom(grid, "f", "right"), null);
  assert.equal(stepFrom(grid, "gone", "right"), null);
});

test("left and right do not cross from one project's columns into the next project's", () => {
  const grouped = [column("working", ["a"], "p1"), column("checking", [], "p1"), column("plan", ["b"], "p2")];
  assert.equal(stepFrom(grouped, "a", "right"), null);
  assert.equal(stepFrom(grouped, "b", "left"), null);
});

test("left and right from a card go to the card in the next column, by row", () => {
  const two = [column("plan", ["a", "b"]), column("ready", ["c", "d"])];
  assert.equal(stepFrom(two, "b", "right"), "d");
  assert.equal(stepFrom(two, "a", "right"), "c");
  assert.equal(stepFrom(two, "d", "left"), "b");
});

test("each project group has one Tab stop: the rover card where the rover is in it, else the group's first card", () => {
  const groups = [column("plan", [], "p1"), column("ready", ["a", "b"], "p1"), column("plan", ["c"], "p2"), column("ready", ["d"], "p2"), column("plan", [], "p3")];
  assert.deepEqual(stopsOf(groups, "b"), ["b", "c"]);
  assert.deepEqual(stopsOf(groups, "d"), ["a", "d"]);
  assert.deepEqual(stopsOf(groups, "gone"), ["a", "c"]);
  assert.deepEqual(stopsOf([column("plan", ["x", "y"]), column("ready", ["z"])], "z"), ["z"], "with no grouping the whole board is one group");
  assert.deepEqual(stopsOf([], "a"), []);
});

test("Home and End go to the ends of the column the card is in", () => {
  assert.equal(edgeFrom(grid, "b", "first"), "a");
  assert.equal(edgeFrom(grid, "b", "last"), "c");
  assert.equal(edgeFrom(grid, "gone", "last"), null);
});

test("N and Shift N go to the next and previous card that needs the owner, wrap around, and say when it is only the one in hand", () => {
  const order = ["a", "b", "c", "d", "e"];
  const needing = new Set(["b", "d"]);
  assert.equal(needStep(order, needing, "a", 1), "b");
  assert.equal(needStep(order, needing, "b", 1), "d");
  assert.equal(needStep(order, needing, "d", 1), "b", "wraps");
  assert.equal(needStep(order, needing, "b", -1), "d", "wraps backwards");
  assert.equal(needStep(order, needing, "c", -1), "b");
  assert.equal(needStep(order, new Set(["b"]), "b", 1), "b", "the card itself is all there is");
  assert.equal(needStep(order, new Set(), "a", 1), null);
  assert.equal(needStep([], needing, "a", 1), null);
});

test("focus lands on the next card of the column, else its heading, else the filters, and never nowhere", () => {
  const before = [column("plan", ["a", "b", "c"]), column("ready", ["d"])];
  const at = (id: string) => whereIs(before, id);
  assert.deepEqual(landingAfter(at("a"), [column("plan", ["b", "c"]), column("ready", ["d"])]), { kind: "card", id: "b" });
  assert.deepEqual(landingAfter(at("a"), [column("plan", ["c"]), column("ready", ["d", "b"])]), { kind: "card", id: "c" }, "b moved away, so c is the next one still here");
  assert.deepEqual(landingAfter(at("c"), [column("plan", ["a", "b"]), column("ready", ["d"])]), { kind: "card", id: "b" }, "the last card has no next one, so the one before it");
  assert.deepEqual(landingAfter(at("c"), [column("plan", ["a"]), column("ready", ["d", "b"])]), { kind: "card", id: "a" }, "b moved away, so the nearest one before c that is still here");
  assert.deepEqual(landingAfter(at("d"), [column("plan", ["a"]), column("ready", [])]), { kind: "heading", group: "", stage: "ready" }, "an empty column has only its heading");
  assert.deepEqual(landingAfter(at("d"), []), { kind: "filters" }, "no such column any more");
  assert.deepEqual(landingAfter(null, before), { kind: "filters" });
});

test("a card moved Shift Right goes to the next column when the table allows it and says why when it does not", () => {
  const ready = task("t", { state: "ready", title: "Rate limiter" });
  const forward = shiftOutcome(ready, 1);
  assert.deepEqual(forward.kind === "move" && [forward.target.label, forward.target.move], ["Working", "start"]);
  assert.deepEqual(shiftOutcome(ready, -1), { kind: "refused", text: "Rate limiter can't move to Planning. A task can't go back to a draft." });
  const draft = task("t", { state: "draft", title: "Rate limiter", objective: "o", criteria: [{ id: "c", text: "x" }] });
  const made = shiftOutcome(draft, 1);
  assert.deepEqual(made.kind === "move" && made.target.move, "ready");
  assert.deepEqual(shiftOutcome({ ...draft, objective: "" }, 1), { kind: "refused", text: "Rate limiter can't move to Ready. Add what should be true and a criterion first." });
  const pushed = shiftOutcome(task("t", { state: "verified", title: "Rate limiter" }), 1);
  assert.deepEqual(pushed.kind === "move" && pushed.target.move, "approve");
  assert.deepEqual(shiftOutcome(task("t", { state: "done", title: "Rate limiter" }), 1), { kind: "refused", text: "Rate limiter has no column to the right." });
  assert.deepEqual(shiftOutcome(task("t", { state: "active", title: "Rate limiter" }), 1), { kind: "refused", text: "Rate limiter can't move to Checking. Checks start when a persona hands in work." });
  assert.deepEqual(shiftOutcome(task("t", { state: "deferred", title: "Rate limiter" }), 1), { kind: "refused", text: "Rate limiter is off the board. Use the Move to button to bring it back or cancel it." }, "a task off the board has no neighbour");
});

test("menu keys wrap Up and Down and Home and End go to the ends", () => {
  assert.equal(roveIndex("ArrowDown", 0, 3), 1);
  assert.equal(roveIndex("ArrowDown", 2, 3), 0);
  assert.equal(roveIndex("ArrowDown", -1, 3), 0);
  assert.equal(roveIndex("ArrowUp", 0, 3), 2);
  assert.equal(roveIndex("ArrowUp", 2, 3), 1);
  assert.equal(roveIndex("Home", 2, 3), 0);
  assert.equal(roveIndex("End", 0, 3), 2);
  assert.equal(roveIndex("a", 0, 3), null);
  assert.equal(roveIndex("ArrowDown", 0, 0), null);
});

test("the key help names the letters when they are on and points to the button when they are off", () => {
  assert.ok(boardHelp.includes("M opens Move to"));
  assert.ok(!boardHelpWithoutLetters.includes("M opens"));
  assert.ok(boardHelpWithoutLetters.includes("Move to button"));
});
