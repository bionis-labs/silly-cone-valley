import assert from "node:assert/strict";
import { test } from "node:test";

import { focusKeys, type FocusTarget } from "./focuskey.ts";

const target = (over: Partial<FocusTarget>): FocusTarget => ({ id: "", href: null, text: "", ...over });

test("an element with an id is found by its id alone", () => {
  assert.deepEqual(focusKeys([target({ id: "recheck-t1", text: "Check again" })]), ["#recheck-t1"]);
});

test("buttons without an id are never matched by their text, so repeated buttons cannot steal focus", () => {
  assert.deepEqual(focusKeys([target({ text: "Check again" }), target({ text: "Check again" })]), ["", ""]);
});

test("two buttons with the same text but their own ids keep distinct keys", () => {
  const keys = focusKeys([target({ id: "recheck-a", text: "Check again" }), target({ id: "recheck-b", text: "Check again" })]);
  assert.equal(new Set(keys).size, 2);
});

test("links that share an href are told apart by their text and then by their place", () => {
  const keys = focusKeys([
    target({ href: "#/tasks/1", text: "Build alpha" }),
    target({ href: "#/tasks/1", text: "Read the report" }),
    target({ href: "#/tasks/1", text: "Read the report" }),
  ]);
  assert.equal(new Set(keys).size, 3);
});

test("the same link keeps the same key when the list around it is drawn again", () => {
  const links = [target({ href: "#/tasks/1", text: "Read the report" })];
  assert.deepEqual(focusKeys(links), focusKeys([target({ href: "#/tasks/1", text: "Read the report" })]));
});
