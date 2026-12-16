import assert from "node:assert/strict";
import { test } from "node:test";

import { onceKey } from "./idempotency.ts";

const counting = () => {
  let n = 0;
  return () => `key-${++n}`;
};

test("a retry of the same form content sends the same key, so a lost response cannot make a second goal", () => {
  const attempt = onceKey(counting());

  assert.equal(attempt.for("add a logo"), "key-1");
  assert.equal(attempt.for("add a logo"), "key-1");
});

test("editing the content before the retry gets a new key, so the edit is not answered with the old result", () => {
  const attempt = onceKey(counting());

  assert.equal(attempt.for("add a logo"), "key-1");
  assert.equal(attempt.for("add a logo and a favicon"), "key-2");
  assert.equal(attempt.for("add a logo and a favicon"), "key-2");
});

test("after a success the same content is a new request with a new key", () => {
  const attempt = onceKey(counting());

  assert.equal(attempt.for("add a logo"), "key-1");
  attempt.done();
  assert.equal(attempt.for("add a logo"), "key-2");
});

test("the default key is a fresh uuid", () => {
  const attempt = onceKey();
  const first = attempt.for("x");
  attempt.done();

  assert.match(first, /^[0-9a-f-]{36}$/);
  assert.notEqual(attempt.for("x"), first);
});
