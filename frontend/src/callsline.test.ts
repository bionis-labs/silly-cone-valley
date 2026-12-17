import assert from "node:assert/strict";
import { test } from "node:test";

import { callsText, MAX_CALL_RUNS, placeCalls, recentRuns, skippedRuns, stateText, type Anchor } from "./callsline.ts";
import type { Column } from "./runbarcode.ts";

const call = (seq: number, over: Partial<Column> = {}): Column => ({ seq, at: seq, kind: "read", repeat: 1, label: "Reading a file", outcome: "done", ...over });
const at = (seq: number, runId = "r1"): Anchor => ({ seq, runId });

test("calls land after the last message of their run that came before them", () => {
  const placed = placeCalls([at(10), at(20)], () => [call(12), call(13), call(25)]);

  assert.deepEqual(placed.map((group) => [group.index, group.before, group.calls.map((c) => c.seq)]), [[0, false, [12, 13]], [1, false, [25]]]);
});

test("calls before the first message of a run sit above it", () => {
  const placed = placeCalls([at(10)], () => [call(4), call(5)]);

  assert.deepEqual(placed.map((group) => [group.index, group.before]), [[0, true]]);
});

test("cards without a run take no calls, and each run keeps its own calls", () => {
  const calls = new Map([["r1", [call(11)]], ["r2", [call(31)]]]);
  const placed = placeCalls([at(10, "r1"), null, at(30, "r2")], (run) => calls.get(run) ?? []);

  assert.deepEqual(placed.map((group) => group.index), [0, 2]);
});

test("a quiet gap is not a call, and a group keeps its key while it grows", () => {
  const one = placeCalls([at(10)], () => [call(11), call(12, { kind: "gap" })]);
  const two = placeCalls([at(10)], () => [call(11), call(13)]);

  assert.equal(one[0].calls.length, 1);
  assert.equal(one[0].key, two[0].key);
});

test("only the latest few runs are read", () => {
  const anchors = Array.from({ length: MAX_CALL_RUNS + 3 }, (_, index) => at(index + 1, `r${index}`));

  assert.deepEqual(recentRuns(anchors), anchors.slice(-MAX_CALL_RUNS).map((anchor) => anchor.runId));
  assert.equal(skippedRuns(anchors), 3);
  assert.equal(skippedRuns(anchors.slice(-MAX_CALL_RUNS)), 0);
});

test("the line counts calls and says how many failed or were denied", () => {
  assert.equal(callsText([call(1)]), "1 tool call");
  assert.equal(callsText([call(1), call(2, { outcome: "failed" }), call(3, { kind: "denied", outcome: "failed" })]), "3 tool calls, 1 failed, 1 denied");
  assert.equal(stateText(call(1, { outcome: "running" })), "Running");
  assert.equal(stateText(call(1, { kind: "denied", outcome: "failed" })), "Denied");
});
