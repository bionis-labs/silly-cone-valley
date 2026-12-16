import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Thread } from "./api.ts";
import { floorOf } from "./floormodel.ts";
import { showPack } from "./pack.ts";
import { hoverAllowed, personCardOf, quickHintOf } from "./personacard.ts";
import { approval, inputOf, room, run, task, team } from "./testing/floorkit.ts";

const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const t0 = Date.parse("2026-11-27T12:00:00Z");

const cardOf = (id: string, world: Parameters<typeof inputOf>[0] extends infer W ? Partial<W> : never = {}, extra = {}) => personCardOf(floorOf({ ...inputOf({ roster, now: t0, ...world }), ...extra }), id, showPack);

const thread = (extra: Partial<Thread> = {}): Thread => ({ persona_id: "dinesh", role: "builder", conversation: "c", live: false, live_run_id: "", chat: false, takes_messages: true, turn_running: false, context_tokens: 0, context_window: 0, suggestions: [], items: [], ...extra }) as Thread;

test("an idle person shows their name, role and state, and nothing under it", () => {
  const card = cardOf("dinesh")!;

  assert.equal(card.name, "Dinesh");
  assert.equal(card.sub, roster.find((persona) => persona.id === "dinesh")!.role);
  assert.equal(card.word, "Idle");
  assert.deepEqual(card.line, []);
  assert.deepEqual(card.doing, []);
  assert.equal(card.label, `Dinesh, ${card.sub}, Idle`);
});

test("a working person shows their task and, with a fresh tool call, what they are doing now", () => {
  const world = { runs: [run("r1", "dinesh")], tasks: [task("t1", { persona_id: "dinesh", state: "active", run_id: "r1", title: "Split the settings module" })] };
  const quiet = cardOf("dinesh", world)!;

  assert.equal(quiet.state, "working");
  assert.deepEqual(quiet.line, [{ kind: "model", text: "Split the settings module" }]);
  assert.deepEqual(quiet.doing, []);

  const busy = cardOf("dinesh", world, { activity: [{ runId: "r1", at: t0 - 1000, parts: [{ kind: "app", text: "Editing " }, { kind: "model", text: "router.go" }] }] })!;

  assert.deepEqual(busy.doing, [{ kind: "app", text: "Editing " }, { kind: "model", text: "router.go" }]);
});

test("a person in a war room says where and with whom", () => {
  const card = cardOf("dinesh", { rooms: [room("w1", { state: "open", topic: "Retries" })] })!;

  assert.equal(card.state, "in_war_room");
  assert.equal(card.word, "In a war room");
  assert.equal(card.line.map((part) => part.text).join(""), "Bikeshed: Retries, with Gilfoyle");
});

test("a person who needs you keeps the word and the asking words, not a second line", () => {
  const card = cardOf("dinesh", { runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] })!;

  assert.equal(card.state, "needs_you");
  assert.equal(card.word, "Needs you");
  assert.deepEqual(card.line, []);
});

test("a title follows the role", () => {
  const titled = roster.map((persona) => (persona.id === "dinesh" ? { ...persona, title: "Chief of Vibes" } : persona));
  const card = personCardOf(floorOf(inputOf({ roster: titled, now: t0 })), "dinesh", showPack)!;

  assert.match(card.sub, /, Chief of Vibes$/);
});

test("nobody sent home and nobody unknown has a card", () => {
  const without = roster.filter((persona) => persona.id !== "dinesh");

  assert.equal(personCardOf(floorOf(inputOf({ roster: without, now: t0 })), "dinesh", showPack), null);
  assert.equal(cardOf("nobody"), null);
});

test("only a mouse opens a card, and never over the Floor map", () => {
  assert.equal(hoverAllowed("mouse", false), true);
  assert.equal(hoverAllowed("touch", false), false);
  assert.equal(hoverAllowed("pen", false), false);
  assert.equal(hoverAllowed("mouse", true), false);
});

test("the quick-send hint is the composer's, and says nothing when it is only the usual line", () => {
  assert.equal(quickHintOf(null, false), "");
  assert.equal(quickHintOf(thread(), false), "");
  assert.match(quickHintOf(thread({ live: true, chat: true, turn_running: true }), false), /goes into that turn/);
  assert.match(quickHintOf(thread({ live: true, chat: false }), false), /goes into that run/);
  assert.match(quickHintOf(thread(), true), /Claude Code cannot be used/);
});
