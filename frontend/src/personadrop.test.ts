import assert from "node:assert/strict";
import { test } from "node:test";
import type { Persona, Task } from "./api.ts";
import { dropVerdict } from "./personadrop.ts";

const task = (over: Partial<Task>): Task => ({ id: "t1", title: "Fix it", state: "ready", role: "", ...over }) as Task;
const person = (over: Partial<Persona>): Persona => ({ id: "p1", name: "Dinesh", role: "builder", ...over }) as Persona;

test("a free builder may start a ready task", () => {
  assert.deepEqual(dropVerdict(task({}), person({}), false), { ok: true });
});

test("a task that cannot start refuses the drop", () => {
  const verdict = dropVerdict(task({ state: "active" }), person({}), false);
  assert.equal(verdict.ok, false);
});

test("another role is refused with the role named", () => {
  const verdict = dropVerdict(task({}), person({ role: "devops" }), false);
  assert.deepEqual(verdict, { ok: false, reason: "Dinesh is a devops. This task needs a builder." });
});

test("a busy persona is refused", () => {
  assert.deepEqual(dropVerdict(task({}), person({}), true), { ok: false, reason: "Dinesh is busy." });
});

test("a task of another role accepts that role", () => {
  assert.deepEqual(dropVerdict(task({ role: "qa" }), person({ role: "qa" }), false), { ok: true });
});
