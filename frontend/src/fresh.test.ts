import assert from "node:assert/strict";
import { test } from "node:test";
import { freshOf } from "./fresh.ts";

const key = (item: { id: string }) => item.id;

test("nothing is fresh before there is a baseline, even when items are already there", () => {
  assert.deepEqual(freshOf(null, [{ id: "a" }], key).fresh, []);
});

test("an item the baseline did not have is fresh, in the order it arrived, and the next baseline holds every item", () => {
  const next = freshOf(new Set(["a"]), [{ id: "a" }, { id: "b" }, { id: "c" }], key);
  assert.deepEqual(next.fresh, [{ id: "b" }, { id: "c" }]);
  assert.deepEqual([...next.known], ["a", "b", "c"]);
});

test("an item that left and came back is fresh again", () => {
  const gone = freshOf(new Set(["a"]), [], key);
  assert.deepEqual(freshOf(gone.known, [{ id: "a" }], key).fresh, [{ id: "a" }]);
});
