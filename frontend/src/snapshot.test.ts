import assert from "node:assert/strict";
import { test } from "node:test";

import { Latest } from "./snapshot.ts";

test("a response that lands after a newer request was made is dropped", () => {
  const latest = new Latest();
  const older = latest.begin();
  const newer = latest.begin();

  assert.equal(latest.accept(newer), true);
  assert.equal(latest.accept(older), false);
});

test("the newest request is taken even when an older one is still in flight", () => {
  const latest = new Latest();
  const older = latest.begin();
  const newer = latest.begin();

  assert.equal(latest.accept(newer), true);
  assert.equal(latest.isCurrent(older), false);
  assert.equal(latest.isCurrent(newer), true);
});

test("a snapshot older than the one already shown is dropped, and an equal or newer one is taken", () => {
  const latest = new Latest();
  latest.adopt(10);

  assert.equal(latest.accept(latest.begin(), 9), false);
  assert.equal(latest.accept(latest.begin(), 10), true);
  assert.equal(latest.accept(latest.begin(), 12), true);
  assert.equal(latest.accept(latest.begin(), 11), false);
});

test("a snapshot without a sequence number is judged by request order alone", () => {
  const latest = new Latest();
  latest.adopt(10);

  assert.equal(latest.accept(latest.begin()), true);
});
