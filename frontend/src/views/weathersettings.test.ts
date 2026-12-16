import assert from "node:assert/strict";
import { test } from "node:test";

import { weatherStatus } from "./weathersettings.ts";

const status = (weather: Parameters<typeof weatherStatus>[0]["weather"]) => weatherStatus({ weather });

test("the weather line says off, the conditions or that the lookup failed", () => {
  assert.equal(status(null), "Off.");
  assert.equal(status({ set: false, place: "", outside: null }), "Off.");
  assert.equal(status({ set: true, place: "Santiago", outside: null }), "Could not look up the weather just now.");
  assert.equal(status({ set: true, place: "Santiago", outside: { kind: "rain", temp_c: 13.6, place: "Santiago" } }), "Outside: rain, 14 degrees, Santiago.");
  assert.equal(status({ set: true, place: "x", outside: { kind: "hail", temp_c: 3, place: "x" } }), "Could not look up the weather just now.");
});
