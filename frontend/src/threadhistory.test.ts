import assert from "node:assert/strict";
import { test } from "node:test";

import type { ThreadItem } from "./api.ts";
import { conversationOf, forgetGone, itemKey, olderText, remember, type ConversationHistory } from "./threadmodel.ts";

const said = (seq: number, run: string, kind: ThreadItem["kind"] = "persona") => ({ seq, at: null, run_id: run, message_id: "", text: `${kind} ${seq}`, kind, goal: null, task: null }) as ThreadItem;
const card = (kind: "goal" | "task" | "room", id: string, seq: number) =>
  ({ seq, at: null, run_id: "", message_id: "", text: "", kind, goal: kind === "goal" ? { id } : null, task: kind === "task" ? { id } : null, ...(kind === "room" ? { room: { id } } : {}) }) as unknown as ThreadItem;
const queued = (id: string) => ({ seq: 0, at: null, run_id: "", message_id: id, text: id, kind: "queued", goal: null, task: null }) as ThreadItem;

test("a message is known by its run and sequence, a card by what it is about, so a card that moved is the same card", () => {
  assert.equal(itemKey(said(5, "r1")), "persona:r1:5");
  assert.notEqual(itemKey(said(5, "r1")), itemKey(said(5, "r2")));
  assert.notEqual(itemKey(said(5, "r1", "owner")), itemKey(said(5, "r1")));
  assert.equal(itemKey(card("goal", "g1", 5)), itemKey(card("goal", "g1", 90)));
  assert.notEqual(itemKey(card("goal", "g1", 5)), itemKey(card("task", "g1", 5)));
  assert.equal(itemKey(card("room", "x", 1)), "room:x");
});

test("remembering counts only what was new, replaces a card that changed and never keeps a queued message", () => {
  const history: ConversationHistory = new Map();

  assert.equal(remember(history, [said(1, "r1"), card("goal", "g1", 2), queued("q1")]), 2);
  assert.equal(remember(history, [said(1, "r1"), card("goal", "g1", 9), said(3, "r1")]), 1);

  assert.deepEqual([...history.values()].map((item) => item.seq), [1, 9, 3]);
});

test("the conversation is everything remembered in order of sequence with the newest page's queued messages last", () => {
  const history: ConversationHistory = new Map();
  remember(history, [said(30, "r2"), said(10, "r1"), card("task", "t1", 20)]);

  const shown = conversationOf(history, [said(30, "r2"), queued("q1"), queued("q2")]);

  assert.deepEqual(shown.map((item) => item.seq), [10, 20, 30, 0, 0]);
  assert.deepEqual(shown.slice(3).map((item) => item.message_id), ["q1", "q2"]);
  assert.equal(conversationOf(history, []).length, 3, "a queued message that left the page is gone");
});

test("the words said after older items load count what was added", () => {
  assert.equal(olderText(0), "There is nothing older.");
  assert.equal(olderText(1), "Showed 1 older item.");
  assert.equal(olderText(48), "Showed 48 older items.");
});

test("a card that left the newest page's window is forgotten, while the cards and messages of older pages stay", () => {
  const history: ConversationHistory = new Map();
  remember(history, [card("goal", "old-goal", 20), said(50, "r0"), said(110, "r0"), said(95, "r1"), card("goal", "gone", 120), card("task", "kept", 130), said(140, "r1")]);

  forgetGone(history, [said(95, "r1"), card("task", "kept", 130), said(140, "r1"), queued("q1")], 60);

  assert.deepEqual([...history.values()].map((item) => itemKey(item)), ["goal:old-goal", "persona:r0:50", "persona:r0:110", "persona:r1:95", "task:kept", "persona:r1:140"]);
});

test("a newest page with nothing on it forgets nothing", () => {
  const history: ConversationHistory = new Map();
  remember(history, [card("goal", "g", 20)]);

  forgetGone(history, []);
  forgetGone(history, [queued("q")]);
  forgetGone(history, [said(300, "r")], 400);

  assert.equal(history.size, 1);
  forgetGone(history, [], 10);
  assert.equal(history.size, 0, "a page whose window starts below the card and does not hold it drops it");
});

test("an ask marker is known by its ask, so it moves and is forgotten like a card", () => {
  const marker = (id: string, seq: number) => ({ seq, at: null, run_id: "r1", message_id: "", text: "", kind: "ask", goal: null, task: null, ask: { id, kind: "question", title: "Database", state: "open" } }) as ThreadItem;
  assert.equal(itemKey(marker("ask-db", 4)), "ask:ask-db");
  assert.equal(itemKey(marker("ask-db", 4)), itemKey(marker("ask-db", 70)));
  const history: ConversationHistory = new Map();
  remember(history, [marker("ask-db", 80), marker("ask-old", 10)]);
  forgetGone(history, [said(90, "r1")], 60);
  assert.deepEqual([...history.keys()], ["ask:ask-old"]);
});
