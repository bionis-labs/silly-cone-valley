import assert from "node:assert/strict";
import { test } from "node:test";

import { ageWords } from "./age.ts";

const since = "2026-12-02T10:00:00.000Z";
const after = (ms: number): number => Date.parse(since) + ms;
const second = 1000;
const minute = 60 * second;
const hour = 60 * minute;
const day = 24 * hour;

test("under a minute says so and never counts seconds", () => {
  assert.equal(ageWords(since, after(0)), "In this state for under a minute");
  assert.equal(ageWords(since, after(59 * second)), "In this state for under a minute");
});

test("minutes count down to the hour", () => {
  assert.equal(ageWords(since, after(minute)), "In this state for 1 min");
  assert.equal(ageWords(since, after(12 * minute + 40 * second)), "In this state for 12 min");
  assert.equal(ageWords(since, after(59 * minute + 59 * second)), "In this state for 59 min");
});

test("hours count to a day", () => {
  assert.equal(ageWords(since, after(hour)), "In this state for 1 hour");
  assert.equal(ageWords(since, after(2 * hour + 50 * minute)), "In this state for 2 hours");
  assert.equal(ageWords(since, after(23 * hour + 59 * minute)), "In this state for 23 hours");
});

test("days are whole days, with one day singular", () => {
  assert.equal(ageWords(since, after(day)), "In this state for 1 day");
  assert.equal(ageWords(since, after(3 * day + 5 * hour)), "In this state for 3 days");
  assert.equal(ageWords(since, after(40 * day)), "In this state for 40 days");
});

test("a time in the future, from a clock that disagrees, reads as under a minute", () => {
  assert.equal(ageWords(since, after(-5 * minute)), "In this state for under a minute");
});

test("no time or a bad time gives no words at all", () => {
  assert.equal(ageWords("", after(minute)), null);
  assert.equal(ageWords("yesterday", after(minute)), null);
});

test("the words change only when the unit's count does", () => {
  const words = [0, 30 * second, 59 * second, minute, 90 * second, 2 * minute].map((ms) => ageWords(since, after(ms)));
  assert.deepEqual(words, ["In this state for under a minute", "In this state for under a minute", "In this state for under a minute", "In this state for 1 min", "In this state for 1 min", "In this state for 2 min"]);
});
