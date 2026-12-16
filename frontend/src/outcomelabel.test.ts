import assert from "node:assert/strict";
import { test } from "node:test";

import { outcomeLabel } from "./format.ts";

test("a run that a newer conversation run took over says so in plain words, and an outcome nobody named is shown as it is", () => {
  assert.equal(outcomeLabel("replaced"), "Replaced by a newer conversation run");
  assert.equal(outcomeLabel("stopped"), "Stopped");
  assert.equal(outcomeLabel("something_new"), "something_new");
});
