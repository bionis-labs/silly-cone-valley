import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { hides, nextWakeMs, refusalLine, snoozable, snoozeAriaLabel, snoozeChoices, snoozedLine, wakeAriaLabel, wakeLine } from "./snoozemodel.ts";

const goldenFile = JSON.parse(readFileSync(new URL("../../domain/testdata/needs_wire.json", import.meta.url), "utf8")) as { snoozable: { kind: string; snoozable: boolean; keys: string[] }[] };

const at = (iso: string) => Date.parse(iso);

test("a snoozed need is hidden until the instant it wakes and not at it", () => {
  const snoozes = new Map([["approval:a1", "2026-12-21T16:00:00Z"]]);

  assert.equal(hides(snoozes, "approval:a1", at("2026-12-21T15:59:59.999Z")), true);
  assert.equal(hides(snoozes, "approval:a1", at("2026-12-21T16:00:00Z")), false);
  assert.equal(hides(snoozes, "approval:a1", at("2026-12-21T16:00:01Z")), false);
  assert.equal(hides(snoozes, "ask:other", at("2026-12-21T15:00:00Z")), false);
});

test("a snooze row with a time that cannot be read hides nothing", () => {
  assert.equal(hides(new Map([["ask:a", "soon"]]), "ask:a", 0), false);
});

test("the next wake is the nearest instant still ahead, and nothing when every row is over", () => {
  const snoozes = new Map([
    ["approval:old", "2026-12-21T10:00:00Z"],
    ["ask:later", "2026-12-21T18:00:00Z"],
    ["task:soon", "2026-12-21T16:30:00Z"],
  ]);

  assert.equal(nextWakeMs(snoozes, at("2026-12-21T16:00:00Z")), at("2026-12-21T16:30:00Z"));
  assert.equal(nextWakeMs(snoozes, at("2026-12-21T16:30:00Z")), at("2026-12-21T18:00:00Z"));
  assert.equal(nextWakeMs(snoozes, at("2026-12-21T18:00:00Z")), null);
  assert.equal(nextWakeMs(new Map(), 0), null);
});

test("the wake line names the clock time, and the day when it is not today", () => {
  const now = new Date(2026, 11, 21, 12, 0);

  assert.equal(wakeLine(new Date(2026, 11, 21, 14, 30).toISOString(), now), "Wakes at 14:30");
  assert.equal(wakeLine(new Date(2026, 11, 22, 9, 0).toISOString(), now), "Wakes tomorrow at 09:00");
});

test("the choices are one hour, four hours and tomorrow", () => {
  assert.deepEqual(snoozeChoices, [
    { choice: "hour", label: "1 hour" },
    { choice: "four_hours", label: "4 hours" },
    { choice: "tomorrow", label: "Tomorrow" },
  ]);
});

test("the toast names the clock time, and the day when it is not today", () => {
  const now = new Date(2026, 11, 21, 12, 0);

  assert.equal(snoozedLine(new Date(2026, 11, 21, 14, 30).toISOString(), now), "Snoozed until 14:30.");
  assert.equal(snoozedLine(new Date(2026, 11, 22, 9, 0).toISOString(), now), "Snoozed until tomorrow at 09:00.");
});

test("every need the engine can snooze is snoozable, and a lane, a runtime, GitHub and news are not", () => {
  for (const key of ["approval:a1", "confirmation:c1", "ask:q1", "goal:g1:plan", "goal:g1:plan_failed", "goal:g1:answered", "goal:g1:ship", "goal:g1:cancel_open", "goal:g1:amendment", "task:t1", "room:rm1", "hire:qa", "suggestion:s1", "note:n1"]) assert.equal(snoozable(key), true, key);
  for (const key of ["goal:g1", "suggestion:", "note:", "goal:g1:tasks", "lane:usage_limit", "lane:login", "runtime:claude", "github:pr:1", "done:g1", "brief:2026-12-21", ""]) assert.equal(snoozable(key), false, key);
});

test("a refusal reads as the prefix, then the reason with a capital and one final period", () => {
  assert.equal(refusalLine("Not snoozed", "that is not waiting for you now"), "Not snoozed. That is not waiting for you now.");
  assert.equal(refusalLine("Not snoozed", "Already done."), "Not snoozed. Already done.");
  assert.equal(refusalLine("Not woken", "Can't reach the engine. Try again."), "Not woken. Can't reach the engine. Try again.");
  assert.equal(refusalLine("Not woken", "  "), "Not woken.");
});

test("a snooze button is named for its card, and for the kind of card when the card has no words", () => {
  assert.equal(snoozeAriaLabel("goal:g1:ship", "Ship the thing"), "Snooze Ship the thing");
  assert.equal(snoozeAriaLabel("ask:q1", ""), "Snooze question");
  assert.equal(snoozeAriaLabel("confirmation:c1", "  "), "Snooze confirmation");
  assert.equal(snoozeAriaLabel("approval:a1", ""), "Snooze request");
  assert.equal(snoozeAriaLabel("hire:qa", ""), "Snooze hire");
  assert.equal(snoozeAriaLabel("suggestion:s1", ""), "Snooze goal suggestion");
  assert.equal(snoozeAriaLabel("note:n1", ""), "Snooze note");
  assert.equal(wakeAriaLabel("Ship the thing"), "Wake now: Ship the thing");
  assert.equal(wakeAriaLabel(""), "Wake now: item");
});

test("the page agrees with the engine's golden on which kinds of need can be snoozed", () => {
  assert.ok(goldenFile.snoozable.length > 0);
  for (const entry of goldenFile.snoozable) {
    assert.ok(entry.keys.length > 0, entry.kind);
    for (const key of entry.keys) assert.equal(snoozable(key), entry.snoozable, `${entry.kind}: ${key}`);
  }
});
