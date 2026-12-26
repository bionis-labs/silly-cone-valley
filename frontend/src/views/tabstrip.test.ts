import assert from "node:assert/strict";
import { test } from "node:test";

import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createTabStrip } from "./tabstrip.ts";

const page = installPage();

function strip(content: number, room: number) {
  page.reset({});
  const tabs = new TestElement("div", page.fake);
  const tab = new TestElement("button", page.fake);
  tabs.append(tab);
  const moves: number[] = [];
  Object.assign(tabs, { scrollWidth: content, clientWidth: Math.min(content, room - 80), scrollLeft: 0, scrollBy: ({ left }: { left: number }) => void moves.push(left), box: { x: 40, y: 0, width: room - 80, height: 36 } });
  const made = createTabStrip(tabs as unknown as HTMLElement, "files");
  Object.assign(made.element, { clientWidth: room });
  const [back, on] = (made.element as unknown as TestElement).find("button").filter((node) => node.className === "strip-step");
  const off = () => [back, on].map((node) => node!.getAttribute("aria-disabled"));
  return { made, tabs: tabs as TestElement & { scrollLeft: number }, tab, back: back!, on: on!, moves, off };
}

test("tabs that fit have no scroll buttons", () => {
  const { made, back, on } = strip(300, 500);
  made.sync();
  assert.deepEqual([back.hidden, on.hidden], [true, true]);
});

test("tabs that do not fit have a button at each end, off where there is nothing more to show", () => {
  const { made, tabs, back, on, off, moves } = strip(900, 500);
  made.sync();
  assert.deepEqual([back.hidden, on.hidden], [false, false]);
  assert.deepEqual(off(), ["true", "false"]);
  on.fire("click");
  back.fire("click");
  assert.deepEqual(moves, [336, -336]);
  tabs.scrollLeft = 200;
  tabs.fire("scroll");
  assert.deepEqual(off(), ["false", "false"]);
  tabs.scrollLeft = 480;
  tabs.fire("scroll");
  assert.deepEqual(off(), ["false", "true"]);
});

test("the chosen tab is scrolled whole into view with a little of its neighbour", () => {
  const { made, tabs, tab } = strip(900, 500);
  Object.assign(tab, { box: { x: 400, y: 0, width: 120, height: 36 } });
  made.reveal(tab as unknown as Element);
  assert.equal(tabs.scrollLeft, 520 - 460 + 24);
  Object.assign(tab, { box: { x: 10, y: 0, width: 120, height: 36 } });
  made.reveal(tab as unknown as Element);
  assert.equal(tabs.scrollLeft, 84 + 10 - 40 - 24);
});
