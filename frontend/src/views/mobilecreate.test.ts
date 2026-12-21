import assert from "node:assert/strict";
import { test } from "node:test";

import type { EditResult, RecordDetail, RecordEdit, RecordHeader } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, goal, room, task, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createMobileEditRecord, createMobileEditTask } from "./mobileedit.ts";
import { createMobileNewGoal, createMobileNewRoom, createMobileNewTask } from "./mobilenew.ts";
import { createMobileRecord } from "./mobilerecord.ts";
import { createMobileRooms } from "./mobilerooms.ts";
import { createMobileTask } from "./mobiletask.ts";
import { createMobileWork } from "./mobilework.ts";

const page = installPage();
const hash = () => (globalThis as unknown as { window: { location: { hash: string } } }).window.location.hash;
type Control = TestElement & { value: string; disabled: boolean };

const storeWith = (capabilities = ["goal.submit", "task.create", "room.open", "record.edit"], tasks = [task("t1", { state: "ready", title: "Rate limit", objective: "Return 429", criteria: [{ id: "c1", text: "Over the limit gets 429" }], constraints: ["No new deps"], scope: ["internal/**"] })]) => {
  page.reset({});
  (globalThis as unknown as { window: { location: { hash: string } } }).window.location.hash = "";
  const store = new Store();
  store.setCapabilities(capabilities);
  store.setPersonas(team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\treviewer\ncarla\tCarla\tbuilder"));
  store.load(deskOf([]), null, { board: boardOf(tasks), usage: {} as never, goals: [goal("g1")], rooms: { as_of_seq: 1, rooms: [room("a")] } });
  return store;
};

const control = (view: { node: HTMLElement }, id: string) => (view.node as unknown as TestElement).byId(id) as Control;
const submit = async (view: { node: HTMLElement }) => {
  (view.node as unknown as TestElement).find("form")[0]!.fire("submit");
  await page.settle();
};
const alerts = (view: { node: HTMLElement }) => (view.node as unknown as TestElement).find("p").filter((node) => node.getAttribute("role") === "alert" && !node.hidden).map((node) => node.textContent);
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });

test("Work offers a button to start a goal or a task, which goes to the form and is off when the engine does not allow it", () => {
  const store = storeWith();
  for (const [part, label, target] of [["goals", "New goal", "#/new/goal"], ["tasks", "New task", "#/new/task"]] as const) {
    const work = createMobileWork(store, part);
    work.render();
    const button = control(work, "mobile-work-new");
    assert.equal(button.getAttribute("aria-label"), label);
    assert.equal(button.textContent, "");
    assert.equal(button.disabled, false);
    button.fire("click");
    assert.equal(hash(), target);
  }
  const locked = createMobileWork(storeWith([]), "goals");
  locked.render();
  assert.equal(control(locked, "mobile-work-new").disabled, true);
});

test("a new goal asks for the project and the goal, refuses an empty goal with the reason, and goes to the goal it created", async () => {
  const store = storeWith();
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { result: goal("g9") } }) });
  const view = createMobileNewGoal(store);
  view.render();
  assert.equal((view.node as unknown as TestElement).find("h1")[0]!.textContent, "New goal");
  assert.deepEqual((control(view, "mobile-goal-project") as TestElement).find("option").map((option) => option.textContent), ["Demo"]);

  await submit(view);
  assert.deepEqual(alerts(view), ["Write the goal first, so the host has something to plan."]);
  assert.equal(page.commands().length, 0);

  control(view, "mobile-goal-project").value = "p";
  control(view, "mobile-goal-brief").value = "  Add a /version endpoint  ";
  await submit(view);
  assert.deepEqual(sent().map((call) => [call.type, call.payload]), [["goal.submit", { project_id: "p", brief: "Add a /version endpoint" }]]);
  assert.equal(hash(), "#/goal/g9");
});

test("a new goal says to add a project first when there is none", () => {
  const store = storeWith();
  store.load(deskOf([]), null, { board: { as_of_seq: 1, projects: [], tasks: [] }, usage: {} as never, goals: [] });
  const view = createMobileNewGoal(store);
  view.render();
  const note = (view.node as unknown as TestElement).find("p").find((node) => node.textContent.startsWith("Add a project first"))!;
  assert.equal(note.hidden, false);
  assert.equal(note.find("a")[0]!.getAttribute("href"), "#/projects");
  assert.equal(control(view, "mobile-goal-project").disabled, false);
});

test("a new task sends the contract with one line per criterion and only the labels that were chosen, then goes to the task", async () => {
  const store = storeWith();
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { result: task("t9", { title: "Add a limit" }) } }) });
  const view = createMobileNewTask(store);
  view.render();
  control(view, "task-project").value = "p";
  control(view, "task-title").value = "Add a limit";
  control(view, "task-objective").value = "Over the limit gets 429";
  control(view, "task-criteria").value = "Returns 429\n\nThe limit is configurable";
  control(view, "task-size").value = "S";
  await submit(view);

  assert.deepEqual(sent().map((call) => [call.type, call.payload]), [
    ["task.create", { project_id: "p", title: "Add a limit", objective: "Over the limit gets 429", criteria: ["Returns 429", "The limit is configurable"], constraints: [], scope: [], size: "S" }],
  ]);
  assert.equal(hash(), "#/task/t9");
});

test("a refused new task keeps what was typed and says why", async () => {
  const store = storeWith();
  page.reset({ "/api/v1/commands": () => ({ status: 400, body: { error: { code: "invalid", message: "invalid: criteria needs at least one line" } } }) });
  const view = createMobileNewTask(store);
  view.render();
  control(view, "task-project").value = "p";
  control(view, "task-title").value = "Add a limit";
  await submit(view);
  assert.deepEqual(alerts(view), ["criteria needs at least one line"]);
  assert.equal(control(view, "task-title").value, "Add a limit");
  assert.equal(hash(), "");
});

test("a new war room offers everyone but the host, sends the pair in order and goes to the room", async () => {
  const store = storeWith();
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { result: room("r9") } }) });
  const view = createMobileNewRoom(store);
  view.render();
  assert.deepEqual((control(view, "room-first") as TestElement).find("option").map((option) => option.textContent), ["Pick a persona", "Dinesh, builder", "Gilfoyle, reviewer", "Carla, builder"]);

  await submit(view);
  assert.deepEqual(alerts(view), ["Pick two personas."]);

  control(view, "room-first").value = "gilfoyle";
  control(view, "room-second").value = "dinesh";
  control(view, "room-topic").value = "Who owns the limiter";
  await submit(view);
  assert.deepEqual(sent().map((call) => [call.type, call.payload]), [["room.open", { persona_ids: ["gilfoyle", "dinesh"], topic: "Who owns the limiter" }]]);
  assert.equal(hash(), "#/room/r9");
});

test("the war rooms list offers to open one", () => {
  const rooms = createMobileRooms(storeWith());
  rooms.render();
  const button = control(rooms, "mobile-room-new");
  assert.equal(button.textContent, "Open a war room");
  button.fire("click");
  assert.equal(hash(), "#/new/room");
  const locked = createMobileRooms(storeWith([]));
  locked.render();
  assert.equal(control(locked, "mobile-room-new").disabled, true);
});

test("a task that can still be edited shows Edit contract, and a started one does not", () => {
  const ready = createMobileTask(storeWith(), "t1");
  ready.render();
  const button = control(ready, "mobile-task-edit");
  assert.equal(button.textContent, "Edit contract");
  button.fire("click");
  assert.equal(hash(), "#/edit/task/t1");

  const started = createMobileTask(storeWith(undefined, [task("t1", { state: "active" })]), "t1");
  started.render();
  assert.equal(control(started, "mobile-task-edit"), null);
});

test("editing a contract starts from what the task has, saves the lines, and returns to the task", async () => {
  const store = storeWith();
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { result: task("t1") } }) });
  const view = createMobileEditTask(store, "t1");
  view.render();
  assert.equal(control(view, "edit-title").value, "Rate limit");
  assert.equal(control(view, "edit-criteria").value, "Over the limit gets 429");
  assert.equal(control(view, "edit-scope").value, "internal/**");

  control(view, "edit-objective").value = "Return 429 with Retry-After";
  control(view, "edit-constraints").value = "No new deps\nKeep signatures";
  await submit(view);

  const [call] = sent();
  assert.equal(call!.type, "task.edit");
  assert.deepEqual(call!.payload, { task_id: "t1", title: "Rate limit", objective: "Return 429 with Retry-After", criteria: ["Over the limit gets 429"], constraints: ["No new deps", "Keep signatures"], scope: ["internal/**"] });
  assert.equal(hash(), "#/task/t1");
});

test("a later change to the board does not wipe a contract being typed", () => {
  const store = storeWith();
  const view = createMobileEditTask(store, "t1");
  view.render();
  control(view, "edit-title").value = "Half typed";
  view.render();
  assert.equal(control(view, "edit-title").value, "Half typed");
});

test("a task past editing, or one that is gone, shows that instead of a form", () => {
  const started = createMobileEditTask(storeWith(undefined, [task("t1", { state: "active" })]), "t1");
  started.render();
  assert.equal(control(started, "edit-title"), null);
  assert.match((started.node as unknown as TestElement).textContent, /can't be edited now/);
  const gone = createMobileEditTask(storeWith(), "nope");
  gone.render();
  assert.equal((gone.node as unknown as TestElement).find("h1")[0]!.textContent, "Task not found");
});

const recordId = "decisions/2026-11-28-rate-limit";
const header: RecordHeader = {
  id: recordId, type: "decision", title: "Add a rate limit", author: "erlich", decided_by: "owner", item: "g1", run: "", project: "p", status: "accepted",
  created: "2026-11-28T12:00:00Z", updated: "2026-11-28T12:00:00Z", readable: true, problem: "", untrusted: false,
};
const detail = (over: Partial<RecordDetail> = {}): RecordDetail => ({ record: header, body: "Ship it on Friday.", base_hash: "a".repeat(64), editable: true, links: [], backlinks: [], history: [], history_problem: "", sources: [], ...over });

test("a record shows Edit record only when it can be edited and the engine allows it", async () => {
  const editable = createMobileRecord(storeWith(), recordId, async () => detail());
  await page.settle();
  const button = control(editable, "mobile-record-edit");
  button.fire("click");
  assert.equal(hash(), "#/edit/record/decisions/2026-11-28-rate-limit");

  const locked = createMobileRecord(storeWith(), recordId, async () => detail({ editable: false }));
  await page.settle();
  assert.equal(control(locked, "mobile-record-edit"), null);
  const noRight = createMobileRecord(storeWith([]), recordId, async () => detail());
  await page.settle();
  assert.equal(control(noRight, "mobile-record-edit"), null);
});

test("editing a record opens the shared editor on its text, saves with its base hash, and returns to the record", async () => {
  const saved: RecordEdit[] = [];
  const result: EditResult = { id: recordId, base_hash: "e".repeat(64), updated: "2026-11-29T09:00:00Z", revision: null, uncommitted: "" };
  const view = createMobileEditRecord(storeWith(), recordId, async () => detail(), async (edit) => {
    saved.push(edit);
    return result;
  });
  await page.settle();
  assert.equal((view.node as unknown as TestElement).find("h1")[0]!.textContent, "Add a rate limit");
  assert.equal(control(view, "record-edit-body").value, "Ship it on Friday.");

  control(view, "record-edit-body").value = "Ship it on Monday.";
  control(view, "record-edit-body").fire("input");
  control(view, "record-edit-save").fire("click");
  await page.settle();

  assert.deepEqual(saved, [{ id: recordId, base_hash: "a".repeat(64), title: "Add a rate limit", body: "Ship it on Monday." }]);
  assert.equal(hash(), "#/record/decisions/2026-11-28-rate-limit");
  view.stop();
});

test("cancelling an untouched record edit goes back to the record, and a record that cannot be edited shows no editor", async () => {
  const view = createMobileEditRecord(storeWith(), recordId, async () => detail());
  await page.settle();
  control(view, "record-edit-cancel").fire("click");
  assert.equal(hash(), "#/record/decisions/2026-11-28-rate-limit");
  view.stop();

  const locked = createMobileEditRecord(storeWith(), recordId, async () => detail({ editable: false }));
  await page.settle();
  assert.equal(control(locked, "record-edit-body"), null);
  assert.match((locked.node as unknown as TestElement).textContent, /can't be edited/);
  locked.stop();
});
