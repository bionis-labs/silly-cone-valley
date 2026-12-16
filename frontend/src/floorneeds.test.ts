import assert from "node:assert/strict";
import { test } from "node:test";

import { floorOf, type FloorView } from "./floormodel.ts";
import { coneLabel, moreLine, needsListOf, needsTitle } from "./floorneeds.ts";
import { approval, goal, inputOf, run, task, team } from "./testing/floorkit.ts";

const roster = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\tbuilder");

test("the needs list names whose each need is, keeps the owner's own needs without a name, and counts what is not listed", () => {
  const view = floorOf(
    inputOf({
      roster,
      runs: [run("r1", "dinesh", { approvals: [approval("a1")] })],
      tasks: [task("t1", { title: "Ship it", persona_id: "dinesh", state: "verified" })],
      goals: [goal("g1", { state: "proposed" })],
    }),
  );
  const list = needsListOf(view);
  const fromDesks = view.desks.flatMap((desk) => desk.needs.map((need) => [desk.name, desk.personaId, need.key]));
  assert.deepEqual(list.lines.filter((line) => line.who !== null).map((line) => [line.who, line.personaId, line.key]), fromDesks);
  assert.deepEqual(list.lines.filter((line) => line.who === null).map((line) => line.key), view.you.map((need) => need.key));
  assert.ok(list.lines.every((line) => (line.who === null) === (line.personaId === null)));
  assert.ok(list.lines.length > 0);
  assert.equal(list.total, view.waiting);
  assert.equal(list.more, Math.max(0, view.waiting - list.lines.length));
  assert.ok(list.lines.some((line) => line.who === "Dinesh" && line.href !== ""));
});

test("a calm floor has no lines and nothing more", () => {
  const list = needsListOf(floorOf(inputOf({ roster })));
  assert.deepEqual(list, { lines: [], more: 0, total: 0 });
});

test("what waits beyond the listed needs is counted as more, and never below zero", () => {
  const calm = floorOf(inputOf({ roster }));
  const over: FloorView = { ...calm, waiting: 5 };
  assert.deepEqual([needsListOf(over).more, needsListOf(over).total], [5, 5]);
  const flagged = floorOf(inputOf({ roster, runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] }));
  const lines = needsListOf(flagged).lines.length;
  assert.equal(needsListOf({ ...flagged, waiting: lines + 2 }).more, 2);
  assert.equal(needsListOf({ ...flagged, waiting: 0 }).more, 0);
});

test("the cone's name says how many wait, or that nothing does", () => {
  assert.equal(coneLabel(0), "Needs you: nothing waiting");
  assert.equal(coneLabel(1), "Needs you: 1 waiting");
  assert.equal(coneLabel(12), "Needs you: 12 waiting");
});

test("the more line is singular for one and plural otherwise", () => {
  assert.equal(moreLine(1), "1 more waits in the Inbox.");
  assert.equal(moreLine(2), "2 more wait in the Inbox.");
  assert.equal(moreLine(30), "30 more wait in the Inbox.");
});

test("the needs title is a sentence for none, one and many", () => {
  assert.equal(needsTitle(0), "Nothing waits for you");
  assert.equal(needsTitle(1), "1 thing waits for you");
  assert.equal(needsTitle(4), "4 things wait for you");
});

test("two needs with the same words say which goal or task each is about, with hidden characters shown", () => {
  const view = floorOf(
    inputOf({
      roster,
      tasks: [task("t1", { title: "Write the limiter", persona_id: "dinesh", state: "verified" })],
      goals: [goal("g1", { state: "ready_to_ship", brief: "Add a rate limit\nmore" }), goal("g2", { state: "ready_to_ship", brief: "Fix the login‮ page" })],
    }),
  );
  const lines = needsListOf(view).lines;
  assert.deepEqual(lines.filter((line) => line.key.startsWith("goal:")).map((line) => [line.text, line.about]), [["Approve the push.", "Add a rate limit"], ["Approve the push.", "Fix the login<U+202E> page"]]);
  assert.equal(lines.find((line) => line.key === "task:t1")?.about, "Write the limiter");
});
