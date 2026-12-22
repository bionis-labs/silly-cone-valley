import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";

import type { AnyEvent } from "./events.ts";
import { floorOf, floorSignature } from "./floormodel.ts";
import { Store } from "./store.ts";
import { boardOf, deskOf, goal, inputOf, run, task, team } from "./testing/floorkit.ts";

const realWindow = (globalThis as { window?: unknown }).window;

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined };
});

afterEach(() => {
  (globalThis as { window?: unknown }).window = realWindow;
});

const WALL = Date.parse("2026-12-04T12:00:00Z");
const iso = (ms: number) => new Date(ms).toISOString();
const roster = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\n");

function open(clock = { wall: WALL }) {
  const store = new Store();
  store.effectEnv = { wall: () => clock.wall };
  store.setPersonas(roster);
  store.load({ ...deskOf([run("r1", "dinesh")]), as_of_seq: 10 }, null, { board: boardOf([task("t1", { persona_id: "dinesh", title: "Fix the door" })]), usage: {} as never, goals: [goal("g1", { brief: "Ship the thing\nmore lines" })] });
  return { store, clock };
}

const shipped = (seq: number, at = WALL): AnyEvent => ({ seq, type: "goal.shipped", v: 1, at: iso(at), data: { goal_id: "g1", branch: "b", pull_request: "", compare: "" } });

test("a live push becomes one mark with the goal's first line as its name, and the store says it changed", () => {
  const { store } = open();
  let changes = 0;
  store.subscribe(() => (changes += 1));
  store.ingest(shipped(11));
  assert.equal(store.effectMarks.length, 1);
  assert.deepEqual(store.effectMarks[0], { kind: "ship", id: "goal.shipped#11", at: WALL, what: "goal", name: "Ship the thing", goalId: "g1", taskId: "" });
  assert.ok(changes > 0);
});

test("an event at or before the loaded snapshot is a replay and makes no mark", () => {
  const { store } = open();
  store.ingest(shipped(10));
  store.ingest(shipped(3));
  assert.equal(store.effectMarks.length, 0);
});

test("an old event makes no mark", () => {
  const { store } = open();
  store.ingest(shipped(11, WALL - 60_000));
  assert.equal(store.effectMarks.length, 0);
  store.ingest(shipped(13));
  assert.equal(store.effectMarks.length, 1);
});

test("a breaker's run is named by the persona who held it, a task breaker by the task and its owner, and a retired persona freeze makes no mark", () => {
  const { store } = open();
  store.ingest({ seq: 11, type: "run.breaker_tripped", v: 1, at: iso(WALL), data: { run_id: "r1", breaker: "tool_loop", action: "stop", tool: "Bash", count: 8, detail: "d", enforced: true } });
  assert.deepEqual(store.effectMarks.map((mark) => (mark.kind === "siren" ? [mark.name, mark.personaId, mark.what] : [])), [["Dinesh", "dinesh", "persona"]]);
  const other = open();
  other.store.ingest({ seq: 11, type: "task.breaker_tripped", v: 1, at: iso(WALL), data: { task_id: "t1", breaker: "containment", action: "freeze", count: 3, detail: "d", enforced: true } });
  assert.deepEqual(other.store.effectMarks.map((mark) => (mark.kind === "siren" ? [mark.name, mark.personaId, mark.what] : [])), [["Fix the door", "dinesh", "task"]]);
  const third = open();
  third.store.ingest({ seq: 11, type: "persona.frozen", v: 1, at: iso(WALL), data: { persona_id: "dinesh", reason: "r" } } as unknown as AnyEvent);
  assert.deepEqual(third.store.effectMarks, []);
});

test("the floor view carries the marks, and a new mark is a new signature so the Map is told", () => {
  const { store } = open();
  const input = () => ({ ...inputOf({ roster }), effects: store.effectMarks });
  const before = floorSignature(floorOf(input()));
  assert.deepEqual(floorOf(input()).effects, []);
  store.ingest(shipped(11));
  const view = floorOf(input());
  assert.equal(view.effects.length, 1);
  assert.notEqual(floorSignature(view), before);
});
