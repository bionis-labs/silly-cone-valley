import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { floorOf, floorSignature, type FloorView } from "./floormodel.ts";
import { showPack } from "./pack.ts";
import { lineOf, nextDue, queueTargets } from "./floorqueue.ts";
import type { AskList } from "./askmodel.ts";
import { approval, inputOf, room, run, task, team } from "./testing/floorkit.ts";
import { needyStore, noon, snoozedEvent } from "./testing/snoozekit.ts";
import { installPage } from "./testing/pageenv.ts";
import { floorViewOf } from "./views/floorview.ts";

installPage();

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const now = Date.parse("2026-11-27T12:00:00Z");
const nobody: ReadonlySet<string> = new Set();

const card = (id: string, ageMs: number) => approval(id, { opened_at: new Date(now - ageMs).toISOString() });
const asking = (personaId: string, ...ages: number[]) => run(`r-${personaId}`, personaId, { waiting: true, approvals: ages.map((age, i) => card(`${personaId}-${i}`, age)) });
const floor = (...runs: ReturnType<typeof run>[]): FloorView => floorOf(inputOf({ roster, runs, now }));

test("a person joins the line when their oldest need is a minute old, and not before", () => {
  assert.deepEqual(lineOf(floor(asking("dinesh", 59_999)), now, nobody, nobody), []);
  assert.deepEqual(lineOf(floor(asking("dinesh", 60_000)), now, nobody, nobody), ["dinesh"]);
});

test("the oldest need stands first, equal times go by persona id, and five is all the line holds", () => {
  const view = floor(asking("jared", 70_000), asking("gabe", 90_000), asking("dinesh", 80_000), asking("carla", 80_000), asking("gwart", 100_000), asking("bighead", 65_000));

  assert.deepEqual(lineOf(view, now, nobody, nobody), ["gwart", "gabe", "carla", "dinesh", "jared"]);
});

test("people in a war room, away from their desk, without a seat or busy with a turn stay out", () => {
  const busy = { ...asking("carla", 90_000), waiting: false, approvals: [] };
  const view = floorOf(inputOf({ roster, now, runs: [asking("dinesh", 90_000), asking("gabe", 90_000), asking("gwart", 90_000), busy], tasks: [task("t1", { persona_id: "carla", state: "active", attention: "blocked" })], rooms: [room("r1")] }));
  const unseated = { ...view, desks: view.desks.map((desk) => (desk.personaId === "gabe" ? { ...desk, seat: null } : desk)) };
  const seen = { ...unseated, desks: unseated.desks.map((desk) => ({ ...desk, needs: desk.needs.map((need) => ({ ...need, since: now - 90_000 })) })) };

  assert.deepEqual(lineOf(seen, now, new Set(["gwart"]), nobody), []);
  assert.deepEqual(lineOf(seen, now, nobody, nobody), ["gwart"]);
});

test("a coned off person with no need of their own stays out, and one with another need follows that need", () => {
  const frozen = task("t1", { persona_id: "gwart", state: "frozen", attention: "frozen", frozen: "stop" });
  const seen = new Map([["task:t1", now - 3_600_000]]);
  const view = (...runs: ReturnType<typeof run>[]) => floorOf({ ...inputOf({ roster, now, runs, tasks: [frozen] }), seen });

  assert.deepEqual(lineOf(view(), now, nobody, new Set(["gwart"])), []);
  assert.deepEqual(lineOf(view(asking("gwart", 10_000)), now, nobody, nobody), []);
  assert.deepEqual(lineOf(view(asking("gwart", 60_000)), now, nobody, nobody), ["gwart"]);
});

test("someone in line keeps a place while any need is left, at the place that need gives them", () => {
  const inLine = new Set(["dinesh"]);
  const view = floor(asking("dinesh", 10_000), asking("carla", 80_000));

  assert.deepEqual(lineOf(view, now, nobody, inLine), ["carla", "dinesh"]);
  assert.deepEqual(lineOf(view, now, nobody, nobody), ["carla"]);
  assert.deepEqual(lineOf(floor(asking("carla", 80_000)), now, nobody, inLine), ["carla"]);
});

test("the next due moment is when the next person reaches the minute", () => {
  const view = floor(asking("dinesh", 90_000), asking("carla", 10_000), asking("gabe", 40_000));

  assert.equal(nextDue(view, now, nobody), now + 20_000);
  assert.equal(nextDue(view, now, new Set(["gabe"])), now + 50_000);
  assert.equal(nextDue(floor(asking("dinesh", 90_000)), now, nobody), null);
  assert.equal(nextDue(floor(), now, nobody), null);
});

test("the line stands at the owner's door, the first facing north and the rest facing the one ahead", () => {
  const targets = queueTargets(showPack, ["dinesh", "carla"]);

  assert.deepEqual([...targets], [
    ["dinesh", { place: [5.5, 8.6], facing: 2, seated: false }],
    ["carla", { place: [4.4, 8.6], facing: 3, seated: false }],
  ]);
  assert.deepEqual(showPack.queue.slice(2), [{ place: [3.3, 8.6], facing: 3 }, { place: [2.2, 8.6], facing: 3 }, { place: [1.1, 8.6], facing: 3 }]);
});

test("a need with no time of its own keeps the first time the store saw it, until it ends", (t) => {
  const store = needyStore({ as_of_seq: 1, open: [], past_deadline: [], recent: [] } as never as AskList);
  t.after(() => store.stopSnoozeTimer());
  store.setPersonas(store.roster.map((persona) => (persona.role === "host" ? { ...persona, suggestions: [{ id: "s1", brief: "Add a logo", at: null }] } : persona)));
  store.proposals = [{ id: "n1", persona_id: "dinesh", run_id: "r1", title: "t", text: "x", state: "pending", proposed_at: "2026-12-21T12:00:00Z", decided_at: null, record_id: "", reason: "" }];
  store.github = { red: [{ address: "o/r#1", repo: "o/r", number: 1, title: "t", tries: 0, reason: "host_off" }] } as never;
  const view = (at: number) => {
    store.now = () => at;
    return floorViewOf(store, showPack, at);
  };
  const untimed = (seen: FloorView) => [...seen.desks.flatMap((desk) => desk.needs), ...seen.you].filter((need) => !/^(card|ask|confirmation):/.test(need.key));
  const first = view(noon);
  const later = view(noon + 120_000);

  assert.ok(untimed(first).length >= 11);
  assert.deepEqual(untimed(later).map((need) => [need.key, need.since]), untimed(first).map((need) => [need.key, noon]));
  assert.equal(floorSignature(later).includes(String(noon + 120_000)), false);

  const host = store.roster.find((persona) => persona.role === "host")!;
  store.now = () => noon + 180_000;
  store.upsertPersona({ ...host, suggestions: [] });
  store.now = () => noon + 240_000;
  store.upsertPersona({ ...host, suggestions: [{ id: "s1", brief: "Add a logo", at: null }] });
  const back = untimed(view(noon + 300_000));

  assert.equal(back.find((need) => need.key === "suggestion:s1")!.since, noon + 240_000);
  assert.equal(back.find((need) => need.key === "note:n1")!.since, noon);

  store.ingest(snoozedEvent("note:n1", 3));
  view(noon + 360_000);
  assert.ok(!untimed(view(noon + 360_000)).some((need) => need.key === "note:n1"));
});
