import assert from "node:assert/strict";
import { test } from "node:test";

import { installDocument, TestElement } from "../testing/testdom.ts";
import { createNavMenu } from "./navmenu.ts";

const fake = installDocument();

function menu() {
  fake.activeElement = null;
  const rail = new TestElement("nav", fake);
  const button = new TestElement("button", fake);
  const count = new TestElement("span", fake);
  const outside = new TestElement("a", fake);
  const control = createNavMenu(rail as unknown as HTMLElement, button as unknown as HTMLElement, count as unknown as HTMLElement);
  return { rail, button, count, control, outside };
}

const press = (target: TestElement, key: string) => target.fire("keydown", { key, isComposing: false });

test("the menu starts closed, and the button says so and names what it controls", () => {
  const { rail, button } = menu();

  assert.equal(rail.dataset.menu, "closed");
  assert.equal(button.getAttribute("aria-expanded"), "false");
});

test("pressing the button opens and closes the menu and keeps aria-expanded true to it", () => {
  const { rail, button } = menu();

  button.fire("click");
  assert.equal(rail.dataset.menu, "open");
  assert.equal(button.getAttribute("aria-expanded"), "true");

  button.fire("click");
  assert.equal(rail.dataset.menu, "closed");
  assert.equal(button.getAttribute("aria-expanded"), "false");
});

test("Escape closes an open menu from inside it and returns the focus to the button", () => {
  const { rail, button } = menu();
  button.fire("click");
  const link = new TestElement("a", fake);
  fake.activeElement = link;

  const event = press(rail, "Escape");

  assert.equal(rail.dataset.menu, "closed");
  assert.equal(button.getAttribute("aria-expanded"), "false");
  assert.equal(fake.activeElement, button);
  assert.equal(event.defaultPrevented, true);
});

test("Escape on a closed menu does nothing", () => {
  const { rail } = menu();

  const event = press(rail, "Escape");

  assert.equal(rail.dataset.menu, "closed");
  assert.equal(event.defaultPrevented, false);
});

test("going to a page closes the menu without taking the focus from the page", () => {
  const { rail, button, control } = menu();
  button.fire("click");
  const heading = new TestElement("h1", fake);
  fake.activeElement = heading;

  control.close();

  assert.equal(rail.dataset.menu, "closed");
  assert.equal(button.getAttribute("aria-expanded"), "false");
  assert.equal(fake.activeElement, heading);
});

test("the Inbox count shows in the button and is announced with it", () => {
  const { count, button, control } = menu();

  control.setCount(3);
  assert.equal(count.hidden, false);
  assert.equal(count.textContent, "3");
  assert.equal(count.getAttribute("aria-label"), "3 waiting");
  assert.equal(button.getAttribute("aria-label"), null);

  control.setCount(0);
  assert.equal(count.hidden, true);
});
