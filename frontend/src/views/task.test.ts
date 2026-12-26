import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, Receipt, Review, Task, TaskPage } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { boardOf, deskOf, goal as blankGoal, run, task as blankTask } from "../testing/floorkit.ts";
import { cutsOf, drag, pairFiles, rangesIn } from "../testing/pairs.ts";
import { parseShare } from "../sharemodel.ts";
import { mountTask } from "./task.ts";

const page = installPage();

const researchTask = (extra: Partial<Task> = {}): Task =>
  blankTask("task-1", { goal_id: "g1", kind: "research", role: "researcher", state: "done", title: "Survey the libraries", commit: "f".repeat(40), record: "research/2026-11-28-survey", scope: ["ignored/**"], ...extra });

const review: Review = { commit: "f".repeat(40), files: [{ path: "report.md", kind: "added", added: 12, removed: 0 }], text: "+# report", truncated: false };

async function open(task: Task, receipts: Receipt[] = [], world: { goal?: Goal; others?: Task[] } = {}) {
  const body: TaskPage = { task, receipts, events: [], next_after: 0, more: false };
  page.reset({ "/api/v1/snapshot/task/task-1/review": () => ({ status: 200, body: review }), "/api/v1/snapshot/task/task-1": () => ({ status: 200, body }) });
  const store = new Store();
  if (world.goal) store.goals = [world.goal];
  if (world.others) store.board = boardOf([task, ...world.others]);
  const host = new TestElement("section", page.fake);
  const stop = mountTask(host as unknown as HTMLElement, store, "task-1");
  await page.settle();
  return { host, stop, store };
}

const chips = (host: TestElement) => host.find("span").filter((node) => node.className === "chip").map((node) => node.textContent);
const panels = (host: TestElement) => host.find("section").map((node) => node.getAttribute("aria-label"));

test("a published research task says published, links its record and does not say it was merged into the goal", async () => {
  const { host, stop } = await open(researchTask());

  assert.ok(chips(host).includes("Published"));
  assert.ok(chips(host).includes("Research"));
  assert.ok(panels(host).includes("Published"));
  assert.ok(!panels(host).includes("Merged"));
  const panel = host.find("section").find((node) => node.getAttribute("aria-label") === "Published")!;
  assert.ok(panel.textContent.includes("Published to Records"));
  const link = host.byId("open-in-records");
  assert.equal(link?.textContent, "Open in Records");
  assert.equal(link?.getAttribute("href"), "#/records/research/2026-11-28-survey");
  assert.ok(!/merged/i.test(host.textContent), "nothing on the page says merged");
  stop();
});

test("a research task shows its report under that name, and no scope it does not have", async () => {
  const { host, stop } = await open(researchTask());

  assert.ok(host.find("h2").some((node) => node.textContent === "Read the report"));
  assert.ok(!host.find("h2").some((node) => node.textContent === "What changed"));
  assert.ok(!host.textContent.includes("May change: ignored/**"));
  stop();
});

test("a verified research task reads Publishing and has no merged panel", async () => {
  const { host, stop } = await open(researchTask({ state: "verified", record: undefined }));

  assert.ok(chips(host).includes("Publishing"));
  assert.ok(!chips(host).includes("Merging"));
  assert.ok(!panels(host).includes("Published"));
  assert.ok(!panels(host).includes("Merged"));
  stop();
});

test("a published research task whose record is missing from the answer still says published and offers no link", async () => {
  const { host, stop } = await open(researchTask({ record: undefined }));

  assert.ok(panels(host).includes("Published"));
  assert.equal(host.byId("open-in-records"), null);
  stop();
});

test("a code task of a goal keeps its Merged panel and its What changed heading", async () => {
  const { host, stop } = await open(blankTask("task-1", { goal_id: "g1", kind: "code", state: "done", title: "Build it", commit: "e".repeat(40) }));

  assert.ok(panels(host).includes("Merged"));
  assert.ok(chips(host).includes("Merged"));
  assert.ok(host.find("h2").some((node) => node.textContent === "What changed"));
  assert.ok(host.textContent.includes("May change") || host.textContent.includes("No limit on which files it may change."));
  stop();
});

test("a task that changed a folder lists what changed in place and says nothing in it is pushed", async () => {
  const changes = { added: ["a.md"], changed: ["plan.md"], removed: [], left: 0 };
  const { host, stop } = await open(blankTask("task-1", { state: "done", title: "Write notes", bases: [{ root: "notes", commit: "m0" }], delivery: [{ root: "notes", commit: "m1", tree: "t", changes }] }));

  assert.ok(panels(host).includes("Done"));
  assert.ok(!panels(host).includes("Pushed"));
  assert.ok(host.textContent.includes("The folder notes was changed in place. Nothing in it is pushed."));
  assert.ok(host.textContent.includes("Started from the folder as it was. Changed in place: 1 added, 1 changed."));
  const files = host.find("ul").find((node) => node.className === "files")!;
  assert.deepEqual(files.find("li").map((node) => node.find("span").map((part) => part.textContent)), [["a.md", "added"], ["plan.md", "changed"]]);
  stop();
});

const buttonsOf = (host: TestElement) => host.find("button").filter((node) => !node.hidden).map((node) => node.textContent).filter((name) => name !== "Save review" && name !== "Add consult");

test("a task ready to push shows what the guard noticed on the push card and under its check, as plain lines", async () => {
  const commit = "c".repeat(40);
  const guard: Receipt = {
    id: "r1", gate: "guard", verdict: "pass", commit, started_at: "2026-12-07T00:00:00Z", ended_at: "2026-12-07T00:00:00Z",
    evidence: [{ kind: "diff", ref: "", summary: "3 files changed, with notes for the reviewer", notes: ["This task changed project.json, the file that sets the project's checks.", "This task deleted 1 protected file: limit_test.go."] }], review: null,
  };
  const { host, stop } = await open(blankTask("task-1", { state: "verified", commit, branch: "scv/task-1" }), [guard]);

  const push = host.find("section").find((node) => node.getAttribute("aria-label") === "Approve the push")!;
  assert.ok(push, String(panels(host)));
  assert.ok(push.textContent.includes("The guard noticed this in the commit. It did not stop the work, so judge it yourself:"));
  assert.deepEqual(push.find("li").map((node) => node.textContent), ["This task changed project.json, the file that sets the project's checks.", "This task deleted 1 protected file: limit_test.go."]);
  const checks = host.find("section").find((node) => node.getAttribute("aria-label") === "Checks")!;
  assert.deepEqual(checks.find("ul").filter((node) => node.getAttribute("aria-label") === "Notes for the reviewer").flatMap((node) => node.find("li")).map((node) => node.textContent), ["This task changed project.json, the file that sets the project's checks.", "This task deleted 1 protected file: limit_test.go."]);
  stop();
});

test("a task with no notes shows no guard lines on its push card", async () => {
  const commit = "c".repeat(40);
  const { host, stop } = await open(blankTask("task-1", { state: "verified", commit, branch: "scv/task-1" }));

  assert.ok(!host.textContent.includes("The guard noticed"));
  stop();
});

test("the buttons of a task are the moves the board allows: a draft is made ready or cancelled but not deferred", async () => {
  const complete = { objective: "Do it", criteria: [{ id: "c1", text: "Works" }] };
  const draft = await open(blankTask("task-1", { state: "draft", ...complete }));
  assert.deepEqual(buttonsOf(draft.host).filter((name) => name !== "Edit contract"), ["Make ready", "Cancel task"]);
  draft.stop();

  const bare = await open(blankTask("task-1", { state: "draft", objective: "", criteria: [] }));
  assert.ok(!buttonsOf(bare.host).includes("Make ready"), "the engine would refuse an incomplete contract");
  assert.ok(bare.host.textContent.includes("Add what should be true and at least one acceptance criterion with Edit contract, then make it ready."));
  assert.ok(!bare.host.textContent.includes("A draft is not visible to personas yet."));
  bare.stop();

  const ready = await open(blankTask("task-1", { state: "ready", ...complete }));
  assert.ok(buttonsOf(ready.host).includes("Defer"));
  ready.stop();

  const deferred = await open(blankTask("task-1", { state: "deferred", ...complete }));
  assert.deepEqual(buttonsOf(deferred.host), ["Bring back", "Cancel task"]);
  deferred.stop();

  const frozen = await open(blankTask("task-1", { state: "frozen", ...complete }));
  assert.deepEqual(buttonsOf(frozen.host), ["Unfreeze", "Cancel task"]);
  frozen.stop();
});

test("the Start picker offers the personas of the task's role and marks one with a live run or an active task as busy", async () => {
  const roster = [{ id: "dinesh", name: "Dinesh", role: "builder" }, { id: "bighead", name: "Big Head", role: "builder" }, { id: "carla", name: "Carla", role: "builder" }, { id: "gilfoyle", name: "Gilfoyle", role: "reviewer" }];
  const ready = blankTask("task-1", { state: "ready", title: "Rate limiter" });
  const body: TaskPage = { task: ready, receipts: [], events: [], next_after: 0, more: false };
  page.reset({ "/api/v1/snapshot/task/task-1": () => ({ status: 200, body }) });
  const store = new Store();
  store.setPersonas(roster);
  store.desk = deskOf([run("r1", "dinesh", { state: "live" }), run("r2", "carla", { state: "interrupted" })]);
  store.board = boardOf([ready, blankTask("other", { state: "active", persona_id: "bighead" })]);
  const host = new TestElement("section", page.fake);
  const stop = mountTask(host as unknown as HTMLElement, store, "task-1");
  await page.settle();

  const select = host.byId("start-task-persona")! as TestElement & { value: string };
  assert.deepEqual(select.find("option").map((option) => [option.textContent, option.attributes.has("disabled")]), [["Dinesh (busy)", true], ["Big Head (busy)", true], ["Carla", false]], "an interrupted run does not hold the persona, and a reviewer is not a builder");
  assert.equal(select.value, "carla");
  assert.notEqual((host.byId("start-task-1") as TestElement & { disabled?: boolean }).disabled, true);
  stop();
});

test("when every builder is busy or there is none, the task page's Start says so and cannot be pressed", async () => {
  const ready = blankTask("task-1", { state: "ready", title: "Rate limiter" });
  const body: TaskPage = { task: ready, receipts: [], events: [], next_after: 0, more: false };
  const cases: [{ id: string; name: string; role: string }[], string][] = [
    [[{ id: "dinesh", name: "Dinesh", role: "builder" }], "Every builder is busy. Try again when one finishes."],
    [[{ id: "gilfoyle", name: "Gilfoyle", role: "reviewer" }], "Nobody on the team has the builder role."],
  ];
  for (const [roster, said] of cases) {
    page.reset({ "/api/v1/snapshot/task/task-1": () => ({ status: 200, body }) });
    const store = new Store();
    store.setPersonas(roster);
    store.desk = deskOf([run("r1", "dinesh", { state: "live" })]);
    const host = new TestElement("section", page.fake);
    const stop = mountTask(host as unknown as HTMLElement, store, "task-1");
    await page.settle();
    assert.ok(host.textContent.includes(said));
    assert.equal((host.byId("start-task-1") as TestElement & { disabled?: boolean }).disabled, true);
    stop();
  }
});

test("a single task shows its size, work type and owner on its page, and nothing when it has none", async () => {
  const labelled = await open(blankTask("task-1", { state: "draft", size: "XL", work_type: "refactor", owner: "dinesh" }));

  assert.ok(chips(labelled.host).includes("Size XL"));
  assert.ok(chips(labelled.host).includes("Type: Refactor"));
  assert.equal(labelled.host.byId("task-owner")?.textContent, "dinesh");
  labelled.stop();

  const plain = await open(blankTask("task-1", { state: "draft" }));
  assert.ok(!chips(plain.host).some((text) => text.startsWith("Size") || text.startsWith("Type")));
  assert.equal(plain.host.byId("task-owner"), null);
  plain.stop();
});

async function pickerOf(task: Task, busy: string[]): Promise<string> {
  const roster = [{ id: "dinesh", name: "Dinesh", role: "builder" }, { id: "carla", name: "Carla", role: "builder" }, { id: "jared", name: "Jared", role: "builder" }];
  const body: TaskPage = { task, receipts: [], events: [], next_after: 0, more: false };
  page.reset({ "/api/v1/snapshot/task/task-1": () => ({ status: 200, body }) });
  const store = new Store();
  store.setPersonas(roster);
  store.desk = deskOf(busy.map((id, index) => run(`r${index}`, id, { state: "live" })));
  store.board = boardOf([task]);
  const host = new TestElement("section", page.fake);
  const stop = mountTask(host as unknown as HTMLElement, store, "task-1");
  await page.settle();
  const value = (host.byId("start-task-persona")! as TestElement & { value: string }).value;
  stop();
  return value;
}

test("the Start picker begins on the owner when they are free, and falls back to the first free builder when they are busy", async () => {
  assert.equal(await pickerOf(blankTask("task-1", { state: "ready", owner: "jared" }), []), "jared");
  assert.equal(await pickerOf(blankTask("task-1", { state: "ready", owner: "jared" }), ["jared"]), "dinesh");
  assert.equal(await pickerOf(blankTask("task-1", { state: "ready" }), []), "dinesh");
  assert.equal(await pickerOf(blankTask("task-1", { state: "changes_requested", owner: "jared", persona_id: "carla" }), []), "carla", "the persona who worked on it comes first");
});

test("the Start picker frees a builder when the run that held them ends, with no reload", async () => {
  const roster = [{ id: "dinesh", name: "Dinesh", role: "builder" }];
  const ready = blankTask("task-1", { state: "ready", persona_id: "dinesh", title: "Rate limiter" });
  const body: TaskPage = { task: ready, receipts: [], events: [], next_after: 0, more: false };
  page.reset({ "/api/v1/snapshot/task/task-1": () => ({ status: 200, body }) });
  const store = new Store();
  store.setPersonas(roster);
  store.desk = deskOf([run("r1", "dinesh", { state: "live" })]);
  store.board = boardOf([ready]);
  const host = new TestElement("section", page.fake);
  const stop = mountTask(host as unknown as HTMLElement, store, "task-1");
  await page.settle();
  assert.ok(host.textContent.includes("Every builder is busy"));

  store.desk = deskOf([run("r1", "dinesh", { state: "ended" })]);
  store.setPersonas(roster);
  await page.settle();

  assert.ok(!host.textContent.includes("Every builder is busy"));
  assert.notEqual((host.byId("start-task-1") as TestElement & { disabled?: boolean }).disabled, true);
  stop();
});

const headActions = (host: TestElement) => host.find("div").find((node) => node.className === "page-actions");
const menuOf = (host: TestElement) => host.find("details").find((node) => node.className === "more-actions");
const isPrimary = (node: TestElement) => node.className.split(" ").includes("primary");

test("the page head carries the one action that moves the task on, and every other move waits in the More menu", async () => {
  const complete = { objective: "Do it", criteria: [{ id: "c1", text: "Works" }] };
  const draft = await open(blankTask("task-1", { state: "draft", ...complete }));
  assert.deepEqual(headActions(draft.host)!.find("button").filter(isPrimary).map((node) => node.textContent), ["Make ready"]);
  assert.deepEqual(menuOf(draft.host)!.find("button").map((node) => node.textContent), ["Cancel task"]);
  assert.ok(menuOf(draft.host)!.find("button")[0].className.split(" ").includes("quiet-danger"));
  draft.stop();

  const bare = await open(blankTask("task-1", { state: "draft", objective: "", criteria: [] }));
  assert.deepEqual(headActions(bare.host)!.find("button").filter(isPrimary).map((node) => node.textContent), ["Edit contract"]);
  bare.stop();

  const ready = await open(blankTask("task-1", { state: "ready", ...complete }));
  assert.ok(headActions(ready.host)!.find("button").some((node) => node.id === "start-task-1" && isPrimary(node)));
  assert.deepEqual(menuOf(ready.host)!.find("button").map((node) => node.textContent), ["Defer", "Cancel task"]);
  ready.stop();
});

test("the delivery steps are the head action of a task ready to push, with Draft PR as the default, and the push card only explains", async () => {
  const commit = "c".repeat(40);
  const { host, stop } = await open(blankTask("task-1", { state: "verified", commit, branch: "scv/task-1" }));

  const steps = headActions(host)!.find("button").filter((node) => node.id.startsWith("deliver-task-1-"));
  assert.deepEqual(steps.map((node) => node.textContent), ["Commit", "Push", "Draft PR", "Open PR", "Merge"]);
  assert.deepEqual(steps.map((node) => isPrimary(node)), [false, false, true, false, false]);
  assert.ok(steps.every((node) => !(node as unknown as { disabled: boolean }).disabled));
  const card = host.find("section").find((node) => node.getAttribute("aria-label") === "Approve the push")!;
  assert.equal(card.find("button").length, 0);
  stop();
});

test("the review line says who chose the level and why, and a none task is named No review", async () => {
  const { host, stop } = await open(blankTask("task-1", { state: "active", review: { level: "none", by: "host", reason: "A typo in the README." } }));

  const panel = host.find("section").find((node) => node.getAttribute("aria-labelledby") === "task-review-title")!;
  assert.ok(panel.textContent.includes("No review, chosen by the host."));
  assert.ok(panel.textContent.includes("A typo in the README."));
  assert.ok(host.byId("task-review-level"));
  stop();
});

test("a verified task keeps its review line but offers no way to change it", async () => {
  const { host, stop } = await open(blankTask("task-1", { state: "verified", commit: "a".repeat(40), review: { level: "none", by: "owner", reason: "" } }));

  const panel = host.find("section").find((node) => node.getAttribute("aria-labelledby") === "task-review-title")!;
  assert.ok(panel.textContent.includes("No review, set by you."));
  assert.ok(panel.textContent.includes("No reviewer read this task."));
  assert.equal(host.byId("task-review-level"), null);
  stop();
});

const complete = { objective: "Do it", criteria: [{ id: "c1", text: "Works" }] };

async function openEditForm(task: Task) {
  const opened = await open(task);
  page.answers["/api/v1/commands"] = () => ({ status: 200, body: { result: {} } });
  opened.host.byId("edit-contract")!.fire("click");
  return opened;
}

const editForm = (host: TestElement) => host.find("form").find((form) => form.find("input").some((node) => node.getAttribute("id") === "edit-title"))!;

const sentPayload = () => {
  const sent = JSON.parse(String(page.commands()[0]?.body));
  return (sent.payload ?? sent) as Record<string, unknown>;
};

test("the edit form offers the roles of the task's kind, begins on its own and sends a new one with the contract", async () => {
  const { host, stop } = await openEditForm(blankTask("task-1", { state: "ready", role: "builder", ...complete }));

  const select = host.byId("edit-role")!;
  assert.deepEqual(select.find("option").map((node) => node.textContent), ["builder", "qa", "devops", "ux"]);
  select.value = "qa";
  page.calls = [];
  editForm(host).fire("submit");
  await page.settle();

  assert.equal(sentPayload().role, "qa");
  stop();
});

test("saving the edit form without choosing another role sends no role", async () => {
  const { host, stop } = await openEditForm(blankTask("task-1", { state: "draft", role: "", ...complete }));

  assert.equal(host.byId("edit-role")?.value, "builder");
  page.calls = [];
  editForm(host).fire("submit");
  await page.settle();

  assert.ok(!("role" in sentPayload()));
  stop();
});

test("a task that has started has no role select in its edit form", async () => {
  const { host, stop } = await openEditForm(blankTask("task-1", { state: "ready", attempts: 1, persona_id: "erlich", ...complete }));

  assert.ok(host.byId("edit-title"));
  assert.equal(host.byId("edit-role"), null);
  stop();
});

test("the engine's refusal of a role shows beside the role select, not at the foot of the form", async () => {
  const { host, stop } = await openEditForm(blankTask("task-1", { state: "ready", role: "builder", ...complete }));
  page.answers["/api/v1/commands"] = () => ({ status: 400, body: { error: { code: "invalid", field: "role", message: "a code task is built by a builder, a QA, a devops or a UX." } } });
  host.byId("edit-role")!.value = "researcher";
  editForm(host).fire("submit");
  await page.settle();

  const problem = host.byId("edit-role-problem")!;
  assert.equal(problem.hidden, false);
  assert.ok(problem.textContent.startsWith("a code task is built by"));
  stop();
});

const uxConsult = { role: "ux", ask: "Is the empty state clear?" };

const consultFormOf = (host: TestElement) => host.find("form").find((form) => form.getAttribute("aria-label") === "Add a consult")!;

const sentConsults = () => (sentPayload().consults ?? null) as { role: string; ask: string }[] | null;

test("a code task offers a role select without its own role, the host, the reviewer or a role already asked, and a one-line question", async () => {
  const { host, stop } = await open(blankTask("task-1", { state: "ready", role: "builder", kind: "code", review: { level: "light", by: "host", reason: "Small.", consults: [uxConsult] } }));

  const roles = host.byId("task-consult-role")!.find("option").map((node) => node.getAttribute("value"));
  assert.deepEqual(roles, ["architect", "researcher", "pm", "qa", "legal", "growth", "devops"]);
  assert.equal(host.byId("task-consult-count")!.textContent, "0 of 1000");
  assert.ok(host.byId("task-consult-remove-ux"));
  assert.equal(host.byId("task-consult-add")!.disabled, false, "Enter and the button both answer an empty question with the message");
  stop();
});

test("a research task and a verified task offer no consult control", async () => {
  let opened = await open(blankTask("task-1", { state: "ready", role: "researcher", kind: "research" }));
  assert.equal(host(opened).byId("task-consult-role"), null);
  opened.stop();

  opened = await open(blankTask("task-1", { state: "verified", commit: "a".repeat(40), kind: "code", review: { level: "full", by: "host", reason: "", consults: [uxConsult] } }));
  assert.equal(host(opened).byId("task-consult-role"), null);
  assert.equal(host(opened).byId("task-consult-remove-ux"), null);
  opened.stop();
});

const host = (opened: { host: TestElement }) => opened.host;

test("Add consult keeps the level and reason, adds the role with the trimmed question and says so", async () => {
  const opened = await open(blankTask("task-1", { state: "ready", role: "builder", kind: "code", review: { level: "light", by: "host", reason: "Small.", consults: [uxConsult] } }));
  page.answers["/api/v1/commands"] = () => ({ status: 200, body: { result: {} } });
  opened.host.byId("task-consult-role")!.value = "qa";
  const ask = opened.host.byId("task-consult-ask")!;
  ask.value = "  Which inputs break it?  ";
  ask.fire("input");
  assert.equal(opened.host.byId("task-consult-count")!.textContent, "22 of 1000");
  consultFormOf(opened.host).fire("submit");
  await page.settle();

  const payload = sentPayload();
  assert.deepEqual([payload.task_id, payload.level, payload.reason], ["task-1", "light", "Small."]);
  assert.deepEqual(sentConsults(), [uxConsult, { role: "qa", ask: "Which inputs break it?" }]);
  opened.stop();
});

test("a question that is empty or too long sends nothing and says why beside the question", async () => {
  const opened = await open(blankTask("task-1", { state: "ready", role: "builder", kind: "code" }));
  opened.host.byId("task-consult-ask")!.value = "x".repeat(1001);
  opened.host.byId("task-consult-ask")!.fire("input");
  assert.equal(opened.host.byId("task-consult-add")!.disabled, false);
  assert.equal(opened.host.byId("task-consult-problem")!.textContent, "The question is 1 characters too long. It takes 1000.", "shown as it is typed");
  consultFormOf(opened.host).fire("submit");
  await page.settle();
  assert.equal(page.commands().length, 0);
  assert.equal(opened.host.byId("task-consult-problem")!.textContent, "The question is 1 characters too long. It takes 1000.");
  opened.stop();
});

test("an empty question sent with Enter says what to write beside the field", async () => {
  const opened = await open(blankTask("task-1", { state: "ready", role: "builder", kind: "code" }));
  consultFormOf(opened.host).fire("submit");
  await page.settle();
  assert.equal(page.commands().length, 0);
  assert.equal(opened.host.byId("task-consult-problem")!.textContent, "Write the question the consult answers.");
  opened.stop();
});

test("Save review sends the level in the select even when the page did not redraw after the change", async () => {
  const opened = await open(blankTask("task-1", { state: "ready", role: "builder", kind: "code", review: { level: "full", by: "host", reason: "" } }));
  const select = opened.host.byId("task-review-level")!;
  select.value = "light";
  select.fire("change");
  opened.host.find("form").find((form) => form.getAttribute("aria-label") !== "Add a consult")!.fire("submit");
  await page.settle();
  assert.equal(sentPayload().level, "light");
  opened.stop();
});

test("Remove sends the list without that role and keeps the level", async () => {
  const opened = await open(blankTask("task-1", { state: "active", role: "builder", kind: "code", review: { level: "full", by: "owner", reason: "", consults: [uxConsult, { role: "qa", ask: "Edge cases?" }] } }));
  page.answers["/api/v1/commands"] = () => ({ status: 200, body: { result: {} } });
  opened.host.byId("task-consult-remove-ux")!.fire("click");
  await page.settle();

  assert.equal(sentPayload().level, "full");
  assert.deepEqual(sentConsults(), [{ role: "qa", ask: "Edge cases?" }]);
  opened.stop();
});

test("the engine's refusal shows beside the consult control", async () => {
  const opened = await open(blankTask("task-1", { state: "ready", role: "builder", kind: "code" }));
  page.answers["/api/v1/commands"] = () => ({ status: 400, body: { error: { code: "invalid", field: "consults", message: "cannot ask the task's own role." } } });
  opened.host.byId("task-consult-ask")!.value = "Anything?";
  opened.host.byId("task-consult-ask")!.fire("input");
  consultFormOf(opened.host).fire("submit");
  await page.settle();

  const problem = opened.host.byId("task-consult-problem")!;
  assert.equal(problem.hidden, false);
  assert.equal(problem.textContent, "cannot ask the task's own role.");
  assert.equal(opened.host.byId("task-consult-ask")!.value, "Anything?", "the question is kept");
  opened.stop();
});

test("the owner and the started line of the history are marked for the person card, in the same words", async () => {
  const task = blankTask("task-1", { state: "active", owner: "dinesh" });
  const body: TaskPage = { task, receipts: [], events: [{ seq: 1, type: "task.started", v: 1, at: "2026-12-03T10:00:00Z", data: { task_id: "task-1", run_id: "r", persona_id: "erlich", attempt: 1, base: "b", profile: "p" } }], next_after: 0, more: false };
  page.reset({ "/api/v1/snapshot/task/task-1": () => ({ status: 200, body }) });
  const store = new Store();
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host" }, { id: "dinesh", name: "Dinesh", role: "builder" }]);
  const host = new TestElement("section", page.fake);
  const stop = mountTask(host as unknown as HTMLElement, store, "task-1");
  await page.settle();

  const marked = host.find("span").filter((node) => node.getAttribute("data-persona-id") !== null);
  assert.deepEqual(marked.map((node) => [node.getAttribute("data-persona-id"), node.textContent]), [["erlich", "Erlich"], ["dinesh", "Dinesh"]]);
  assert.equal(host.byId("task-owner")?.textContent, "Dinesh");
  assert.ok(host.textContent.includes("Erlich started attempt 1"));
  stop();
});

test("a task in a goal's plan says its step, links the goal and lists what it waits for and what needs it", async () => {
  const item = (key: string, task_id: string) => ({ key, title: key, objective: "o", criteria: [], constraints: [], scope: [], size: "S", role: "builder", kind: "code" as const, depends_on: [], depends_on_keys: [], task_id });
  const goal = blankGoal("g1", { plan: { rationale: "", items: [item("first", "task-0"), item("second", "task-1"), item("third", "task-2")] } });
  const before = blankTask("task-0", { goal_id: "g1", title: "Lay the groundwork" });
  const after = blankTask("task-2", { goal_id: "g1", title: "Build on it", deps: ["task-1"] });
  const { host, stop } = await open(blankTask("task-1", { goal_id: "g1", deps: ["task-0"] }), [], { goal, others: [before, after] });

  const panel = host.find("section").find((node) => node.getAttribute("aria-labelledby") === "task-plan-title")!;
  assert.ok(panel.textContent.includes("Step 2 of 3 in the goal's plan."));
  const hrefs = panel.find("a").map((node) => [node.textContent, node.getAttribute("href")]);
  assert.ok(hrefs.some(([text, href]) => text === "Open the goal" && href === "#/goals/g1"));
  assert.ok(hrefs.some(([text, href]) => text === "All tasks in this goal" && href === "#/tasks?goal=g1"));
  assert.ok(hrefs.some(([text, href]) => text === "Lay the groundwork" && href === "#/tasks/task-0"));
  assert.ok(hrefs.some(([text, href]) => text === "Build on it" && href === "#/tasks/task-2"));
  stop();
});

const childrenOf = (node: TestElement) => node.find("section").filter((section) => section.getAttribute("aria-label") !== null || section.getAttribute("aria-labelledby") !== null);
const sideOf = (host: TestElement) => host.find("aside").find((node) => node.className === "record-side")!;
const mainOf = (host: TestElement) => host.find("div").find((node) => node.className === "record-main")!;

test("the task page is a main column that opens with the contract and a side card of facts, the way a record is", async () => {
  const commit = "c".repeat(40);
  const branch = "scv/add-a-version-endpoint-9c1c2b3a";
  const { host, stop } = await open(blankTask("task-1", { state: "verified", commit, branch, persona_id: "dinesh", role: "builder", attempts: 2, ...complete }));

  const layout = host.find("div").find((node) => node.className === "record")!;
  assert.deepEqual(layout.find("*").filter((node) => node === mainOf(host) || node === sideOf(host)), [mainOf(host), sideOf(host)]);
  const names = childrenOf(mainOf(host)).map((node) => node.getAttribute("aria-label") ?? node.getAttribute("aria-labelledby"));
  assert.equal(names[0], "Contract");
  assert.ok(names.indexOf("Contract") < names.indexOf("Approve the push") && names.indexOf("Approve the push") < names.indexOf("Checks"));
  assert.equal(host.find("h1").length, 1);

  const facts = sideOf(host).find("dl")[0];
  const labels = facts.find("dt").map((node) => node.textContent);
  assert.deepEqual(labels, ["Persona", "Role", "Project", "Branch", "Commit", "Attempts"]);
  const values = new Map(facts.find("div").map((row) => [row.find("dt")[0].textContent, row.find("dd")[0]]));
  assert.equal(values.get("Branch")!.find("code")[0].className, "mono");
  assert.equal(values.get("Branch")!.textContent, branch);
  assert.equal(values.get("Commit")!.textContent, commit);
  stop();
});

test("the checks of a task fold away when every one passed and nothing needs reading, and stay open when one failed", async () => {
  const commit = "c".repeat(40);
  const receipt = (gate: string, verdict: string): Receipt => ({ id: gate, gate, verdict, commit, started_at: "2026-12-07T00:00:00Z", ended_at: "2026-12-07T00:00:00Z", evidence: [{ kind: "x", ref: "", summary: `${gate} output`, notes: [] }], review: null });
  const passed = await open(blankTask("task-1", { state: "verified", commit, branch: "b" }), [receipt("build", "pass"), receipt("test", "pass")]);
  const folded = passed.host.find("section").find((node) => node.getAttribute("aria-label") === "Checks")!.find("details")[0];
  assert.equal(folded.find("summary")[0].textContent, "All 2 checks passed");
  assert.notEqual(folded.getAttribute("open"), true);
  passed.stop();

  const failed = await open(blankTask("task-1", { state: "changes_requested", commit, branch: "b" }), [receipt("build", "pass"), receipt("test", "fail")]);
  const open_ = failed.host.find("section").find((node) => node.getAttribute("aria-label") === "Checks")!.find("details")[0];
  assert.equal(open_.find("summary")[0].textContent, "2 checks");
  assert.ok(open_.getAttribute("open") === true || open_.open === true);
  failed.stop();
});

test("the edit form groups each label with its field, keeps the role in a grid and offers one primary Save", async () => {
  const { host, stop } = await openEditForm(blankTask("task-1", { state: "ready", role: "builder", ...complete }));

  const form = editForm(host);
  assert.ok(form.className.split(" ").includes("task-form"));
  assert.equal(form.find("div").filter((node) => node.className === "field").length, 6);
  assert.equal(form.find("div").filter((node) => node.className === "field-grid").length, 1);
  assert.deepEqual(form.find("button").map((node) => [node.textContent, node.className]), [["Save contract", "primary"], ["Discard changes", "quiet"]]);
  stop();
});

test("a slider on the task page stays where it was left, and on the page, when the page draws again", async () => {
  const { host, store, stop } = await open(researchTask());
  store.shareRemoved(parseShare({ id: "s1", task_id: "task-1", persona_id: "dinesh", title: "Settings", created_at: "2026-12-10T08:00:00Z", files: pairFiles(1, 1, "Settings, dark") })!);
  const [range] = rangesIn(host);
  assert.ok(range, "the task page shows the slider");
  drag(range, 20);
  range.focus();
  const cuts = cutsOf(range);
  const title = host.find("h1")[0];
  store.setPersonas([{ id: "dinesh", name: "Dinesh", role: "builder" }]);
  assert.notEqual(host.find("h1")[0], title, "the page did draw again");
  assert.equal(rangesIn(host)[0], range);
  assert.equal(range.value, "20");
  assert.equal(cutsOf(range), cuts);
  assert.equal(page.fake.activeElement, range);
  stop();
});
