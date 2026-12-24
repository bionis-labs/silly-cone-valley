import assert from "node:assert/strict";
import { test } from "node:test";

import { readFileSync } from "node:fs";

import { installDocument, TestElement } from "../testing/testdom.ts";
import { createNavMore } from "./navmore.ts";

const fake = installDocument();

function more() {
  fake.activeElement = null;
  const button = new TestElement("button", fake);
  const list = new TestElement("ul", fake);
  const link = new TestElement("a", fake);
  list.append(link);
  const outside = new TestElement("a", fake);
  const placed: number[] = [];
  const clicks: ((target: unknown) => void)[] = [];
  const control = createNavMore(button as unknown as HTMLElement, list as unknown as HTMLElement, { place: () => void placed.push(1), outside: (listener) => void clicks.push(listener) });
  return { button, list, link, outside, placed, control, click: (target: TestElement) => clicks.forEach((listener) => listener(target)) };
}

test("the list starts hidden and the button says so", () => {
  const { button, list } = more();

  assert.equal(list.dataset.open, "false");
  assert.equal(button.getAttribute("aria-expanded"), "false");
});

test("the button opens and closes the list, places it each time it opens and keeps aria-expanded true to it", () => {
  const { button, list, placed } = more();

  button.fire("click");
  assert.equal(list.dataset.open, "true");
  assert.equal(button.getAttribute("aria-expanded"), "true");
  assert.equal(placed.length, 1);

  button.fire("click");
  assert.equal(list.dataset.open, "false");
  assert.equal(button.getAttribute("aria-expanded"), "false");
});

test("Escape closes the list from inside it and gives the focus back to the button, and does nothing while it is closed", () => {
  const { button, list, link } = more();
  fake.activeElement = link;
  const closed = list.fire("keydown", { key: "Escape", isComposing: false });
  assert.equal(closed.defaultPrevented, false);

  button.fire("click");
  const event = list.fire("keydown", { key: "Escape", isComposing: false });

  assert.equal(list.dataset.open, "false");
  assert.equal(event.defaultPrevented, true);
  assert.equal(fake.activeElement, button);
});

test("a press outside closes the list and a press inside it or on the button does not", () => {
  const { button, list, link, outside, control, click } = more();
  button.fire("click");

  click(link);
  click(button);
  assert.equal(list.dataset.open, "true");
  click(outside);
  assert.equal(list.dataset.open, "false");
  control.close();
  assert.equal(list.dataset.open, "false");
});

test("marking the current page puts a flag on the button and clearing it takes it off", () => {
  const { button, control } = more();

  control.mark(true);
  assert.equal(button.getAttribute("data-current"), "true");
  control.mark(false);
  assert.equal(button.getAttribute("data-current"), null);
});

test("the rail has the eight main pages in work order and the other seven behind More, in their own order", () => {
  const html = readFileSync(new URL("../../index.html", import.meta.url), "utf8");
  const nav = html.slice(html.indexOf('<ul class="nav" id="main-nav">'), html.indexOf("</ul>", html.indexOf('id="more-nav"')));
  const split = nav.indexOf('class="nav-more"');
  const routes = (text: string) => [...text.matchAll(/data-route="([a-z]+)"/g)].map((match) => match[1]);

  assert.deepEqual(routes(nav.slice(0, split)), ["floor", "inbox", "projects", "goals", "tasks", "team", "records", "knowledge"]);
  assert.deepEqual(routes(nav.slice(split)), ["search", "runs", "schedules", "usage", "footprint", "skills", "settings", "welcome"]);
});
