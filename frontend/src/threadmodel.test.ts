import assert from "node:assert/strict";
import { test } from "node:test";

import type { Goal, Thread, ThreadItem } from "./api.ts";
import { decodeEvent } from "./events.ts";
import { conversationOf, itemKey, replyTextOf, sendHint, sentText, compactionText, contextText, controlsKey, eventTouchesThread, newConversationWarning, planningNote, suggestionsKey, threadSignature, type ThreadScope } from "./threadmodel.ts";

const blank = (id: string): Goal => ({
  id, project_id: "p1", brief: "ship it", state: "planning", branch: "", problem: "", note: "", answer: "", answered: false, plan: { rationale: "", items: [] }, tasks: [],
  total: 0, merged: 0, cancelled: 0, pull_request: "", compare: "", published: false, plan_wait: "",
});
const thread = (over: Partial<Thread> = {}): Thread => ({ persona_id: "erlich", role: "host", conversation: "", live: false, live_run_id: "", chat: false, takes_messages: false, turn_running: false, context_tokens: 0, context_window: 0, items: [], suggestions: [], ...over });
const message = (kind: ThreadItem["kind"], seq: number, text: string): ThreadItem => ({ kind, seq, at: null, run_id: "", message_id: "", text, goal: null, task: null });

test("a goal that waits for the host says why, and one that plans says it is planning", () => {
  const planning = { ...blank("g1"), state: "planning" as const };
  assert.equal(planningNote({ ...planning, plan_wait: "persona_busy" }, "Erlich")?.title, "Erlich has not started planning");
  assert.match(planningNote({ ...planning, plan_wait: "lane_paused" }, "Erlich")?.text ?? "", /paused/);
  assert.equal(planningNote(planning, "Erlich")?.title, "Erlich is planning");
});

test("a goal that is not planning, or whose planning failed, has no planning note", () => {
  assert.equal(planningNote({ ...blank("g1"), state: "running" }, "Erlich"), null);
  assert.equal(planningNote({ ...blank("g1"), state: "planning", problem: "no host" }, "Erlich"), null);
});

test("starting over warns that the talk is forgotten and goals stay for the host", () => {
  assert.match(newConversationWarning("host"), /goal and its tasks stay|Every goal/);
  assert.match(newConversationWarning("builder"), /Finished work/);
});

test("the composer says whether a message goes into the live run or waits for it to end", () => {
  assert.equal(sendHint(thread({ live: true, chat: false })), "It cannot take a message right now. Your message waits and is delivered as soon as it can take one.");
  assert.equal(sendHint(thread({ live: true, chat: true, takes_messages: false })), "It cannot take a message right now. Your message waits and is delivered as soon as it can take one.");
  assert.equal(sendHint(thread({ live: true, chat: false, takes_messages: true, turn_running: true })), "It is working on a task. Your message goes into that run, and it reads it at its next step, unless it hands its work in first.");
  assert.equal(sendHint(thread({ live: true, chat: true, takes_messages: true, turn_running: true })), "It is answering now. Your message goes into that turn, and it reads it at its next step.");
  assert.match(sendHint(thread({ live: true, chat: true, takes_messages: true })), /Shift Enter/);
  assert.match(sendHint(thread()), /Shift Enter/);
});

test("after a send one sentence says whether the message was delivered or queued", () => {
  assert.equal(sentText({ message_id: "m", run_id: "", queued: true, during_turn: false }, "Dinesh"), "Queued. Dinesh gets your message as soon as they can take it.");
  assert.equal(sentText({ message_id: "m", run_id: "r", queued: false, during_turn: true }, "Dinesh"), "Sent to Dinesh while it works. It reads your message at its next step.");
  assert.equal(sentText({ message_id: "m", run_id: "r", queued: false, during_turn: true }, "Dinesh", true), "Sent to Dinesh while it works on its task. It reads your message at its next step, unless it hands its work in first.");
  assert.equal(sentText({ message_id: "m", run_id: "r", queued: false, during_turn: false }, "Dinesh", true), "Sent to Dinesh.");
  assert.equal(sentText({ message_id: "m", run_id: "r", queued: false, during_turn: false }, "Dinesh"), "Sent to Dinesh.");
});

test("the thread signature changes with a new message, a state change or a queued message and not otherwise", () => {
  const sign = (t: Thread) => threadSignature(t, "Erlich", "Erlich");
  const base = thread({ items: [message("owner", 1, "hello")] });
  assert.equal(sign(base), sign(thread({ items: [message("owner", 1, "hello")] })));
  assert.notEqual(sign(base), sign(thread({ items: [message("owner", 1, "hello"), message("persona", 2, "hi")] })));
  assert.notEqual(sign(base), sign(thread({ items: [message("owner", 1, "hello"), message("queued", 0, "later")] })));
  assert.equal(sign(base), sign({ ...base, turn_running: true, context_tokens: 5 }), "what the list does not draw does not redraw it");
});

test("a goal card is redrawn when its goal is cancelled, and a task card when its review verdict arrives", () => {
  const goalItem = (goal: Goal): ThreadItem => ({ ...message("goal", 3, ""), goal });
  const taskItem = (verdict: "" | "pass" | "fail"): ThreadItem => ({ ...message("task", 4, ""), task: { id: "t1", title: "T", state: "active", goal_id: "g1", attempts: 1, review_verdict: verdict, kind: "code" } });
  const sign = (items: ThreadItem[]) => threadSignature(thread({ items }), "Erlich", "Erlich");

  assert.notEqual(sign([goalItem(blank("g1"))]), sign([goalItem({ ...blank("g1"), cancelled: 2 })]));
  assert.notEqual(sign([goalItem(blank("g1"))]), sign([goalItem({ ...blank("g1"), note: "changed" })]));
  assert.notEqual(sign([taskItem("")]), sign([taskItem("pass")]));
});

test("a rename of the persona or of the host redraws the list, because the cards print the names", () => {
  const base = thread({ items: [message("persona", 1, "hi")] });

  assert.notEqual(threadSignature(base, "Erlich", "Erlich"), threadSignature(base, "Jared", "Erlich"));
  assert.notEqual(threadSignature(base, "Jared", "Erlich"), threadSignature(base, "Jared", "Gavin"));
});

test("the new-conversation buttons are rebuilt when the confirm opens or the role changes, and not when the thread moves on", () => {
  const key = (t: Thread | null, confirming: boolean) => controlsKey(t, confirming);

  assert.equal(key(thread(), false), key(thread({ turn_running: true, items: [message("owner", 1, "x")], context_tokens: 9 }), false));
  assert.notEqual(key(thread(), false), key(thread(), true));
  assert.notEqual(key(thread(), false), key(thread({ role: "builder" }), false));
  assert.notEqual(key(null, false), key(thread(), false));
});

test("the suggestion cards are rebuilt when a suggestion, a project, who is answering or a permission changes, and not otherwise", () => {
  const suggestion = { id: "s1", brief: "add a logo", at: null };
  const project = { id: "p1", name: "Demo", repository: "/r", base_branch: "main" };
  const allowed = { accept: true, dismiss: true };
  const key = (over: { s?: typeof suggestion[]; p?: typeof project[]; answering?: string; who?: string; allowed?: typeof allowed } = {}) =>
    suggestionsKey(over.s ?? [suggestion], over.p ?? [project], over.answering ?? "", over.who ?? "Erlich", over.allowed ?? allowed);

  assert.equal(key(), key());
  assert.notEqual(key(), key({ s: [suggestion, { ...suggestion, id: "s2" }] }));
  assert.notEqual(key(), key({ p: [] }));
  assert.notEqual(key(), key({ answering: "s1" }));
  assert.notEqual(key(), key({ who: "Jared" }));
  assert.notEqual(key(), key({ allowed: { accept: false, dismiss: true } }));
});

test("the conversation size says how close it is to compacting when a window is set", () => {
  const format = (n: number) => `${n / 1000}k`;
  assert.equal(contextText({ context_tokens: 0, context_window: 200000 }, format), "No turns yet");
  assert.equal(contextText({ context_tokens: 52000, context_window: 200000 }, format), "52k of 200k before it compacts");
  assert.match(contextText({ context_tokens: 52000, context_window: 0 }, format), /52k so far/);
  assert.match(compactionText("done"), /compacted/);
  assert.match(compactionText("failed"), /did not work/);
});

const at = "2026-11-27T12:00:00Z";
const wire = (type: string, data: object) => {
  const decoded = decodeEvent({ seq: 1, type, v: 1, at, data });
  assert.ok(decoded);
  return decoded;
};

const scopeOf = (role: string, over: Partial<ThreadScope> = {}): ThreadScope => ({
  personaId: "erlich",
  role,
  personaOfRun: (runId) => ({ mine: "erlich", theirs: "dinesh" })[runId] ?? "",
  personaOfTask: (taskId) => ({ built: "erlich", others: "dinesh" })[taskId] ?? "",
  goalOfTask: (taskId) => (taskId === "goal-task" ? "g1" : ""),
  ...over,
});

test("a persona event moves the page of that persona and no other", () => {
  const queued = (personaId: string) => wire("persona.message_queued", { persona_id: personaId, message_id: "m", text: "hi" });
  const host = scopeOf("host");

  assert.equal(eventTouchesThread(queued("erlich"), host), true);
  assert.equal(eventTouchesThread(queued("dinesh"), host), false);
  assert.equal(eventTouchesThread(wire("persona.message_delivered", { persona_id: "erlich", message_id: "m", run_id: "theirs" }), host), true, "it is about the persona, whichever run it names");
  assert.equal(eventTouchesThread(wire("persona.goal_suggested", { persona_id: "erlich", suggestion_id: "s", brief: "x" }), host), true);
  assert.equal(eventTouchesThread(wire("persona.suggestion_resolved", { persona_id: "dinesh", suggestion_id: "s", outcome: "dismissed", goal_id: "" }), host), false);
  assert.equal(eventTouchesThread(wire("persona.conversation_started", { persona_id: "erlich", session: "x" }), host), true);
  assert.equal(eventTouchesThread(wire("persona.conversation_ended", { persona_id: "erlich", session: "x" }), host), true);
  assert.equal(eventTouchesThread(wire("persona.updated", { persona_id: "erlich", from: "a", to: "b" }), host), true);
});

test("a run event moves the page of the persona that owns the run, found by the run or by the event itself", () => {
  const host = scopeOf("host");

  assert.equal(eventTouchesThread(wire("run.message", { run_id: "mine", role: "assistant", text: "hi" }), host), true);
  assert.equal(eventTouchesThread(wire("run.message", { run_id: "theirs", role: "assistant", text: "hi" }), host), false);
  assert.equal(eventTouchesThread(wire("run.message", { run_id: "unknown", role: "assistant", text: "hi" }), host), false);
  assert.equal(eventTouchesThread(wire("run.started", { run_id: "fresh", persona_id: "erlich", workspace: "w", model: "m", confined: true }), host), true);
  assert.equal(eventTouchesThread(wire("run.started", { run_id: "fresh", persona_id: "dinesh", workspace: "w", model: "m", confined: true }), host), false);
  for (const type of ["run.hibernated", "run.ended", "run.resumed", "run.interrupted", "run.turn.interrupted", "run.compacted", "run.turn.completed", "run.init.validated"]) {
    const data = {
      "run.hibernated": {}, "run.ended": { outcome: "stopped", exit_code: 0, swept: 0 }, "run.resumed": { cli_version: "v" }, "run.interrupted": { reason: "r" },
      "run.turn.interrupted": { escalated: false }, "run.compacted": { result: "done", pre_tokens: 1, detail: "" },
      "run.turn.completed": { is_error: false, terminal_reason: "", turns: 1, input: 1, output: 1, cache_read: 0, cache_write: 0, cost_usd: 0, context_tokens: 1 },
      "run.init.validated": { cli_version: "v", tools: [], permission_mode: "p" },
    }[type];
    assert.equal(eventTouchesThread(wire(type, { run_id: "mine", ...data }), host), true, type);
    assert.equal(eventTouchesThread(wire(type, { run_id: "theirs", ...data }), host), false, type);
  }
});

test("tool calls and approvals do not move the thread, whoever owns the run", () => {
  const host = scopeOf("host");

  assert.equal(eventTouchesThread(wire("tool.completed", { run_id: "mine", tool_use_id: "u", is_error: false, size: 1, preview: "" }), host), false);
  assert.equal(eventTouchesThread(wire("approval.decided", { run_id: "mine", approval_id: "a", tool_use_id: "u", decision: "allow", keep: "", rules: [], note: "" }), host), false);
});

test("the host page follows the goals and the tasks of goals, a builder page its own tasks, and the reviewer page every task", () => {
  const goalReady = wire("goal.ready", { goal_id: "g1" });
  const merged = wire("task.merged", { task_id: "goal-task", goal_id: "g1", commit: "c" });
  const solo = wire("task.ready", { task_id: "built" });
  const theirs = wire("task.ready", { task_id: "others" });
  const reviewed = wire("receipt.recorded", { task_id: "others", receipt_id: "r", gate: "review", profile: "p", commit: "c", verdict: "pass" });
  const started = wire("task.started", { task_id: "new", run_id: "fresh", persona_id: "erlich", attempt: 1, base: "b", profile: "p" });

  assert.deepEqual([goalReady, merged, solo].map((e) => eventTouchesThread(e, scopeOf("host"))), [true, true, false]);
  assert.deepEqual([goalReady, merged, solo, theirs, reviewed, started].map((e) => eventTouchesThread(e, scopeOf("builder"))), [false, false, true, false, false, true]);
  assert.deepEqual([goalReady, merged, solo, theirs, reviewed].map((e) => eventTouchesThread(e, scopeOf("reviewer"))), [false, true, true, true, true]);
});

test("the pages of every role that takes tasks follow their own tasks like a builder's and the pages of the other roles follow none", () => {
  const solo = wire("task.ready", { task_id: "built" });
  const theirs = wire("task.ready", { task_id: "others" });
  for (const role of ["architect", "researcher", "pm", "qa", "legal", "growth", "devops", "ux"]) {
    assert.deepEqual([solo, theirs].map((e) => eventTouchesThread(e, scopeOf(role))), [true, false], role);
  }
  assert.deepEqual([solo, theirs].map((e) => eventTouchesThread(e, scopeOf("someone-new"))), [false, false]);
});

test("an event that is not about threads, such as a project, moves no page", () => {
  assert.equal(eventTouchesThread(wire("project.added", { project_id: "p", name: "n", root: "r", kind: "repository", repository: "r", base_branch: "main" }), scopeOf("host")), false);
});

test("a share added for this persona reloads the thread, a removal reloads every thread, and a share item has its own key", () => {
  const host = { personaId: "erlich", role: "host", personaOfRun: () => "", personaOfTask: () => "", goalOfTask: () => "", inRoom: () => false } as ThreadScope;
  const added = (persona: string) => wire("share.added", { share_id: "s1", persona_id: persona, run_id: "r", task_id: "", title: "T", note: "", files: [] });
  assert.equal(eventTouchesThread(added("erlich"), host), true);
  assert.equal(eventTouchesThread(added("dinesh"), host), false);
  assert.equal(eventTouchesThread(wire("share.removed", { share_id: "s1" }), host), true);
  assert.equal(itemKey({ seq: 4, at: null, run_id: "r", message_id: "", text: "", kind: "share", goal: null, task: null, share: { id: "s1" } }), "share:s1");
});

test("only a finished persona reply with words in it counts as a reply", () => {
  assert.equal(replyTextOf(message("persona", 1, "Use the retry wrapper.")), "Use the retry wrapper.");
  assert.equal(replyTextOf(message("persona", 1, "  \n ")), null);
  assert.equal(replyTextOf(message("owner", 1, "Use the retry wrapper.")), null);
  assert.equal(replyTextOf(message("queued", 1, "Use the retry wrapper.")), null);
  assert.equal(replyTextOf(message("compaction", 1, "done")), null);
});
