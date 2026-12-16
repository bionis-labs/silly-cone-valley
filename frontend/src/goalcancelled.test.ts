import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, Task } from "./api.ts";
import { hasRepositoryWork, hasResearch, mergeVerb, progressMeterLabel, progressOf, progressText, readyText, shipIntro } from "./goalmodel.ts";

const goal = (tasks: string[]): Goal => ({
  id: "g1", project_id: "p", brief: "Brief", state: "running", branch: "scv/goal-g1", problem: "", note: "", answer: "", answered: false, plan: { rationale: "", items: [] },
  tasks: tasks.map((id) => ({ task_id: id, key: id, title: id, state: "ready", persona_id: "", kind: "code", attempts: 0, attention: "" })), total: tasks.length, merged: 0, cancelled: 0,
  pull_request: "", compare: "", published: false, plan_wait: "",
});
const task = (id: string, kind: Task["kind"], state: Task["state"]): Task => ({
  id, project_id: "p", title: id, objective: "o", criteria: [], constraints: [], scope: [], state, persona_id: "", run_id: "", attempts: 0, branch: "", blocker: "", frozen: "", base: "",
  commit: "", checklist: [], pull_request: "", compare: "", attention: "", goal_id: "g1", deps: [], role: kind === "research" ? "researcher" : "builder", kind, size: "S", stalled: "", merge: "", waiting: "",
  waiting_needs_you: false,
});

test("code that is done and research that was cancelled read as a goal of code: merged, no research in Records, no research line on the push card", () => {
  const tasks = [task("a", "code", "done"), task("b", "research", "cancelled")];
  const progress = progressOf(goal(["a", "b"]), tasks);

  assert.equal(progressText(progress), "1 of 2 merged, 1 cancelled");
  assert.equal(progressMeterLabel(progress), "Tasks merged");
  assert.equal(readyText(tasks), "Every task is merged. The goal is ready to push.");
  assert.equal(shipIntro(tasks), "Every task is merged into");
  assert.equal(mergeVerb(tasks), "They merge into");
  assert.equal(hasResearch(tasks), false);
  assert.equal(hasRepositoryWork(tasks), true);
});

test("research that is done and code that was cancelled read as a goal of research: published, and no merging into a branch", () => {
  const tasks = [task("a", "research", "done"), task("b", "code", "cancelled")];
  const progress = progressOf(goal(["a", "b"]), tasks);

  assert.equal(progressText(progress), "1 of 2 published, 1 cancelled");
  assert.equal(progressMeterLabel(progress), "Tasks published");
  assert.equal(hasResearch(tasks), true);
  assert.equal(hasRepositoryWork(tasks), false);
  assert.ok(!/merg/i.test(progressText(progress)));
});

test("a goal whose every task was cancelled has neither research nor repository work, and its progress is plain", () => {
  const tasks = [task("a", "research", "cancelled"), task("b", "code", "cancelled")];
  const progress = progressOf(goal(["a", "b"]), tasks);

  assert.equal(hasResearch(tasks), false);
  assert.equal(hasRepositoryWork(tasks), false);
  assert.equal(progressText(progress), "0 of 2 merged, 2 cancelled");
  assert.equal(progressMeterLabel(progress), "Tasks merged");
});

test("a cancelled research task does not turn a goal of code into a mixed one while another is still going", () => {
  const tasks = [task("a", "code", "active"), task("b", "research", "cancelled"), task("c", "research", "active")];

  assert.equal(progressText(progressOf(goal(["a", "b", "c"]), tasks)), "0 of 3 done, 1 cancelled");
  assert.equal(hasResearch([task("b", "research", "cancelled")]), false);
  assert.equal(hasResearch([task("c", "research", "active")]), true);
});

test("a goal read from the snapshot alone leaves its cancelled research out of the kinds too", () => {
  const read = { ...goal(["a", "b"]), merged: 1, total: 2, cancelled: 1 };
  read.tasks[0] = { ...read.tasks[0], state: "done", kind: "code" };
  read.tasks[1] = { ...read.tasks[1], state: "cancelled", kind: "research" };

  assert.equal(progressText(progressOf(read, [])), "1 of 2 merged, 1 cancelled");
});
