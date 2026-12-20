import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, GoalAmendment, GoalDetail, GoalTaskDetail } from "../api.ts";
import { noAutoApproval } from "../goalmodel.ts";
import { Store } from "../store.ts";
import { goal as blankGoal } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountGoal } from "./goal.ts";
import { createMobileGoal } from "./mobilegoal.ts";

const page = installPage();

const item = (key: string) => ({
  key, title: `Task ${key}`, objective: "o", criteria: ["c"], constraints: [], scope: [], size: "S", role: "builder", kind: "code" as const, depends_on: [], depends_on_keys: [], task_id: `task-${key}`,
});

const row = (key: string, state: GoalTaskDetail["state"]): GoalTaskDetail => ({
  task_id: `task-${key}`, key, title: `Task ${key}`, state, persona_id: "", kind: "code", attempts: 0, attention: "", deps: [], size: "S", role: "builder",
  waiting: "", waiting_needs_you: false, merge: "", stalled: "", review: null,
});

const pending: GoalAmendment = { reason: "More pages", brief: "", added: [{ ...item("faq"), title: "Write the FAQ" }], dropped: [{ key: "guide", title: "Task guide", task_id: "task-guide" }] };

function detailOf(goal: Partial<Goal> = {}): GoalDetail {
  const tasks = [row("api", "active"), row("guide", "ready")];
  return {
    goal: blankGoal("g1", {
      project_id: "p", brief: "Ship the docs", state: "running", plan: { rationale: "", items: [item("api"), item("guide")] }, total: 2,
      tasks: tasks.map(({ task_id, key, title, state, persona_id, kind, attempts, attention }) => ({ task_id, key, title, state, persona_id, kind, attempts, attention })), ...goal,
    }),
    tasks,
    ship: null,
  };
}

const commands = () => page.commands().map((call) => JSON.parse(String(call.body)) as { type: string; payload: Record<string, unknown> });

async function openDesktop(detail: GoalDetail) {
  page.reset({
    "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }),
  });
  const host = new TestElement("section", page.fake);
  const stop = mountGoal(host as unknown as HTMLElement, new Store(), "g1");
  await page.settle();
  return { host, stop };
}

const button = (host: TestElement, label: string) => host.find("button").find((node) => node.textContent === label);

test("a running goal offers to drop only the task that has not started", async () => {
  const { host, stop } = await openDesktop(detailOf());

  const drops = host.find("button").filter((node) => node.textContent === "Drop task");
  assert.deepEqual(drops.map((node) => node.getAttribute("aria-label")), ["Drop task: Task guide"]);
  drops[0]!.click();
  await page.settle();
  assert.deepEqual(commands(), [{ type: "goal.amend", payload: { goal_id: "g1", reason: "Dropped “Task guide”", drop: ["guide"] } }]);
  stop();
});

test("a goal with a waiting change shows what it adds and drops, offers Approve change and Reject change, and no other drops", async () => {
  const { host, stop } = await openDesktop(detailOf({ amendment: pending }));

  const panel = host.find("section").find((node) => node.getAttribute("aria-labelledby") === "goal-amendment-title")!;
  assert.ok(panel.textContent.includes("A change to the plan"));
  assert.ok(panel.textContent.includes("Write the FAQ"));
  assert.ok(panel.textContent.includes("Task guide"));
  assert.equal(button(host, "Drop task"), undefined);
  assert.equal(button(host, "Edit brief"), undefined);
  button(host, "Approve change")!.click();
  await page.settle();
  assert.deepEqual(commands(), [{ type: "goal.approve_amendment", payload: { goal_id: "g1" } }]);
  stop();
});

test("rejecting a change sends goal.reject_amendment", async () => {
  const { host, stop } = await openDesktop(detailOf({ amendment: pending }));

  button(host, "Reject change")!.click();
  await page.settle();

  assert.deepEqual(commands(), [{ type: "goal.reject_amendment", payload: { goal_id: "g1", note: "" } }]);
  stop();
});

test("a change on hold counts down to applying it and can be stopped", async () => {
  const until = new Date(Date.now() + 25_000).toISOString();
  const { host, stop } = await openDesktop(detailOf({ amendment: pending, auto_approval: { ...noAutoApproval, checked: true, held_until: until } }));

  const panel = host.find("section").find((node) => node.getAttribute("aria-labelledby") === "goal-amendment-title")!;
  assert.ok(panel.textContent.includes("Change approved automatically"));
  assert.match(panel.textContent, /Applies in 0:2\d/);
  assert.ok(button(host, "Approve now"));
  button(host, "Stop")!.click();
  await page.settle();
  assert.deepEqual(commands(), [{ type: "goal.stop_auto_approval", payload: { goal_id: "g1" } }]);
  stop();
});

test("editing the brief sends the new brief and an unchanged one is refused before it is sent", async () => {
  const { host, stop } = await openDesktop(detailOf());

  button(host, "Edit brief")!.click();
  const field = host.find("textarea").find((node) => node.id === "goal-brief")!;
  assert.equal(field.textContent, "Ship the docs");
  const form = host.find("form").find((node) => node.getAttribute("aria-label") === "Edit the brief")!;
  form.fire("submit");
  await page.settle();
  assert.deepEqual(commands(), []);

  (field as unknown as { value: string }).value = "Ship the docs and a guide";
  field.fire("input");
  form.fire("submit");
  await page.settle();
  assert.deepEqual(commands(), [{ type: "goal.amend", payload: { goal_id: "g1", reason: "Brief edited", brief: "Ship the docs and a guide" } }]);
  stop();
});

test("the phone shows the same change with Approve change and Reject change and drops only unstarted tasks", async () => {
  page.reset({
    "/api/v1/snapshot/goal/": () => ({ status: 200, body: detailOf({ amendment: pending }) }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }),
  });
  const screen = createMobileGoal(new Store(), "g1");
  await page.settle();
  const node = screen.node as unknown as TestElement;

  assert.ok(node.textContent.includes("A change to the plan"));
  assert.ok(node.textContent.includes("Write the FAQ"));
  assert.ok(button(node, "Approve change"));
  assert.ok(button(node, "Reject change"));
  assert.equal(button(node, "Drop task"), undefined);
  screen.stop();

  page.reset({
    "/api/v1/snapshot/goal/": () => ({ status: 200, body: detailOf() }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }),
  });
  const plain = createMobileGoal(new Store(), "g1");
  await page.settle();
  const drops = button(plain.node as unknown as TestElement, "Drop task")!;
  drops.click();
  await page.settle();
  assert.deepEqual(commands(), [{ type: "goal.amend", payload: { goal_id: "g1", reason: "Dropped “Task guide”", drop: ["guide"] } }]);
  plain.stop();
});
