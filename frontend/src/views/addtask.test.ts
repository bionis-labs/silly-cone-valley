import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, GoalAmendment, GoalDetail } from "../api.ts";
import { addTaskInput } from "../addtaskmodel.ts";
import { noAutoApproval } from "../goalmodel.ts";
import { Store } from "../store.ts";
import { goal as blankGoal } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { addTaskPanel } from "./addtask.ts";
import { mountGoal } from "./goal.ts";
import { createMobileGoal } from "./mobilegoal.ts";

const page = installPage();

const item = (key: string) => ({
  key, title: `Task ${key}`, objective: "o", criteria: ["c"], constraints: [], scope: [], size: "S", role: "builder", kind: "code" as const, depends_on: [], depends_on_keys: [], task_id: `task-${key}`,
});

const waiting: GoalAmendment = { reason: "More pages", brief: "", added: [], dropped: [] };

let counter = 0;

const goalOf = (extra: Partial<Goal> = {}): Goal => {
  counter += 1;
  return blankGoal(`g${counter}`, { project_id: "p", brief: "Ship the docs", state: "running", plan: { rationale: "", items: [item("nav"), item("api")] }, total: 2, ...extra });
};

const detailOf = (goal: Goal): GoalDetail => ({ goal, tasks: [], ship: null });

type Call = { label: string; work: () => Promise<unknown>; done: string; classes: string; id: string };

function stubControls() {
  const calls: Call[] = [];
  const act = (label: string, work: () => Promise<unknown>, done: string, classes: string, id: string) => {
    calls.push({ label, work, done, classes, id });
    const node = new TestElement("button", page.fake);
    node.setAttribute("id", id);
    node.append(label);
    node.addEventListener("click", () => void work());
    return node as unknown as HTMLButtonElement;
  };
  return { calls, controls: { act, panelClass: "panel" } };
}

const commands = () => page.commands().map((call) => JSON.parse(String(call.body)) as { type: string; payload: Record<string, unknown> });

const accepting = () => page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });

const field = (root: TestElement, id: string) => root.querySelector(`#${id}`)!;

function type(root: TestElement, id: string, value: string) {
  const node = field(root, id);
  (node as unknown as { value: string }).value = value;
  node.fire(node.tag === "select" ? "change" : "input");
}

const choose = type;

const panelOf = (goal: Goal, floor: string[] = ["builder"], controls = stubControls()) => ({ ...controls, panel: addTaskPanel(goal, floor, controls.controls) as unknown as TestElement | null });

test("a goal that cannot take a task has no form", () => {
  assert.equal(panelOf(goalOf({ state: "proposed" })).panel, null);
  assert.equal(panelOf(goalOf({ state: "shipped" })).panel, null);
  assert.equal(panelOf(goalOf({ amendment: waiting })).panel, null);
});

test("a running goal has a title, What to do, Kind, After and one Add task button", () => {
  const { panel, calls } = panelOf(goalOf());

  assert.deepEqual(panel!.find("label").map((label) => label.textContent), ["Title", "What to do", "Kind", "After"]);
  assert.equal(field(panel!, "goal-add-title").tag, "input");
  assert.equal(field(panel!, "goal-add-objective").tag, "textarea");
  const options = (id: string) => field(panel!, id).find("option").map((option) => [option.getAttribute("value"), option.textContent]);
  assert.deepEqual(options("goal-add-kind"), [["code", "Code"], ["document", "Document"], ["research", "Research"]]);
  assert.deepEqual(options("goal-add-after"), [["", "None"], ["nav", "Task nav"], ["api", "Task api"]]);
  assert.deepEqual(panel!.find("button").map((button) => button.textContent), ["Add task"]);
  assert.equal(calls.length, 1);
  assert.equal(calls[0]!.done, "The task was added.");
});

test("a ready goal also takes a task", () => {
  assert.ok(panelOf(goalOf({ state: "ready_to_ship" })).panel);
});

test("Add task sends the amendment the model builds, then forgets the draft", async () => {
  accepting();
  const goal = goalOf();
  const { panel } = panelOf(goal, ["pm", "builder"]);
  type(panel!, "goal-add-title", "Add a footer");
  type(panel!, "goal-add-objective", "Put the footer on every page");
  choose(panel!, "goal-add-after", "nav");

  field(panel!, "goal-add-send").click();
  await page.settle();

  const expected = addTaskInput(goal, { title: "Add a footer", objective: "Put the footer on every page", kind: "code", after: "nav" }, ["pm", "builder"]);
  assert.deepEqual(commands(), [{ type: "goal.amend", payload: { goal_id: goal.id, ...expected } }]);
  const again = panelOf(goal).panel!;
  assert.equal((field(again, "goal-add-title") as unknown as { value: string }).value, "");
});

test("the chosen kind sets the role the task is sent with", async () => {
  accepting();
  const goal = goalOf();
  const { panel } = panelOf(goal, ["builder"]);
  type(panel!, "goal-add-title", "Look into caching");
  type(panel!, "goal-add-objective", "Find out what is slow");
  choose(panel!, "goal-add-kind", "research");

  field(panel!, "goal-add-send").click();
  await page.settle();

  const added = (commands()[0]!.payload.add as { kind: string; role: string }[])[0]!;
  assert.deepEqual([added.kind, added.role], ["research", "researcher"]);
});

test("a blank title shows its problem beside the form and nothing is sent", async () => {
  accepting();
  const { panel } = panelOf(goalOf());
  const problem = field(panel!, "goal-add-problem");
  assert.equal(problem.hidden, true);

  field(panel!, "goal-add-send").click();
  await page.settle();

  assert.deepEqual(commands(), []);
  assert.equal(problem.hidden, false);
  assert.equal(problem.textContent, "Write the task's title.");
  assert.equal(field(panel!, "goal-add-title").getAttribute("aria-invalid"), "true");

  type(panel!, "goal-add-title", "Add a footer");
  assert.equal(problem.textContent, "Write what to do.");
  assert.equal(field(panel!, "goal-add-title").getAttribute("aria-invalid"), null);
  assert.equal(field(panel!, "goal-add-objective").getAttribute("aria-invalid"), "true");

  type(panel!, "goal-add-objective", "Put the footer on every page");
  assert.equal(problem.hidden, true);
});

test("what was typed survives the page drawing the form again", () => {
  const goal = goalOf();
  const first = panelOf(goal).panel!;
  type(first, "goal-add-title", "Add a footer");
  type(first, "goal-add-objective", "Put the footer on every page");
  choose(first, "goal-add-kind", "document");
  choose(first, "goal-add-after", "api");

  const second = panelOf(goal).panel!;
  const value = (id: string) => (field(second, id) as unknown as { value: string }).value;
  assert.deepEqual(["goal-add-title", "goal-add-objective", "goal-add-kind", "goal-add-after"].map(value), ["Add a footer", "Put the footer on every page", "document", "api"]);
});

test("a task to wait for that left the plan is forgotten", () => {
  const goal = goalOf();
  type(panelOf(goal).panel!, "goal-add-after", "api");

  const shorter = { ...goal, plan: { ...goal.plan, items: [item("nav")] } };
  const redrawn = panelOf(shorter).panel!;
  assert.equal((field(redrawn, "goal-add-after") as unknown as { value: string }).value, "");
});

test("pressing Enter in the form presses Add task", async () => {
  accepting();
  const goal = goalOf();
  const { panel } = panelOf(goal);
  type(panel!, "goal-add-title", "Add a footer");
  type(panel!, "goal-add-objective", "Put the footer on every page");

  const event = panel!.fire("submit");
  await page.settle();

  assert.equal(event.defaultPrevented, true);
  assert.equal(commands().length, 1);
});

async function openDesktop(goal: Goal) {
  page.reset({
    "/api/v1/snapshot/goal/": () => ({ status: 200, body: detailOf(goal) }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }),
  });
  const host = new TestElement("section", page.fake);
  const stop = mountGoal(host as unknown as HTMLElement, new Store(), goal.id);
  await page.settle();
  return { host, stop };
}

test("the goal page adds a task through goal.amend", async () => {
  const goal = goalOf();
  const { host, stop } = await openDesktop(goal);

  type(host, "goal-add-title", "Add a footer");
  type(host, "goal-add-objective", "Put the footer on every page");
  field(host, "goal-add-send").click();
  await page.settle();

  const expected = addTaskInput(goal, { title: "Add a footer", objective: "Put the footer on every page", kind: "code", after: "" }, []);
  assert.deepEqual(commands(), [{ type: "goal.amend", payload: { goal_id: goal.id, ...expected } }]);
  stop();
});

test("the goal page hides the form while a change waits", async () => {
  const { host, stop } = await openDesktop(goalOf({ amendment: waiting, auto_approval: noAutoApproval }));

  assert.equal(host.find("form").some((form) => form.getAttribute("aria-label") === "Add a task"), false);
  stop();
});

test("the phone goal screen adds a task through goal.amend", async () => {
  const goal = goalOf();
  page.reset({
    "/api/v1/snapshot/goal/": () => ({ status: 200, body: detailOf(goal) }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }),
  });
  const screen = createMobileGoal(new Store(), goal.id);
  await page.settle();
  const node = screen.node as unknown as TestElement;

  type(node, "goal-add-title", "Add a footer");
  type(node, "goal-add-objective", "Put the footer on every page");
  choose(node, "goal-add-after", "nav");
  node.find("button").find((button) => button.textContent === "Add task")!.click();
  await page.settle();

  const expected = addTaskInput(goal, { title: "Add a footer", objective: "Put the footer on every page", kind: "code", after: "nav" }, []);
  assert.deepEqual(commands(), [{ type: "goal.amend", payload: { goal_id: goal.id, ...expected } }]);
  screen.stop();
});

test("the phone goal screen hides the form for a goal that is not running", async () => {
  const goal = goalOf({ state: "proposed" });
  page.reset({ "/api/v1/snapshot/goal/": () => ({ status: 200, body: detailOf(goal) }) });
  const screen = createMobileGoal(new Store(), goal.id);
  await page.settle();

  assert.equal((screen.node as unknown as TestElement).querySelector("#goal-add-title"), null);
  screen.stop();
});
