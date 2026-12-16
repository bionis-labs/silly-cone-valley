import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, GoalDetail, GoalTaskDetail } from "../api.ts";
import { Store } from "../store.ts";
import { goal as blankGoal } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountGoal } from "./goal.ts";

const page = installPage();

const row = (key: string, extra: Partial<GoalTaskDetail> = {}): GoalTaskDetail => ({
  task_id: `task-${key}`, key, title: `Task ${key}`, state: "done", persona_id: "", kind: "code", attempts: 1, attention: "", deps: [], size: "S", role: "builder",
  waiting: "", waiting_needs_you: false, merge: "", stalled: "", review: null, ...extra,
});
const research = (key: string, extra: Partial<GoalTaskDetail> = {}): GoalTaskDetail => row(key, { kind: "research", role: "researcher", record: `research/2026-11-28-${key}`, ...extra });

function detailOf(goal: Partial<Goal>, tasks: GoalTaskDetail[], ship: GoalDetail["ship"] = null): GoalDetail {
  const done = tasks.filter((t) => t.state === "done").length;
  return {
    goal: blankGoal("g1", {
      project_id: "p", brief: "Brief", branch: "scv/goal-g1", total: tasks.length, merged: done, cancelled: tasks.filter((t) => t.state === "cancelled").length,
      tasks: tasks.map(({ task_id, key, title, state, persona_id, kind, attempts, attention, record }) => ({ task_id, key, title, state, persona_id, kind, attempts, attention, record })), ...goal,
    }),
    tasks,
    ship,
  };
}

async function open(detail: GoalDetail) {
  page.reset({ "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }) });
  const host = new TestElement("section", page.fake);
  const stop = mountGoal(host as unknown as HTMLElement, new Store(), "g1");
  await page.settle();
  return { host, stop };
}

const chips = (host: TestElement) => host.find("span").filter((node) => node.className === "chip").map((node) => node.textContent);
const card = (tasks: { id: string; title: string }[]): GoalDetail["ship"] => ({ tasks: tasks.map((t) => ({ task_id: t.id, title: t.title, commit: "a".repeat(40), own: [] })), roots: [], folder_roots: [], checks: [], diff_problem: "", diff: null });

test("code done and research cancelled, ready to push: the push card says every task is merged and has no research line", async () => {
  const tasks = [row("a"), research("b", { state: "cancelled", record: undefined })];
  const { host, stop } = await open(detailOf({ state: "ready_to_ship" }, tasks, card([{ id: "task-a", title: "Task a" }])));

  const ship = host.find("section").find((node) => node.getAttribute("aria-label") === "Approve the push")!;
  assert.ok(ship.textContent.includes("Every task is merged into scv/goal-g1. Approving pushes"));
  assert.ok(!/research|Records|published/i.test(ship.textContent), ship.textContent);
  assert.ok(chips(host).includes("1 of 2 merged, 1 cancelled"));
  assert.ok(!chips(host).some((text) => /published/.test(text)));
  stop();
});

test("research done and code cancelled, published: nothing on the page says merged and no branch is named", async () => {
  const tasks = [research("a"), row("b", { state: "cancelled" })];
  const { host, stop } = await open(detailOf({ state: "shipped", published: true }, tasks, card([{ id: "task-a", title: "Task a" }])));

  assert.ok(chips(host).includes("1 of 2 published, 1 cancelled"));
  assert.ok(!/merg|pushed to|pull request/i.test(host.textContent.replace("Nothing was pushed.", "")), host.textContent);
  assert.ok(!host.textContent.includes("scv/goal-g1"));
  assert.equal(host.find("progress")[0].getAttribute("aria-label"), "Tasks published");
  stop();
});

test("research still running and code cancelled: the running note is the research one and names no branch", async () => {
  const tasks = [research("a", { state: "active", record: undefined }), row("b", { state: "cancelled" })];
  const { host, stop } = await open(detailOf({ state: "running" }, tasks));

  assert.ok(host.textContent.includes("Each research task is published to Records when it is done. Nothing is pushed."));
  assert.ok(!/merge into|scv\/goal-g1/.test(host.textContent));
  stop();
});

test("a running goal whose every task was cancelled has no running note at all", async () => {
  const tasks = [research("a", { state: "cancelled", record: undefined }), row("b", { state: "cancelled" })];
  const { host, stop } = await open(detailOf({ state: "running" }, tasks));

  assert.ok(!host.textContent.includes("Each research task"));
  assert.ok(!host.textContent.includes("They merge into"));
  assert.ok(!host.textContent.includes("Nothing reaches your repository"));
  stop();
});
