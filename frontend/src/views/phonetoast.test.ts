import assert from "node:assert/strict";
import { test } from "node:test";

import { installPage } from "../testing/pageenv.ts";
import { installPopovers, TestElement } from "../testing/testdom.ts";
import { clearToasts, phoneToastShelf, toast } from "./ui.ts";

const page = installPage();
installPopovers();

function open() {
  page.reset({});
  const delays: number[] = [];
  const timers: (() => void)[] = [];
  Object.assign(window, { setTimeout: (run: () => void, ms: number) => (ms > 100 ? (delays.push(ms), timers.push(run)) : 0), clearTimeout: () => {} });
  const shelf = phoneToastShelf() as unknown as TestElement;
  page.body.append(shelf);
  return { shelf, delays, timers };
}

test("every phone toast has a time limit, longer with an action or a problem", () => {
  const { delays } = open();

  toast("Saved.");
  toast("Fix started.", { action: { label: "Open goal", run: () => {} } });
  toast("Could not save.", { tone: "problem" });

  assert.deepEqual(delays, [6000, 10000, 10000]);
});

test("a touched toast stays until it is let go", () => {
  const { shelf, timers } = open();
  toast("Saved.");
  const item = shelf.children[0] as TestElement;

  item.fire("pointerdown");
  timers.at(-1)!();
  assert.equal(shelf.children.length, 1);
  item.fire("pointerup");
  timers.at(-1)!();

  assert.equal(shelf.children.length, 0);
});

test("a screen change clears older toasts and keeps the one its own action raised", () => {
  const { shelf } = open();
  toast("Old.");
  const shelfNode = shelf as unknown as HTMLElement;
  (shelfNode.children[0] as HTMLElement).dataset.raised = String(Date.now() - 5000);
  toast("New.");

  clearToasts(shelfNode);

  assert.equal(shelf.textContent, "New.");
});
