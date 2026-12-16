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
