import assert from "node:assert/strict";
import { test } from "node:test";

import { ARRIVAL_MS, arrivalsOf, markArrivals, SETTLE_MS, STAMP_MS, type Row, type Seen } from "./arrivals.ts";
import { installDocument, TestElement } from "./testing/testdom.ts";

const rows = (...pairs: [string, string][]): Row[] => pairs.map(([key, look]) => ({ key, look }));

function settledWith(list: Row[], at = 0): Seen {
  const first = arrivalsOf(null, list, at).seen;
  return arrivalsOf(first, list, at + SETTLE_MS).seen;
}

test("the first render of a list marks nothing, so opening a page is still", () => {
  const { marks } = arrivalsOf(null, rows(["a", "ready"], ["b", "ready"]), 0);
  assert.deepEqual(marks, [null, null]);
});

test("rows that appear while the list is still settling are its first content, not arrivals", () => {
  const first = arrivalsOf(null, [], 0).seen;
  const { marks } = arrivalsOf(first, rows(["a", "ready"], ["b", "ready"]), SETTLE_MS - 1);
  assert.deepEqual(marks, [null, null]);
});

test("after the list settled, a new row arrives and a row whose state words changed is marked changed", () => {
  const seen = settledWith(rows(["a", "ready"], ["b", "working"]));
  const { marks } = arrivalsOf(seen, rows(["c", "ready"], ["a", "ready"], ["b", "checking"]), SETTLE_MS + 10);
  assert.deepEqual(marks, [{ kind: "arrived", elapsed: 0 }, null, { kind: "changed", elapsed: 0 }]);
});

test("a re-render inside the pulse keeps the mark and says how far it has run, so the pulse continues instead of restarting", () => {
  const seen = settledWith(rows(["a", "ready"]));
  const arrived = arrivalsOf(seen, rows(["a", "ready"], ["b", "ready"]), SETTLE_MS + 100).seen;
  const { marks } = arrivalsOf(arrived, rows(["a", "ready"], ["b", "ready"]), SETTLE_MS + 400);
  assert.deepEqual(marks, [null, { kind: "arrived", elapsed: 300 }]);
});

test("once the pulse has run its course the row is plain again", () => {
  const seen = settledWith(rows(["a", "ready"]));
  const arrived = arrivalsOf(seen, rows(["a", "ready"], ["b", "ready"]), SETTLE_MS + 100).seen;
  const { marks } = arrivalsOf(arrived, rows(["a", "ready"], ["b", "ready"]), SETTLE_MS + 100 + ARRIVAL_MS);
  assert.deepEqual(marks, [null, null]);
});

test("a row with no key is never marked, and the same rows again mark nothing", () => {
  const seen = settledWith(rows(["a", "ready"], ["", "x"]));
  assert.deepEqual(arrivalsOf(seen, rows(["a", "ready"], ["", "y"], ["", "z"]), SETTLE_MS + 5).marks, [null, null, null]);
});

test("a row that left and comes back later arrives again", () => {
  const seen = settledWith(rows(["a", "ready"], ["b", "ready"]));
  const gone = arrivalsOf(seen, rows(["a", "ready"]), SETTLE_MS + 10).seen;
  const { marks } = arrivalsOf(gone, rows(["a", "ready"], ["b", "ready"]), SETTLE_MS + 20);
  assert.deepEqual(marks, [null, { kind: "arrived", elapsed: 0 }]);
});

const fake = installDocument();

function el(tag: string, attributes: Record<string, string> = {}, ...children: (TestElement | string)[]): TestElement {
  const node = new TestElement(tag, fake);
  for (const [name, value] of Object.entries(attributes)) node.setAttribute(name, value);
  node.append(...children);
  return node;
}

const item = (key: string, state: string) => el("li", { "data-key": key }, el("span", { "data-tone": state }, state));

test("a marked list pulses the row that arrived and the row whose state changed, and a rebuild mid-pulse carries the pulse on", () => {
  const list = el("ul", { "data-arrivals": "tasks" });
  const root = el("section", {}, list);
  const memory = new WeakMap();
  const mark = (now: number) => markArrivals(root as unknown as HTMLElement, now, memory);
  const shown = () => list.children.map((row) => (row as TestElement).getAttribute("data-arrived"));
  list.replaceChildren(item("a", "ready"));
  mark(0);
  mark(SETTLE_MS);
  assert.deepEqual(shown(), [null]);
  list.replaceChildren(item("a", "ready"), item("b", "ready"));
  mark(SETTLE_MS + 10);
  assert.deepEqual(shown(), [null, "arrived"]);
  list.replaceChildren(item("a", "working"), item("b", "ready"));
  mark(SETTLE_MS + 310);
  assert.deepEqual(shown(), ["changed", "arrived"]);
  assert.equal((list.children[1] as TestElement).style.animationDelay, "-300ms");
  mark(SETTLE_MS + 310 + ARRIVAL_MS);
  assert.deepEqual(shown(), [null, null]);
});

test("rows of one group are one list across its containers, so a card moving between columns is a change, not an arrival", () => {
  const ready = el("ul", { "data-arrivals": "board" }, item("a", "ready"));
  const working = el("ul", { "data-arrivals": "board" });
  const root = el("div", {}, ready, working);
  const memory = new WeakMap();
  markArrivals(root as unknown as HTMLElement, 0, memory);
  markArrivals(root as unknown as HTMLElement, SETTLE_MS, memory);
  ready.replaceChildren();
  working.replaceChildren(item("a", "working"));
  markArrivals(root as unknown as HTMLElement, SETTLE_MS + 5, memory);
  assert.equal((working.children[0] as TestElement).getAttribute("data-arrived"), "changed");
});

const verifiedLook = "ok:Ready to push";
const workingLook = "live:Working";

test("a row that turns verified, sent back or shipped carries a stamp for the pulse, and a new row or a row of other words does not", () => {
  const seen = settledWith(rows(["a", workingLook], ["b", workingLook], ["c", workingLook], ["d", workingLook]));
  const { marks } = arrivalsOf(seen, rows(["a", verifiedLook], ["b", "danger:Needs changes"], ["c", "ok:Pushed"], ["d", "live:Checking"], ["e", verifiedLook]), SETTLE_MS + 10);
  assert.deepEqual(marks.map((mark) => mark?.stamp?.word ?? null), ["VERIFIED", "SENT BACK", "SHIPPED", null, null]);
  assert.deepEqual(marks[4], { kind: "arrived", elapsed: 0 });
});

test("a row that already shows the stamp's state is not stamped again when another chip changes", () => {
  const seen = settledWith(rows(["a", `${verifiedLook}|idle:Attempt 1`]));
  const { marks } = arrivalsOf(seen, rows(["a", `${verifiedLook}|idle:Attempt 2`]), SETTLE_MS + 10);
  assert.deepEqual(marks, [{ kind: "changed", elapsed: 0 }]);
});

test("a stamp stays for its own, longer pulse and then goes", () => {
  const seen = settledWith(rows(["a", workingLook]));
  const stamped = arrivalsOf(seen, rows(["a", verifiedLook]), SETTLE_MS + 10).seen;
  assert.equal(arrivalsOf(stamped, rows(["a", verifiedLook]), SETTLE_MS + 10 + ARRIVAL_MS).marks[0]?.stamp?.word, "VERIFIED");
  assert.equal(arrivalsOf(stamped, rows(["a", verifiedLook]), SETTLE_MS + 10 + STAMP_MS).marks[0], null);
});

test("the stamp is a hidden decoration on the row, and it leaves with the pulse; the chip's words stay", () => {
  const list = el("ul", { "data-arrivals": "tasks" });
  const root = el("section", {}, list);
  const memory = new WeakMap();
  const mark = (now: number) => markArrivals(root as unknown as HTMLElement, now, memory);
  const row = (look: string) => el("li", { "data-key": "a" }, el("span", { "data-tone": look.split(":")[0] }, look.split(":")[1]));
  const stampOf = () => ((list.children[0] as TestElement).children as TestElement[]).find((child) => child.getAttribute("class") === "stamp");
  list.replaceChildren(row("live:Working"));
  mark(0);
  mark(SETTLE_MS);
  list.replaceChildren(row("ok:Ready to push"));
  mark(SETTLE_MS + 10);
  assert.equal(stampOf()?.textContent, "VERIFIED");
  assert.equal(stampOf()?.getAttribute("aria-hidden"), "true");
  assert.equal((list.children[0] as TestElement).children.length, 2, "the chip stays beside it");
  list.replaceChildren(row("ok:Ready to push"));
  mark(SETTLE_MS + 400);
  assert.equal(stampOf()?.textContent, "VERIFIED", "a rebuild mid-pulse puts it back");
  mark(SETTLE_MS + 10 + STAMP_MS);
  assert.equal(stampOf(), undefined);
});
