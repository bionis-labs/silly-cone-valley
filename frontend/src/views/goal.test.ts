import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, GoalDetail, GoalTaskDetail } from "../api.ts";
import { Store } from "../store.ts";
import { goal as blankGoal } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountGoal } from "./goal.ts";

const page = installPage();

const row = (key: string, extra: Partial<GoalTaskDetail> = {}): GoalTaskDetail => ({
  task_id: `task-${key}`, key, title: `Task ${key}`, state: "done", persona_id: "", kind: "code", attempts: 1, attention: "", deps: [], size: "S", role: "builder",
  waiting: "", waiting_needs_you: false, merge: "", stalled: "", review: null, ...extra,
});
const research = (key: string, extra: Partial<GoalTaskDetail> = {}): GoalTaskDetail =>
  row(key, { kind: "research", role: "researcher", record: `research/2026-11-28-${key}`, ...extra });

function detailOf(goal: Partial<Goal>, tasks: GoalTaskDetail[], ship: GoalDetail["ship"] = null): GoalDetail {
  return {
    goal: blankGoal("g1", {
      project_id: "p", brief: "Compare the libraries", branch: "scv/goal-g1", total: tasks.length, merged: tasks.filter((t) => t.state === "done").length,
      tasks: tasks.map(({ task_id, key, title, state, persona_id, kind, attempts, attention, record }) => ({ task_id, key, title, state, persona_id, kind, attempts, attention, record })), ...goal,
    }),
    tasks,
    ship,
  };
}

async function open(detail: GoalDetail) {
  page.reset({ "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }) });
  const store = new Store();
  const host = new TestElement("section", page.fake);
  const stop = mountGoal(host as unknown as HTMLElement, store, "g1");
  await page.settle();
  return { host, stop };
}

const chips = (host: TestElement) => host.find("span").filter((node) => node.className === "chip").map((node) => node.textContent);
const links = (host: TestElement) => host.find("a").map((node) => [node.textContent, node.getAttribute("href")]);
const shipCard = (tasks: { id: string; title: string; commit: string }[]): GoalDetail["ship"] => ({
  tasks: tasks.map((t) => ({ task_id: t.id, title: t.title, commit: t.commit, own: [] })), roots: [], folder_roots: [], checks: [], diff_problem: "", diff: null,
});

test("the push card of a goal lists what the guard noticed under the task it belongs to", async () => {
  const commit = "c".repeat(40);
  const ship = shipCard([{ id: "task-limiter", title: "Task limiter", commit }])!;
  ship.tasks[0].own = [{
    id: "r1", gate: "guard", verdict: "pass", commit, started_at: "2026-12-07T00:00:00Z", ended_at: "2026-12-07T00:00:00Z",
    evidence: [{ kind: "diff", ref: "", summary: "2 files changed, with notes for the reviewer", notes: ["This task deleted 1 protected file: limit_test.go."] }], review: null,
  }];
  const { host, stop } = await open(detailOf({ state: "ready_to_ship" }, [row("limiter")], ship));

  const card = host.find("section").find((node) => node.getAttribute("aria-label") === "Approve the push")!;
  const item = card.find("ol")[0].find("li")[0];
  assert.ok(item.textContent.includes("The guard noticed this in the commit. It did not stop the work, so judge it yourself:"));
  assert.ok(item.textContent.includes("This task deleted 1 protected file: limit_test.go."));
  stop();
});

test("a goal whose research was published says so, counts it as published, links each record and never says pushed or merged", async () => {
  const { host, stop } = await open(detailOf({ state: "shipped", published: true }, [research("survey"), research("compare")], shipCard([{ id: "task-survey", title: "Task survey", commit: "a".repeat(40) }])));

  assert.ok(chips(host).includes("Published"));
  assert.ok(chips(host).includes("2 of 2 published"));
  assert.deepEqual(chips(host).filter((text) => /merg/i.test(text)), [], "no chip says merged or merging");
  const panel = host.find("section").find((node) => node.getAttribute("aria-label") === "Published");
  assert.ok(panel);
  assert.ok(panel.textContent.startsWith("PublishedDone. The research is in Records. Nothing was pushed."));
  assert.deepEqual(panel.find("a").map((node) => [node.textContent, node.getAttribute("href")]), [
    ["Task survey", "#/records/research/2026-11-28-survey"],
    ["Task compare", "#/records/research/2026-11-28-compare"],
  ]);
  assert.equal(host.find("section").filter((node) => node.getAttribute("aria-label") === "Pushed").length, 0, "no push panel");
  assert.ok(!/merged/i.test(host.textContent), host.textContent);
  assert.equal(host.find("button").filter((node) => /push/i.test(node.textContent)).length, 0, "no push button");
  stop();
});

test("a task row of a published research task says Published and carries a research chip", async () => {
  const { host, stop } = await open(detailOf({ state: "shipped", published: true }, [research("survey")]));

  assert.deepEqual(chips(host).filter((text) => text === "Research" || text === "Published"), ["Published", "Research", "Published"]);
  stop();
});

test("a goal of research and code ready to push says the research is in Records and not on the branch, and lists it with a link to its record", async () => {
  const tasks = [research("survey"), row("limiter")];
  const { host, stop } = await open(detailOf({ state: "ready_to_ship" }, tasks, shipCard([{ id: "task-survey", title: "Task survey", commit: "b".repeat(40) }, { id: "task-limiter", title: "Task limiter", commit: "c".repeat(40) }])));

  const ship = host.find("section").find((node) => node.getAttribute("aria-label") === "Approve the push");
  assert.ok(ship);
  assert.ok(ship.textContent.includes("Every code and document task is merged into scv/goal-g1. Research tasks are published to Records and are not on the branch."));
  assert.ok(!ship.textContent.includes("Every task is merged"));
  const items = ship.find("ol")[0].find("li");
  assert.equal(items.length, 2);
  assert.ok(items[0].textContent.includes("Published to Records. It is not part of this branch."));
  assert.deepEqual(items[0].find("a").map((node) => node.getAttribute("href")), ["#/tasks/task-survey", "#/records/research/2026-11-28-survey"]);
  assert.ok(items[1].textContent.includes("cccccccc"), "the code task keeps its commit");
  assert.ok(chips(host).includes("2 of 2 done: 1 merged, 1 published"));
  stop();
});

test("a goal of code only keeps the words it had", async () => {
  const { host, stop } = await open(detailOf({ state: "ready_to_ship" }, [row("a"), row("b")], shipCard([{ id: "task-a", title: "Task a", commit: "d".repeat(40) }, { id: "task-b", title: "Task b", commit: "e".repeat(40) }])));

  const ship = host.find("section").find((node) => node.getAttribute("aria-label") === "Approve the push")!;
  assert.ok(ship.textContent.includes("Every task is merged into scv/goal-g1. Approving pushes"));
  assert.ok(chips(host).includes("2 of 2 merged"));
  stop();
});

test("a mixed goal that was pushed says how many tasks were merged and links the published research", async () => {
  const tasks = [research("survey"), row("limiter")];
  const { host, stop } = await open(detailOf({ state: "shipped", published: false, pull_request: "https://github.com/acme/demo/pull/1" }, tasks, shipCard([{ id: "task-survey", title: "Task survey", commit: "b".repeat(40) }, { id: "task-limiter", title: "Task limiter", commit: "c".repeat(40) }])));

  const pushed = host.find("section").find((node) => node.getAttribute("aria-label") === "Pushed")!;
  assert.ok(pushed.textContent.includes("1 task was merged and pushed together."));
  assert.ok(pushed.textContent.includes("1 research task was published to Records and is not on the branch:"));
  assert.ok(links(pushed).some(([text, href]) => text === "Task survey" && href === "#/records/research/2026-11-28-survey"));
  stop();
});

test("a running goal of research alone says each task is published when it is done and that nothing is pushed", async () => {
  const { host, stop } = await open(detailOf({ state: "running" }, [research("survey", { state: "active", record: "" }), research("compare", { state: "ready", record: "" })]));

  assert.ok(host.textContent.includes("Each research task is published to Records when it is done. Nothing is pushed."));
  assert.ok(!host.textContent.includes("They merge into"));
  const meter = host.find("progress")[0];
  assert.equal(meter.getAttribute("aria-label"), "Tasks published");
  assert.deepEqual(host.find("span").filter((node) => node.textContent === "Publishing" || node.textContent === "Published").length, 0);
  stop();
});

test("a running goal of research and code says which tasks merge and that the research is published", async () => {
  const { host, stop } = await open(detailOf({ state: "running" }, [research("survey", { state: "verified", record: "" }), row("limiter", { state: "active" })]));

  assert.ok(host.textContent.includes("Code and document tasks merge into scv/goal-g1. Research is published to Records. Nothing reaches your repository until you approve the push."));
  assert.ok(chips(host).includes("Publishing"), "a verified research task reads Publishing, not Merging");
  assert.ok(!chips(host).includes("Merging"));
  assert.equal(host.find("progress")[0].getAttribute("aria-label"), "Tasks done");
  stop();
});

test("the cancel question of a goal whose tasks are all merged does not say that nothing has run", async () => {
  const { host, stop } = await open(detailOf({ state: "ready_to_ship" }, [row("limiter")], shipCard([{ id: "task-limiter", title: "Task limiter", commit: "f".repeat(40) }])));

  host.byId("goal-cancel")!.fire("click");
  await page.settle();

  const question = host.byId("goal-confirm-text")!.textContent;
  assert.ok(!question.includes("Nothing has run yet"));
  assert.ok(question.includes("not pushed"));
  stop();
});

test("a task row's name is marked for the person card and the size stays beside it in the same words", async () => {
  const { host, stop } = await open(detailOf({ state: "running" }, [row("a", { persona_id: "dinesh" }), row("b", { persona_id: "", size: "M" }), row("c", { persona_id: "erlich", size: "" })]));

  const marked = host.find("span").filter((node) => node.getAttribute("data-persona-id") !== null);
  assert.deepEqual(marked.map((node) => node.getAttribute("data-persona-id")), ["dinesh", "erlich"]);
  const meta = host.find("li").filter((node) => node.className === "goal-task").map((node) => node.find("p").find((line) => line.className === "row-meta")!.textContent);
  assert.deepEqual(meta, ["dinesh, Size S", "Size M", "erlich"]);
  stop();
});

test("the goal page links to its tasks on the Tasks page, already filtered to the goal", async () => {
  const { host, stop } = await open(detailOf({ state: "running" }, [row("a", { state: "active" }), row("b", { state: "ready" })]));

  assert.ok(links(host).some(([text, href]) => text === "Open on the Tasks page" && href === "#/tasks?goal=g1"));
  stop();
});
