import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { AnyEvent } from "./events.ts";
import { Feed, isScheduled } from "./feed.ts";

const at = "2026-11-25T10:00:00Z";
const run_id = "r1";

const requested = (seq: number): AnyEvent => ({ seq, type: "tool.requested", v: 1, at, data: { run_id, tool_use_id: "t1", tool: "Bash", input: '{"command":"ls"}', input_hash: "h", verdict: "allow", tier: "T0" } });
const completed = (seq: number): AnyEvent => ({ seq, type: "tool.completed", v: 1, at, data: { run_id, tool_use_id: "t1", is_error: false, size: 4, preview: "" } });
const opened = (seq: number): AnyEvent => ({ seq, type: "approval.opened", v: 1, at, data: { run_id, approval_id: "a1", tool_use_id: "t2", tool: "Bash", input: "{}", hash: "h", tier: "T2", expires_at: at } });
const decided = (seq: number): AnyEvent => ({ seq, type: "approval.decided", v: 1, at, data: { run_id, approval_id: "a1", tool_use_id: "t2", decision: "allow", note: "" } });
const said = (seq: number, role: string, text: string): AnyEvent => ({ seq, type: "run.message", v: 1, at, data: { run_id, role, text } });

test("a run that did not start in the mode the app asked for shows the engine's sentence, at the start and at a resume", () => {
  const feed = new Feed();
  const note = "Claude Code started this run in the \"default\" permission mode instead of auto mode, so it may ask you before it uses a tool.";

  feed.load([
    { seq: 1, type: "run.init.validated", v: 1, at, data: { run_id, cli_version: "2.1.335", tools: [], permission_mode: "default", note } },
    { seq: 2, type: "run.resumed", v: 1, at, data: { run_id, cli_version: "2.1.335", note } },
    { seq: 3, type: "run.resumed", v: 1, at, data: { run_id, cli_version: "2.1.335" } },
  ]);

  assert.deepEqual(feed.entries.map((e) => e.detail), [note, note, undefined]);
});

test("a finished tool call updates its own entry instead of adding one", () => {
  const feed = new Feed();
  feed.load([requested(1), completed(2)]);

  assert.equal(feed.entries.length, 1);
  assert.equal(feed.entries[0].status, "done");
});

test("a call that asked the owner shows as its request, not twice", () => {
  const feed = new Feed();
  const asked: AnyEvent = { seq: 1, type: "tool.requested", v: 1, at, data: { run_id, tool_use_id: "t2", tool: "Bash", input: "{}", input_hash: "h", verdict: "ask", tier: "T2" } };

  feed.load([asked, opened(2)]);

  assert.deepEqual(feed.entries.map((e) => e.kind), ["request"]);
});

test("a decision closes the request that was open", () => {
  const feed = new Feed();
  feed.load([opened(1)]);
  assert.equal(feed.entries[0].status, "open");

  feed.add(decided(2));

  assert.equal(feed.entries[0].status, "allowed");
});

test("events that arrive while the history loads are applied after it, once", () => {
  const feed = new Feed();
  feed.add(said(3, "assistant", "later"));
  assert.equal(feed.entries.length, 0);

  feed.load([said(1, "owner", "hi"), said(2, "assistant", "hello"), said(3, "assistant", "later")]);

  assert.deepEqual(feed.entries.map((e) => e.detail), ["hi", "hello", "later"]);
  assert.equal(feed.cursor, 3);
});

test("an event already seen is ignored", () => {
  const feed = new Feed();
  feed.load([said(5, "owner", "hi")]);

  assert.equal(feed.add(said(5, "owner", "hi")), false);
  assert.equal(feed.add(said(4, "owner", "older")), false);
  assert.equal(feed.entries.length, 1);
});

test("a turn the owner stopped is not shown as an error", () => {
  const feed = new Feed();
  const stopped: AnyEvent = { seq: 1, type: "run.turn.completed", v: 1, at, data: { run_id, is_error: true, terminal_reason: "aborted_tools", turns: 1, input: 1, output: 1, cache_read: 0, cache_write: 0, cost_usd: 0, context_tokens: 1 } };

  feed.load([stopped]);

  assert.equal(feed.entries[0].kind, "turn");
  assert.equal(feed.entries[0].title, "Turn stopped");
});

test("owner and assistant messages are told apart", () => {
  const feed = new Feed();
  feed.load([said(1, "owner", "hi"), said(2, "assistant", "hello")]);

  assert.deepEqual(feed.entries.map((e) => e.kind), ["owner", "assistant"]);
});

test("a message a schedule sent is titled Schedule, in the engine's own words, and the owner's stays You", () => {
  const engine = readFileSync(new URL("../../domain/schedulemessage.go", import.meta.url), "utf8");
  const said = (name: string) => new RegExp(`${name}\\s+= "([^"]+)"`).exec(engine)![1]!;
  for (const line of ["scheduleRan", "scheduleByHand", "scheduleStopped"]) assert.ok(isScheduled(`${said("ScheduledTitle")}Errors\n${said(line)}\nLook.`), line);
  assert.ok(!isScheduled("Scheduled: lunch\nThe schedule changed."));
  assert.ok(!isScheduled("hi"));
});

test("a tripped breaker is a problem entry that says what the engine did and why", () => {
  const feed = new Feed();
  const tripped = (seq: number, action: string, enforced: boolean): AnyEvent => ({ seq, type: "run.breaker_tripped", v: 1, at, data: { run_id, breaker: "tool_loop", action, tool: "Bash", count: 8, detail: "repeated the same call 8 times", enforced } });

  feed.load([tripped(1, "steer", true), tripped(2, "stop", true), tripped(3, "freeze", true), tripped(4, "stop", false)]);

  assert.deepEqual(feed.entries.map((e) => e.kind), ["problem", "problem", "problem", "problem"]);
  assert.deepEqual(feed.entries.map((e) => e.title), [
    "Told to change approach",
    "Stopped by a circuit breaker",
    "Coned off by a circuit breaker",
    "Stopped by a circuit breaker (breakers are off, nothing was done)",
  ]);
  assert.equal(feed.entries[1].detail, "repeated the same call 8 times");
});

test("a breaker that could not read the history of a resumed run says so", () => {
  const feed = new Feed();
  const blind: AnyEvent = { seq: 1, type: "run.breaker_tripped", v: 1, at, data: { run_id, breaker: "history_unreadable", action: "", tool: "", count: 0, detail: "the circuit breakers could not read this run's history and count from zero", enforced: false } };

  feed.load([blind]);

  assert.deepEqual(feed.entries.map((e) => [e.kind, e.title]), [["problem", "Circuit breakers lost this run's history"]]);
});

test("a tool call of a regular Claude session says that the owner's settings decided, not an engine verdict", () => {
  const feed = new Feed();
  const deferred: AnyEvent = { seq: 1, type: "tool.requested", v: 1, at, data: { run_id, tool_use_id: "t3", tool: "Bash", input: "{}", input_hash: "h", verdict: "left_to_runtime", tier: "T0" } };

  feed.load([deferred]);

  assert.equal(feed.entries[0].note, "your Claude settings decide");
  assert.equal(feed.entries[0].status, undefined);
});

const submitted = (seq: number, isError: boolean): AnyEvent[] => [
  { seq, type: "tool.requested", v: 1, at, data: { run_id, tool_use_id: "s1", tool: "mcp__scv__work_submit", input: "{}", input_hash: "h", verdict: "allow", tier: "T0" } },
  { seq: seq + 1, type: "tool.completed", v: 1, at, data: { run_id, tool_use_id: "s1", is_error: isError, size: 4, preview: "" } },
];
const ended = (seq: number, outcome: string): AnyEvent => ({ seq, type: "run.ended", v: 1, at, data: { run_id, outcome, exit_code: 1, swept: 0 } });

test("a run that handed its work in and was then stopped ends as handed in", () => {
  const feed = new Feed();
  feed.load([...submitted(1, false), ended(3, "stopped")]);

  assert.equal(feed.handedIn, true);
  assert.equal(feed.entries.at(-1)?.detail, "handed_in");
  assert.equal(feed.endedAs("stopped"), "handed_in");
});

test("a run whose hand-in failed, or that never tried, still ends as stopped", () => {
  const failed = new Feed();
  failed.load([...submitted(1, true), ended(3, "stopped")]);
  const never = new Feed();
  never.load([ended(1, "stopped")]);

  assert.equal(failed.entries.at(-1)?.detail, "stopped");
  assert.equal(failed.endedAs("stopped"), "stopped");
  assert.equal(never.endedAs("stopped"), "stopped");
});

test("a hand-in does not hide a run that crashed afterwards", () => {
  const feed = new Feed();
  feed.load([...submitted(1, false), ended(3, "crashed")]);

  assert.equal(feed.endedAs("crashed"), "crashed");
});
