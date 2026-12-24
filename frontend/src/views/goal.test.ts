import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, GoalDetail, GoalTaskDetail, PullPhase } from "../api.ts";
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
  assert.ok(items[0].textContent.includes("Published to Records."));
  assert.deepEqual(items[0].find("a").map((node) => node.getAttribute("href")), ["#/tasks/task-survey", "#/records/research/2026-11-28-survey"]);
  assert.ok(items[1].textContent.includes("cccccccc"), "the code task keeps its commit");
  assert.ok(chips(host).includes("2 of 2 done: 1 merged, 1 published"));
  stop();
});

test("a goal of code only keeps the words it had", async () => {
  const { host, stop } = await open(detailOf({ state: "ready_to_ship" }, [row("a"), row("b")], shipCard([{ id: "task-a", title: "Task a", commit: "d".repeat(40) }, { id: "task-b", title: "Task b", commit: "e".repeat(40) }])));

  const ship = host.find("section").find((node) => node.getAttribute("aria-label") === "Approve the push")!;
  assert.ok(ship.textContent.includes("Every task is merged into scv/goal-g1. Pick how far to take"));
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

test("a running goal of research alone counts its tasks as published", async () => {
  const { host, stop } = await open(detailOf({ state: "running" }, [research("survey", { state: "active", record: "" }), research("compare", { state: "ready", record: "" })]));

  const meter = host.find("progress")[0];
  assert.equal(meter.getAttribute("aria-label"), "Tasks published");
  assert.deepEqual(host.find("span").filter((node) => node.textContent === "Publishing" || node.textContent === "Published").length, 0);
  stop();
});

test("a running goal of research and code reads Publishing for its verified research task", async () => {
  const { host, stop } = await open(detailOf({ state: "running" }, [research("survey", { state: "verified", record: "" }), row("limiter", { state: "active" })]));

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

async function openPushed(phase: PullPhase) {
  const detail = detailOf({ state: "shipped", landings: [{ root: "repo", branch: "scv/compare-the-libraries-g1", pushed: true, pull_request: "https://github.com/acme/demo/pull/1", compare: "" }] }, [row("limiter")], shipCard([{ id: "task-limiter", title: "Task limiter", commit: "c".repeat(40) }]));
  page.reset({
    "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }),
    "/api/v1/snapshot/goal-pull-requests/": () => ({ status: 200, body: { pull_requests: [{ root: "repo", address: "https://github.com/acme/demo/pull/1", phase }] } }),
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: null } }),
  });
  const host = new TestElement("section", page.fake);
  const stop = mountGoal(host as unknown as HTMLElement, new Store(), "g1");
  await page.settle();
  return { host, stop };
}

const labelsOf = (host: TestElement) => host.find("button").map((node) => node.textContent);

const stageLabels = ["Commit", "Push", "Draft PR", "Open PR", "Merge"];
const stepsOf = (host: TestElement) => host.find("button").filter((node) => stageLabels.includes(node.textContent));
const disabledOf = (host: TestElement) => stepsOf(host).map((node) => (node as unknown as { disabled: boolean }).disabled);

test("a goal with a draft pull request has the first three steps spent, and Open PR sends goal.ship with that stage", async () => {
  const { host, stop } = await openPushed("draft");

  assert.deepEqual(stepsOf(host).map((node) => node.textContent), stageLabels);
  assert.deepEqual(disabledOf(host), [true, true, true, false, false]);
  assert.ok(chips(host).includes("Draft"));
  stepsOf(host)[3].fire("click");
  await page.settle();
  assert.deepEqual(page.commands().map((call) => JSON.parse(String(call.body))), [{ type: "goal.ship", payload: { goal_id: "g1", stage: "open_pr" } }]);
  stop();
});

test("a goal whose pull request is open for review has only Merge left, and Merge sends goal.ship with the merged stage", async () => {
  const { host, stop } = await openPushed("open");

  assert.deepEqual(disabledOf(host), [true, true, true, true, false]);
  stepsOf(host)[4].fire("click");
  await page.settle();
  assert.deepEqual(page.commands().map((call) => JSON.parse(String(call.body))), [{ type: "goal.ship", payload: { goal_id: "g1", stage: "merged" } }]);
  stop();
});

test("a merged pull request says so, has no step left to offer and keeps the browser button", async () => {
  const { host, stop } = await openPushed("merged");

  assert.deepEqual(stepsOf(host), []);
  assert.ok(chips(host).includes("Merged"));
  assert.ok(labelsOf(host).includes("Open in browser"));
  stop();
});

test("when the host cannot say where the pull request stands, the goal counts as a draft and keeps the browser button", async () => {
  const { host, stop } = await openPushed("unknown");

  assert.deepEqual(disabledOf(host), [true, true, true, false, false]);
  assert.ok(labelsOf(host).includes("Open in browser"));
  stop();
});

test("a goal that was only committed locally can still push, open a pull request and merge", async () => {
  const detail = detailOf({ state: "shipped", landings: [{ root: "repo", branch: "scv/goal-g1", pushed: false, pull_request: "", compare: "" }] }, [row("limiter")]);
  page.reset({ "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }), "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: null } }) });
  const host = new TestElement("section", page.fake);
  const stop = mountGoal(host as unknown as HTMLElement, new Store(), "g1");
  await page.settle();

  assert.deepEqual(disabledOf(host), [true, false, false, false, false]);
  stepsOf(host)[1].fire("click");
  await page.settle();
  assert.deepEqual(page.commands().map((call) => JSON.parse(String(call.body))), [{ type: "goal.ship", payload: { goal_id: "g1", stage: "pushed" } }]);
  stop();
});

test("the decision on a proposed plan is a group of its own, after the plan and the question, so the stylesheet can keep it in view", async () => {
  const item = (key: string) => ({ key, title: key, objective: "o", criteria: [], constraints: [], scope: [], size: "S", role: "builder", kind: "code" as const, depends_on: [], depends_on_keys: [], task_id: "" });
  const { host, stop } = await open(detailOf({ state: "proposed", plan: { rationale: "", items: [item("a"), item("b")] } }, []));

  const bar = host.find("div").find((node) => node.getAttribute("aria-label") === "Plan decision")!;
  assert.ok(bar.className.split(" ").includes("decision-bar"));
  assert.equal(bar.getAttribute("role"), "group");
  assert.deepEqual(bar.find("button").map((node) => node.textContent), ["Approve plan", "Send back with a note", "Cancel goal"]);
  const sections = host.find("section").map((node) => node.getAttribute("aria-label"));
  assert.ok(sections.indexOf("The plan") < sections.indexOf("Decide on the plan"));
  assert.equal(host.find("section").find((node) => node.getAttribute("aria-label") === "Decide on the plan")!.find("button").length, 0);
  stop();
});

test("a task that waits for another shows the title in a clipped chip that carries the full title", async () => {
  const long = "Wire the version endpoint into the health check so the dashboard can show it";
  const { host, stop } = await open(detailOf({ state: "running" }, [row("a", { title: long, state: "done" }), row("b", { deps: ["task-a"], state: "ready" })]));

  const clipped = host.find("span").find((node) => node.className === "chip chip-clip")!;
  assert.equal(clipped.getAttribute("title"), long);
  assert.equal(clipped.find("span").filter((node) => node.className === "chip-text")[0].textContent, long);
  stop();
});

const longLine = "Add a version endpoint to the public API so that deploy tooling can read the running build and compare it with the release notes";

test("a long first line makes a clamped heading with the whole line in its title and in The goal section, and a short one-line brief has no such section", async () => {
  const long = await open(detailOf({ state: "running", brief: `${longLine}\nAnd a test.` }, [row("a", { state: "active" })]));

  const heading = long.host.find("h1")[0];
  assert.ok(heading.textContent.endsWith("…"));
  assert.ok(heading.textContent.length < longLine.length);
  assert.equal(heading.getAttribute("title"), longLine);
  const section = long.host.find("section").find((node) => node.getAttribute("aria-label") === "The goal")!;
  assert.ok(section.textContent.includes(longLine));
  assert.equal(long.host.find("header")[0].className, "page-head");
  long.stop();

  const short = await open(detailOf({ state: "running", brief: "Compare the libraries" }, [row("a", { state: "active" })]));
  assert.equal(short.host.find("h1")[0].textContent, "Compare the libraries");
  assert.equal(short.host.find("h1")[0].getAttribute("title"), null);
  assert.equal(short.host.find("section").filter((node) => node.getAttribute("aria-label") === "The goal").length, 0);
  short.stop();
});

test("a single long line is shown whole below its clamped heading", async () => {
  const { host, stop } = await open(detailOf({ state: "running", brief: longLine }, [row("a", { state: "active" })]));

  assert.ok(host.find("section").find((node) => node.getAttribute("aria-label") === "The goal")!.textContent.includes(longLine));
  stop();
});

test("branch names are set in the monospace face wherever the page names them", async () => {
  const { host, stop } = await open(detailOf({ state: "ready_to_ship", branch: "scv/add-a-version-endpoint-9c1c2b3a" }, [row("limiter")], shipCard([{ id: "task-limiter", title: "Task limiter", commit: "c".repeat(40) }])));

  const names = host.find("code").filter((node) => node.className === "mono branch-name");
  assert.deepEqual(names.map((node) => node.textContent), ["scv/add-a-version-endpoint-9c1c2b3a"]);
  stop();
});

test("the Pushed panel names the pushed branch in the monospace face", async () => {
  const { host, stop } = await open(detailOf({ state: "shipped", landings: [{ root: "repo", branch: "scv/add-a-version-endpoint-9c1c2b3a", pushed: true, pull_request: "", compare: "" }] }, [row("limiter")]));

  const panel = host.find("section").find((node) => node.getAttribute("aria-label") === "Pushed")!;
  assert.deepEqual(panel.find("code").map((node) => [node.className, node.textContent]), [["mono branch-name", "scv/add-a-version-endpoint-9c1c2b3a"]]);
  assert.ok(panel.textContent.includes("Branch scv/add-a-version-endpoint-9c1c2b3a is on origin."));
  stop();
});

test("the goal page has its title, project and numbers while it loads, from the goal the list already holds", async () => {
  const detail = detailOf({ state: "running", brief: "Compare the libraries" }, [row("a", { state: "active" })]);
  page.reset({ "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }) });
  const store = new Store();
  store.goals = [detail.goal];
  const host = new TestElement("section", page.fake);
  const stop = mountGoal(host as unknown as HTMLElement, store, "g1");
  const head = () => [host.find("p")[0].textContent, host.find("header")[0].textContent];

  const loading = head();
  await page.settle();

  assert.ok(loading[1].startsWith("Compare the libraries"));
  assert.deepEqual(head(), loading);
  stop();
});

test("the goal page names the issue the goal came from and opens it on the Mac, and a goal without one says nothing", async () => {
  const from = { address: "https://github.com/o/r/issues/7", repo: "o/r", number: 7 };
  const named = await open(detailOf({ state: "running", issue: from }, [row("limiter")]));
  const line = named.host.find("p").find((node) => node.className === "goal-issue")!;
  assert.equal(line.textContent, "Issueo/r#7");
  assert.equal(line.find("button")[0]!.getAttribute("aria-label"), "o/r#7, opens github.com");
  named.stop();

  const bare = await open(detailOf({ state: "running" }, [row("limiter")]));
  assert.equal(bare.host.find("p").some((node) => node.className === "goal-issue"), false);
  bare.stop();
});

async function scheduled(schedules: unknown[]) {
  const detail = detailOf({ state: "shipped", schedule_id: "s1" }, [row("limiter")]);
  page.reset({
    "/api/v1/snapshot/goal/": () => ({ status: 200, body: detail }),
    "/api/v1/snapshot/schedules": () => ({ status: 200, body: { as_of_seq: 1, signals_folder: "/s", schedules } }),
  });
  const host = new TestElement("section", page.fake);
  const stop = mountGoal(host as unknown as HTMLElement, new Store(), "g1");
  await page.settle();
  return { host, stop };
}

test("a goal a schedule started names that schedule and links to it", async () => {
  const { host, stop } = await scheduled([{ id: "s1", name: "Error watch" }]);
  assert.deepEqual(links(host).filter(([, href]) => href === "#/schedules/s1"), [["Error watch", "#/schedules/s1"]]);
  stop();
});

test("a goal whose schedule is gone says Removed and links nowhere", async () => {
  const { host, stop } = await scheduled([]);
  assert.ok(host.textContent.includes("ScheduleRemoved"));
  assert.deepEqual(links(host).filter(([, href]) => href === "#/schedules/s1"), []);
  stop();
});
