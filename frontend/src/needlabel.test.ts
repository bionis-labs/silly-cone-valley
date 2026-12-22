import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { parseAskList, type AskList } from "./askmodel.ts";
import { labelOfKey, taskLabel } from "./needlabel.ts";
import { snoozedEvent, snoozableKeys, needyStore } from "./testing/snoozekit.ts";
import { room, task } from "./testing/floorkit.ts";
import { installPage } from "./testing/pageenv.ts";

installPage();

const asksWire = JSON.parse(readFileSync(new URL("./testdata/asks_wire.json", import.meta.url), "utf8")) as object;
const needy = () => needyStore(parseAskList({ ...asksWire, past_deadline: [] }) as AskList);

function snoozedLabels(store: ReturnType<typeof needy>): Map<string, string> {
  snoozableKeys(store).forEach((key, at) => store.ingest(snoozedEvent(key, 2 + at)));
  const labels = new Map(store.snoozedNeeds.map(({ need, label }) => [need.key, label]));
  store.stopSnoozeTimer();
  return labels;
}

test("every snoozed need is named by the words of its own card", () => {
  const labels = snoozedLabels(needy());

  assert.equal(labels.get("approval:a1"), "Dinesh asks to run a command");
  assert.equal(labels.get("confirmation:c1"), "Push main.");
  assert.equal(labels.get("ask:ask-name"), "Dinesh asks you: What should the cache package be called?");
  assert.equal(labels.get("goal:g1:ship"), "Brief g1");
  assert.equal(labels.get("task:t1"), "Add a limiter");
  assert.equal(labels.get("room:rm1"), "Who owns the cache");
  assert.equal(labels.get("hire:builder"), "Needed: builder");
});

test("no two snoozed needs share a name", () => {
  const labels = [...snoozedLabels(needy()).values()];

  assert.equal(new Set(labels).size, labels.length);
});

test("a key nothing in the lists answers to has no name", () => {
  const store = needy();
  const lists = {
    cards: [],
    confirmations: [],
    asks: [],
    goals: [],
    tasks: [],
    rooms: [],
    hires: [],
    suggestions: [],
    notes: [],
    nameOf: () => "",
    taskById: () => undefined,
  };

  for (const key of ["approval:a1", "confirmation:c1", "ask:q1", "goal:g1:ship", "task:t1", "room:r1", "suggestion:s1", "note:n1", "runtime:claude", ""]) assert.equal(labelOfKey(key, lists), undefined, key);
  store.stopSnoozeTimer();
});

test("a task whose war room is escalated is named for the task and then the room, since the room is what its snooze is kept under", () => {
  const waiting = task("t1", { title: "Add a limiter", attempts: 1, attention: "", waiting_needs_you: true });
  const escalated = room("rm1", { task_id: "t1", attempt: 1, state: "escalated", topic: "Who owns the cache" });

  assert.equal(taskLabel(waiting, [escalated]), "Add a limiter, war room: Who owns the cache");
  assert.equal(taskLabel(waiting, []), "Add a limiter");
});

test("the fold names a war room by its task when the task stands for it, and by its topic when no task does", () => {
  const waiting = task("t1", { title: "Add a limiter", attempts: 1, attention: "", waiting_needs_you: true });
  const lists = {
    cards: [],
    confirmations: [],
    asks: [],
    goals: [],
    tasks: [waiting],
    rooms: [room("rm1", { task_id: "t1", attempt: 1, state: "escalated", topic: "Who owns the cache" }), room("rm2", { task_id: "", state: "escalated", topic: "Loose room" })],
    hires: [],
    nameOf: () => "",
    taskById: (id: string) => (id === "t1" ? waiting : undefined),
  };

  assert.equal(labelOfKey("room:rm1", lists), "Add a limiter, war room: Who owns the cache");
  assert.equal(labelOfKey("room:rm2", lists), "Loose room");
});
