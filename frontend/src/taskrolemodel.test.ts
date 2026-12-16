import assert from "node:assert/strict";
import { test } from "node:test";
import { canMoveRole, roleChoices, roleNote, roleOf, roleToSend } from "./taskrolemodel.ts";

test("the roles offered are the ones the task's kind allows, from the engine's table", () => {
  assert.deepEqual(roleChoices({ kind: "code" }), ["builder", "qa", "devops", "ux"]);
  assert.ok(roleChoices({ kind: "research" }).includes("researcher"));
  assert.ok(!roleChoices({ kind: "code" }).includes("researcher"));
  assert.equal(roleNote({ kind: "code" }), "A code task can be done by builder, qa, devops, ux.");
});

test("a task with no role is a builder's, and choosing it again sends nothing", () => {
  assert.equal(roleOf({ role: "" }), "builder");
  assert.deepEqual(roleToSend({ role: "" }, "builder"), {});
  assert.deepEqual(roleToSend({ role: "qa" }, "qa"), {});
  assert.deepEqual(roleToSend({ role: "qa" }, "ux"), { role: "ux" });
});

test("only a task that never started can change role", () => {
  assert.equal(canMoveRole({ attempts: 0, persona_id: "", run_id: "" }), true);
  assert.equal(canMoveRole({ attempts: 1, persona_id: "", run_id: "" }), false);
  assert.equal(canMoveRole({ attempts: 0, persona_id: "erlich", run_id: "" }), false);
});
