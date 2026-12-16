import assert from "node:assert/strict";
import { test } from "node:test";

import type { AnyEvent } from "../events.ts";
import { Barcode, GAP_MS, maxOffset, MAX_COLUMNS, COLUMN_PITCH } from "../runbarcode.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createRunBarcode } from "./runbarcode.ts";

const page = installPage();

const call = (seq: number, tool: string, after = seq * 1000, hash = `h${seq}`): AnyEvent =>
  ({ seq, type: "tool.requested", v: 1, at: new Date(Date.parse("2026-12-15T10:00:00Z") + after).toISOString(), data: { run_id: "r1", tool_use_id: `t${seq}`, tool, input: "{}", input_hash: hash, verdict: "allow", tier: "T0" } }) as AnyEvent;

function open(history: AnyEvent[], loaded = true) {
  const barcode = new Barcode();
  if (loaded) barcode.load(history);
  const view = createRunBarcode({ barcodeFor: () => barcode });
  const node = view.node as unknown as TestElement;
  const pan = node.children[0] as TestElement;
  const strip = pan.children[0] as TestElement;
  const foot = node.children[1] as TestElement;
  const line = foot.children[0] as TestElement;
  const latest = foot.children[1] as TestElement;
  return { barcode, view, node, pan, strip, foot, line, latest };
}

const verbs = (strip: TestElement) => strip.children.map((child) => (child as TestElement).getAttribute("data-verb"));

test("the strip draws one column per call, hides itself until the history is read and says what it shows in words", () => {
  const waiting = open([], false);
  waiting.view.paint("r1");
  assert.equal(waiting.node.hidden, true);

  const shown = open([call(1, "Read"), call(2, "Edit"), call(3, "Bash")]);
  shown.view.paint("r1");
  assert.equal(shown.node.hidden, false);
  assert.deepEqual(verbs(shown.strip), ["read", "edit", "shell"]);
  assert.equal(shown.line.textContent, "3 calls, 1 read, 1 edit, 1 shell");
  assert.equal(shown.strip.getAttribute("aria-hidden"), null);
  assert.equal(shown.pan.getAttribute("tabindex"), "0");
  assert.match(shown.pan.getAttribute("aria-label") ?? "", /^3 calls, 1 read, 1 edit, 1 shell\. /);
});

test("a new call appends one column and the glow marks only that column, never the first paint", () => {
  const { barcode, view, strip } = open([call(1, "Read"), call(2, "Read")]);
  view.paint("r1");
  assert.deepEqual(strip.children.map((child) => (child as TestElement).getAttribute("data-fresh")), [null, null]);

  const before = [...strip.children];
  barcode.add(call(3, "Edit"));
  view.paint("r1");

  assert.equal(strip.children.length, 3);
  assert.deepEqual(strip.children.slice(0, 2), before);
  assert.deepEqual(strip.children.map((child) => (child as TestElement).getAttribute("data-fresh")), [null, null, "true"]);

  barcode.add(call(4, "Read"));
  view.paint("r1");

  assert.deepEqual(strip.children.map((child) => (child as TestElement).getAttribute("data-fresh")), [null, null, null, "true"]);
});

test("a repeated call carries the repeat mark and the line names the longest repeat", () => {
  const { strip, line, view } = open([call(1, "Read", 1000, "a"), call(2, "Read", 2000, "a"), call(3, "Read", 3000, "a")]);
  view.paint("r1");

  assert.deepEqual(strip.children.map((child) => (child as TestElement).getAttribute("data-repeat")), [null, "true", "true"]);
  assert.match(line.textContent, /longest repeat 3$/);
});

test("a call after a quiet minute puts one dim gap column before it", () => {
  const { barcode, view, strip } = open([call(1, "Read", 0)]);
  view.paint("r1");
  barcode.add(call(2, "Read", GAP_MS + 1));
  view.paint("r1");

  assert.deepEqual(verbs(strip), ["read", "gap", "read"]);
});

test("a run with nothing to show says so, and no run id hides the strip", () => {
  const { view, node, line } = open([]);
  view.paint("r1");
  assert.equal(line.textContent, "No tool calls yet");
  view.paint("");
  assert.equal(node.hidden, true);
});

test("a very long run keeps only the latest columns on the page and says so", () => {
  const { strip, line, view } = open(Array.from({ length: MAX_COLUMNS + 20 }, (_, i) => call(i + 1, "Read", i * 1000)));
  view.paint("r1");

  assert.equal(strip.children.length, MAX_COLUMNS);
  assert.match(line.textContent, new RegExp(`The strip shows the latest ${MAX_COLUMNS} columns\\.$`));
});

test("nothing from a call's input reaches the page", () => {
  const secret: AnyEvent = { ...call(1, "Bash"), data: { run_id: "r1", tool_use_id: "t", tool: "Bash", input: JSON.stringify({ command: "cat hunter2.txt" }), input_hash: "x", verdict: "allow", tier: "T0" } } as AnyEvent;
  const { node, view } = open([secret]);
  view.paint("r1");

  assert.ok(!node.textContent.includes("hunter2"));
  assert.ok(!JSON.stringify(node).includes("hunter2"));
});

const VIEWPORT = 400;
const laidOut = (width = VIEWPORT) => {
  page.fake.sizeOf = (element) => ({ width: element.className === "barcode-pan" ? width : 0, height: 0 });
};
const shift = (strip: TestElement) => 0 - Number(/translateX\((-?[\d.]+)px\)/.exec(strip.style.transform ?? "")?.[1] ?? "0");
const press = (pan: TestElement, x: number) => pan.fire("pointerdown", { pointerId: 1, pointerType: "mouse", button: 0, clientX: x });
const dragTo = (pan: TestElement, x: number) => pan.fire("pointermove", { pointerId: 1, pointerType: "mouse", clientX: x });
const manyReads = (count: number) => Array.from({ length: count }, (_, i) => call(i + 1, "Read", i * 1000, `h${i}`));

test("a strip wider than its box shows the newest column and follows each new call, with no wheel capture", () => {
  laidOut();
  const { barcode, view, pan, strip, latest } = open(manyReads(100));
  view.paint("r1");

  assert.equal(shift(strip), maxOffset(100, VIEWPORT));
  assert.equal(latest.hidden, true);
  barcode.add(call(101, "Edit", 101_000));
  view.paint("r1");
  assert.equal(shift(strip), maxOffset(101, VIEWPORT));
  assert.equal(pan.listeners.has("wheel"), false);
});

test("a strip that fits its box does not pan and offers no Latest button", () => {
  laidOut(2000);
  const { view, strip, latest } = open(manyReads(10));
  view.paint("r1");

  assert.equal(shift(strip), 0);
  assert.equal(latest.hidden, true);
});

test("dragging pans the strip and stops following, Latest brings it back and follows again, and a release ends the drag", () => {
  laidOut();
  const { barcode, view, pan, strip, latest } = open(manyReads(100));
  view.paint("r1");
  const end = maxOffset(100, VIEWPORT);

  press(pan, 300);
  assert.equal(pan.getAttribute("data-dragging"), "");
  assert.ok(pan.captures.has(1));
  dragTo(pan, 400);
  assert.equal(shift(strip), end - 100);
  assert.equal(latest.hidden, false);
  pan.fire("pointerup", { pointerId: 1 });
  assert.equal(pan.getAttribute("data-dragging"), null);
  assert.ok(!pan.captures.has(1));

  barcode.add(call(101, "Edit", 101_000));
  view.paint("r1");
  assert.equal(shift(strip), end - 100);
  assert.equal(latest.hidden, false);

  latest.fire("click");
  assert.equal(shift(strip), maxOffset(101, VIEWPORT));
  assert.equal(latest.hidden, true);
  barcode.add(call(102, "Edit", 102_000));
  view.paint("r1");
  assert.equal(shift(strip), maxOffset(102, VIEWPORT));
});

test("a drag cannot pan past either end, and dragging back to the end follows again", () => {
  laidOut();
  const { barcode, view, pan, strip, latest } = open(manyReads(100));
  view.paint("r1");

  press(pan, 0);
  dragTo(pan, 99_999);
  assert.equal(shift(strip), 0);
  dragTo(pan, -99_999);
  assert.equal(shift(strip), maxOffset(100, VIEWPORT));
  assert.equal(latest.hidden, true);
  pan.fire("pointercancel", { pointerId: 1 });
  barcode.add(call(101, "Edit", 101_000));
  view.paint("r1");
  assert.equal(shift(strip), maxOffset(101, VIEWPORT));
});

test("a second pointer or a right button does not start a drag", () => {
  laidOut();
  const { view, pan, strip } = open(manyReads(100));
  view.paint("r1");

  pan.fire("pointerdown", { pointerId: 1, pointerType: "mouse", button: 2, clientX: 300 });
  assert.equal(pan.getAttribute("data-dragging"), null);
  press(pan, 300);
  pan.fire("pointermove", { pointerId: 2, pointerType: "touch", clientX: 50 });
  assert.equal(shift(strip), maxOffset(100, VIEWPORT));
});

test("the arrow keys, Home and End pan the strip and stop following, and other keys are left alone", () => {
  laidOut();
  const { view, pan, strip, latest } = open(manyReads(100));
  view.paint("r1");
  const end = maxOffset(100, VIEWPORT);

  const left = pan.fire("keydown", { key: "ArrowLeft" });
  assert.equal(left.defaultPrevented, true);
  assert.ok(shift(strip) < end);
  assert.equal(latest.hidden, false);
  pan.fire("keydown", { key: "Home" });
  assert.equal(shift(strip), 0);
  pan.fire("keydown", { key: "ArrowRight" });
  assert.equal(shift(strip), 6 * COLUMN_PITCH);
  pan.fire("keydown", { key: "End" });
  assert.equal(shift(strip), end);
  assert.equal(latest.hidden, true);
  assert.equal(pan.fire("keydown", { key: "Tab" }).defaultPrevented, false);
});

test("a long run that trims columns from the front keeps what the owner was looking at", () => {
  laidOut();
  const { barcode, view, pan, strip } = open(manyReads(MAX_COLUMNS));
  view.paint("r1");
  press(pan, 0);
  dragTo(pan, 0);
  pan.fire("pointermove", { pointerId: 1, pointerType: "mouse", clientX: 800 });
  pan.fire("pointerup", { pointerId: 1 });
  const before = shift(strip);

  barcode.add(call(MAX_COLUMNS + 1, "Edit", MAX_COLUMNS * 1000));
  view.paint("r1");

  assert.equal(strip.children.length, MAX_COLUMNS);
  assert.equal(shift(strip), before - COLUMN_PITCH);
});
