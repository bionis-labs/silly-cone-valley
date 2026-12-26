import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, GoalAmendment, GoalTask } from "./api.ts";
import { amendable, amendmentHeading, amendmentLines, amendmentSummary, briefInput, briefProblem, canDropTask, canEditBrief, dropInput } from "./amendmentmodel.ts";
import { noAutoApproval } from "./goalmodel.ts";

const item = (key: string, title = `Task ${key}`) => ({
  key, title, objective: "", criteria: [], constraints: [], scope: [], size: "S", role: "builder", kind: "code" as const, depends_on: [], depends_on_keys: [], task_id: `t-${key}`,
});

const goal = (extra: Partial<Goal> = {}): Goal => ({
  id: "g1", project_id: "p", brief: "Ship the docs", state: "running", branch: "", problem: "", note: "", answer: "", answered: false,
  plan: { rationale: "", items: [item("api"), item("guide")] }, tasks: [], total: 2, merged: 0, cancelled: 0, landings: [], published: false, folder_roots: [], plan_wait: "", auto_approval: noAutoApproval, ...extra,
});

const task = (key: string, state: GoalTask["state"]): GoalTask => ({ task_id: `t-${key}`, key, title: `Task ${key}`, state, persona_id: "", kind: "code", attempts: 0, attention: "" });

const pending: GoalAmendment = { reason: "More pages", brief: "Ship the docs and a guide\nwith examples", added: [item("faq", "Write the FAQ")], dropped: [{ key: "guide", title: "Task guide", task_id: "t-guide" }] };

test("only a running or ready goal can change", () => {
  assert.equal(amendable(goal()), true);
  assert.equal(amendable(goal({ state: "ready_to_ship" })), true);
  for (const state of ["planning", "proposed", "shipped", "cancelled"] as const) assert.equal(amendable(goal({ state })), false, state);
});

test("a task can be dropped only while it has not started, also while another change waits", () => {
  for (const state of ["draft", "ready", "deferred", "frozen"] as const) assert.equal(canDropTask(goal(), task("api", state)), true, state);
  for (const state of ["active", "verifying", "changes_requested", "verified", "done", "cancelled"] as const) assert.equal(canDropTask(goal(), task("api", state)), false, state);
  assert.equal(canDropTask(goal({ amendment: pending }), task("api", "ready")), true);
  assert.equal(canDropTask(goal({ state: "ready_to_ship" }), task("api", "ready")), false);
  assert.equal(canDropTask(goal(), task("missing", "ready")), false);
});

test("the brief can be edited also while another change waits", () => {
  assert.equal(canEditBrief(goal()), true);
  assert.equal(canEditBrief(goal({ amendment: pending })), true);
  assert.equal(canEditBrief(goal({ state: "proposed" })), false);
});

test("dropping a task and editing the brief build the commands the engine expects", () => {
  assert.deepEqual(dropInput(task("api", "ready")), { reason: "Dropped “Task api”", drop: ["api"] });
  assert.deepEqual(briefInput("  New brief \n"), { reason: "Brief edited", brief: "New brief" });
});

test("an empty or unchanged brief is refused with a sentence that says what to do", () => {
  assert.equal(briefProblem(goal(), "   "), "Write the new brief.");
  assert.equal(briefProblem(goal(), " Ship the docs "), "The brief has not changed.");
  assert.equal(briefProblem(goal(), "Ship the docs and more"), "");
});

test("a waiting change reads as its added tasks, dropped tasks and new brief", () => {
  assert.deepEqual(amendmentLines(pending), [
    { kind: "add", text: "Write the FAQ" },
    { kind: "drop", text: "Task guide" },
    { kind: "brief", text: "Ship the docs and a guide" },
  ]);
  assert.equal(amendmentSummary(pending), "1 task added, 1 task dropped, new brief");
  assert.equal(amendmentSummary({ ...pending, brief: "", added: [item("a"), item("b")], dropped: [] }), "2 tasks added");
});

test("the heading says whether the change is on hold", () => {
  assert.equal(amendmentHeading(true), "Change approved automatically");
  assert.equal(amendmentHeading(false), "A change to the plan");
});
