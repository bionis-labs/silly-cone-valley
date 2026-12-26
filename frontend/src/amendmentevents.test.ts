import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal } from "./api.ts";
import { countdownText, holdTransitions } from "./holdmodel.ts";
import { decodeEvent } from "./events.ts";
import { applyGoalEvent, goalsNeedingYou, needOf, noAutoApproval } from "./goalmodel.ts";
import { goal as blank } from "./testing/floorkit.ts";

const until = "2026-12-20T15:00:30Z";

const planItem = (key: string) => ({
  key, title: `Task ${key}`, objective: "o", criteria: ["c"], constraints: [], scope: [], size: "S", role: "builder", kind: "code" as const, depends_on: [], depends_on_keys: [], task_id: `t-${key}`,
});

const running = (extra: Partial<Goal> = {}): Goal => blank("g1", { state: "running", brief: "Ship the docs", plan: { rationale: "", items: [planItem("api"), planItem("guide")] }, ...extra });

const event = (type: string, data: object) => {
  const decoded = decodeEvent({ seq: 1, type, v: 1, at: "2026-12-20T15:00:00Z", data });
  assert.ok(decoded, type);
  return decoded;
};

const proposed = event("goal.amendment_proposed", {
  goal_id: "g1",
  amendment: {
    reason: "More pages", brief: "Ship the docs and a guide",
    add: [{ key: "faq", contract: { title: "Write the FAQ", objective: "o", criteria: ["c"], constraints: [], scope: [] }, kind: "document", role: "writer", size: "S", depends_on: ["api"] }],
    drop: ["guide"],
  },
});

test("a proposed change shows its added and dropped tasks on the goal, with the dropped titles read from the plan", () => {
  const { goals, refresh } = applyGoalEvent([running({ auto_approval: { ...noAutoApproval, held_until: until } })], proposed);

  assert.equal(refresh, false);
  const amendment = goals[0]!.amendment!;
  assert.equal(amendment.reason, "More pages");
  assert.equal(amendment.brief, "Ship the docs and a guide");
  assert.deepEqual(amendment.added.map((item) => [item.key, item.title, item.kind, item.depends_on_keys]), [["faq", "Write the FAQ", "document", ["api"]]]);
  assert.deepEqual(amendment.dropped, [{ key: "guide", title: "Task guide", task_id: "t-guide" }]);
  assert.equal(goals[0]!.auto_approval.held_until, null);
});

test("the hold of a change comes from its own event and stopping it keeps the change waiting", () => {
  const withChange = applyGoalEvent([running()], proposed).goals;
  const held = applyGoalEvent(withChange, event("goal.auto_approval_held", { goal_id: "g1", until })).goals;
  assert.equal(held[0]!.auto_approval.held_until, until);
  assert.equal(needOf(held[0]!, []), null);

  const stopped = applyGoalEvent(held, event("goal.auto_approval_stopped", { goal_id: "g1" })).goals;
  assert.ok(stopped[0]!.amendment);
  assert.deepEqual(needOf(stopped[0]!, []), { kind: "amendment", text: "Read the change to the plan and approve it." });
  assert.deepEqual(goalsNeedingYou(stopped, []).map(({ need }) => need.kind), ["amendment"]);
});

test("a rejected change leaves the goal as it was", () => {
  const withChange = applyGoalEvent([running()], proposed).goals;
  const { goals } = applyGoalEvent(withChange, event("goal.amendment_rejected", { goal_id: "g1", note: "Not now" }));

  assert.equal(goals[0]!.amendment, null);
  assert.equal(needOf(goals[0]!, []), null);
});

const sameChange = { reason: "More pages", brief: "", add: [{ key: "faq", contract: { title: "Write the FAQ", objective: "o", criteria: ["c"], constraints: [], scope: [] }, kind: "document", role: "writer", size: "S", depends_on: ["api"] }], drop: ["guide"] };

test("the owner's own change keeps the host's waiting", () => {
  const withChange = applyGoalEvent([running()], proposed).goals;
  const { goals, refresh } = applyGoalEvent(withChange, event("goal.amended", { goal_id: "g1", amendment: { reason: "Task added", brief: "", add: [], drop: [] }, task_ids: [], approved_by: "owner", note: "" }));

  assert.equal(goals[0]!.amendment?.reason, "More pages");
  assert.equal(refresh, true);
});

test("an applied change clears the waiting change and asks for the goal to be read again", () => {
  const withChange = applyGoalEvent([running()], proposed).goals;
  const { goals, refresh } = applyGoalEvent(withChange, event("goal.amended", {
    goal_id: "g1", amendment: sameChange, task_ids: [], approved_by: "owner", note: "",
  }));

  assert.equal(goals[0]!.amendment, null);
  assert.equal(refresh, true);
});

test("a ready goal with a waiting change needs the change decided before the push", () => {
  const ready = applyGoalEvent([running({ state: "ready_to_ship" })], proposed).goals[0]!;

  assert.equal(needOf(ready, [])?.kind, "amendment");
});

test("the hold of a change counts down to applying it and the owner is told when it starts and ends", () => {
  assert.equal(countdownText(25, "apply"), "Applies in 0:25");
  assert.equal(countdownText(0, "apply"), "Applying now");
  const waiting = applyGoalEvent([running()], proposed).goals;
  const held = applyGoalEvent(waiting, event("goal.auto_approval_held", { goal_id: "g1", until })).goals;
  const applied = applyGoalEvent(held, event("goal.amended", { goal_id: "g1", amendment: sameChange, task_ids: [], approved_by: "engine", note: "" })).goals;
  const stopped = applyGoalEvent(held, event("goal.auto_approval_stopped", { goal_id: "g1" })).goals;

  assert.deepEqual(holdTransitions(waiting, held), ["A change to “Ship the docs” qualified for auto-approval. It applies when its hold ends unless you stop it."]);
  assert.deepEqual(holdTransitions(held, applied), ["The change to “Ship the docs” was applied."]);
  assert.deepEqual(holdTransitions(held, stopped), ["Auto-approval stopped for the change to “Ship the docs”. It waits for you."]);
});
