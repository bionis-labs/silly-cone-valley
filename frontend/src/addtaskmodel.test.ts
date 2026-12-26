import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, GoalAmendment } from "./api.ts";
import { addTaskInput, addTaskProblem, afterChoices, canAddTask, keyOf, roleFor, type AddTaskDraft } from "./addtaskmodel.ts";
import { noAutoApproval } from "./goalmodel.ts";

const item = (key: string) => ({
  key, title: `Task ${key}`, objective: "", criteria: [], constraints: [], scope: [], size: "S", role: "builder", kind: "code" as const, depends_on: [], depends_on_keys: [], task_id: `t-${key}`,
});

const goal = (extra: Partial<Goal> = {}): Goal => ({
  id: "g1", project_id: "p", brief: "Ship the docs", state: "running", branch: "", problem: "", note: "", answer: "", answered: false,
  plan: { rationale: "", items: [item("nav"), item("api")] }, tasks: [], total: 2, merged: 0, cancelled: 0, landings: [], published: false, folder_roots: [], plan_wait: "", auto_approval: noAutoApproval, ...extra,
});

const waiting: GoalAmendment = { reason: "More pages", brief: "", added: [], dropped: [] };

const draft = (extra: Partial<AddTaskDraft> = {}): AddTaskDraft => ({ title: "Add a footer", objective: "Put the footer on every page", kind: "code", after: "", ...extra });

const planKey = /^[a-z0-9][a-z0-9-]{0,31}$/;

test("a key is the title in lowercase words joined by hyphens", () => {
  assert.equal(keyOf("Fix the Login Bug!", []), "fix-the-login-bug");
  assert.equal(keyOf("  Café   au lait ", []), "cafe-au-lait");
});

test("a key that is taken gets -2, then -3", () => {
  assert.equal(keyOf("Fix login", ["fix-login"]), "fix-login-2");
  assert.equal(keyOf("Fix login", ["fix-login", "fix-login-2"]), "fix-login-3");
});

test("a title of only symbols becomes task, then task-2", () => {
  assert.equal(keyOf("!!! ???", []), "task");
  assert.equal(keyOf("!!! ???", ["task"]), "task-2");
});

test("a key is at most 32 characters, never starts or ends with a hyphen, and stays a plan key", () => {
  const long = keyOf("Rewrite the whole onboarding flow so that it reads well on small screens", []);
  assert.ok(long.length <= 32);
  assert.match(long, planKey);
  assert.ok(!long.endsWith("-"));
  const taken = [long];
  const second = keyOf("Rewrite the whole onboarding flow so that it reads well on small screens", taken);
  assert.ok(second.length <= 32);
  assert.match(second, planKey);
  assert.ok(!second.endsWith("-"));
  assert.notEqual(second, long);
  assert.match(keyOf("-- a --", []), planKey);
  assert.equal(keyOf("-- a --", []), "a");
  const edge = keyOf(`${"a".repeat(31)} b`, []);
  assert.equal(edge, "a".repeat(31));
});

test("the role is the first one for the kind that someone on the floor holds, else the first one for the kind", () => {
  assert.equal(roleFor("code", ["pm", "builder"]), "builder");
  assert.equal(roleFor("document", ["qa", "pm"]), "pm");
  assert.equal(roleFor("research", ["builder"]), "researcher");
  assert.equal(roleFor("code", []), "builder");
});

test("the amendment adds one medium task whose only criterion is its objective", () => {
  assert.deepEqual(addTaskInput(goal(), draft({ after: "nav" }), ["pm", "builder"]), {
    reason: "Task added",
    add: [{ key: "add-a-footer", title: "Add a footer", objective: "Put the footer on every page", criteria: ["Put the footer on every page"], kind: "code", role: "builder", size: "M", review: "full", review_reason: "Added by the owner.", depends_on: ["nav"] }],
  });
});

test("the engine asks every added task for a review level and a reason, so it gets the full review", () => {
  const added = addTaskInput(goal(), draft(), ["builder"]).add![0]!;
  assert.deepEqual([added.review, added.review_reason], ["full", "Added by the owner."]);
});

test("a task that waits for nothing has no depends_on", () => {
  const input = addTaskInput(goal(), draft(), ["builder"]);
  assert.equal("depends_on" in input.add![0]!, false);
});

test("the title and objective are trimmed and clipped to the plan limits", () => {
  const input = addTaskInput(goal(), draft({ title: `  ${"t".repeat(200)}  `, objective: ` ${"o".repeat(60000)} ` }), ["builder"]);
  const added = input.add![0]!;
  assert.equal(added.title.length, 120);
  assert.equal(added.objective.length, 50000);
  assert.equal(added.criteria[0]!.length, 2000);
});

test("the key avoids the keys of the plan and of the goal's tasks", () => {
  const taken = goal({ tasks: [{ task_id: "t-add-a-footer", key: "add-a-footer", title: "x", state: "done", persona_id: "", kind: "code", attempts: 1, attention: "" }] });
  assert.equal(addTaskInput(taken, draft(), ["builder"]).add![0]!.key, "add-a-footer-2");
  const inPlan = goal({ plan: { rationale: "", items: [item("add-a-footer")] } });
  assert.equal(addTaskInput(inPlan, draft(), ["builder"]).add![0]!.key, "add-a-footer-2");
});

test("a problem names what is missing, and is empty when the form is fine", () => {
  assert.equal(addTaskProblem(goal(), draft({ title: "   " })), "Write the task's title.");
  assert.equal(addTaskProblem(goal(), draft({ objective: "" })), "Write what to do.");
  assert.equal(addTaskProblem(goal(), draft({ after: "gone" })), "Pick a task that is in the plan.");
  assert.equal(addTaskProblem(goal(), draft({ after: "nav" })), "");
  assert.equal(addTaskProblem(goal(), draft()), "");
});

test("a dropped task is not offered after, and picking it is a problem", () => {
  const dropped = goal({ tasks: [{ task_id: "t-nav", key: "nav", title: "Task nav", state: "cancelled", persona_id: "", kind: "code", attempts: 0, attention: "" }] });
  assert.deepEqual(afterChoices(dropped).map((choice) => choice.key), ["api"]);
  assert.deepEqual(afterChoices(goal()).map((choice) => choice.key), ["nav", "api"]);
  assert.equal(addTaskProblem(dropped, draft({ after: "nav" })), "Pick a task that is in the plan.");
  assert.equal(addTaskProblem(dropped, draft({ after: "api" })), "");
});

test("a task can be added to a running or ready goal, also while a change waits", () => {
  assert.equal(canAddTask(goal()), true);
  assert.equal(canAddTask(goal({ state: "ready_to_ship" })), true);
  assert.equal(canAddTask(goal({ amendment: waiting })), true);
  assert.equal(canAddTask(goal({ state: "proposed" })), false);
  assert.equal(canAddTask(goal({ state: "shipped" })), false);
});
