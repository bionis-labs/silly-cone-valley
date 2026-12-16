import assert from "node:assert/strict";
import { test } from "node:test";

import type { Persona } from "../api.ts";
import { FLIP_TO_BACK, FLIP_TO_FRONT } from "../cardbackmodel.ts";
import { createRoster } from "../roster.ts";
import { withCanvases } from "../testing/canvas.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";

const fake = installDocument();
const persona: Persona = { id: "dinesh", name: "Dinesh", role: "builder" };

function open(opened: () => Promise<void> = async () => {}) {
  const restore = withCanvases(fake);
  const list = new TestElement("ul", fake);
  const empty = new TestElement("p", fake);
  const reads: string[] = [];
  const roster = createRoster(list as unknown as HTMLElement, empty as unknown as HTMLElement, {
    rename: async (id, name) => ({ id, name, role: "" }),
    onError: () => {},
    makeHost: async () => "",
    sendHome: async () => "",
    record: { read: (id) => (reads.push(id), { facts: [{ label: "Tasks finished", value: "3" }], note: "Recent and visible." }), open: opened },
  });
  roster.replace([persona], 1);
  restore();
  const card = list.children[0] as TestElement;
  const toggle = card.find("button").find((button) => button.className === "trade-toggle")!;
  const faces = card.find("div");
  const front = faces.find((node) => node.className.includes("trade-front"))!;
  const back = faces.find((node) => node.className.includes("trade-back"))!;
  return { card, toggle, front, back, reads, roster };
}

test("the back starts hidden and the toggle is a real button named for the person", () => {
  const { toggle, front, back } = open();
  assert.equal(toggle.tag, "button");
  assert.equal(toggle.textContent, FLIP_TO_BACK);
  assert.equal(toggle.getAttribute("aria-labelledby"), `flip-dinesh name-dinesh`);
  assert.equal(toggle.getAttribute("aria-controls"), back.id);
  assert.equal(front.hidden, false);
  assert.equal(back.hidden, true);
});

test("pressing the toggle swaps the faces, renames the toggle and writes the record as text in reading order", () => {
  const { toggle, front, back } = open();
  toggle.click();
  assert.equal(front.hidden, true);
  assert.equal(back.hidden, false);
  assert.equal(toggle.textContent, FLIP_TO_FRONT);
  assert.deepEqual(back.children.map((child) => (child as TestElement).tag), ["h3", "dl", "p"]);
  assert.deepEqual(back.find("dt").map((node) => node.textContent), ["Tasks finished"]);
  assert.deepEqual(back.find("dd").map((node) => node.textContent), ["3"]);
  toggle.click();
  assert.equal(front.hidden, false);
  assert.equal(back.hidden, true);
  assert.equal(toggle.textContent, FLIP_TO_BACK);
});

test("Escape flips back and focus stays on the toggle; Escape on the front does nothing", () => {
  const { card, toggle, front, back } = open();
  card.fire("keydown", { key: "Escape" });
  assert.equal(front.hidden, false);
  toggle.click();
  toggle.focus();
  card.fire("keydown", { key: "Escape" });
  assert.equal(front.hidden, false);
  assert.equal(back.hidden, true);
  assert.equal(fake.activeElement, toggle);
});

test("a click on the name area or on the back flips, and focus in a hidden face moves to the toggle", () => {
  const { card, toggle, front, back } = open();
  const head = card.children[0] as TestElement;
  const profile = front.find("a")[1];
  profile.focus();
  head.fire("click");
  assert.equal(back.hidden, false);
  assert.equal(fake.activeElement, toggle);
  back.fire("click");
  assert.equal(front.hidden, false);
});

test("the card head stays outside both faces, and the front keeps the card's own controls", () => {
  const { card, front, back } = open();
  assert.equal((card.children[0] as TestElement).className, "card-head");
  assert.equal(card.find("h2").length, 1);
  assert.equal(front.find("button").some((button) => button.className === "make-host"), true);
  assert.equal(front.find("button").some((button) => button.className.includes("send-home")), true);
  assert.equal(back.find("button").length + back.find("a").length + back.find("input").length, 0);
});

test("opening the back asks for the Always Blue board and repaints when it arrives, and a refresh repaints only while open", async () => {
  let release = () => {};
  const { toggle, reads, roster } = open(() => new Promise<void>((resolve) => (release = resolve)));
  roster.refreshRecords();
  assert.equal(reads.length, 0);
  toggle.click();
  assert.equal(reads.length, 1);
  roster.refreshRecords();
  assert.equal(reads.length, 2);
  release();
  await Promise.resolve();
  await Promise.resolve();
  assert.equal(reads.length, 3);
  toggle.click();
  roster.refreshRecords();
  assert.equal(reads.length, 3);
});
