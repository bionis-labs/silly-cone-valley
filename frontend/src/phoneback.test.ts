import assert from "node:assert/strict";
import { test } from "node:test";

import { startPhoneBack, type BackWindow } from "./phoneback.ts";

class Key extends Event {
  readonly key: string;
  constructor(type: string, init: KeyboardEventInit) {
    super(type, init);
    this.key = init.key ?? "";
  }
}
(globalThis as { KeyboardEvent?: unknown }).KeyboardEvent ??= Key;

function rig(start: string) {
  const heard = new Map<string, (event: { target: unknown }) => void>();
  const open: { selector: string; node: unknown }[] = [];
  const target = { location: { hash: start }, addEventListener: (type: string, run: (event: { target: unknown }) => void) => void heard.set(type, run) } as unknown as BackWindow;
  const page = { addEventListener: target.addEventListener, querySelectorAll: (selector: string) => open.filter((one) => one.selector === selector).map((one) => one.node) } as unknown as Document;
  startPhoneBack(target, page, () => "#/search?q=cone");
  const arrive = () => heard.get("hashchange")!({ target: null });
  const link = (kind: string) => ({ closest: () => ({ matches: (selector: string) => selector === kind }) });
  const go = (hash: string, kind = "") => {
    heard.get("click")!({ target: link(kind) });
    target.location.hash = hash;
    arrive();
  };
  const back = () => {
    const before = target.location.hash;
    const handled = target.scvBack!();
    if (target.location.hash !== before) arrive();
    return handled;
  };
  return { target, open, go, back, at: () => target.location.hash };
}

test("back goes up one screen at a time and says it is at the top only on the Inbox", () => {
  const phone = rig("#/inbox");
  phone.go("#/more", ".mobile-tab");
  phone.go("#/projects");
  phone.go("#/project/p1");
  const seen = [];
  while (phone.back()) seen.push(phone.at());
  assert.deepEqual(seen, ["#/projects", "#/more", "#/inbox"]);
  assert.equal(phone.back(), false);
  assert.equal(phone.at(), "#/inbox");
});

test("two quick presses go up two screens before the page has moved", () => {
  const phone = rig("#/inbox");
  phone.go("#/goal/g1");
  phone.go("#/task/t1");
  assert.equal(phone.target.scvBack!(), true);
  assert.equal(phone.target.scvBack!(), true);
  assert.equal(phone.at(), "#/inbox");
});

test("a tapped notification opens above the Inbox", () => {
  const phone = rig("#/task/t1");
  assert.equal(phone.back(), true);
  assert.equal(phone.at(), "#/inbox");
  assert.equal(phone.back(), false);
});

test("back from a found message returns to the search as it was left", () => {
  const phone = rig("#/inbox");
  phone.go("#/search");
  phone.go("#/talk/dinesh?at=12");
  phone.back();
  assert.equal(phone.at(), "#/search?q=cone");
  phone.back();
  assert.equal(phone.at(), "#/inbox");
});

test("back closes the dialog on top and stays on the screen", () => {
  const phone = rig("#/task/t1");
  const closed: string[] = [];
  phone.open.push({ selector: "dialog[open]", node: { close: () => closed.push("under") } }, { selector: "dialog[open]", node: { close: () => closed.push("top") } });
  assert.equal(phone.back(), true);
  assert.deepEqual(closed, ["top"]);
  assert.equal(phone.at(), "#/task/t1");
});

test("back closes the snooze menu with Escape, also on the Inbox", () => {
  const phone = rig("#/inbox");
  const item = new EventTarget();
  const keys: string[] = [];
  item.addEventListener("keydown", (event) => keys.push((event as KeyboardEvent).key));
  phone.open.push({ selector: ".snooze-menu:not([hidden]) button", node: item });
  assert.equal(phone.back(), true);
  assert.deepEqual(keys, ["Escape"]);
  assert.equal(phone.at(), "#/inbox");
});
