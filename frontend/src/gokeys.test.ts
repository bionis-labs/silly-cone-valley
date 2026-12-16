import assert from "node:assert/strict";
import { test } from "node:test";

import { goStep, goTargets, goWindowMs, type GoKeyEvent } from "./gokeys.ts";

const press = (key: string, timeStamp: number, extra: Partial<GoKeyEvent> = {}): GoKeyEvent => ({ key, ctrlKey: false, metaKey: false, altKey: false, defaultPrevented: false, timeStamp, target: null, ...extra });

test("G arms the keys and the next letter within the window goes to its page", () => {
  const armed = goStep(null, press("g", 1000), true, false);
  assert.equal(armed.armedAt, 1000);
  assert.equal(armed.consume, false);
  const gone = goStep(armed.armedAt, press("t", 1000 + goWindowMs), true, false);
  assert.equal(gone.go, "#/tasks");
  assert.equal(gone.consume, true);
  assert.equal(gone.armedAt, null);
});

test("G then G is Goals, and a letter after the window is just a letter", () => {
  const armed = goStep(null, press("g", 0), true, false);
  assert.equal(goStep(armed.armedAt, press("g", 10), true, false).go, "#/goals");
  const late = goStep(armed.armedAt, press("t", goWindowMs + 1), true, false);
  assert.equal(late.go, null);
  assert.equal(late.consume, false);
});

test("a key that is not a page disarms, and every page has its own key", () => {
  const armed = goStep(null, press("g", 0), true, false);
  assert.equal(goStep(armed.armedAt, press("x", 5), true, false).armedAt, null);
  assert.equal(new Set(goTargets.map((target) => target.key)).size, goTargets.length);
});

test("nothing happens with shortcuts off, a dialog open, a modifier or a text field", () => {
  const armed = 0;
  assert.equal(goStep(armed, press("t", 5), false, false).go, null);
  assert.equal(goStep(armed, press("t", 5), true, true).go, null);
  assert.equal(goStep(armed, press("t", 5, { metaKey: true }), true, false).go, null);
  assert.equal(goStep(armed, press("t", 5, { target: { tagName: "INPUT" } as unknown as EventTarget }), true, false).go, null);
  assert.equal(goStep(null, press("g", 0, { target: { tagName: "TEXTAREA" } as unknown as EventTarget }), true, false).armedAt, null);
});

test("a slash asks for the page's filters or search", () => {
  const step = goStep(null, press("/", 0), true, false);
  assert.equal(step.search, true);
  assert.equal(step.consume, true);
});
