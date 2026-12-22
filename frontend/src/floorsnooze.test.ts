import assert from "node:assert/strict";
import { test } from "node:test";

import { needsListOf } from "./floorneeds.ts";
import { showPack } from "./pack.ts";
import { needyStore, snoozedEvent } from "./testing/snoozekit.ts";
import { installPage } from "./testing/pageenv.ts";
import { floorViewOf } from "./views/floorview.ts";

installPage();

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
