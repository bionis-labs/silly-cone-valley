import assert from "node:assert/strict";
import { test } from "node:test";

import type { Run } from "./api.ts";
import { Store } from "./store.ts";
import { boardOf, deskOf, run, team } from "./testing/floorkit.ts";
import { installPage } from "./testing/pageenv.ts";

const page = installPage();
const roster = team("erlich\tHost\thost\ndinesh\tDinesh\tbuilder");
const ended = (id: string, personaId: string): Run => run(id, personaId, { state: "ended", ended_as: "stopped" });

function storeWith(live: Run[]): Store {
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf(live), null, { board: boardOf([]), usage: {} as never, goals: [] });
  return store;
}

const fetchedRuns = () => page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/run"));

test("the desk lists live runs only, and a run that is not on it is read once by id and then kept", async () => {
  const store = storeWith([run("live", "erlich")]);
  page.reset({ "/api/v1/snapshot/run/old": () => ({ status: 200, body: { run: ended("old", "dinesh"), events: [], next_after: 0, more: false } }) });

  assert.equal(store.runById("old"), undefined);
  store.lookUpRun("old");
  store.lookUpRun("old");
  await page.settle();

  assert.equal(store.runById("old")?.state, "ended");
  assert.equal(store.runById("live")?.id, "live");
  assert.equal(store.runIsUnknown("old"), false);
  store.lookUpRun("old");
  assert.deepEqual(fetchedRuns().map((call) => call.path), ["/api/v1/snapshot/run/old?limit=1"]);
});

test("a run the engine does not know is reported unknown, and the next desk read lets the page ask again", async () => {
  const store = storeWith([]);
  page.reset({});

  store.lookUpRun("nobody");
  assert.equal(store.runIsUnknown("nobody"), false, "it is still being asked");
  await page.settle();
  assert.equal(store.runIsUnknown("nobody"), true);

  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.equal(store.runIsUnknown("nobody"), false);
  store.lookUpRun("nobody");
  await page.settle();
  assert.equal(fetchedRuns().length, 2);
});

test("a run that is live on the desk is never taken from the past, and a past run that turns out to be live is dropped at the next desk", async () => {
  const store = storeWith([]);
  page.reset({ "/api/v1/snapshot/run/r1": () => ({ status: 200, body: { run: run("r1", "erlich"), events: [], next_after: 0, more: false } }) });
  store.lookUpRun("r1");
  await page.settle();
  assert.equal(store.runById("r1")?.state, "live");

  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });

  assert.equal(store.runById("r1"), undefined);
});

test("run history pages newest first, appends older pages, and a reload of the first page puts new runs in front without losing the older ones", async () => {
  const store = storeWith([]);
  const answers = [
    { runs: [ended("e5", "erlich"), ended("e4", "erlich")], next: 4 },
    { runs: [ended("e3", "erlich"), ended("e2", "erlich")], next: 2 },
    { runs: [ended("e6", "erlich"), ended("e5", "erlich"), ended("e4", "erlich")], next: 4 },
  ];
  page.reset({ "/api/v1/snapshot/runs": () => ({ status: 200, body: answers.shift() }) });

  assert.equal(store.runHistory, null);
  await store.loadRunHistory();
  assert.deepEqual(store.runHistory?.runs.map((r) => r.id), ["e5", "e4"]);
  assert.equal(store.runHistory?.more, true);
  await store.loadRunHistory(true);
  assert.deepEqual(store.runHistory?.runs.map((r) => r.id), ["e5", "e4", "e3", "e2"]);
  await store.loadRunHistory();
  assert.deepEqual(store.runHistory?.runs.map((r) => r.id), ["e6", "e5", "e4", "e3", "e2"]);
  assert.deepEqual(page.calls.map((call) => call.path), ["/api/v1/snapshot/runs", "/api/v1/snapshot/runs?before=4", "/api/v1/snapshot/runs"]);
  assert.equal(store.runById("e6")?.state, "ended", "a listed ended run is known by id");
});

test("the last page of the history says there is no more", async () => {
  const store = storeWith([]);
  page.reset({ "/api/v1/snapshot/runs": () => ({ status: 200, body: { runs: [ended("e1", "erlich")], next: 0 } }) });

  await store.loadRunHistory();
  await store.loadRunHistory(true);

  assert.equal(store.runHistory?.more, false);
  assert.equal(page.calls.length, 1, "nothing older to ask for");
});

test("the latest run of a persona is always the engine's newest, shown from the desk's copy when it is on the desk, and asked again when a run starts or ends", async () => {
  const store = storeWith([run("live", "erlich", { turns: 1 })]);
  page.reset({ "/api/v1/snapshot/runs": () => ({ status: 200, body: { runs: [run("live", "erlich", { turns: 0 })], next: 0 } }) });

  assert.equal(store.latestRunOf("erlich"), undefined, "unknown while it is being read, even with a live run on the desk");
  assert.equal(store.latestRunOf("erlich"), undefined);
  await page.settle();
  assert.equal(store.latestRunOf("erlich")?.turns, 1, "the desk's copy is the fresher one");
  assert.deepEqual(page.calls.map((call) => call.path), ["/api/v1/snapshot/runs?persona=erlich&limit=1"]);

  store.ingest({ seq: 9, type: "run.started", v: 1, at: "2026-11-26T12:00:00Z", data: { run_id: "x", persona_id: "erlich", workspace: "w", model: "m", confined: true } } as never);
  assert.equal(store.latestRunOf("erlich"), undefined, "a newer run may exist now");
  await page.settle();
  assert.equal(page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/runs")).length, 2);
});

test("a persona's newest run that is not on the desk comes from the engine, and an answer to a question asked before a run ended is not kept", async () => {
  const store = storeWith([run("old-live", "dinesh")]);
  const answers = [{ runs: [ended("older", "dinesh")], next: 0 }, { runs: [ended("newer", "dinesh")], next: 0 }];
  page.reset({ "/api/v1/snapshot/runs": () => ({ status: 200, body: answers.shift() }) });
  store.latestRunOf("dinesh");
  store.ingest({ seq: 10, type: "run.ended", v: 1, at: "2026-11-26T12:00:00Z", data: { run_id: "x", outcome: "stopped", exit_code: 0, swept: 0 } } as never);

  await page.settle();
  assert.equal(store.latestRunOf("dinesh"), undefined, "the first answer was about an earlier moment");
  await page.settle();

  assert.equal(store.latestRunOf("dinesh")?.id, "newer");
});

test("a persona with no run at all has none, and that is not mistaken for still asking", async () => {
  const store = storeWith([]);
  page.reset({ "/api/v1/snapshot/runs": () => ({ status: 200, body: { runs: [], next: 0 } }) });

  store.latestRunOf("dinesh");
  await page.settle();

  assert.equal(store.latestRunOf("dinesh"), null);
});
