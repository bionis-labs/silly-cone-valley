import assert from "node:assert/strict";
import { test } from "node:test";

import { ApiError, type LogCheck } from "./api.ts";
import { buttonFor, eventCount, failureText, logChecker, logCheckLimits, reasonText, stateOf, verdictLine, type LogCheckOutcome } from "./auditmodel.ts";
import { onceKey } from "./idempotency.ts";

const intact = (events: number): LogCheck => ({ ok: true, events, checked_at: "2026-12-02T12:30:00Z" });
const broken = (events: number, seq: number, reason: string): LogCheck => ({ ok: false, events, first_bad_seq: seq, reason, checked_at: "2026-12-02T12:30:00Z" });

test("an intact log says how many events were checked, with a thousands separator", () => {
  assert.equal(verdictLine(intact(12408)), "Checked 12,408 events. The chain is intact.");
});

test("one event is singular and an empty log says there is nothing to check yet", () => {
  assert.equal(verdictLine(intact(1)), "Checked 1 event. The chain is intact.");
  assert.equal(eventCount(1), "1 event");
  assert.equal(eventCount(2), "2 events");
  assert.equal(verdictLine(intact(0)), "The log is empty, so there is nothing to check yet.");
});

test("a broken chain names the first bad event, the reason in plain words and that the events before it still check out", () => {
  assert.equal(
    verdictLine(broken(5200, 5201, "hash_mismatch")),
    "The chain breaks at event 5,201: this event was changed after it was written. Events before it still check out.",
  );
});

test("every reason the engine can send has its own plain sentence and an unknown one still reads as a sentence", () => {
  assert.equal(reasonText("hash_mismatch"), "this event was changed after it was written");
  assert.equal(reasonText("link_broken"), "it does not follow from the event before it, so one of them was changed or replaced");
  assert.equal(reasonText("sequence_gap"), "one or more events are missing just before it");
  assert.equal(reasonText("something_new"), "it does not match the chain");
  assert.equal(reasonText(undefined), "it does not match the chain");
});

test("a break at the very first event does not claim that earlier events check out", () => {
  assert.equal(verdictLine(broken(0, 2, "sequence_gap")), "The chain breaks at event 2: one or more events are missing just before it.");
});

test("the limits say what a change in the middle is, what it cannot see and that the vault is not covered", () => {
  assert.match(logCheckLimits, /changed or deleted/);
  assert.match(logCheckLimits, /reads the events only/);
  assert.match(logCheckLimits, /tables the app reads its current state from/);
  assert.match(logCheckLimits, /run, task, goal or war room an event is filed under/);
  assert.match(logCheckLimits, /cut off the end of the log/);
  assert.match(logCheckLimits, /Someone who can write the database can add events at the end that pass/);
  assert.match(logCheckLimits, /vault is not covered.*git, not in this log/);
});

test("the button reads Verify the log, then Verify again after a result and Try again after a busy answer or a failure", () => {
  const fresh = stateOf(null);
  assert.deepEqual(buttonFor("idle", fresh), { label: "Verify the log", busy: false });
  assert.deepEqual(buttonFor("idle", stateOf({ kind: "checked", result: intact(3) })), { label: "Verify again", busy: false });
  assert.deepEqual(buttonFor("idle", stateOf({ kind: "checked", result: broken(3, 4, "link_broken") })), { label: "Verify again", busy: false });
  assert.deepEqual(buttonFor("idle", stateOf({ kind: "busy" })), { label: "Try again", busy: false });
  assert.deepEqual(buttonFor("idle", stateOf({ kind: "failed", error: new Error("x") })), { label: "Try again", busy: false });
  assert.deepEqual(buttonFor("checking", fresh), { label: "Verifying the log…", busy: true });
});

test("a state carries the verdict line and the time for a result, the busy sentence for a busy answer and the error for a failure", () => {
  const state = stateOf({ kind: "checked", result: intact(2) });
  assert.equal(state.kind, "intact");
  assert.equal(state.kind === "intact" && state.line, "Checked 2 events. The chain is intact.");
  assert.equal(state.kind === "intact" && /^Checked .*2026.*\.$/.test(state.time), true);
  assert.equal(stateOf({ kind: "checked", result: broken(1, 2, "hash_mismatch") }).kind, "broken");
  assert.deepEqual(stateOf({ kind: "busy" }), { kind: "busy", line: "A check is already running. Try again in a moment." });
  assert.deepEqual(stateOf({ kind: "ignored" }), { kind: "fresh" });
});

test("a click while a check runs is ignored and sends nothing", async () => {
  let finish: (value: LogCheck) => void = () => {};
  const keys: string[] = [];
  const checker = logChecker((key) => {
    keys.push(key);
    return new Promise((resolve) => (finish = resolve));
  });
  assert.equal(checker.phase, "idle");

  const first = checker.click();
  assert.equal(checker.phase, "checking");
  const second = await Promise.race([checker.click(), new Promise<LogCheckOutcome>((resolve) => setTimeout(() => resolve({ kind: "failed", error: "waited" }), 200))]);
  finish(intact(4));

  assert.deepEqual(second, { kind: "ignored" });
  assert.deepEqual(await first, { kind: "checked", result: intact(4) });
  assert.equal(keys.length, 1);
  assert.equal(checker.phase, "idle");
});

test("a failed check keeps its idempotency key for the retry and a finished one starts the next click with a new key", async () => {
  const keys: string[] = [];
  const answers: Array<() => Promise<LogCheck>> = [() => Promise.reject(new Error("the line dropped")), () => Promise.resolve(intact(1)), () => Promise.resolve(intact(2))];
  let n = 0;
  const checker = logChecker((key) => {
    keys.push(key);
    return answers[n++]();
  }, onceKey(() => `key-${keys.length}`));

  const failed = await checker.click();
  const retried = await checker.click();
  const next = await checker.click();

  assert.equal(failed.kind, "failed");
  assert.equal(retried.kind, "checked");
  assert.equal(next.kind, "checked");
  assert.deepEqual(keys, ["key-0", "key-0", "key-2"]);
});

test("the engine's busy answer is its own outcome, and the next click uses a new key", async () => {
  const keys: string[] = [];
  const answers: Array<() => Promise<LogCheck>> = [() => Promise.reject(new ApiError(409, "audit_busy", "audit: a check of the log is already running")), () => Promise.resolve(intact(1))];
  let n = 0;
  const checker = logChecker((key) => {
    keys.push(key);
    return answers[n++]();
  }, onceKey(() => `key-${keys.length}`));

  const busy: LogCheckOutcome = await checker.click();
  await checker.click();

  assert.deepEqual(busy, { kind: "busy" });
  assert.deepEqual(keys, ["key-0", "key-1"]);
});

test("any other engine error is a failure that carries the error", async () => {
  const error = new ApiError(500, "internal", "something went wrong, see the engine log");
  const checker = logChecker(() => Promise.reject(error));

  assert.deepEqual(await checker.click(), { kind: "failed", error });
});

test("a stopped scan has its own sentence and any other failure is capitalised and ends with a full stop", () => {
  assert.equal(failureText(new ApiError(503, "audit_stopped", "audit: the check stopped before the end of the log")), "The check stopped after 2 minutes before the end of the log.");
  assert.equal(failureText(new ApiError(500, "internal", "something went wrong, see the engine log")), "Could not check the log. Something went wrong, see the engine log.");
  assert.equal(failureText(new Error("offline")), "Could not check the log. Can't reach the engine. Try again.");
});
