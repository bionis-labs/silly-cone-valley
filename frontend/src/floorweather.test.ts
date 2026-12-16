import assert from "node:assert/strict";
import { test } from "node:test";

import { conditionsDueIn, conditionsKey, conditionsOf, DRIFT_MS, FLASH_MS, outsideOf, outsideText, WEATHER_KINDS, type Outside } from "./floorweather.ts";

const outside = (kind: Outside["kind"]): Outside => ({ kind, tempC: 14, place: "Santiago" });

test("the wire reads into the closed set and nothing else", () => {
  assert.equal(outsideOf(null), null);
  assert.equal(outsideOf({ set: true, place: "x", outside: null }), null);
  assert.equal(outsideOf({ set: true, place: "x", outside: { kind: "hail", temp_c: 3, place: "x" } }), null);
  assert.equal(outsideOf({ set: true, place: "x", outside: { kind: "rain", temp_c: Number.NaN, place: "x" } }), null);
  assert.deepEqual(outsideOf({ set: true, place: "x", outside: { kind: "rain", temp_c: 14.6, place: "Santiago" } }), { kind: "rain", tempC: 15, place: "Santiago" });
  for (const kind of WEATHER_KINDS) assert.ok(outsideOf({ set: true, place: "", outside: { kind, temp_c: 0, place: "" } }));
});

test("the text equivalent is plain words", () => {
  assert.equal(outsideText(outside("rain")), "Outside: rain, 14 degrees");
  assert.equal(outsideText({ ...outside("partly_cloudy"), tempC: -3 }), "Outside: partly cloudy, -3 degrees");
});

test("clouds drift only with Motion on, and only kinds that have clouds", () => {
  const ms = DRIFT_MS * 40 + 1000;
  assert.equal(conditionsOf(outside("cloudy"), ms, false)?.drift, 0);
  assert.equal(conditionsOf(outside("cloudy"), ms, true)?.drift, 40);
  assert.equal(conditionsOf(outside("clear"), ms, true)?.drift, 0);
  assert.equal(conditionsOf(outside("fog"), ms, true)?.drift, 0);
  assert.equal(conditionsOf(null, ms, true), null);
});

test("lightning is one short static frame, rare, storm only and never under Motion off", () => {
  let flashes = 0;
  let lastAt = -Infinity;
  for (let ms = 0; ms < DRIFT_MS * 100; ms += 50) {
    if (conditionsOf(outside("storm"), ms, true)?.flash) {
      flashes++;
      if (ms - lastAt > FLASH_MS) assert.ok(ms - lastAt >= 5000, "no more than once per five seconds");
      lastAt = ms;
    }
    assert.equal(conditionsOf(outside("storm"), ms, false)?.flash, false);
    assert.equal(conditionsOf(outside("rain"), ms, true)?.flash, false);
  }
  assert.ok(flashes > 0);
});

test("the next change is the next drift beat, or the end of a flash, or nothing", () => {
  assert.equal(conditionsDueIn(outside("cloudy"), DRIFT_MS * 3 + 1000, true), DRIFT_MS - 1000);
  assert.equal(conditionsDueIn(outside("cloudy"), 1000, false), null);
  assert.equal(conditionsDueIn(outside("clear"), 1000, true), null);
  assert.equal(conditionsDueIn(outside("storm"), 100, true), FLASH_MS - 100);
  assert.equal(conditionsDueIn(outside("storm"), DRIFT_MS + 100, true), DRIFT_MS - 100);
});

test("the key changes exactly when the drawing does", () => {
  const a = conditionsKey(conditionsOf(outside("cloudy"), 0, true));
  assert.equal(a, conditionsKey(conditionsOf(outside("cloudy"), DRIFT_MS - 1, true)));
  assert.notEqual(a, conditionsKey(conditionsOf(outside("cloudy"), DRIFT_MS, true)));
  assert.equal(conditionsKey(null), "");
});
