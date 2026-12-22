import assert from "node:assert/strict";
import { test } from "node:test";

import { needsListOf } from "./floorneeds.ts";
import { showPack } from "./pack.ts";
import { needyStore, snoozedEvent } from "./testing/snoozekit.ts";
import { installPage } from "./testing/pageenv.ts";
import { floorViewOf } from "./views/floorview.ts";

installPage();

test("a suggestion and a note sit on the Floor as often as the badge counts them, before and after a snooze", (t) => {
  const store = needyStore({ as_of_seq: 1, open: [], past_deadline: [], recent: [] } as never);
  t.after(() => store.stopSnoozeTimer());
  store.confirmations = { ...store.confirmations!, open: store.confirmations!.open.filter((confirmation) => confirmation.id !== "c2") };
  store.setPersonas(store.roster.map((persona) => (persona.role === "host" ? { ...persona, suggestions: [{ id: "s1", brief: "Add a logo", at: null }] } : persona)));
  store.proposals = [{ id: "n1", persona_id: "dinesh", run_id: "r1", title: "Deploys on Friday", text: "x", state: "pending", proposed_at: "2026-12-21T12:00:00Z", decided_at: null, record_id: "", reason: "" }];
  const placed = () => needsListOf(floorViewOf(store, showPack, store.now())).lines.map((line) => line.key);

  assert.equal(placed().length, store.waitingCount);
  assert.deepEqual(placed().filter((key) => /^(suggestion|note):/.test(key)).sort(), ["note:n1", "suggestion:s1"]);

  store.ingest(snoozedEvent("suggestion:s1"));
  store.ingest(snoozedEvent("note:n1", 3));

  assert.equal(placed().length, store.waitingCount);
  assert.deepEqual(placed().filter((key) => /^(suggestion|note):/.test(key)), []);
});

test("a snoozed war room leaves the Floor's cone, its Needs you list and the host's desk", () => {
  const store = needyStore({ as_of_seq: 1, open: [], past_deadline: [], recent: [] } as never);
  const keysOf = () => needsListOf(floorViewOf(store, showPack, store.now())).lines.map((line) => line.key);
  const before = floorViewOf(store, showPack, store.now()).waiting;
  assert.ok(keysOf().includes("room:rm1"));
  store.ingest(snoozedEvent("room:rm1"));
  const view = floorViewOf(store, showPack, store.now());
  store.stopSnoozeTimer();
  assert.equal(view.waiting, before - 1);
  assert.ok(!keysOf().includes("room:rm1"));
  assert.ok(!view.desks.some((desk) => desk.needs.some((need) => need.key === "room:rm1")));
});
