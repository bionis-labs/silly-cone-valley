import assert from "node:assert/strict";
import { test } from "node:test";

import { keepFocus } from "./dom.ts";
import { installDocument, TestElement } from "./testing/testdom.ts";

type Scrolling = TestElement & { scrollTop: number };

function pageOf(top: number) {
  const document = installDocument();
  const scroller = document.createElement("div") as Scrolling;
  const root = document.createElement("section") as Scrolling;
  scroller.append(root);
  scroller.scrollTop = top;
  return { scroller, root };
}

test("a repaint that is measured while the page is empty leaves the page where the reader was", () => {
  const { scroller, root } = pageOf(1500);
  keepFocus(root as unknown as HTMLElement, () => {
    scroller.scrollTop = 0;
  });
  assert.equal(scroller.scrollTop, 1500);
});

test("a page at the top is left alone, and so is a scroll the repaint did not disturb", () => {
  const top = pageOf(0);
  keepFocus(top.root as unknown as HTMLElement, () => undefined);
  assert.equal(top.scroller.scrollTop, 0);
  const moved = pageOf(300);
  keepFocus(moved.root as unknown as HTMLElement, () => undefined);
  assert.equal(moved.scroller.scrollTop, 300);
});
