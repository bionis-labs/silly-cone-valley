import assert from "node:assert/strict";
import { test } from "node:test";

import { addedText, alreadyThereText, phoneName, removedText, shortFingerprint } from "./phonemodel.ts";

test("the two answers have their own words", () => {
  assert.equal(addedText(true), "Phone added.");
  assert.equal(addedText(false), alreadyThereText);
  assert.equal(alreadyThereText, "Already there. If the phone still cannot connect, remove it under Paired phones and pair it again.");
});

test("a phone with no comment is called Phone and a long fingerprint is cut after its first characters", () => {
  assert.equal(phoneName(""), "Phone");
  assert.equal(phoneName("alex-phone"), "alex-phone");
  assert.equal(shortFingerprint("SHA256:abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG"), "SHA256:abcdefghijk…");
  assert.equal(shortFingerprint("SHA256:abc"), "SHA256:abc");
});

test("a removal says which phone went, or that it was already gone", () => {
  assert.equal(removedText("alex-phone", 1), "Removed alex-phone.");
  assert.equal(removedText("alex-phone", 0), "alex-phone was already gone.");
});
