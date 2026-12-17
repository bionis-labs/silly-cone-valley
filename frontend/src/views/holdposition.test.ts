import assert from "node:assert/strict";
import { test } from "node:test";

import { TestElement } from "../testing/testdom.ts";
import { holdPosition } from "./shared.ts";
import { installPage } from "../testing/pageenv.ts";

const page = installPage();

type Rect = { top: number; bottom: number };

function row(key: string | null, rect: () => Rect): TestElement {
  const node = new TestElement("li", page.fake);
  if (key !== null) node.setAttribute("data-key", key);
  (node as unknown as { getBoundingClientRect: () => Rect }).getBoundingClientRect = rect;
  return node;
}

function scene(heights: Record<string, number>, order: string[], scrollTop: number) {
  const list = new TestElement("ul", page.fake);
  const scroller = new TestElement("div", page.fake) as unknown as TestElement & { scrollTop: number };
  scroller.scrollTop = scrollTop;
  (scroller as unknown as { getBoundingClientRect: () => Rect }).getBoundingClientRect = () => ({ top: 100, bottom: 500 });
  const place = (keys: string[]) => {
    let y = 100;
    const rows = keys.map((key) => {
      const top = y;
      y += heights[key]!;
      return row(key, () => ({ top: top - scroller.scrollTop, bottom: top + heights[key]! - scroller.scrollTop }));
    });
    list.replaceChildren(...rows);
  };
  place(order);
  return { list, scroller, place };
}

test("a rebuild that grows content above the viewport leaves the same message at the same place", () => {
  const heights = { a: 100, b: 100, c: 100, d: 100 };
  const { list, scroller, place } = scene(heights, ["a", "b", "c", "d"], 150);
  const before = list.children[2] as TestElement;
  const seen = (before as unknown as { getBoundingClientRect: () => Rect }).getBoundingClientRect().top;
  const restore = holdPosition(scroller as unknown as HTMLElement, list as unknown as HTMLElement);
  heights.a = 260;
  place(["a", "b", "c", "d"]);
  restore();
  const after = (list.children[2] as unknown as { getBoundingClientRect: () => Rect }).getBoundingClientRect().top;
  assert.equal(after, seen);
});

test("with no keyed message on screen the position is left alone", () => {
  const { list, scroller } = scene({ a: 100 }, [], 40);
  const restore = holdPosition(scroller as unknown as HTMLElement, list as unknown as HTMLElement);
  restore();
  assert.equal(scroller.scrollTop, 40);
});

test("where the page has no layout the position is left alone", () => {
  const list = new TestElement("ul", page.fake);
  const scroller = new TestElement("div", page.fake) as unknown as TestElement & { scrollTop: number };
  scroller.scrollTop = 12;
  holdPosition(scroller as unknown as HTMLElement, list as unknown as HTMLElement)();
  assert.equal(scroller.scrollTop, 12);
});
