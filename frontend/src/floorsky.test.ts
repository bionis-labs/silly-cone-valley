import assert from "node:assert/strict";
import { test } from "node:test";

import { skyDueIn, skyForTheme, skyOf, stepOf } from "./floorsky.ts";

const at = (hours: number, minutes = 0, seconds = 0) => new Date(2026, 11, 13, hours, minutes, seconds).getTime();

test("the sky is quantised to ten minute steps of the local clock", () => {
  assert.equal(stepOf(at(0, 0)), 0);
  assert.equal(stepOf(at(0, 9, 59)), 0);
  assert.equal(stepOf(at(0, 10)), 1);
  assert.equal(stepOf(at(23, 59)), 143);
  assert.deepEqual(skyOf(at(12, 3)), skyOf(at(12, 9, 59)));
  assert.notDeepEqual(skyOf(at(12, 9)), skyOf(at(12, 10)));
  assert.equal(skyOf(at(12, 4)).key, skyOf(at(12, 6)).key);
});

test("the phases follow the day", () => {
  const phases = [[2, "night"], [6, "dawn"], [12, "day"], [18, "golden"], [20, "dusk"], [23, "night"]] as const;
  for (const [hour, phase] of phases) assert.equal(skyOf(at(hour)).phase, phase, `${hour}:00`);
});

test("stars show at night only, and the day has none", () => {
  assert.equal(skyOf(at(2)).stars, 1);
  assert.equal(skyOf(at(13)).stars, 0);
  assert.ok(skyOf(at(19, 40)).stars > 0 && skyOf(at(19, 40)).stars < 1);
});

test("the sun crosses by day and the moon by night, low at the ends", () => {
  const noon = skyOf(at(12, 30)).body;
  assert.equal(noon?.kind, "sun");
  assert.ok((noon?.height ?? 0) > 0.9);
  const low = skyOf(at(18, 50)).body;
  assert.equal(low?.kind, "sun");
  assert.ok((low?.height ?? 1) < 0.2);
  const moon = skyOf(at(1)).body;
  assert.equal(moon?.kind, "moon");
  assert.ok((moon?.across ?? -1) >= 0 && (moon?.across ?? 2) <= 1);
  const earlier = skyOf(at(21, 30)).body;
  const later = skyOf(at(3)).body;
  assert.ok((earlier?.across ?? 1) < (later?.across ?? 0));
});

test("the end of the day is nearly the start of the next", () => {
  const near = (a: string, b: string) => [1, 3, 5].every((i) => Math.abs(Number.parseInt(a.slice(i, i + 2), 16) - Number.parseInt(b.slice(i, i + 2), 16)) <= 4);
  assert.ok(near(skyOf(at(23, 50)).top, skyOf(at(0, 0)).top));
});

test("the next change is at the next ten minute boundary", () => {
  assert.equal(skyDueIn(at(12, 3, 0)), 7 * 60_000);
  assert.equal(skyDueIn(at(12, 10, 0)), 10 * 60_000);
  assert.equal(skyDueIn(at(12, 9, 30)), 30_000);
});

test("the office theme dims a bright sky and lifts a dark one", () => {
  const day = skyOf(at(12));
  const dimmed = skyForTheme(day, "night");
  assert.notEqual(dimmed.top, day.top);
  assert.equal(skyForTheme(day, "day"), day);
  const night = skyOf(at(2));
  assert.equal(skyForTheme(night, "night"), night);
  assert.notEqual(skyForTheme(night, "day").top, night.top);
});
