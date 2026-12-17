import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "../store.ts";
import { goal as blankGoal } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountGoals } from "./goals.ts";

const page = installPage();

function open(goals: ReturnType<typeof blankGoal>[]) {
  page.reset({});
  const store = new Store();
  store.goals = goals;
  const host = new TestElement("section", page.fake);
  const stop = mountGoals(host as unknown as HTMLElement, store);
  return { store, host, stop };
}

const headings = (host: TestElement) => host.find("h2").filter((node) => !node.hidden).map((node) => node.textContent);

test("goals sit in sections by what they ask of the owner, each with its count", () => {
  const { host, stop } = open([
    blankGoal("a", { brief: "Plan me", state: "proposed" }),
    blankGoal("b", { brief: "Build me", state: "running" }),
    blankGoal("c", { brief: "Pushed one", state: "shipped" }),
  ]);

  assert.deepEqual(headings(host), ["Waiting for you (1)", "In progress (1)", "Finished (1)"]);
  assert.ok(host.find("div").find((node) => node.className.includes("empty-state"))!.hidden);
  stop();
});

test("with no goals the page shows one empty state with a New goal action, and the form opens from it and closes on Cancel", () => {
  const { host, stop } = open([]);

  assert.deepEqual(headings(host), []);
  const empty = host.find("div").find((node) => node.className.includes("empty-state"))!;
  assert.ok(!empty.hidden);
  const form = host.byId("goal-form")!;
  assert.ok(form.hidden);
  empty.find("button")[0].fire("click");
  assert.ok(!form.hidden);
  assert.equal(host.byId("goal-new")!.getAttribute("aria-expanded"), "true");
  host.byId("goal-form-cancel")!.fire("click");
  assert.ok(form.hidden);
  stop();
});

test("finished goals show the 12 newest and a control for the rest", () => {
  const finished = Array.from({ length: 15 }, (_, index) => blankGoal(`f${index}`, { brief: `Done ${index}`, state: "shipped" }));
  const { host, stop } = open(finished);

  const list = () => host.find("ul").find((node) => node.getAttribute("aria-label") === "Finished goals")!;
  assert.equal(list().find("li").filter((node) => node.className === "goal-row").length, 12);
  assert.equal(host.find("h2").find((node) => node.textContent.startsWith("Finished"))!.textContent, "Finished (15)");
  assert.equal(host.byId("goals-finished-more")!.textContent, "Show 3 more");
  host.byId("goals-finished-more")!.fire("click");
  assert.equal(list().find("li").filter((node) => node.className === "goal-row").length, 15);
  assert.equal(host.byId("goals-finished-more")!.textContent, "Show fewer");
  stop();
});

test("a long first line is clamped in the row with the whole line in its title, and a short one has no title", () => {
  const long = "Add a version endpoint to the public API so that deploy tooling can read the running build and compare it with the release notes";
  const { host, stop } = open([blankGoal("a", { brief: long, state: "running" }), blankGoal("b", { brief: "Short one", state: "running" })]);

  const links = host.find("a").filter((node) => node.className === "row-title");
  const clamped = links.find((node) => node.textContent.endsWith("…"))!;
  assert.ok(clamped.textContent.length < long.length);
  assert.equal(clamped.getAttribute("title"), long);
  assert.equal(links.find((node) => node.textContent === "Short one")!.getAttribute("title"), null);
  stop();
});
