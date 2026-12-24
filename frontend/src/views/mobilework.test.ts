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
import { createMobileTask } from "./mobiletask.ts";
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

test("task rows list what is not done or off the board, with the person and a link to the task", () => {
  const rows = taskRowsOf([task("t1", { state: "active", persona_id: "dinesh" }), task("t2", { state: "done" }), task("t3", { state: "cancelled" })], name, (id) => id.toUpperCase());
  assert.deepEqual(rows.map((row) => [row.id, row.word, row.line, row.href]), [["t1", "Working", "DINESH", "#/task/t1"]]);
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
  assert.deepEqual(taskNode.find("a").filter((link) => link.className === "work-row").map((link) => link.getAttribute("href")), ["#/task/t1"]);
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

test("a goal that is ready to ship has the five delivery steps and a running goal only Add task, Edit brief and Cancel goal", async () => {
  const ship = await goalScreen("ready_to_ship");
  assert.deepEqual(ship.buttons().filter((label) => ["Commit", "Push", "Draft PR", "Open PR", "Merge"].includes(label)), ["Commit", "Push", "Draft PR", "Open PR", "Merge"]);
  ship.screen.stop();
  const running = await goalScreen("running");
  assert.deepEqual(running.buttons(), ["Add task", "Edit brief", "Cancel goal"]);
  running.screen.stop();
});

test("a shipped goal says where its branch is and offers only the steps beyond it", async () => {
  const landing = { root: "repo", branch: "scv/g1", pushed: true, pull_request: "https://github.com/o/r/pull/3", compare: "" };
  const detail: GoalDetail = { goal: goal("g1", { state: "shipped", brief: "Add a version endpoint", landings: [landing] }), tasks: [], ship: null };
  page.reset({
    "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }),
    "/api/v1/snapshot/goal-pull-requests/": () => ({ status: 200, body: { pull_requests: [{ root: "repo", address: landing.pull_request, phase: "open" }] } }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { goal: {}, note: "" } } }),
  });
  const screen = createMobileGoal(new Store(), "g1");
  await page.settle();
  const node = screen.node as unknown as TestElement;
  const steps = node.find("button").filter((button) => ["Commit", "Push", "Draft PR", "Open PR", "Merge"].includes(button.textContent));

  assert.ok(node.textContent.includes("Branch scv/g1 is on origin."));
  assert.ok(node.textContent.includes("Open pull request"));
  assert.deepEqual(node.find("a").filter((link) => link.textContent === "Open the pull request").map((link) => link.getAttribute("href")), ["https://github.com/o/r/pull/3"]);
  assert.deepEqual(steps.map((button) => (button as unknown as { disabled: boolean }).disabled), [true, true, true, true, false]);
  steps[4]!.click();
  await page.settle();
  assert.deepEqual(page.commands().map((call) => JSON.parse(String(call.body))), [{ type: "goal.ship", payload: { goal_id: "g1", stage: "merged" } }]);
  screen.stop();
});

async function taskScreen(id: string, tasks = [task("t1", { state: "verified", attention: "approve", title: "Document the modules", persona_id: "dinesh" })]) {
  const store = loaded(tasks, []);
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { task: {}, note: "" } } }) });
  const screen = createMobileTask(store, id);
  screen.render();
  const node = screen.node as unknown as TestElement;
  return { screen, node, buttons: () => node.find("button").map((button) => button.textContent) };
}

test("a task waiting for approval shows its title and who has it, and a step sends task.approve with its stage", async () => {
  const { screen, node, buttons } = await taskScreen("t1");
  assert.equal(node.find("h1")[0]!.textContent, "Document the modules");
  assert.ok(node.textContent.includes("Dinesh"));
  assert.deepEqual(buttons(), ["Commit", "Push", "Draft PR", "Open PR", "Merge", "Cancel task"]);
  node.find("button").find((button) => button.textContent === "Open PR")!.click();
  await page.settle();
  assert.deepEqual(page.commands().map((call) => JSON.parse(String(call.body))), [{ type: "task.approve", payload: { task_id: "t1", stage: "open_pr" } }]);
  screen.stop();
});

test("a working task offers Stop, a frozen one Unfreeze, and a task that is gone says so", async () => {
  const working = await taskScreen("t1", [task("t1", { state: "active", persona_id: "dinesh" })]);
  assert.deepEqual(working.buttons(), ["Stop"]);
  const frozen = await taskScreen("t1", [task("t1", { state: "frozen", attention: "frozen" })]);
  assert.deepEqual(frozen.buttons(), ["Unfreeze", "Cancel task"]);
  const gone = await taskScreen("nope");
  assert.equal(gone.node.find("h1")[0]!.textContent, "Task not found");
  assert.deepEqual(gone.buttons(), []);
});

test("the checklist names each criterion by its text, not its id", async () => {
  const { node } = await taskScreen("t1", [task("t1", { state: "verifying", criteria: [{ id: "a1", text: "alpha.txt is committed" }], checklist: [{ criterion: "a1", met: true, evidence: "" }] })]);
  assert.ok(node.textContent.includes("alpha.txt is committed"));
  assert.ok(!node.textContent.includes("a1"));
});

test("a running goal lists its tasks as links to their task screens", async () => {
  const detail: GoalDetail = {
    goal: goal("g1", { state: "running", brief: "Add a version endpoint" }),
    tasks: [{ task_id: "t1", key: "alpha", title: "Build the alpha module", state: "done", persona_id: "dinesh", kind: "code", attempts: 1, attention: "" } as GoalDetail["tasks"][number]],
    ship: null,
  };
  page.reset({ "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }) });
  const screen = createMobileGoal(new Store(), "g1");
  await page.settle();
  const rows = (screen.node as unknown as TestElement).find("a").filter((link) => link.className === "work-row");
  assert.deepEqual(rows.map((link) => [link.getAttribute("href"), link.textContent.includes("Build the alpha module")]), [["#/task/t1", true]]);
  screen.stop();
});

test("the phone's goal screen names the issue the goal came from and links to it", async () => {
  const from = { address: "https://github.com/o/r/issues/7", repo: "o/r", number: 7 };
  page.reset({ "/api/v1/snapshot/goal/": () => ({ status: 200, body: { ...detailOf("running"), goal: { ...detailOf("running").goal, issue: from } } }) });
  const screen = createMobileGoal(new Store(), "g1");
  await page.settle();
  const line = (screen.node as unknown as TestElement).find("p").find((node) => node.className === "goal-issue")!;

  assert.equal(line.textContent, "Issueo/r#7");
  assert.equal(line.find("a")[0]!.getAttribute("href"), from.address);
  assert.equal(line.find("a")[0]!.getAttribute("target"), "_blank");
  screen.stop();
});
