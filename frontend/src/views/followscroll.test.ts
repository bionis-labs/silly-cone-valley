import assert from "node:assert/strict";
import { test } from "node:test";

import { followScroll } from "./shared.ts";

type Watch = () => void;

function setup(initial: { clientHeight: number; scrollHeight: number; scrollTop: number }) {
  const watchers: Watch[] = [];
  const globals = globalThis as unknown as { ResizeObserver?: unknown };
  const before = globals.ResizeObserver;
  globals.ResizeObserver = class {
    constructor(run: Watch) {
      watchers.push(run);
    }
    observe() {}
  };
  const listeners = new Map<string, () => void>();
  const scroller = {
    ...initial,
    addEventListener: (name: string, run: () => void) => listeners.set(name, run),
  };
  const jump = { hidden: true, addEventListener: (name: string, run: () => void) => listeners.set(`jump-${name}`, run) };
  const scroll = followScroll(scroller as unknown as HTMLElement, jump as unknown as HTMLElement);
  globals.ResizeObserver = before;
  return {
    scroller,
    scroll,
    resize: (clientHeight: number) => {
      scroller.clientHeight = clientHeight;
      for (const run of watchers) run();
    },
    scrolled: (scrollTop: number) => {
      scroller.scrollTop = scrollTop;
      listeners.get("scroll")?.();
    },
  };
}

test("a scroller away from the bottom keeps its bottom edge when the pane shrinks and grows", () => {
  const view = setup({ clientHeight: 700, scrollHeight: 2000, scrollTop: 1300 });
  view.scrolled(1000);
  view.resize(570);
  assert.equal(view.scroller.scrollTop, 1130);
  view.resize(700);
  assert.equal(view.scroller.scrollTop, 1000);
  assert.equal(view.scroll.isFollowing(), false);
});

test("a following scroller stays on the last line when the pane shrinks", () => {
  const view = setup({ clientHeight: 700, scrollHeight: 2000, scrollTop: 1300 });
  view.resize(570);
  assert.equal(view.scroller.scrollTop, 2000);
  assert.equal(view.scroll.isFollowing(), true);
});

test("a resize that leaves the height alone does not move a scroller away from the bottom", () => {
  const view = setup({ clientHeight: 700, scrollHeight: 2000, scrollTop: 1300 });
  view.scrolled(1000);
  view.resize(700);
  assert.equal(view.scroller.scrollTop, 1000);
});

test("a pinned message is shown again after the pane takes its size, until the pin is let go", () => {
  const view = setup({ clientHeight: 0, scrollHeight: 2000, scrollTop: 0 });
  view.scroll.hold();
  view.scroll.pin(() => void (view.scroller.scrollTop = 400));
  view.scroller.scrollTop = 0;
  view.resize(700);
  assert.equal(view.scroller.scrollTop, 400);
  view.scroll.pin(null);
  view.resize(600);
  assert.equal(view.scroller.scrollTop, 500);
});
