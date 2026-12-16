import assert from "node:assert/strict";
import { test } from "node:test";

import type { GoalDetail, Persona } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, goal as blankGoal, task } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountGoal } from "./goal.ts";

const page = installPage();

const host: Persona = { id: "erlich", name: "Erlich", role: "host" };

const item = (key: string, review?: { level: string; by: string; reason: string }) => ({ key, title: `Task ${key}`, objective: "Do it.", criteria: ["It works."], constraints: [], scope: [], size: "S", role: "builder", kind: "code" as const, depends_on: [], depends_on_keys: [], task_id: "", ...(review === undefined ? {} : { review }) });

async function open() {
  const detail: GoalDetail = {
    goal: blankGoal("g1", { project_id: "p", brief: "Build the limiter", state: "proposed", plan: { rationale: "Because.", items: [item("a", { level: "light", by: "host", reason: "A small endpoint." }), item("b"), item("c", { level: "none", by: "host", reason: "A typo fix." })] } }),
    tasks: [],
    ship: null,
  };
  page.reset({ "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }) });
  const store = new Store();
  store.setPersonas([host]);
  const root = new TestElement("section", page.fake);
  const stop = mountGoal(root as unknown as HTMLElement, store, "g1");
  await page.settle();
  return { root, stop };
}

test("the plan card explains the three review levels once, above the items", async () => {
  const { root, stop } = await open();
  const legend = root.byId("plan-review-legend");
  assert.ok(legend);
  assert.ok(legend.textContent.includes("None: No reviewer reads this task."));
  assert.ok(legend.textContent.includes("Full: A reviewer reads the change against every category"));
  assert.equal(root.textContent.split("asks for changes only for a blocker or a major problem").length - 1, 1);
  stop();
});

test("each item keeps its own line with who chose the level and why, and its select points at the legend", async () => {
  const { root, stop } = await open();
  const lines = root.find("p").map((node) => node.textContent);
  assert.ok(lines.includes("Light review, chosen by the host. A small endpoint."));
  assert.ok(lines.includes("No review, chosen by the host. A typo fix."));
  const select = root.byId("plan-review-0");
  assert.ok(select);
  assert.ok(select.getAttribute("aria-describedby")!.split(" ").includes("plan-review-legend"));
  stop();
});

test("changing a level says so on the item and nowhere else", async () => {
  const { root, stop } = await open();
  const select = root.byId("plan-review-1") as TestElement & { value: string };
  assert.equal(root.byId("plan-review-1-meaning")!.hidden, true);
  select.value = "none";
  select.fire("change");
  const meaning = root.byId("plan-review-1-meaning")!;
  assert.equal(meaning.hidden, false);
  assert.ok(meaning.textContent.includes("You changed this from the host's choice."));
  stop();
});

test("a task row on the goal page says No review, Light review and each consult, and stays quiet for the default", async () => {
  const row = (id: string) => ({ task_id: id, key: id, title: `Task ${id}`, state: "active" as const, persona_id: "", kind: "code" as const, attempts: 1, attention: "" as const, deps: [], size: "S", role: "builder", waiting: "", waiting_needs_you: false, merge: "", stalled: "", review: null });
  const detail: GoalDetail = { goal: blankGoal("g1", { project_id: "p", brief: "Build it", state: "running", total: 3 }), tasks: [row("t1"), row("t2"), row("t3")], ship: null };
  page.reset({ "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }) });
  const store = new Store();
  store.setPersonas([host]);
  store.board = boardOf([
    task("t1", { goal_id: "g1", state: "active", review: { level: "none", by: "host", reason: "" } }),
    task("t2", { goal_id: "g1", state: "active", review: { level: "full", by: "host", reason: "", consults: [{ role: "ux", ask: "Is it clear?" }] } }),
    task("t3", { goal_id: "g1", state: "active", review: { level: "full", by: "host", reason: "" } }),
  ]);
  const root = new TestElement("section", page.fake);
  const stop = mountGoal(root as unknown as HTMLElement, store, "g1");
  await page.settle();
  const rowText = (id: string) => root.find("li").find((node) => node.textContent.startsWith(`Task ${id}`))!.textContent;
  assert.ok(rowText("t1").includes("No review"));
  assert.ok(rowText("t2").includes("UX consult"));
  assert.ok(!rowText("t2").includes("review"));
  assert.ok(!/review|consult/i.test(rowText("t3")));
  stop();
});
