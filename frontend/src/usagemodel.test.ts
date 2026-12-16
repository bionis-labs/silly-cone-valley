import assert from "node:assert/strict";
import { test } from "node:test";

import type { Usage } from "./api.ts";
import { highestShare, metersOf, usageRowOf } from "./usagemodel.ts";

const NOW = Date.parse("2026-12-08T12:00:00Z");
const later = "2026-12-08T15:00:00Z";
const usage = (windows: Usage["windows"]): Usage => ({ windows, personas: [], limits: 0, rooms: {} as never, lane: {} as never, chip: false, as_of_seq: 1 });
const reported = (kind: string, utilization: number | null, extra: Partial<Usage["windows"][number]> = {}) => ({ kind, status: "allowed", utilization, resets_at: later, seen_at: "2026-12-08T11:00:00Z", ...extra });

test("no window reported gives no meter, so the page can say so instead of drawing an empty bar", () => {
  assert.deepEqual(metersOf(usage([]), NOW), []);
  assert.deepEqual(metersOf(null, NOW), []);
});

test("a reported window is a known meter with its share, and the two main windows come first", () => {
  const meters = metersOf(usage([reported("seven_day_opus", 0.1), reported("seven_day", 0.3), reported("five_hour", 0.42)]), NOW);

  assert.deepEqual(meters.map((meter) => meter.key), ["five_hour", "seven_day", "seven_day_opus"]);
  assert.equal(meters[0].share, "42% used");
  assert.equal(meters[0].level, "low");
  assert.equal(meters[0].cue, "");
  assert.match(meters[0].reset, /^Resets at /);
});

test("from 80 per cent the meter says so in words, and a rejected window says the limit was reached", () => {
  const meters = metersOf(usage([reported("five_hour", 0.85), reported("seven_day", 0.5, { status: "rejected" })]), NOW);

  assert.deepEqual(meters.map((meter) => [meter.level, meter.cue]), [["high", "Nearly used"], ["mid", "Limit reached"]]);
});

test("a window with no number is within the limit when allowed and unknown otherwise, and one that reset since the report is unknown, never an empty or full bar", () => {
  const meters = metersOf(usage([reported("five_hour", null), reported("seven_day", 0.9, { resets_at: "2026-12-08T09:00:00Z" }), reported("seven_day_opus", null, { status: "" })]), NOW);

  assert.deepEqual(meters.map((meter) => [meter.known, meter.level, meter.share, meter.fraction]), [[false, "unknown", "Within the limit", 0], [false, "unknown", "Unknown", 0], [false, "unknown", "Unknown", 0]]);
  assert.equal(meters[0].reset, "No percentage reported");
  assert.equal(meters[1].reset, "Reset since the last report");
  assert.equal(meters[2].reset, "The Claude CLI has not reported it yet");
});

test("the highest share ignores unknown windows and is a whole number", () => {
  assert.equal(highestShare(metersOf(usage([reported("five_hour", 0.424), reported("seven_day", 0.61)]), NOW)), 61);
  assert.equal(highestShare(metersOf(usage([reported("five_hour", null)]), NOW)), null);
});

test("a persona's row has the six columns people read, with the pairs joined", () => {
  const row = usageRowOf({ persona_id: "dinesh", runs: 2, turns: 3, input_tokens: 12, output_tokens: 20, cache_read_tokens: 28, cache_write_tokens: 4, context_tokens: 110 }, "Dinesh");

  assert.deepEqual(row.cells.map((cell) => cell.text), ["Dinesh", "2", "3", "12 / 20", "28 / 4", "110"]);
});
