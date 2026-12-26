import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, GoalDetail, Thread } from "../api.ts";
import { Store } from "../store.ts";
import { goal as blankGoal } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountGoal } from "./goal.ts";
import { mountInbox } from "./inbox.ts";
import { mountPersona } from "./persona.ts";

const page = installPage();

const until = new Date(Date.now() + 90_000).toISOString();
const held = (): Goal =>
  blankGoal("g1", {
    project_id: "p", brief: "Add the limiter", state: "proposed",
    plan: {
      rationale: "Small.",
      items: [{ key: "alpha", title: "Alpha", objective: "Add it.", criteria: [], constraints: [], scope: [], size: "S", role: "builder", kind: "code", depends_on: [], depends_on_keys: [], task_id: "" }],
    },
    auto_approval: { checked: true, reason: "", held_until: until, approved_by: "", note: "" },
  });

const refused = () => ({ status: 500, body: { error: { code: "internal", message: "the store is not answering" } } });
const failure = "The automatic approval was not stopped. the store is not answering";

const button = (host: TestElement, id: string) => {
  const node = host.byId(id);
  assert.ok(node, `${id} is on the page`);
  return node as unknown as TestElement & { disabled: boolean };
};
const alerts = (host: TestElement) => host.find("p").filter((node) => node.getAttribute("role") === "alert" && !node.hidden).map((node) => node.textContent);

test("a Stop the engine refuses on the Inbox leaves the button usable and says why", async () => {
  page.reset({ "/api/v1/commands": refused, "/api/v1/snapshot/goals": () => ({ status: 200, body: { goals: [held()] } }) });
  const store = new Store();
  store.goals = [held()];
  const host = new TestElement("section", page.fake);
  const stop = mountInbox(host as unknown as HTMLElement, store);

  button(host, "inbox-stop-g1").fire("click");
  await page.settle();

  assert.equal(page.commands().length, 1);
  assert.equal(button(host, "inbox-stop-g1").disabled, false, "Stop can be pressed again");
  assert.deepEqual(alerts(host), [failure]);

  page.answers["/api/v1/commands"] = () => ({ status: 200, body: { goal_id: "g1" } });
  button(host, "inbox-stop-g1").fire("click");
  await page.settle();
  assert.equal(page.commands().length, 2, "the second press reached the engine");
  assert.deepEqual(alerts(host), [], "the failure line goes away once Stop worked");
  stop();
});

test("a Stop the engine refuses in the host's thread leaves the button usable and says why", async () => {
  const thread: Thread = {
    persona_id: "erlich", role: "host", conversation: "c1", live: false, live_run_id: "", chat: true, turn_running: false, background: [],
    context_tokens: 0, context_window: 0, suggestions: [],
    items: [{ seq: 1, at: null, run_id: "", message_id: "", text: "", kind: "goal", goal: held(), task: null }],
  };
  page.reset({ "/api/v1/commands": refused, "/api/v1/snapshot/thread/": () => ({ status: 200, body: thread }) });
  const host = new TestElement("section", page.fake);
  const stop = mountPersona(host as unknown as HTMLElement, new Store(), "erlich");
  await page.settle();

  button(host, "thread-stop-g1").fire("click");
  await page.settle();

  assert.equal(page.commands().length, 1);
  assert.equal(button(host, "thread-stop-g1").disabled, false, "Stop can be pressed again");
  assert.deepEqual(alerts(host), [failure]);
  stop();
});

test("a Stop the engine refuses on the goal page leaves Stop and Approve now usable and says why", async () => {
  const detail: GoalDetail = { goal: held(), tasks: [], ship: null };
  page.reset({ "/api/v1/commands": refused, "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }) });
  const host = new TestElement("section", page.fake);
  const stop = mountGoal(host as unknown as HTMLElement, new Store(), "g1");
  await page.settle();

  button(host, "goal-stop-hold").fire("click");
  await page.settle();

  assert.equal(page.commands().length, 1);
  assert.equal(button(host, "goal-stop-hold").disabled, false, "Stop can be pressed again");
  assert.equal(button(host, "goal-approve").disabled, false, "Approve now can be pressed");
  assert.ok(host.textContent.includes("the store is not answering"), host.textContent);
  stop();
});
