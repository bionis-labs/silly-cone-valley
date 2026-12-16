import assert from "node:assert/strict";
import { test } from "node:test";

import { tabTitle } from "./format.ts";

test("a tab title has no quote marks and never a double space where one was", () => {
  assert.equal(tabTitle('Add Farewell that returns "goodbye, " plus the name'), "Add Farewell that returns goodbye, plus the name · Silly-Cone Valley");
  assert.equal(tabTitle("Say “hello” to  the world, don't"), "Say hello to the world, don't · Silly-Cone Valley");
  assert.equal(tabTitle('" "  '), "Silly-Cone Valley");
});

test("a long title is cut at a word and says so", () => {
  const long = "Add a Farewell function to demo.go that returns goodbye plus the name, with a test in demo_test.go and one README line";
  const title = tabTitle(long);
  assert.ok(title.endsWith("… · Silly-Cone Valley"), title);
  assert.ok(title.length <= 80 + " · Silly-Cone Valley".length + 1, title);
  assert.ok(long.startsWith(title.slice(0, title.indexOf("…")).trimEnd()));
  assert.ok(!title.includes(" ,"));
});

test("hidden characters in a title are shown, not kept", () => {
  assert.equal(tabTitle("a‮b"), "a<U+202E>b · Silly-Cone Valley");
});
