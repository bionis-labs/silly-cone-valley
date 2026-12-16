import assert from "node:assert/strict";
import { test } from "node:test";

import type { GoalDetail, Persona } from "../api.ts";
import { Store } from "../store.ts";
import { goal as blankGoal } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountGoal } from "./goal.ts";

const page = installPage();

const host: Persona = { id: "erlich", name: "Erlich", role: "host" };
const builder: Persona = { id: "dinesh", name: "Dinesh", role: "builder" };

const item = (key: string, extra: Partial<{ depends_on: string[]; depends_on_keys: string[]; role: string }> = {}) => ({
  key, title: `Task ${key}`, objective: "Do it.", criteria: ["It works."], constraints: [], scope: [], size: "S", role: "builder", kind: "code" as const, depends_on: [], depends_on_keys: [], task_id: "", ...extra,
});

async function open(people: Persona[], items: ReturnType<typeof item>[]) {
  const detail: GoalDetail = { goal: blankGoal("g1", { project_id: "p", brief: "Build it", state: "proposed", plan: { rationale: "Because.", items } }), tasks: [], ship: null };
  page.reset({ "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }) });
  const store = new Store();
  store.setPersonas(people);
  store.setHirable([]);
  const root = new TestElement("section", page.fake);
  const stop = mountGoal(root as unknown as HTMLElement, store, "g1");
  await page.settle();
  return { root, stop };
}

const startLines = (root: TestElement) => root.find("p").filter((node) => node.className === "deps").map((node) => node.textContent);

test("a task whose role nobody holds on the floor says it waits for someone to be hired", async () => {
  const { root, stop } = await open([host], [item("a"), item("b", { role: "architect" })]);

  assert.deepEqual(startLines(root), ["Waits for a builder to be hired.", "Waits for an architect to be hired."]);
  stop();
});

test("a task with someone of its role on the floor starts right away", async () => {
  const { root, stop } = await open([host, builder], [item("a")]);

  assert.deepEqual(startLines(root), ["Starts right away."]);
  stop();
});

test("a task that waits for another and has no one of its role says both", async () => {
  const { root, stop } = await open([host], [item("a"), item("b", { depends_on: ["Task a"], depends_on_keys: ["a"] })]);

  assert.deepEqual(startLines(root), ["Waits for a builder to be hired.", "Waits for Task a. No builder is on the floor yet."]);
  stop();
});
