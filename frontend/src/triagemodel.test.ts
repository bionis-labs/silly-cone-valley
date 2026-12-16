import assert from "node:assert/strict";
import { test } from "node:test";

import { clearedNow, orderTriage, placeOf, placeText, restText, skipTo, triageKey, type TriageItem } from "./triagemodel.ts";

const item = (id: string, at: number, held: TriageItem["held"]): TriageItem => ({ id, kind: "request", personaId: "dinesh", at, held });

test("triage starts with the biggest unblocker and takes the oldest among equals", () => {
  const order = orderTriage([item("old", 1, null), item("small", 2, { tasks: 0, people: ["dinesh"] }), item("big", 9, { tasks: 3, people: ["dinesh", "jared"] }), item("tie", 3, { tasks: 0, people: ["dinesh"] })]);
  assert.deepEqual(order.map((entry) => entry.id), ["big", "small", "tie", "old"]);
});

test("the place says which card it is, stays on the same index when a card is decided, and skip wraps", () => {
  const order = [item("a", 1, null), item("b", 2, null), item("c", 3, null)];
  assert.deepEqual(placeOf(order, "b", 0), { id: "b", number: 2, of: 3 });
  assert.equal(placeText(placeOf(order, "b", 0)!), "2 of 3");
  assert.deepEqual(placeOf(order.filter((entry) => entry.id !== "b"), "b", 1), { id: "c", number: 2, of: 2 });
  assert.deepEqual(placeOf(order.slice(0, 2), "c", 2), { id: "b", number: 2, of: 2 }, "the last card decided lands on the new last card");
  assert.equal(placeOf([], "a", 0), null);
  assert.equal(skipTo(order, "c"), "a");
  assert.equal(skipTo(order, "a"), "b");
  assert.equal(skipTo([], "a"), "");
});

const press = (key: string, extra: Record<string, unknown> = {}) => ({ key, ctrlKey: false, metaKey: false, altKey: false, defaultPrevented: false, target: null, ...extra });

test("T, A, D and S are single plain keys, off with the shortcuts setting, in a dialog, in a field or with a modifier", () => {
  assert.equal(triageKey(press("t"), true, false), "toggle");
  assert.equal(triageKey(press("A"), true, false), "allow");
  assert.equal(triageKey(press("d"), true, false), "deny");
  assert.equal(triageKey(press("s"), true, false), "skip");
  assert.equal(triageKey(press("x"), true, false), null);
  assert.equal(triageKey(press("Enter"), true, false), null);
  assert.equal(triageKey(press("a"), false, false), null);
  assert.equal(triageKey(press("a"), true, true), null);
  assert.equal(triageKey(press("a", { metaKey: true }), true, false), null);
  assert.equal(triageKey(press("a", { repeat: true }), true, false), null);
  assert.equal(triageKey(press("a", { target: { tagName: "TEXTAREA" } }), true, false), null);
  assert.equal(triageKey(press("a", { target: { tagName: "DIV", isContentEditable: true } }), true, false), null);
});

test("a real keyboard event keeps its modifiers and target, which live on its prototype", () => {
  class RealKey {
    get key() { return "a"; }
    get ctrlKey() { return true; }
    get metaKey() { return false; }
    get altKey() { return false; }
    get defaultPrevented() { return false; }
    get repeat() { return false; }
    get target() { return { tagName: "DIV" }; }
  }
  assert.equal(triageKey(new RealKey(), true, false), null);
  class PlainKey extends RealKey {
    get ctrlKey() { return false; }
    get target() { return { tagName: "TEXTAREA" }; }
  }
  assert.equal(triageKey(new PlainKey(), true, false), null);
  class FreeKey extends PlainKey {
    get target() { return { tagName: "DIV" }; }
  }
  assert.equal(triageKey(new FreeKey(), true, false), "allow");
});

test("the room is cleared only when the count falls to zero from something while the page is open", () => {
  assert.equal(clearedNow(null, 0), false);
  assert.equal(clearedNow(0, 0), false);
  assert.equal(clearedNow(3, 0), true);
  assert.equal(clearedNow(3, 1), false);
});

test("what is left says how many things need a page", () => {
  assert.equal(restText(0), "");
  assert.equal(restText(1), "1 more thing in the Inbox needs a page of its own.");
  assert.equal(restText(4), "4 more things in the Inbox need a page of their own.");
});
