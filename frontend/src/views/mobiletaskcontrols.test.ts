import assert from "node:assert/strict";
import { test } from "node:test";

import type { Run, Task } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, run, task, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { parseShare } from "../sharemodel.ts";
import { cutsOf, drag, pairFiles, rangesIn } from "../testing/pairs.ts";
import { createMobileTask } from "./mobiletask.ts";

const page = installPage();

const screenFor = (tasks: Task[], runs: Run[] = []) => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { task: {}, note: "" } } }) });
  const store = new Store();
  store.setPersonas(team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\tbuilder"));
  store.load(deskOf(runs), null, { board: boardOf(tasks), usage: {} as never, goals: [] });
  const screen = createMobileTask(store, tasks[0]!.id);
  screen.render();
  const node = screen.node as unknown as TestElement;
  const buttons = () => node.find("button").map((button) => button.textContent);
  const press = async (label: string) => {
    node.find("button").find((button) => button.textContent === label)!.click();
    await page.settle();
  };
  const sent = () => page.commands().map((call) => JSON.parse(String(call.body)));
  return { screen, node, buttons, press, sent, store };
};

test("a ready task offers Edit contract, Start task, Defer and Cancel task, and Defer sends task.defer", async () => {
  const { screen, buttons, press, sent } = screenFor([task("t1", { state: "ready" })]);
  assert.deepEqual(buttons(), ["Edit contract", "Start task", "Defer", "Cancel task"]);
  await press("Defer");
  assert.deepEqual(sent(), [{ type: "task.defer", payload: { task_id: "t1" } }]);
  screen.stop();
});

test("Start task sends the persona picked in the list", async () => {
  const { screen, node, press, sent } = screenFor([task("t1", { state: "ready" })]);
  const select = node.find("select").find((candidate) => candidate.id === "mobile-start-persona")!;
  assert.deepEqual(select.find("option").map((option) => option.textContent), ["Dinesh", "Gilfoyle"]);
  select.value = "gilfoyle";
  select.fire("change");
  await press("Start task");
  assert.deepEqual(sent(), [{ type: "task.start", payload: { task_id: "t1", persona_id: "gilfoyle" } }]);
  screen.stop();
});

test("the persona picked stays picked when the screen draws again", () => {
  const { screen, node } = screenFor([task("t1", { state: "ready" })]);
  const first = node.find("select").find((candidate) => candidate.id === "mobile-start-persona")!;
  first.value = "gilfoyle";
  first.fire("change");
  screen.render();
  assert.equal(node.find("select").find((candidate) => candidate.id === "mobile-start-persona")!.value, "gilfoyle");
  screen.stop();
});

test("a task sent back by the checks offers Start again, and says it retries by itself", () => {
  const { screen, node, buttons } = screenFor([task("t1", { state: "changes_requested", persona_id: "dinesh" })]);
  assert.ok(buttons().includes("Start again"));
  assert.ok(node.textContent.includes("sent back automatically up to three attempts"));
  screen.stop();
});

test("when every builder is busy the task cannot start and says why", () => {
  const { screen, node, buttons } = screenFor([task("t1", { state: "ready" })], [run("r1", "dinesh"), run("r2", "gilfoyle")]);
  const start = node.find("button").find((button) => button.textContent === "Start task")!;
  assert.equal(start.disabled, true);
  assert.ok(node.textContent.includes("Every builder is busy"));
  assert.ok(buttons().includes("Cancel task"));
  screen.stop();
});

test("a draft with no criteria points at Edit contract; once it has them it offers Make ready, which sends task.ready", async () => {
  const bare = screenFor([task("t1", { state: "draft", objective: "", criteria: [] })]);
  assert.deepEqual(bare.buttons(), ["Edit contract", "Cancel task"]);
  assert.ok(bare.node.textContent.includes("Add what should be true"));
  bare.screen.stop();

  const full = screenFor([task("t1", { state: "draft", criteria: [{ id: "c1", text: "It works" }] })]);
  assert.deepEqual(full.buttons(), ["Make ready", "Edit contract", "Cancel task"]);
  await full.press("Make ready");
  assert.deepEqual(full.sent(), [{ type: "task.ready", payload: { task_id: "t1" } }]);
  full.screen.stop();
});

test("a deferred task offers Bring back and Cancel task", async () => {
  const { screen, buttons, press, sent } = screenFor([task("t1", { state: "deferred" })]);
  assert.deepEqual(buttons(), ["Bring back", "Cancel task"]);
  await press("Bring back");
  assert.deepEqual(sent(), [{ type: "task.undefer", payload: { task_id: "t1" } }]);
  screen.stop();
});

test("a working task offers Stop, and Resume only when its run is asleep", async () => {
  const live = screenFor([task("t1", { state: "active", persona_id: "dinesh", run_id: "r1" })], [run("r1", "dinesh")]);
  assert.deepEqual(live.buttons(), ["Stop"]);
  await live.press("Stop");
  assert.deepEqual(live.sent(), [{ type: "task.stop", payload: { task_id: "t1" } }]);
  live.screen.stop();

  const asleep = screenFor([task("t1", { state: "active", persona_id: "dinesh", run_id: "r1" })], [run("r1", "dinesh", { state: "hibernated" })]);
  assert.deepEqual(asleep.buttons(), ["Resume", "Stop"]);
  await asleep.press("Resume");
  assert.deepEqual(asleep.sent(), [{ type: "task.resume", payload: { task_id: "t1" } }]);
  asleep.screen.stop();
});

test("a task whose check stopped offers Check again and names the check", async () => {
  const { screen, node, buttons, press, sent } = screenFor([task("t1", { state: "verifying", attention: "stalled", stalled: "tests" })]);
  assert.ok(buttons().includes("Check again"));
  assert.ok(node.textContent.includes("check stopped before it gave an answer"));
  await press("Check again");
  assert.deepEqual(sent(), [{ type: "task.recheck", payload: { task_id: "t1" } }]);
  screen.stop();
});

test("Cancel task sends task.cancel", async () => {
  const { screen, press, sent } = screenFor([task("t1", { state: "ready" })]);
  await press("Cancel task");
  assert.deepEqual(sent(), [{ type: "task.cancel", payload: { task_id: "t1" } }]);
  screen.stop();
});

const shareOf = (id: string, at: string, label: string, extra: Record<string, unknown> = {}) => parseShare({ id, task_id: "t1", persona_id: "dinesh", title: label, created_at: at, files: [{ n: 1, name: "notes.md", kind: "markdown", media: "text/markdown", size: 1, hash: "h", table: false, url: `/shared/${id}/1/notes.md` }, ...pairFiles(2, 1, label).map((file) => ({ ...file, url: `/shared/${id}/${file.n}/${file.name}` }))], ...extra })!;
const pairsSection = (node: TestElement) => node.find("section").find((section) => section.getAttribute("aria-label") === "Before and after" && !section.hidden);

test("the phone task page shows the task's pairs, newest share first, and no section without one", () => {
  const { screen, node, store } = screenFor([task("t1", { state: "ready" })]);
  assert.equal(pairsSection(node), undefined);
  store.shareRemoved(shareOf("old", "2026-12-10T08:00:00Z", "Older"));
  store.shareRemoved(shareOf("new", "2026-12-10T09:00:00Z", "Newer"));
  screen.render();
  const section = pairsSection(node)!;
  assert.deepEqual(rangesIn(section).map((range) => range.getAttribute("aria-label")), ["Newer, before and after", "Older, before and after"]);
  assert.equal(section.find("a").length, 0);
  store.shareRemoved(shareOf("old", "2026-12-10T08:00:00Z", "Older", { removed_at: "2026-12-10T10:00:00Z" }));
  store.shareRemoved(shareOf("new", "2026-12-10T09:00:00Z", "Newer", { removed_at: "2026-12-10T10:00:00Z" }));
  screen.render();
  assert.equal(pairsSection(node), undefined);
  screen.stop();
});

test("a slider on the phone task page stays where it was left, and on the page, when the page draws again", () => {
  const { screen, node, store } = screenFor([task("t1", { state: "ready" })]);
  store.shareRemoved(shareOf("old", "2026-12-10T08:00:00Z", "Older"));
  screen.render();
  const [range] = rangesIn(node);
  drag(range!, 20);
  range!.focus();
  const cuts = cutsOf(range!);
  store.shareRemoved(shareOf("new", "2026-12-10T09:00:00Z", "Newer"));
  screen.render();
  assert.equal(rangesIn(node)[1], range);
  assert.equal(range!.value, "20");
  assert.equal(cutsOf(range!), cuts);
  assert.equal(page.fake.activeElement, range);
  screen.stop();
});

test("a pair opened full size from the phone task page downloads by link, with nothing saved on the Mac", () => {
  const { screen, node, store } = screenFor([task("t1", { state: "ready" })]);
  store.shareRemoved(shareOf("old", "2026-12-10T08:00:00Z", "Older"));
  screen.render();
  node.find("button").find((button) => button.textContent === "Open the before picture")!.fire("click");
  const dialog = page.body.find("dialog").at(-1)!;
  assert.equal(dialog.find("button").some((button) => button.className === "lightbox-save"), false);
  assert.ok(dialog.find("a").some((link) => link.className.includes("lightbox-save")));
  screen.stop();
});
