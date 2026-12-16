import assert from "node:assert/strict";
import { test } from "node:test";

import type { Hirable, RecordDetail } from "./api.ts";
import { decodeEvent } from "./events.ts";
import { authorLabel, authorOptions } from "./recordsmodel.ts";
import { Store } from "./store.ts";
import { historyOf } from "./taskfeed.ts";
import { boardOf, task, team } from "./testing/floorkit.ts";
import { installPage } from "./testing/pageenv.ts";
import { TestElement } from "./testing/testdom.ts";
import { mountRecord } from "./views/records.ts";
import { mountTasks } from "./views/tasks.ts";

const page = installPage();

const floor = team("erlich\tErlich\thost\ngilfoyle\tGilfoyle\treviewer");
const away: Hirable[] = [
  { id: "dinesh", name: "Dinesh", role: "builder", dismissed: true },
  { id: "carla", name: "Carla", role: "builder", dismissed: false },
];

function storeOf(): Store {
  const store = new Store();
  store.setPersonas(floor);
  store.setHirable(away);
  return store;
}

test("a persona sent home keeps their name in every place that looks a name up, and one who never existed stays an id", () => {
  const store = storeOf();

  assert.equal(store.nameOf("dinesh"), "Dinesh");
  assert.equal(store.nameOf("gilfoyle"), "Gilfoyle");
  assert.equal(store.nameOf("carla"), "Carla", "someone never hired still has a name in the cast list");
  assert.equal(store.nameOf("ghost"), "ghost");
  assert.equal(store.personaOf("dinesh"), undefined, "the floor itself does not list them");
});

test("a person sent home is listed by name for filters, and a cast member never hired is not", () => {
  const store = storeOf();

  assert.deepEqual(authorOptions(store.everyone).map((option) => option.label), ["Anyone", "Erlich", "Gilfoyle", "Dinesh", "You", "The engine"]);
});

test("the stream moves someone between the floor and the list of people who can come back, and their name stays", () => {
  const store = storeOf();
  const at = "2026-12-02T12:00:00Z";

  store.ingest(decodeEvent({ seq: 1, type: "persona.dismissed", v: 1, at, data: { persona_id: "gilfoyle" } })!);
  assert.equal(store.nameOf("gilfoyle"), "Gilfoyle");
  assert.deepEqual(store.hirable.map((person) => [person.id, person.dismissed]), [["dinesh", true], ["carla", false], ["gilfoyle", true]]);
  assert.equal(store.roster.length, 1);

  store.ingest(decodeEvent({ seq: 2, type: "persona.rehired", v: 1, at, data: { persona_id: "gilfoyle", name: "Gilfoyle", role: "reviewer", custom: false } })!);
  store.ingest(decodeEvent({ seq: 3, type: "persona.created", v: 1, at, data: { persona_id: "carla", name: "Carla", role: "builder", custom: false } })!);
  assert.deepEqual(store.hirable.map((person) => person.id), ["dinesh"]);
  assert.equal(store.roster.length, 3);
});

test("a dismissal heard twice adds the person to the list once", () => {
  const store = storeOf();
  const at = "2026-12-02T12:00:00Z";

  store.dismissed("gilfoyle");
  store.ingest(decodeEvent({ seq: 1, type: "persona.dismissed", v: 1, at, data: { persona_id: "gilfoyle" } })!);

  assert.equal(store.hirable.filter((person) => person.id === "gilfoyle").length, 1);
});

test("a task attempt by someone sent home reads with their name in the task's history", () => {
  const store = storeOf();
  const started = decodeEvent({ seq: 1, type: "task.started", v: 1, at: "2026-12-02T12:00:00Z", data: { task_id: "t", run_id: "r", persona_id: "dinesh", attempt: 2, base: "b", profile: "p" } })!;

  const history = historyOf([started], (id) => store.nameOf(id));

  assert.ok(JSON.stringify(history.lines.map((line) => line.text)).includes("Dinesh started attempt 2"));
  assert.ok(!JSON.stringify(history.lines.map((line) => line.text)).includes("dinesh"));
});

test("a record written by someone sent home says who, by name, and so does the Written by of a revision", () => {
  const store = storeOf();

  assert.equal(authorLabel("dinesh", (id) => store.nameOf(id)), "Dinesh");
});

test("the record page names an author who was sent home", async () => {
  const header = {
    id: "notes/n1", type: "note", title: "Cache keys", author: "dinesh", decided_by: "", item: "", run: "", project: "", status: "", created: "2026-11-28T12:00:00Z", updated: "2026-11-28T12:00:00Z", readable: true, problem: "", untrusted: false,
  };
  const detail: RecordDetail = { record: header as RecordDetail["record"], body: "Keys hash the whole request.", base_hash: "c".repeat(64), editable: false, links: [], backlinks: [], history: [], history_problem: "", sources: [] };
  page.reset({ "/api/v1/snapshot/record/": () => ({ status: 200, body: detail }) });
  const host = new TestElement("section", page.fake);
  const stop = mountRecord(host as unknown as HTMLElement, storeOf(), "notes/n1");
  await page.settle();

  assert.ok(host.textContent.includes("Dinesh"), host.textContent);
  assert.ok(!host.textContent.includes("dinesh"), "no bare id");
  stop();
});

test("the task board names the person who had a task, even after they were sent home", () => {
  page.reset({});
  const store = storeOf();
  store.board = boardOf([task("t1", { title: "Add a limiter", state: "active", persona_id: "dinesh", run_id: "r1" })]);
  store.goals = [];
  const host = new TestElement("section", page.fake);
  const stop = mountTasks(host as unknown as HTMLElement, store);

  assert.ok(host.textContent.includes("DemoDinesh"), host.textContent);
  assert.ok(!host.textContent.includes("dinesh"));
  stop();
});
