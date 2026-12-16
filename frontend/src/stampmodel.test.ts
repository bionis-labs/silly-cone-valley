import assert from "node:assert/strict";
import { test } from "node:test";

import { stampAfter, stampOfLook, stampOfWords, wordsOfLook } from "./stampmodel.ts";

test("only the words of a verified, sent back or shipped state make a stamp", () => {
  assert.equal(stampOfWords(["Ready to push"])?.word, "VERIFIED");
  assert.equal(stampOfWords(["Merging"])?.word, "VERIFIED");
  assert.equal(stampOfWords(["Needs changes"])?.tone, "danger");
  assert.equal(stampOfWords(["Pushed"])?.word, "SHIPPED");
  assert.equal(stampOfWords(["Published"])?.word, "SHIPPED");
  for (const words of [["Working"], ["Checking"], ["Cancelled"], ["constructor"], ["toString"], []]) assert.equal(stampOfWords(words), null);
});

test("a look is its chips as tone:words, and any chip of the row can carry the state", () => {
  assert.deepEqual(wordsOfLook("live:Working|idle:Attempt 2"), ["Working", "Attempt 2"]);
  assert.deepEqual(wordsOfLook(""), []);
  assert.equal(stampOfLook("idle:Attempt 2|ok:Pushed")?.word, "SHIPPED");
});

test("a stamp comes only when the row turns into the state, not while it stays there", () => {
  assert.equal(stampAfter("live:Working", "ok:Ready to push")?.word, "VERIFIED");
  assert.equal(stampAfter("ok:Ready to push", "ok:Pushed")?.word, "SHIPPED");
  assert.equal(stampAfter("ok:Ready to push|idle:A", "ok:Ready to push|idle:B"), null);
  assert.equal(stampAfter("ok:Pushed", "live:Working"), null);
});
