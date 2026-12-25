import assert from "node:assert/strict";
import { test } from "node:test";

import { escapeFromAnywhere, looseEscape } from "./escape.ts";

const press = (extra: Record<string, unknown> = {}) => ({ key: "Escape", defaultPrevented: false, isComposing: false, target: null, prevented: false, preventDefault() { this.prevented = true; }, ...extra }) as { prevented: boolean } & KeyboardEvent;

test("an Escape nobody handled is loose; one that something handled, a dialog that is open, text being composed, a text field and other keys are not", () => {
  assert.equal(looseEscape(press(), false), true);
  assert.equal(looseEscape(press({ defaultPrevented: true }), false), false);
  assert.equal(looseEscape(press(), true), false);
  assert.equal(looseEscape(press({ isComposing: true }), false), false);
  assert.equal(looseEscape(press({ target: { tagName: "TEXTAREA" } }), false), false);
  assert.equal(looseEscape(press({ target: { tagName: "DIV", isContentEditable: true } }), false), false);
  assert.equal(looseEscape(press({ key: "Enter" }), false), false);
});

test("a surface closes on a loose Escape only when it had something open, and stops listening when it is turned off", () => {
  let listener: (event: KeyboardEvent) => void = () => {};
  let listening = false;
  const doc = {
    querySelector: () => null,
    addEventListener: (_type: string, run: typeof listener) => void ((listener = run), (listening = true)),
    removeEventListener: () => void (listening = false),
  } as unknown as Document;
  let open = true;
  const off = escapeFromAnywhere(doc, () => {
    const was = open;
    open = false;
    return was;
  });

  const first = press();
  listener(first);
  assert.equal(first.prevented, true);
  const second = press();
  listener(second);
  assert.equal(second.prevented, false, "nothing was open, so the key is left alone");
  off();
  assert.equal(listening, false);
});

test("an Escape on a menu item is left to its menu, so the surface around the menu stays open", () => {
  let listener: (event: KeyboardEvent) => void = () => {};
  const doc = { querySelector: () => null, addEventListener: (_type: string, run: typeof listener) => void (listener = run) } as unknown as Document;
  let closed = 0;
  escapeFromAnywhere(doc, () => ++closed > 0);

  const inMenu = press({ target: { tagName: "BUTTON", getAttribute: () => "menuitem" } });
  listener(inMenu);
  assert.deepEqual([closed, inMenu.prevented], [0, false]);
  listener(press({ target: { tagName: "BUTTON", getAttribute: () => null } }));
  assert.equal(closed, 1);
});
