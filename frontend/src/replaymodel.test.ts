import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, Receipt } from "./api.ts";
import { dungeonOf } from "./dungeonstate.ts";
import type { AnyEvent } from "./events.ts";
import { MAX_STEPS, spansDays, stateAt, stepsOf, timeText, valueText, type ReplayFacts, type TaskFacts, type World } from "./replaymodel.ts";

const base = Date.parse("2026-12-14T14:00:00");
const at = (minutes: number) => new Date(base + minutes * 60_000).toISOString();

const ev = (type: string, minutes: number | string, data: Record<string, unknown> = {}): AnyEvent => ({ seq: 1, type, v: 1, at: typeof minutes === "string" ? minutes : at(minutes), data }) as unknown as AnyEvent;
const receipt = (commit: string, verdict: string, minutes: number): Receipt => ({ id: `r${commit}${minutes}`, gate: "review", verdict, commit, started_at: at(minutes - 1), ended_at: at(minutes), evidence: [], review: null });

const item = (key: string, title: string, deps: string[] = []) => ({ key, title, objective: "", criteria: [], constraints: [], scope: [], size: "S", role: "builder", kind: "code" as const, depends_on: deps, depends_on_keys: deps, task_id: `t-${key}` });

const goalOf = (keys: [string, string, string[]][]): World["goal"] => ({
  plan: { rationale: "", items: keys.map(([key, title, deps]) => item(key, title, deps)) },
  tasks: keys.map(([key, title]) => ({ task_id: `t-${key}`, key, title, state: "active", persona_id: "", kind: "code", attempts: 1, attention: "" })),
  published: false,
  folder_roots: [],
}) as unknown as World["goal"];

const world = (goal: World["goal"]): World => ({ goal, nameOf: (id) => ({ p1: "Dinesh", p2: "Jared" })[id] ?? id, publishes: false });

const facts = (room: string, events: AnyEvent[], receipts: Receipt[] = []): TaskFacts => ({ room, taskId: `t-${room}`, events, receipts });

const run = (tasks: TaskFacts[], extra: Partial<ReplayFacts> = {}): ReplayFacts => ({ tasks, wars: [], goalState: "running", now: base + 600 * 60_000, ...extra });

const flow = (room: string, who: string, start: number) => [
  ev("task.ready", start, { task_id: `t-${room}` }),
  ev("task.started", start + 1, { task_id: `t-${room}`, run_id: "r", persona_id: who, attempt: 1 }),
  ev("task.submitted", start + 5, { task_id: `t-${room}`, run_id: "r", commit: "c1" }),
  ev("task.verified", start + 7, { task_id: `t-${room}`, commit: "c1" }),
  ev("task.merged", start + 8, { task_id: `t-${room}`, goal_id: "g", commit: "c1" }),
];

const stateOf = (input: ReturnType<typeof stateAt>, room: string) => input.views.find((view) => view.id === room)!;

test("a task's events become ordered steps and the map shows each room as it was at the cursor", () => {
  const goal = goalOf([["a", "Build schema", []], ["b", "Build api", ["a"]]]);
  const steps = stepsOf(run([facts("a", flow("a", "p1", 0), [receipt("c1", "pass", 6)]), facts("b", [])]));

  assert.deepEqual(steps.map((step) => step.parts.map((part) => part.verb)), [["ready"], ["started"], ["handed_in"], ["checked_pass"], ["verified"], ["merged"]]);
  assert.equal(stateOf(stateAt(steps, 0, world(goal)), "a").state, "waiting");
  const working = stateOf(stateAt(steps, 2, world(goal)), "a");
  assert.equal(working.state, "working");
  assert.equal(working.person, "Dinesh");
  assert.equal(stateOf(stateAt(steps, 3, world(goal)), "a").state, "checking");
  assert.equal(stateOf(stateAt(steps, 3, world(goal)), "a").personId, "");
  assert.equal(stateOf(stateAt(steps, 5, world(goal)), "a").label, "Merging");
  assert.equal(stateOf(stateAt(steps, 6, world(goal)), "a").label, "Merged");
  assert.equal(stateAt(steps, 6, world(goal)).replay, true);
});

test("a send-back and a re-run move the person out and back in, and the room is sent back in between", () => {
  const goal = goalOf([["a", "Build schema", []]]);
  const events = [
    ev("task.started", 1, { persona_id: "p1", attempt: 1 }),
    ev("task.submitted", 5, {}),
    ev("task.changes_requested", 6, { gate: "review", commit: "c1" }),
    ev("task.started", 8, { persona_id: "p2", attempt: 2 }),
    ev("task.submitted", 12, {}),
  ];
  const steps = stepsOf(run([facts("a", events, [receipt("c1", "fail", 5.5)])]));
  const states = steps.map((_, cursor) => stateOf(stateAt(steps, cursor + 1, world(goal)), "a"));

  assert.deepEqual(states.map((view) => view.state), ["working", "checking", "checking", "sent_back", "working", "checking"]);
  assert.deepEqual(states.map((view) => view.person), ["Dinesh", "", "", "", "Jared", ""]);
  assert.equal(steps.map((step) => step.parts[0].verb).join(), "started,handed_in,checked_fail,sent_back,started,handed_in");
});

test("a war room lights its task's room and the other task's room, then goes dark when it ends", () => {
  const goal = goalOf([["a", "Build schema", []], ["b", "Build api", ["a"]]]);
  const steps = stepsOf(run([facts("a", [ev("task.started", 1, { persona_id: "p1" })]), facts("b", [ev("task.ready", 2)])], {
    wars: [{ taskId: "t-a", otherTaskId: "t-b", openedAt: at(10), endedAt: at(20) }, { taskId: "", otherTaskId: "", openedAt: at(11), endedAt: null }],
  }));

  const during = stateAt(steps, steps.findIndex((step) => step.parts.some((part) => part.verb === "war_on")) + 1, world(goal));
  assert.deepEqual(during.views.filter((view) => view.warRoom).map((view) => view.id).sort(), ["a", "b"]);
  const after = stateAt(steps, steps.length, world(goal));
  assert.equal(after.views.some((view) => view.warRoom === true), false);
  assert.match(valueText(steps, 3, { titleOf: (room) => `Room ${room}`, nameOf: (id) => id, publishes: false }), /^Step 3 of 4: A war room opened in Room a, and 1 more, /);
});

test("a task that never started stays waiting at every step, and a room whose task is not known stays undiscovered", () => {
  const goal = goalOf([["a", "Build schema", []], ["b", "Build api", ["a"]]]);
  goal.plan.items.push(item("c", "Not made yet") as never);
  goal.plan.items[2].task_id = "";
  const steps = stepsOf(run([facts("a", flow("a", "p1", 0)), facts("b", [])]));
  for (let cursor = 0; cursor <= steps.length; cursor++) {
    const input = stateAt(steps, cursor, world(goal));
    assert.equal(stateOf(input, "b").state, "waiting");
    assert.equal(stateOf(input, "c").state, "undiscovered");
  }
});

test("a goal that is still running ends at now with the door closed, and the end of the replay is the live map", () => {
  const goal = goalOf([["a", "Build schema", []], ["b", "Build api", ["a"]]]);
  goal.tasks[0] = { ...goal.tasks[0], state: "done" };
  goal.tasks[1] = { ...goal.tasks[1], state: "active", persona_id: "p2" };
  const events = [...flow("a", "p1", 0), ev("task.ready", 9), ev("task.started", 10, { persona_id: "p2", attempt: 1 })];
  const steps = stepsOf(run([facts("a", flow("a", "p1", 0)), facts("b", events.slice(5))]));
  const end = stateAt(steps, steps.length, world(goal));
  const live = dungeonOf({ ...goal, state: "running" }, (id) => ({ state: id === "t-a" ? "done" : "active", persona_id: id === "t-b" ? "p2" : "", attention: "", waiting_needs_you: false }), world(goal).nameOf, false);

  assert.deepEqual(end.views, live.views);
  assert.equal(stateOf(end, "@exit").state, "closed");
});

test("a goal that is ready to ship opens the door when the last room is merged, and a shipped one closes the loop at the landing", () => {
  const goal = goalOf([["a", "Build schema", []]]);
  const tasks = [facts("a", [...flow("a", "p1", 0), ev("task.landed", 30, { landings: [] })])];
  const ready = stepsOf(run(tasks, { goalState: "ready_to_ship" }));
  assert.equal(ready[ready.length - 1].parts[ready[ready.length - 1].parts.length - 1].verb, "door_open");
  assert.equal(stateOf(stateAt(ready, ready.length, world(goal)), "@exit").state, "open");
  assert.equal(stateOf(stateAt(ready, ready.length - 1, world(goal)), "@exit").state, "closed");

  const shipped = stepsOf(run(tasks, { goalState: "shipped" }));
  assert.equal(shipped[shipped.length - 1].at, base + 30 * 60_000);
  assert.equal(stateOf(stateAt(shipped, shipped.length, world(goal)), "@exit").state, "done");
  assert.equal(stateOf(stateAt(shipped, shipped.length, world(goal)), "@exit").title, "Pushed");
  assert.equal(stateOf(stateAt(shipped, shipped.length - 1, world(goal)), "@exit").state, "open");
});

test("a research goal that ends published opens and finishes the door at the clearing step", () => {
  const goal = goalOf([["a", "Read about it", []]]);
  const steps = stepsOf(run([facts("a", [ev("task.started", 1, { persona_id: "p1" }), ev("task.published", 5, { record: "r" })])], { goalState: "shipped" }));
  const last = steps[steps.length - 1];
  assert.deepEqual(last.parts.map((part) => part.verb), ["published", "door_open", "door_done"]);
  assert.equal(stateOf(stateAt(steps, steps.length, { ...world(goal), publishes: true }), "@exit").title, "Published");
});

test("out of order and missing timestamps never throw, keep a stable order and fall back to a neighbour's time", () => {
  const events = [
    ev("task.ready", 5),
    ev("task.started", "not a time", { persona_id: "p1" }),
    ev("task.submitted", 3),
    ev("task.verified", ""),
  ];
  const steps = stepsOf(run([facts("a", events, [receipt("c1", "pass", 4)])]));
  const times = steps.map((step) => step.at);
  assert.deepEqual([...times].sort((a, b) => a - b), times);
  assert.ok(times.every(Number.isFinite));
  assert.equal(steps.flatMap((step) => step.parts).length, 5);

  const none = stepsOf(run([facts("a", [ev("task.ready", "x"), ev("task.started", "y", { persona_id: "p1" })])]));
  assert.deepEqual(none.map((step) => step.at), [base + 600 * 60_000]);
  assert.equal(none[0].parts.length, 2);
  assert.deepEqual(stepsOf(run([])), []);
  const goal = goalOf([["a", "Build schema", []]]);
  assert.doesNotThrow(() => stateAt([], 5, world(goal)));
  assert.doesNotThrow(() => stateAt(steps, Number.NaN, world(goal)));
  assert.equal(stateOf(stateAt(steps, -3, world(goal)), "a").state, "waiting");
});

test("steps at the same moment merge into one, and a very long history is thinned to the cap without losing the end", () => {
  const same = stepsOf(run([facts("a", [ev("task.ready", 1), ev("task.started", 1, { persona_id: "p1" })]), facts("b", [ev("task.ready", 1)])]));
  assert.equal(same.length, 1);
  assert.equal(same[0].parts.length, 3);

  const many: AnyEvent[] = Array.from({ length: 900 }, (_, index) => ev(index % 2 === 0 ? "task.started" : "task.submitted", index * 0.5, { persona_id: "p1" }));
  const steps = stepsOf(run([facts("a", many)], { now: base + 1_000 * 60_000 }));
  assert.ok(steps.length <= MAX_STEPS);
  assert.equal(steps.flatMap((step) => step.parts).length, 900);
  assert.equal(steps[steps.length - 1].at, base + 449.5 * 60_000);
});

test("the value text says the step, what happened with the names the map shows, and the time", () => {
  const goal = goalOf([["a", "Build schema", []]]);
  const steps = stepsOf(run([facts("a", flow("a", "p1", 0))]));
  const words = { titleOf: (room: string) => goal.plan.items.find((candidate) => candidate.key === room)?.title ?? room, nameOf: world(goal).nameOf, publishes: false };

  assert.equal(valueText(steps, 0, words), "Start: nothing has happened yet, 5 steps");
  assert.equal(valueText(steps, 3, words), `Step 3 of 5: Dinesh handed in Build schema, ${timeText(base + 5 * 60_000, false)}`);
  assert.equal(valueText(steps, 99, words).startsWith("Step 5 of 5: "), true);
  assert.equal(timeText(base + 2 * 60_000, false), "14:02");
  assert.equal(spansDays(steps), false);
  assert.equal(spansDays([{ at: base, parts: [] }, { at: base + 30 * 3_600_000, parts: [] }]), true);
  assert.match(timeText(base, true), /^14 Dec 14:00$/);
});
