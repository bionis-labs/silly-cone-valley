import assert from "node:assert/strict";
import { test } from "node:test";

import type { Usage } from "./api.ts";
import { emptyStack, HIGH_AT, levelOf, stackOf, usedText, windowsOf } from "./floorusage.ts";
import { clockTime } from "./format.ts";

const now = Date.parse("2026-12-03T12:00:00Z");
const fakeCliReset = new Date(4102444800 * 1000).toISOString();

const window = (kind: string, utilization: number, over: Partial<Usage["windows"][number]> = {}): Usage["windows"][number] => ({ kind, status: "allowed", utilization, resets_at: "2026-12-03T15:00:00Z", seen_at: "2026-12-03T11:59:00Z", ...over });
const usage = (windows: Usage["windows"]): Usage => ({ as_of_seq: 1, lane: { paused: false, reason: "", resumes_at: null, detail: "" }, chip: false, limits: 0, windows, personas: [], rooms: {} as never });

test("the stack shows the weekly window when the CLI reports it, with its fraction, level and the Usage page's words", () => {
  const stack = stackOf(usage([window("five_hour", 0.42), window("seven_day", 0.3)]), now);
  assert.equal(stack.shown.label, "Weekly window");
  assert.equal(stack.shown.kind === "known" && stack.shown.fraction, 0.3);
  assert.equal(stack.shown.words, `Weekly window: 30% used, resets at ${clockTime("2026-12-03T15:00:00Z", now)}`);
  assert.equal(usedText(stack.shown), "30% used");
  assert.deepEqual(stack.listed.map((reading) => reading.label), ["Weekly window", "5-hour window"]);
});

test("a plan with only a weekly window shows it and lists nothing about a 5-hour one", () => {
  const stack = stackOf(usage([window("seven_day", 0.87)]), now);
  assert.equal(stack.shown.kind === "known" && stack.shown.fraction, 0.87);
  assert.deepEqual(stack.listed.map((reading) => reading.label), ["Weekly window"]);
});

test("the 5-hour window stands in when there is no usable weekly one: not reported, or reset since the last report", () => {
  assert.equal(stackOf(usage([window("five_hour", 0.6)]), now).shown.label, "5-hour window");
  const stale = stackOf(usage([window("seven_day", 0.9, { resets_at: "2026-12-03T11:00:00Z" }), window("five_hour", 0.6)]), now);
  assert.equal(stale.shown.label, "5-hour window");
  assert.deepEqual(stale.listed.map((reading) => reading.kind), ["unknown", "known"]);
});

test("the CLI's always-full window that resets in 2099 says what it is: full, with its limit, and its far reset", () => {
  const { shown } = stackOf(usage([window("five_hour", 1, { status: "rejected", resets_at: fakeCliReset })]), now);
  assert.equal(shown.kind === "known" && shown.level, "full");
  assert.match(shown.words, /^5-hour window: 100% used, limit reached, resets at .*2100|2099/);
});

test("nothing reported is unknown, never full and never empty: no snapshot, no windows, a snapshot of a shape the page does not know", () => {
  for (const given of [null, undefined, {} as Usage, usage([]), { windows: "none" } as unknown as Usage, { windows: null } as unknown as Usage]) {
    const stack = stackOf(given, now);
    assert.equal(stack.shown.kind, "unknown");
    assert.match(stack.shown.words, /^Weekly window: unknown, the Claude CLI has not reported it yet$/);
    assert.deepEqual(stack.listed, [stack.shown]);
  }
  assert.deepEqual(stackOf(null, 0), emptyStack);
  assert.equal(usedText(emptyStack.shown), "unknown");
});

test("a window that is reported but has no number is unknown, and zero is a real, empty stack", () => {
  assert.equal(stackOf(usage([window("five_hour", Number.NaN)]), now).shown.kind, "unknown");
  assert.equal(stackOf(usage([window("five_hour", null as unknown as number)]), now).shown.kind, "unknown", "the engine sends null for a window the CLI gave no number for");
  assert.equal(stackOf(usage([window("five_hour", Number.POSITIVE_INFINITY)]), now).shown.kind, "unknown");
  assert.equal(stackOf(usage([window("five_hour", "0.5" as unknown as number)]), now).shown.kind, "unknown");
  const zero = stackOf(usage([window("five_hour", 0)]), now).shown;
  assert.equal(zero.kind === "known" && zero.fraction, 0);
  assert.equal(zero.kind === "known" && zero.level, "low");
  assert.match(zero.words, /^5-hour window: 0% used/);
});

test("a fraction outside 0 to 1 is held to the window, not carried past it", () => {
  const over = windowsOf(usage([window("five_hour", 7.5), window("seven_day", -2)]), now);
  assert.equal(over.fiveHour.kind === "known" && over.fiveHour.fraction, 1);
  assert.equal(over.weekly.kind === "known" && over.weekly.fraction, 0);
});

test("a window whose reset time has passed is unknown, not the number it last had", () => {
  const stale = stackOf(usage([window("five_hour", 0.9, { resets_at: "2026-12-03T11:00:00Z" })]), now).shown;
  assert.equal(stale.kind, "unknown");
  assert.equal(stale.kind === "unknown" && stale.why, "reset");
  assert.match(stale.words, /^5-hour window: reset since the last report$/);
  assert.equal(usedText(stale), "reset since the last report");
  assert.equal(stackOf(usage([window("five_hour", 0.9, { resets_at: new Date(now).toISOString() })]), now).shown.kind, "unknown", "a reset at this very moment has happened");
  const nowhere = stackOf(usage([window("five_hour", 0.4, { resets_at: null })]), now).shown;
  assert.equal(nowhere.kind, "known");
  assert.equal(nowhere.words, `5-hour window: 40% used, no reset time reported, last reported at ${clockTime("2026-12-03T11:59:00Z", now)}`, "a window with no reset time says how old the report is, so a stale number is not read as live");
  assert.equal(stackOf(usage([window("five_hour", 0.4, { resets_at: "not a time" })]), now).shown.kind, "known");
});

test("the other windows the CLI reports are listed after the two, in the order reported", () => {
  const { listed } = stackOf(usage([window("seven_day_opus", 0.7), window("five_hour", 0.1), window("seven_day_sonnet", 0.2), window("mystery", 0.3), window("seven_day", 0.4)]), now);
  assert.deepEqual(listed.map((reading) => reading.label), ["Weekly window", "5-hour window", "Weekly window, Opus", "Weekly window, Sonnet", "mystery"]);
});

test("the level steps at half and at 80 per cent, and a full window is its own level", () => {
  assert.deepEqual([0, 0.49, 0.5, 0.79, HIGH_AT, 0.99, 1].map(levelOf), ["low", "low", "mid", "mid", "high", "high", "full"]);
  assert.equal(HIGH_AT, 0.8);
});

test("no money is anywhere in the words, whatever the window says", () => {
  const { listed } = stackOf(usage([window("five_hour", 1, { status: "rejected" }), window("seven_day_opus", 0.2)]), now);
  for (const reading of listed) assert.doesNotMatch(reading.words, /[$€£]|dollar|cost|price|cap\b|budget/i);
});
