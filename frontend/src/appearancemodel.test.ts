import assert from "node:assert/strict";
import { test } from "node:test";

import { colourAnnouncement, contrastSummary, isBlue, noteLines, ratioText, readingsOf, rowText, type ThemeReading } from "./appearancemodel.ts";
import { parseHex, presets } from "./colour.ts";

const hex = (value: string) => parseHex(value)!;

test("a ratio is cut, never rounded up, so a pair just under the line never reads as passing", () => {
  assert.equal(ratioText(4.4999), "4.4 to 1");
  assert.equal(ratioText(4.5), "4.5 to 1");
  assert.equal(ratioText(21), "21.0 to 1");
});

test("the readings cover Night then Daylight with every measured row", () => {
  const readings = readingsOf(presets[0].primary, presets[0].accent);
  assert.deepEqual(readings.map((reading) => reading.name), ["Night", "Daylight"]);
  for (const reading of readings) assert.ok(reading.rows.length >= 15);
  assert.equal(rowText(readings[0].rows[0]).startsWith("Text on the page: "), true);
});

test("every preset reads as passing, naming the closest pair", () => {
  for (const preset of presets) assert.match(contrastSummary(readingsOf(preset.primary, preset.accent)), /^Every pair is readable in Night and Daylight\. The closest is [a-z]/);
});

test("a pair under its minimum is named with its theme and the minimum it misses", () => {
  const base = readingsOf(presets[0].primary, presets[0].accent)[0];
  const broken: ThemeReading = { ...base, rows: [{ ...base.rows[0], ratio: 3.2 }] };
  assert.equal(contrastSummary([broken]), "Text on the page in Night is 3.2 to 1, below the 4.5 to 1 it needs.");
});

test("adjustments are prefixed with the theme they happened in", () => {
  const readings = readingsOf(hex("#ffee00"), hex("#ffee00"));
  const lines = noteLines(readings);
  assert.ok(lines.length > 0);
  assert.ok(lines.every((line) => /^(Night|Daylight): /.test(line)));
});

test("announcements name a preset, or the two codes when none matches", () => {
  assert.equal(colourAnnouncement(presets[2].primary, presets[2].accent), "Colours set to Purple.");
  assert.equal(colourAnnouncement(hex("#123456"), presets[0].accent), `Colours set to primary #123456 and accent ${presets[0].accent}.`);
  assert.equal(isBlue(presets[0].primary, presets[0].accent), true);
  assert.equal(isBlue(presets[0].primary, presets[1].accent), false);
});
