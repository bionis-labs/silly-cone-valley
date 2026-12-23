import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { decodeEvent, eventTypes } from "./events.ts";

const golden = JSON.parse(readFileSync(new URL("../../drivers/httpapi/testdata/wire_events.json", import.meta.url), "utf8")) as Record<string, unknown>[];

test("every event the server sends decodes", () => {
  for (const raw of golden) {
    assert.ok(decodeEvent(raw), String(raw.type));
  }
});

test("the client knows exactly the event types the server sends", () => {
  assert.deepEqual(new Set(golden.map((raw) => raw.type)), new Set(eventTypes));
});

test("an event type this client does not know is skipped, not an error", () => {
  assert.equal(decodeEvent({ seq: 1, type: "run.teleported", v: 1, at: "x", data: {} }), undefined);
});

test("a known event with a field of the wrong kind is refused", () => {
  const started = golden.find((raw) => raw.type === "run.started") as { data: Record<string, unknown> };
  assert.throws(() => decodeEvent({ ...started, data: { ...started.data, confined: "yes" } }), /confined is not a boolean/);
  assert.throws(() => decodeEvent({ ...started, data: { run_id: "x" } }), TypeError);
});

test("a run that was offered skills carries which, as ids and fingerprints, and a malformed list is refused", () => {
  const started = golden.find((raw) => raw.type === "run.started") as { data: Record<string, unknown> };
  assert.deepEqual(started.data.skills, [{ id: "small-changes", hash: "0123456789abcdef" }]);
  assert.ok(decodeEvent(started as never));
  const { skills: _skills, ...bare } = started.data;
  assert.ok(decodeEvent({ ...started, data: bare } as never), "a run with no skills sends none");
  assert.throws(() => decodeEvent({ ...started, data: { ...started.data, skills: [{ id: "small-changes" }] } } as never), /skills is not a skill_refs/);
  assert.throws(() => decodeEvent({ ...started, data: { ...started.data, skills: "small-changes" } } as never), /skills is not a skill_refs/);
});

test("something that is not an envelope is refused", () => {
  for (const bad of [null, "text", [], { type: "run.started" }, { seq: 1, type: "run.started", at: "x", data: [] }]) {
    assert.throws(() => decodeEvent(bad), /not an event envelope/);
  }
});

test("a goal plan with an item of the wrong shape is refused", () => {
  const proposed = golden.find((raw) => raw.type === "goal.plan_proposed") as { data: { plan: { items: Record<string, unknown>[] } } };
  const broken = { ...proposed, data: { ...proposed.data, plan: { rationale: "r", items: [{ ...proposed.data.plan.items[0], depends_on: "api" }] } } };
  assert.throws(() => decodeEvent(broken), /plan is not a plan/);
  assert.throws(() => decodeEvent({ ...proposed, data: { goal_id: "g" } }), TypeError);
});

test("a task of a goal may carry a kind, which must be text when it is there", () => {
  const created = golden.filter((raw) => raw.type === "task.goal_created") as { data: Record<string, unknown> }[];
  const withKind = created.find((raw) => "kind" in raw.data);
  const without = created.find((raw) => !("kind" in raw.data));
  assert.ok(withKind && without, "the golden file holds a goal task of each shape");
  assert.equal(decodeEvent(withKind)?.type, "task.goal_created");
  assert.equal(decodeEvent(without)?.type, "task.goal_created");
  assert.throws(() => decodeEvent({ ...withKind, data: { ...withKind.data, kind: 5 } }), /kind is not a string/);
});

test("a plan item with a kind that is not text is refused", () => {
  const proposed = golden.filter((raw) => raw.type === "goal.plan_proposed") as { data: { plan: { items: Record<string, unknown>[] } } }[];
  const withKind = proposed.find((raw) => raw.data.plan.items.some((item) => "kind" in item));
  assert.ok(withKind);
  const broken = { ...withKind, data: { ...withKind.data, plan: { rationale: "r", items: [{ ...withKind.data.plan.items[0], kind: 5 }] } } };
  assert.throws(() => decodeEvent(broken), /plan is not a plan/);
});

test("a task of a goal carries its dependencies as a list and its priority as a number", () => {
  const created = golden.find((raw) => raw.type === "task.goal_created") as { data: Record<string, unknown> };
  assert.throws(() => decodeEvent({ ...created, data: { ...created.data, deps: "x" } }), /deps is not a string\[\]/);
  assert.throws(() => decodeEvent({ ...created, data: { ...created.data, priority: "2" } }), /priority is not a number/);
});

test("a merge failure may carry the conflicting paths, which must be a list of text when they are there", () => {
  const failed = golden.filter((raw) => raw.type === "task.merge_failed") as { data: Record<string, unknown> }[];
  const withPaths = failed.find((raw) => "conflicts" in raw.data);
  const without = failed.find((raw) => !("conflicts" in raw.data));
  assert.ok(withPaths && without, "the golden file holds a merge failure of each shape");
  assert.equal(decodeEvent(withPaths)?.type, "task.merge_failed");
  assert.equal(decodeEvent(without)?.type, "task.merge_failed");
  assert.throws(() => decodeEvent({ ...withPaths, data: { ...withPaths.data, conflicts: "a.go" } }), /conflicts is not a string\[\]/);
});

test("a war room event with a field of the wrong kind is refused", () => {
  const opened = golden.find((raw) => raw.type === "room.opened") as { data: Record<string, unknown> };
  const said = golden.find((raw) => raw.type === "room.said") as { data: Record<string, unknown> };
  assert.throws(() => decodeEvent({ ...opened, data: { ...opened.data, trigger: { kind: "owner" } } }), /trigger is not a room_trigger/);
  assert.throws(() => decodeEvent({ ...opened, data: { ...opened.data, parties: "dinesh" } }), /parties is not a string\[\]/);
  assert.throws(() => decodeEvent({ ...said, data: { ...said.data, turn: "1" } }), /turn is not a number/);
  assert.throws(() => decodeEvent({ ...said, data: { ...said.data, refs: null } }), /refs is not a string\[\]/);
});


test("a shared picture's pair, side and label are refused when they are of the wrong kind", () => {
  const event = golden.find((item) => JSON.stringify(item).includes('"side":"before"'))!;
  const spoiled = (key: string, value: unknown) => JSON.parse(JSON.stringify(event), (name, found) => (name === key && found !== undefined ? value : found)) as unknown;
  assert.ok(decodeEvent(event));
  for (const [key, value] of [["pair", "1"], ["side", 2], ["label", 3]] as const) assert.throws(() => decodeEvent(spoiled(key, value)), TypeError, key);
});
