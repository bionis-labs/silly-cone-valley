import assert from "node:assert/strict";
import { test } from "node:test";

import { followInputMode } from "./inputmode.ts";

function setup() {
  const source = new EventTarget();
  const root: { dataset: DOMStringMap } = { dataset: {} };
  const stop = followInputMode(source, root);
  return { source, root, stop };
}

test("a press of the pointer marks the page as used with a pointer, a key marks it as used with keys", () => {
  const { source, root } = setup();
  source.dispatchEvent(new Event("pointerdown"));
  assert.equal(root.dataset.input, "pointer");
  source.dispatchEvent(new Event("keydown"));
  assert.equal(root.dataset.input, "keys");
  source.dispatchEvent(new Event("pointerdown"));
  assert.equal(root.dataset.input, "pointer");
});

test("nothing is marked before the first press, and stopping ends the following", () => {
  const { source, root, stop } = setup();
  assert.equal(root.dataset.input, undefined);
  stop();
  source.dispatchEvent(new Event("pointerdown"));
  assert.equal(root.dataset.input, undefined);
});
