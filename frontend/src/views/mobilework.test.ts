import assert from "node:assert/strict";
import { test } from "node:test";

import type { GoalDetail } from "../api.ts";
import { goalRowsOf, taskRowsOf } from "../mobilemodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, goal, task, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobileGoal } from "./mobilegoal.ts";
import { createMobileMore } from "./mobilemore.ts";
import { createMobileWork } from "./mobilework.ts";

const page = installPage();
const name = (id: string) => (id === "p" ? "Demo" : id);

const loaded = (tasks = [task("t1", { goal_id: "g1", state: "active", persona_id: "dinesh" }), task("t2", { state: "done" })], goals = [goal("g1", { state: "running", total: 2 }), goal("g2", { state: "shipped" })]) => {
  page.reset({});
  const store = new Store();
  store.setPersonas(team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder"));
  store.load(deskOf([]), null, { board: boardOf(tasks), usage: {} as never, goals });
  return store;
};

test("goal rows list open goals with their state word and a link to the goal screen", () => {
  const rows = goalRowsOf([goal("g1", { state: "running", total: 2 }), goal("g2", { state: "shipped" }), goal("g3", { state: "cancelled" })], [], name);
  assert.deepEqual(rows.map((row) => [row.id, row.word, row.project, row.href]), [["g1", "Running", "Demo", "#/goal/g1"]]);
});

test("task rows list what is not done or off the board, with the person and no link", () => {
  const rows = taskRowsOf([task("t1", { state: "active", persona_id: "dinesh" }), task("t2", { state: "done" }), task("t3", { state: "cancelled" })], name, (id) => id.toUpperCase());
  assert.deepEqual(rows.map((row) => [row.id, row.word, row.line, row.href]), [["t1", "Working", "DINESH", null]]);
});

test("the Work screen shows the Goals tab as links and the Tasks tab as rows, and says so when empty", () => {
  const store = loaded();
  const goals = createMobileWork(store, "goals");
  goals.render();
  const goalNode = goals.node as unknown as TestElement;
  assert.equal(goalNode.find("h1")[0]!.textContent, "Work");
  assert.deepEqual(goalNode.find("a").filter((link) => link.className === "work-row").map((link) => link.getAttribute("href")), ["#/goal/g1"]);
  assert.deepEqual(goalNode.find("a").filter((link) => link.className === "choice").map((link) => link.getAttribute("aria-current")), ["page", null]);

  const tasks = createMobileWork(store, "tasks");
  tasks.render();
  const taskNode = tasks.node as unknown as TestElement;
  assert.equal(taskNode.find("div").filter((row) => row.className === "work-row").length, 1);
  assert.deepEqual(taskNode.find("a").filter((link) => link.className === "choice").map((link) => link.getAttribute("aria-current")), [null, "page"]);

  const none = createMobileWork(loaded([], []), "goals");
  none.render();
  assert.equal((none.node as unknown as TestElement).find("div").find((div) => div.className.includes("empty-state"))!.hidden, false);
});

test("the More screen says usage is not reported before the first report", () => {
  const more = createMobileMore(loaded());
  more.render();
  const node = more.node as unknown as TestElement;
  assert.equal(node.find("h1")[0]!.textContent, "More");
  assert.equal(node.find("div").find((div) => div.className.includes("empty-state"))!.hidden, false);
});

const detailOf = (state: "proposed" | "running" | "ready_to_ship"): GoalDetail => ({
  goal: goal("g1", { state, brief: "Add a version endpoint", plan: { rationale: "Small and safe", items: [{ title: "Build it", objective: "o", criteria: [], constraints: [], scope: [], depends_on: [], role: "builder", kind: "code", size: "S" }] as never } }),
  tasks: [],
  ship: null,
});

async function goalScreen(state: "proposed" | "running" | "ready_to_ship") {
  page.reset({
    "/api/v1/snapshot/goal/": () => ({ status: 200, body: detailOf(state) }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }),
  });
  const store = new Store();
  store.setPersonas(team("erlich\tErlich\thost"));
  const screen = createMobileGoal(store, "g1");
  await page.settle();
  const node = screen.node as unknown as TestElement;
  const buttons = () => node.find("button").map((button) => button.textContent);
  return { screen, node, buttons };
}

test("a proposed goal shows its plan with Approve plan, Send back and Cancel, and approving sends goal.approve", async () => {
  const { screen, node, buttons } = await goalScreen("proposed");
  assert.equal(node.find("h1")[0]!.textContent, "Add a version endpoint");
  assert.ok(node.textContent.includes("Build it"));
  assert.deepEqual(buttons(), ["Approve plan", "Send back with a note", "Cancel goal"]);
  node.find("button").find((button) => button.textContent === "Approve plan")!.click();
  await page.settle();
  assert.ok(page.commands().some((call) => JSON.stringify(call.body).includes("goal.approve")));
  screen.stop();
});

test("a goal that is ready to ship has Approve push and a running goal only Cancel goal", async () => {
  const ship = await goalScreen("ready_to_ship");
  assert.ok(ship.buttons().includes("Approve push"));
  ship.screen.stop();
  const running = await goalScreen("running");
  assert.deepEqual(running.buttons(), ["Cancel goal"]);
  running.screen.stop();
});
