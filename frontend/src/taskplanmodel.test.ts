import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, Task } from "./api.ts";
import { placeLine, planPlaceOf } from "./taskplanmodel.ts";

const task = (id: string, deps: string[] = [], extra: Partial<Task> = {}) => ({ id, title: `Task ${id}`, deps, goal_id: "g1", ...extra }) as unknown as Task;
const goal = { id: "g1", plan: { rationale: "", items: [{ key: "a", task_id: "a" }, { key: "b", task_id: "b" }, { key: "c", task_id: "c" }] } } as unknown as Goal;

test("a task in a plan says which step it is and what it waits for and what waits for it", () => {
  const tasks = [task("a"), task("b", ["a"]), task("c", ["a", "b"])];
  assert.deepEqual(planPlaceOf(tasks[1]!, goal, tasks), { step: 2, of: 3, waitsFor: [{ id: "a", title: "Task a" }], neededBy: [{ id: "c", title: "Task c" }] });
  assert.equal(placeLine(planPlaceOf(tasks[1]!, goal, tasks)!), "Step 2 of 3 in the goal's plan.");
  assert.deepEqual(planPlaceOf(tasks[0]!, goal, tasks)?.neededBy.map((link) => link.id), ["b", "c"]);
});

test("a dependency that is not on the board is left out, and a task with no plan and no links has no place", () => {
  const lonely = task("x", ["gone"], { goal_id: "" });
  assert.equal(planPlaceOf(lonely, undefined, [lonely]), null);
  const standalone = [task("p", [], { goal_id: "" }), task("q", ["p"], { goal_id: "" })];
  assert.deepEqual(planPlaceOf(standalone[1]!, undefined, standalone), { step: 0, of: 0, waitsFor: [{ id: "p", title: "Task p" }], neededBy: [] });
  assert.equal(placeLine(planPlaceOf(standalone[1]!, undefined, standalone)!), "");
});
