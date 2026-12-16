import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, Thread } from "./api.ts";
import { planningNote, sendHint } from "./threadmodel.ts";

const planning = (wait: Goal["plan_wait"]): Goal => ({
  id: "g1", project_id: "p1", brief: "ship it", state: "planning", branch: "", problem: "", note: "", answer: "", answered: false, plan: { rationale: "", items: [] }, tasks: [],
  total: 0, merged: 0, cancelled: 0, pull_request: "", compare: "", published: false, plan_wait: wait,
});
const thread = (over: Partial<Thread> = {}): Thread => ({ persona_id: "erlich", role: "host", conversation: "", live: false, live_run_id: "", chat: false, takes_messages: false, turn_running: false, context_tokens: 0, context_window: 0, items: [], suggestions: [], ...over });

test("a goal that waits for Claude Code says so and does not say runs are paused", () => {
  const note = planningNote(planning("runtime_unusable"), "Erlich")!;

  assert.equal(note.title, "Erlich has not started planning");
  assert.equal(note.text, "Claude Code cannot be used, so planning has not started. Fix it on the Floor and planning starts by itself.");
  assert.doesNotMatch(note.text, /paused|resume/);
});

test("a host waiting for the owner's answer says so and that planning starts again on the answer", () => {
  const note = planningNote(planning("answer"), "Erlich")!;

  assert.equal(note.title, "Erlich is waiting for your answer");
  assert.equal(note.text, "Erlich asked you a question about this goal. Planning starts again when you answer it.");
});

test("a real lane pause keeps the lane's wording", () => {
  assert.match(planningNote(planning("lane_paused"), "Erlich")!.text, /Runs are paused/);
});

test("a message that would queue while Claude Code cannot be used gets the same hint, a live run keeps its own", () => {
  assert.equal(sendHint(thread(), true), "Claude Code cannot be used right now. Your message waits and is sent once it works again. Fix it on the Floor.");
  assert.match(sendHint(thread({ live: true, chat: true, takes_messages: true, turn_running: true }), true), /goes into that turn/);
  assert.match(sendHint(thread(), false), /Shift Enter/);
  assert.match(sendHint(thread()), /Shift Enter/);
});
