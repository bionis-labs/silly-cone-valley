import assert from "node:assert/strict";
import { test } from "node:test";

import { AWAY_GAP_MS, AWAY_LINES, awayOf, returned, type AwayInput } from "./awaymodel.ts";
import { goal, room, task } from "./testing/floorkit.ts";

const since = Date.parse("2026-12-15T08:00:00Z");
const until = Date.parse("2026-12-15T14:30:00Z");
const during = "2026-12-15T10:00:00Z";
const before = "2026-12-15T07:00:00Z";
const names: Record<string, string> = { dinesh: "Dinesh", jared: "Jared", gilfoyle: "Gilfoyle", erlich: "Erlich", richard: "Richard", monica: "Monica", gavin: "Gavin" };
const nameOf = (id: string) => names[id] ?? id;

const input = (extra: Partial<AwayInput> = {}): AwayInput => ({ since, until, tasks: [], asks: [], rooms: [], goals: [], nameOf, ...extra });
const done = (id: string, persona: string, state_since = during) => task(id, { state: "done", persona_id: persona, state_since });
const ask = (id: string, personaId: string, askedAt = during) => ({ id, personaId, askedAt });

test("a window is a return only after two hours and never on the first launch", () => {
  const now = Date.parse("2026-12-15T12:00:00Z");
  assert.equal(returned(0, now), false);
  assert.equal(returned(now - AWAY_GAP_MS + 1, now), false);
  assert.equal(returned(now - AWAY_GAP_MS, now), true);
  assert.equal(returned(now + 1000, now), false);
});

test("nothing happened is no lines, however much old work the board holds", () => {
  const found = awayOf(input({ tasks: [done("t1", "dinesh", before), task("t2", { state: "active", persona_id: "jared", state_since: during })], asks: [ask("a1", "jared", before)], rooms: [room("r1", { opened_at: before, ended_at: before })] }));
  assert.deepEqual(found.lines, []);
  assert.equal(found.more, 0);
  assert.equal(found.text, "");
});

test("finished tasks are counted for the person since the gap and say finished, not verified", () => {
  const found = awayOf(input({ tasks: [done("t1", "dinesh"), task("t2", { state: "verified", persona_id: "dinesh", state_since: during }), done("t3", "dinesh", before), done("t4", "jared")] }));
  assert.deepEqual(found.lines.map((line) => line.text), ["Dinesh finished 2 tasks.", "Jared finished a task."]);
  assert.equal(found.lines[0]!.name, "Dinesh");
  assert.equal(found.lines[0]!.rest, "finished 2 tasks.");
  assert.equal(found.lines[1]!.href, "#/tasks/t4");
  assert.equal(found.lines[0]!.href, "#/team/dinesh");
});

test("sent back and frozen tasks need a look, and a question ranks above all of it", () => {
  const found = awayOf(input({
    tasks: [done("t1", "dinesh"), task("t2", { state: "changes_requested", persona_id: "gilfoyle", state_since: during }), task("t3", { state: "frozen", persona_id: "gilfoyle", state_since: during }), done("t4", "jared")],
    asks: [ask("a1", "jared")],
  }));
  assert.deepEqual(found.lines.map((line) => line.text), ["Jared has a question and finished a task.", "Gilfoyle has 2 tasks that need a look.", "Dinesh finished a task."]);
  assert.deepEqual(found.lines.map((line) => line.rank), [0, 1, 3]);
  assert.equal(found.lines[0]!.href, "#/questions/a1");
  assert.equal(found.lines[1]!.href, "#/tasks");
});

test("a person with several clauses reads them in rank order with commas and one and", () => {
  const found = awayOf(input({ tasks: [done("t1", "dinesh"), task("t2", { state: "frozen", persona_id: "dinesh", state_since: during })], asks: [ask("a1", "dinesh"), ask("a2", "dinesh")] }));
  assert.equal(found.lines[0]!.text, "Dinesh has 2 questions, has a task that needs a look and finished a task.");
});

test("a war room that opened and closed is one line, one that is still open or escalated says so", () => {
  const cycled = awayOf(input({ rooms: [room("r1", { state: "closed", opened_at: during, ended_at: during }), room("r2", { state: "decided", opened_at: during, ended_at: during })] }));
  assert.deepEqual(cycled.lines.map((line) => line.text), ["2 war rooms opened and closed."]);
  assert.equal(cycled.lines[0]!.href, "#/inbox");
  const one = awayOf(input({ rooms: [room("r1", { state: "decided", opened_at: during, ended_at: during })] }));
  assert.equal(one.lines[0]!.text, "A war room opened and closed.");
  assert.equal(one.lines[0]!.href, "#/rooms/r1");
  const mixed = awayOf(input({ rooms: [room("r1", { state: "open", opened_at: during }), room("r2", { state: "closed", opened_at: before, ended_at: during }), room("r3", { state: "escalated", opened_at: during, ended_at: during })] }));
  assert.deepEqual(mixed.lines.map((line) => line.text), ["A war room needs you.", "1 war room opened, 1 closed."]);
});

test("a goal counts as pushed when it is shipped and its last task changed since the gap", () => {
  const tasks = [done("t1", "dinesh", before), done("t2", "dinesh", during), done("t3", "jared", before)];
  const shipped = goal("g1", { state: "shipped", tasks: [{ task_id: "t1" }, { task_id: "t2" }] as never });
  const old = goal("g2", { state: "shipped", tasks: [{ task_id: "t3" }] as never });
  const running = goal("g3", { state: "running", tasks: [{ task_id: "t2" }] as never });
  const found = awayOf(input({ tasks, goals: [shipped, old, running] }));
  assert.deepEqual(found.lines.map((line) => line.text), ["Dinesh finished a task.", "A goal was pushed."]);
  assert.equal(found.lines[1]!.href, "#/goals/g1");
  assert.equal(awayOf(input({ tasks, goals: [shipped, goal("g4", { state: "shipped", tasks: [{ task_id: "t2" }] as never })] })).lines[1]!.text, "2 goals were pushed.");
});

test("past five lines the rest is counted and the text says so", () => {
  const people = ["dinesh", "jared", "gilfoyle", "erlich", "richard", "monica", "gavin"];
  const found = awayOf(input({ tasks: people.map((persona, index) => done(`t${index}`, persona)) }));
  assert.equal(found.lines.length, AWAY_LINES);
  assert.equal(found.more, 2);
  assert.ok(found.text.endsWith("and 2 more."));
});

test("lines are ranked by need first, then by how much happened, then by name", () => {
  const found = awayOf(input({ tasks: [done("a", "jared"), done("b", "dinesh"), done("c", "dinesh"), done("d", "gilfoyle")], asks: [ask("q", "gilfoyle")] }));
  assert.deepEqual(found.lines.map((line) => line.name), ["Gilfoyle", "Dinesh", "Jared"]);
});

test("the model keeps counts and names only, never a title, brief, topic or question", () => {
  const found = awayOf(input({ tasks: [task("t1", { title: "Rotate the SECRET key", state: "done", persona_id: "dinesh", state_since: during })], rooms: [room("r1", { topic: "SECRET topic", opened_at: during })], goals: [goal("g1", { brief: "SECRET brief", state: "shipped", tasks: [{ task_id: "t1" }] as never })] }));
  assert.ok(!JSON.stringify(found).includes("SECRET"));
});

test("a name with hidden marks is shown as its code points", () => {
  const found = awayOf(input({ tasks: [done("t1", "x")], nameOf: () => "Evil‮yam" }));
  assert.equal(found.lines[0]!.name, "Evil<U+202E>yam");
});

test("the lead says how long the owner was away", () => {
  assert.equal(awayOf(input()).lead, "You were away for 6 h 30 min.");
});

test("a bad time on a task, ask or room is never a change", () => {
  const found = awayOf(input({ tasks: [done("t1", "dinesh", "later")], asks: [ask("a1", "jared", "")], rooms: [room("r1", { opened_at: "x", ended_at: null })] }));
  assert.deepEqual(found.lines, []);
});
