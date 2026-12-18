import assert from "node:assert/strict";
import { test } from "node:test";

import { addedText, alreadyThereText } from "./phonemodel.ts";

test("the two answers have their own words", () => {
  assert.equal(addedText(true), "Phone added.");
  assert.equal(addedText(false), alreadyThereText);
  assert.equal(alreadyThereText, "Already there. If the phone still cannot connect, the line written earlier may point to a different app location or port; remove it from ~/.ssh/authorized_keys and add the phone again.");
});
