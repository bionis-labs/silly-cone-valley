import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, Task } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, goal as blankGoal, task as blankTask, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountTasks } from "./tasks.ts";

const page = installPage();

const roster = team("dinesh\tDinesh\tbuilder");

function open(tasks: Task[], goals: Goal[] = []) {
  page.reset({});
  const store = new Store();
  store.setPersonas(roster);
  store.board = boardOf(tasks);
  store.goals = goals;
  const host = new TestElement("section", page.fake);
  const stop = mountTasks(host as unknown as HTMLElement, store);
  return { host, stop };
}

const t = (id: string, state: Task["state"], extra: Partial<Task> = {}) => blankTask(id, { state, title: id, ...extra });
const hints = (host: TestElement) => host.find("p").filter((node) => node.className === "hint").map((node) => node.textContent);

test("the intro is one short line", () => {
  const { host, stop } = open([t("a", "ready")]);
  const lede = host.find("p").find((node) => node.className === "page-purpose")!;
  assert.ok(lede.textContent.length < 90, lede.textContent);
  stop();
});

test("a column of single tasks never says nobody is working while a goal's task is", () => {
  const { host, stop } = open(
    [t("g1", "active", { goal_id: "gl", persona_id: "dinesh" })],
    [blankGoal("gl", { brief: "Ship it", state: "running", tasks: [{ task_id: "g1", key: "g1", title: "g1", state: "active", persona_id: "dinesh", kind: "code", attempts: 1, attention: "" }] })],
  );

  const all = hints(host).join(" | ");
  assert.ok(!all.includes("Nobody is working"), all);
  assert.ok(!all.includes("No checks are running"), all);
  assert.ok(all.includes("No task here is being checked."), all);
  assert.ok(all.includes("No task here is being worked on."), all);
  stop();
});
