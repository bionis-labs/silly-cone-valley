import assert from "node:assert/strict";
import { test } from "node:test";

import { openRemotes } from "./remotepicker.ts";

test("with the phone's picker present, opening remotes asks it once", () => {
  let asked = 0;
  assert.equal(openRemotes({ scvRemotes: { pick: () => void (asked += 1) } }), true);
  assert.equal(asked, 1);
});

test("without the picker, as on the Mac or in a browser, nothing happens", () => {
  assert.equal(openRemotes({}), false);
});
