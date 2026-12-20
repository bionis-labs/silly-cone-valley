import assert from "node:assert/strict";
import { test } from "node:test";

import { onLongPress } from "./longpress.ts";
import { installPage } from "./testing/pageenv.ts";
import { TestElement } from "./testing/testdom.ts";

const { fake } = installPage();
const pause = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

function pressable() {
  const element = new TestElement("a", fake);
  let fired = 0;
  onLongPress(element as unknown as HTMLElement, () => (fired += 1), 20);
  return { element, fired: () => fired };
}

test("holding still fires once and the click that ends the hold is swallowed", async () => {
  const { element, fired } = pressable();
  element.fire("pointerdown", { clientX: 5, clientY: 5 });
  await pause(40);
  element.fire("pointerup");
  const click = element.fire("click");
  assert.equal(fired(), 1);
  assert.equal(click.defaultPrevented, true);
  assert.equal(click.propagationStopped, true);
});

test("a tap fires nothing and its click goes through", async () => {
  const { element, fired } = pressable();
  element.fire("pointerdown", { clientX: 5, clientY: 5 });
  element.fire("pointerup");
  await pause(40);
  const click = element.fire("click");
  assert.equal(fired(), 0);
  assert.equal(click.defaultPrevented, false);
});

test("moving a finger away, leaving the tab or a cancelled touch stops the hold", async () => {
  for (const stop of [() => ["pointermove", { clientX: 40, clientY: 5 }], () => ["pointerleave", {}], () => ["pointercancel", {}]] as const) {
    const { element, fired } = pressable();
    element.fire("pointerdown", { clientX: 5, clientY: 5 });
    const [type, init] = stop();
    element.fire(type, init);
    await pause(40);
    assert.equal(fired(), 0, type);
  }
});

test("a small wobble does not stop the hold", async () => {
  const { element, fired } = pressable();
  element.fire("pointerdown", { clientX: 5, clientY: 5 });
  element.fire("pointermove", { clientX: 8, clientY: 7 });
  await pause(40);
  assert.equal(fired(), 1);
});

test("the click after a hold is swallowed once, and the next tap works again", async () => {
  const { element } = pressable();
  element.fire("pointerdown", { clientX: 5, clientY: 5 });
  await pause(40);
  element.fire("pointercancel");
  element.fire("pointerdown", { clientX: 5, clientY: 5 });
  element.fire("pointerup");
  assert.equal(element.fire("click").defaultPrevented, false);
});

test("the system's context menu never opens on the tab, and the system's own long press counts as the hold once", async () => {
  const { element, fired } = pressable();
  element.fire("pointerdown", { clientX: 5, clientY: 5 });
  element.fire("pointercancel");
  assert.equal(element.fire("contextmenu").defaultPrevented, true);
  assert.equal(fired(), 1);
  element.fire("contextmenu");
  await pause(40);
  assert.equal(fired(), 1);
});
