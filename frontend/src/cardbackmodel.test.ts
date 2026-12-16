import assert from "node:assert/strict";
import { test } from "node:test";

import type { AlwaysBlueBoard, Room, Task } from "./api.ts";
import { backOf, BACK_NOTE, NOT_LOADED, standingOf } from "./cardbackmodel.ts";

const task = (over: Partial<Task>): Task => ({ id: "t", persona_id: "dinesh", state: "active", attempts: 1, ...over }) as Task;
const room = (over: Partial<Room>): Room => ({ id: "r", parties: [], moderator: { id: "jared", name: "Jared", role: "host" }, ...over }) as Room;
const party = (id: string) => ({ id, name: id, role: "builder" });
const board = (ranking: { persona: string; best: number; games: number }[]): AlwaysBlueBoard => ({ version: 1, office: { games: 1, blue: 0, yellow: 0, longest: null }, ranking: ranking.map((row) => ({ ...row, blue: 0, yellow: 0 })) });
const valueOf = (back: ReturnType<typeof backOf>, label: string) => back.facts.find((fact) => fact.label === label)?.value;

test("a busy person is counted by their own tasks, bounces and rooms only", () => {
  const tasks = [
    task({ id: "a", state: "done" }),
    task({ id: "b", state: "verified", attempts: 3 }),
    task({ id: "c", state: "changes_requested" }),
    task({ id: "d", state: "active", attempts: 2 }),
    task({ id: "e", state: "active" }),
    task({ id: "f", state: "done", persona_id: "gilfoyle", attempts: 4 }),
  ];
  const rooms = [room({ parties: [party("dinesh"), party("gilfoyle")] }), room({ parties: [party("richard")], moderator: { id: "dinesh", name: "Dinesh", role: "host" } }), room({ parties: [party("richard")] })];
  const back = backOf("dinesh", tasks, rooms, null);
  assert.equal(valueOf(back, "Tasks finished"), "2");
  assert.equal(valueOf(back, "Sent back for changes"), "3");
  assert.equal(valueOf(back, "War rooms sat in"), "2");
  assert.equal(valueOf(back, "Always Blue"), undefined);
  assert.equal(back.note, BACK_NOTE);
});

test("a person with nothing has zeros, no Always Blue line and no time on the floor", () => {
  const back = backOf("newcomer", [task({})], [room({})], null);
  assert.deepEqual(back.facts.map((fact) => [fact.label, fact.value]), [["Tasks finished", "0"], ["Sent back for changes", "0"], ["War rooms sat in", "0"]]);
});

test("someone sent home still has the history the page holds, read by id alone", () => {
  const back = backOf("erlich", [task({ persona_id: "erlich", state: "done" })], [room({ parties: [party("erlich")] })], null);
  assert.equal(valueOf(back, "Tasks finished"), "1");
  assert.equal(valueOf(back, "War rooms sat in"), "1");
});

test("a person hired yesterday with one task in flight finished nothing and bounced nothing", () => {
  const back = backOf("fresh", [task({ persona_id: "fresh", state: "active", attempts: 1 })], [], null);
  assert.equal(valueOf(back, "Tasks finished"), "0");
  assert.equal(valueOf(back, "Sent back for changes"), "0");
});

test("data the page has not loaded says so instead of reading zero", () => {
  const back = backOf("dinesh", null, null, null);
  assert.deepEqual(back.facts.map((fact) => fact.value), [NOT_LOADED, NOT_LOADED, NOT_LOADED]);
});

test("Always Blue shows only the person's own standing, with singular and plural words", () => {
  const ranking = board([{ persona: "jared", best: 9, games: 4 }, { persona: "dinesh", best: 1, games: 1 }]);
  assert.equal(valueOf(backOf("dinesh", [], [], standingOf(ranking, "dinesh")), "Always Blue"), "1 blue throw in their best game, 1 game");
  assert.equal(valueOf(backOf("jared", [], [], standingOf(ranking, "jared")), "Always Blue"), "9 blue throws in their best game, 4 games");
  assert.equal(standingOf(ranking, "richard"), null);
  assert.equal(standingOf(null, "dinesh"), null);
});

test("nothing on the back names a task, a goal, a command or a person other than the owner of the card", () => {
  const back = backOf("dinesh", [task({ title: "Rotate the keys", objective: "secret" })], [room({ topic: "who deploys" })], null);
  assert.doesNotMatch(JSON.stringify(back), /Rotate|secret|deploys|jared/i);
});
