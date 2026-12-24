import assert from "node:assert/strict";
import { test } from "node:test";

import { mayLeave } from "../leaveguard.ts";
import type { Schedule } from "../schedulesmodel.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountScheduleForm } from "./scheduleform.ts";

const page = installPage();

const schedule: Schedule = {
  id: "s1", name: "Error watch", every: 15, path: "/s/errors.jsonl", rules: [{ measure: "count", where: "level=error", operator: ">=", number: 3 }], match: "all", repeat: "once", action: "tell", instructions: "Look.",
  on: true, made_by: "owner", state: "waiting", failure: "", next_at: null, last_check_at: null, last_run_at: null, last_goal: "", readings: null,
};

const ok = () => ({ status: 200, body: { accepted: true, result: {} } });
const reading = { rules: [{ value: 4, holds: true }], lines: 4, skipped: 0, holds: true };

async function open(id = "s1", given: Schedule = schedule, store = new Store()) {
  let listed = given;
  page.reset({
    "/api/v1/snapshot/schedules": () => ({ status: 200, body: { as_of_seq: 10, signals_folder: "/s", schedules: [listed] } }),
    "/api/v1/schedules/preview": () => ({ status: 200, body: reading }),
    "/api/v1/commands": ok,
  });
  window.location.hash = "";
  const host = new TestElement("section", page.fake);
  page.body.append(host);
  const stop = mountScheduleForm(host as unknown as HTMLElement, store, id);
  await page.settle();
  const form = () => host.find("form")[0]!;
  const field = (name: string) => host.byId(name)!;
  const button = (text: string) => host.find("button").find((node) => node.textContent === text)!;
  const type = (name: string, value: string) => {
    field(name).value = value;
    form().fire("input", { target: field(name) });
  };
  const submit = async () => {
    form().fire("submit");
    await page.settle();
  };
  return { host, stop, store, form, field, button, type, submit, list: (next: Schedule) => void (listed = next) };
}

const refuses = (field: string, message: string) => () => ({ status: 400, body: { error: { code: "invalid", message, field } } });

test("an engine error about a rule shows at that rule's field and marks it", async () => {
  const { field, submit, stop } = await open();
  page.answers["/api/v1/commands"] = refuses("rules[0].where", "invalid: rules[0].where: is not a query");
  await submit();
  const where = field("schedule-rule-1-where");
  assert.equal(where.getAttribute("aria-invalid"), "true");
  assert.equal(field("schedule-rule-1-where-error").textContent, "Is not a query.");
  assert.equal(where.getAttribute("aria-describedby"), "schedule-rule-1-where-error");
  assert.equal(page.fake.activeElement, where);
  stop();
});

test("leaving an untouched form is free, and leaving a changed one asks first", async () => {
  const { type, button, host, stop } = await open();
  assert.equal(mayLeave("#/schedules"), true);
  type("schedule-name", "Renamed");
  assert.equal(mayLeave("#/models"), false);
  assert.ok(host.textContent.includes("Discard your changes?"));
  button("Discard changes").click();
  assert.equal(window.location.hash, "#/models");
  assert.equal(mayLeave("#/models"), true);
  stop();
});

test("submitting twice saves once", async () => {
  const { form, stop } = await open();
  form().fire("submit");
  form().fire("submit");
  await page.settle();
  assert.equal(page.commands().length, 1);
  stop();
});

async function saving() {
  const opened = await open();
  let release = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));
  opened.form().fire("submit");
  await page.settle();
  const release_ = async () => {
    release();
    await page.settle();
  };
  return { ...opened, release: release_ };
}

test("the fields are inert while a save is in flight, and the way out is not", async () => {
  const { field, button, release, stop, form } = await saving();
  const inert = (name: string) => {
    for (let node: TestElement | null = field(name); node !== null && node !== form(); node = node.parent) if ((node as unknown as { inert?: boolean }).inert) return true;
    return false;
  };
  for (const name of ["schedule-name", "schedule-rule-1-where", "schedule-instructions", "schedule-action-tell", "schedule-every"]) assert.equal(inert(name), true, name);
  assert.equal(inert("schedule-cancel"), false);
  assert.equal(inert("schedule-save"), false);
  page.answers["/api/v1/commands"] = refuses("name", "invalid: name: is taken");
  await release();
  assert.equal(inert("schedule-name"), false);
  assert.equal(page.fake.activeElement, field("schedule-name"));
  assert.ok(button("Save schedule"));
  stop();
});

test("a value that changes during a save is not counted as saved", async () => {
  const { type, release, stop } = await saving();
  type("schedule-name", "Typed late");
  await release();
  assert.equal(mayLeave("#/models"), false);
  stop();
});

test("a save that lands after the owner left does not pull them back", async () => {
  const { release, stop } = await saving();
  stop();
  window.location.hash = "#/models";
  await release();
  assert.equal(window.location.hash, "#/models");
});

test("a save goes back to the list", async () => {
  const { submit, stop } = await open();
  await submit();
  assert.equal(window.location.hash, "#/schedules");
  stop();
});

const saved = (store: Store, seq: number, schedule_id = "s1") => store.ingest({ seq, type: "schedule.saved", at: "", data: { schedule_id, name: "Error watch", by: "host" } });

test("a change made elsewhere shows one line with Reload, and Reload reads the new values", async () => {
  const { host, store, button, field, list, stop, type } = await open();
  saved(store, 11, "other");
  saved(store, 10);
  assert.ok(!host.textContent.includes("changed elsewhere"));
  type("schedule-name", "Mine");
  list({ ...schedule, every: 30 });
  saved(store, 12);
  saved(store, 13);
  assert.equal(host.find("p").filter((node) => !node.hidden && node.textContent.includes("This schedule was changed elsewhere. Saving keeps your version.")).length, 1);
  button("Reload").click();
  await page.settle();
  assert.equal(field("schedule-every").value, "30");
  assert.equal(field("schedule-name").value, "Error watch");
  assert.ok(!host.textContent.includes("changed elsewhere"));
  stop();
});

test("an explicit save still wins over a change made elsewhere", async () => {
  const { host, store, form, stop } = await open();
  saved(store, 11);
  assert.ok(host.textContent.includes("changed elsewhere"));
  form().fire("submit");
  await page.settle();
  assert.equal(page.commands().length, 1);
  assert.equal(window.location.hash, "#/schedules");
  stop();
});

test("the own save's event shows nothing on a form nobody else touched", async () => {
  const { host, store, form, stop } = await open();
  let release = () => {};
  page.gate = new Promise<void>((resolve) => (release = resolve));
  form().fire("submit");
  await page.settle();
  saved(store, 11);
  release();
  await page.settle();
  assert.ok(!host.textContent.includes("changed elsewhere"));
  stop();
});

test("a change that arrives during a save that fails is shown afterwards", async () => {
  const { host, store, release, stop } = await saving();
  saved(store, 11);
  assert.ok(!host.textContent.includes("changed elsewhere"));
  page.answers["/api/v1/commands"] = refuses("name", "invalid: name: is taken");
  await release();
  assert.ok(host.textContent.includes("changed elsewhere"));
  stop();
});

test("a schedule removed elsewhere is named as removed, on the line and on save", async () => {
  const { host, store, submit, stop } = await open();
  store.ingest({ seq: 11, type: "schedule.removed", at: "", data: { schedule_id: "s1" } });
  assert.ok(host.textContent.includes("This schedule was removed."));
  page.answers["/api/v1/commands"] = () => ({ status: 404, body: { error: { code: "not_found", message: "not found: schedule s1" } } });
  await submit();
  assert.ok(!host.textContent.includes("not found"));
  assert.equal(host.textContent.split("This schedule was removed.").length - 1, 1);
  assert.equal(page.region.textContent, "This schedule was removed.");
  stop();
});

test("a save refused because the schedule is gone offers Reload even with no event", async () => {
  const { host, submit, button, stop } = await open();
  page.answers["/api/v1/commands"] = () => ({ status: 404, body: { error: { code: "not_found", message: "not found: schedule s1" } } });
  await submit();
  assert.ok(host.textContent.includes("This schedule was removed."));
  assert.ok(!host.textContent.includes("not found"));
  assert.equal(button("Reload").parent!.hidden, false);
  stop();
});

test("projects that load after the form leave an untouched form clean", async () => {
  const { store, field, type, stop } = await open("s1", { ...schedule, action: "goal" });
  store.board = { projects: [{ id: "p1", name: "Demo" }] } as unknown as Store["board"];
  (store as unknown as { changed: () => void }).changed();
  assert.equal(field("schedule-project").value, "p1");
  assert.equal(mayLeave("#/models"), true);
  type("schedule-name", "Renamed");
  assert.equal(mayLeave("#/models"), false);
  stop();
});

test("changing anything in the watched file forgets the readings, including an answer still on its way", async () => {
  const { host, button, type, stop } = await open();
  const shown = () => host.textContent.includes("Would run");
  button("Check now").click();
  await page.settle();
  assert.ok(shown());
  type("schedule-rule-1-where", "level=warn");
  assert.ok(!shown());
  assert.ok(!host.textContent.includes("Holds: 4"));
  let release = () => {};
  page.gatePath = "/api/v1/schedules/preview";
  page.gate = new Promise<void>((resolve) => (release = resolve));
  button("Check now").click();
  await page.settle();
  type("schedule-path", "/s/other.jsonl");
  release();
  await page.settle();
  assert.ok(!shown());
  stop();
});

test("a badly typed number of minutes is refused instead of saving as All", async () => {
  const { field, submit, stop } = await open();
  Object.assign(field("schedule-rule-1-within"), { validity: { badInput: true } });
  await submit();
  assert.equal(page.commands().length, 0);
  assert.equal(field("schedule-rule-1-within-error").textContent, "Enter whole minutes, or leave it empty.");
  stop();
});
