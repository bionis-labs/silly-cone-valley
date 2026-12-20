import assert from "node:assert/strict";
import { test } from "node:test";

import { clearShare, installShareReceiver, pendingShare, receiveShare, watchShare, type ShareReceiver } from "./incoming.ts";

test("a received share waits for a persona, opens the screen and tells watchers", () => {
  clearShare();
  let opened = 0;
  let heard = 0;
  const stop = watchShare(() => (heard += 1));
  assert.equal(receiveShare({ text: "https://example.com" }, () => (opened += 1)), true);
  assert.equal(pendingShare()?.text, "https://example.com");
  assert.equal(opened, 1);
  assert.equal(heard, 1);
  clearShare();
  assert.equal(pendingShare(), null);
  assert.equal(heard, 2);
  stop();
});

test("an empty share is taken without opening anything, so the phone does not deliver it again", () => {
  clearShare();
  let opened = 0;
  assert.equal(receiveShare({ text: "" }, () => (opened += 1)), true);
  assert.equal(pendingShare(), null);
  assert.equal(opened, 0);
});

test("the receiver is the function the phone calls", () => {
  clearShare();
  const target: ShareReceiver = {};
  let opened = 0;
  installShareReceiver(target, () => (opened += 1));
  assert.equal(target.scvShare!({ files: [{ id: 0, name: "a.txt", type: "text/plain", size: 3 }] }), true);
  assert.equal(pendingShare()?.files.length, 1);
  assert.equal(opened, 1);
  clearShare();
});
