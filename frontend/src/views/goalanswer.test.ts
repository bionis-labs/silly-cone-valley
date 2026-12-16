import assert from "node:assert/strict";
import { test } from "node:test";

import type { GoalDetail } from "../api.ts";
import { Store } from "../store.ts";
import { goal as blankGoal } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountGoal } from "./goal.ts";

const page = installPage();

const answer = "The service listens on **8080**.\n\n<script>alert(1)</script>\n\nSee [the docs](https://pkg.go.dev/net/http).";

const detailOf = (state: "planning" | "cancelled" | "proposed", answered = true): GoalDetail => ({
  goal: blankGoal("g1", { project_id: "p", brief: "Which port does it listen on?", state, answer, answered }),
  tasks: [],
  ship: null,
});

async function open(detail: GoalDetail) {
  page.reset({
    "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }),
  });
  const host = new TestElement("section", page.fake);
  const stop = mountGoal(host as unknown as HTMLElement, new Store(), "g1");
  await page.settle();
  return { host, stop };
}

const chips = (host: TestElement) => host.find("span").filter((node) => node.className === "chip").map((node) => node.textContent);
const earlier = (host: TestElement) => host.find("details").find((node) => node.className.includes("goal-earlier"));
const sent = () => page.commands().map((call) => (JSON.parse(call.body) as { type: string }).type);
const panel = (host: TestElement) => host.find("section").find((node) => node.getAttribute("aria-labelledby") === "goal-answer-title");

test("a goal the host answered shows the answer as Markdown with no markup of its own and offers Close the goal and Plan it", async () => {
  const { host, stop } = await open(detailOf("planning"));

  const answered = panel(host)!;
  assert.equal(answered.find("h2")[0].textContent, "The host's answer");
  assert.deepEqual(answered.find("strong").map((node) => node.textContent), ["8080"]);
  assert.equal(answered.find("script").length, 0);
  assert.equal(answered.find("a").length, 0, "a link in the answer is never an anchor");
  assert.ok(answered.textContent.includes("<script>alert(1)</script>"), "markup shows as the text it is");
  assert.deepEqual(chips(host), ["Answered"]);
  assert.ok(host.byId("goal-close"));
  assert.ok(host.byId("goal-plan-it"));
  assert.equal(host.byId("goal-cancel"), null, "closing an answered goal asks nothing more");
  stop();
});

test("Close the goal sends goal.cancel and Plan it sends goal.replan", async () => {
  let { host, stop } = await open(detailOf("planning"));
  host.byId("goal-close")!.fire("click");
  await page.settle();
  assert.deepEqual(sent(), ["goal.cancel"]);
  stop();

  ({ host, stop } = await open(detailOf("planning")));
  host.byId("goal-plan-it")!.fire("click");
  await page.settle();
  assert.deepEqual(sent(), ["goal.replan"]);
  stop();
});

test("a closed answered goal keeps the answer, read-only, and says it was closed after the answer", async () => {
  const { host, stop } = await open(detailOf("cancelled"));

  assert.ok(panel(host)!.textContent.includes("8080"));
  assert.equal(host.byId("goal-close"), null);
  assert.equal(host.byId("goal-plan-it"), null);
  assert.ok(host.textContent.includes("You closed this goal after the answer. It is read-only."));
  assert.deepEqual(chips(host), ["Closed"]);
  assert.equal(earlier(host), undefined, "the answer is the panel, not a second copy");
  stop();
});

test("a goal the owner asked to plan shows the host planning, not the answer", async () => {
  const { host, stop } = await open(detailOf("planning", false));

  assert.equal(panel(host), undefined);
  assert.ok(host.textContent.includes("The host is planning"));
  const kept = earlier(host)!;
  assert.equal(kept.find("summary")[0].textContent, "The host's earlier answer");
  assert.equal(kept.open, false, "collapsed until the owner opens it");
  assert.deepEqual(kept.find("strong").map((node) => node.textContent), ["8080"]);
  assert.equal(kept.find("script").length, 0);
  assert.equal(kept.find("a").length, 0);
  stop();
});

test("the earlier answer stays on a goal with a plan, and an answered goal has none", async () => {
  const proposed = await open(detailOf("proposed", false));
  assert.ok(earlier(proposed.host));
  proposed.stop();

  const answered = await open(detailOf("planning"));
  assert.equal(earlier(answered.host), undefined);
  answered.stop();
});
