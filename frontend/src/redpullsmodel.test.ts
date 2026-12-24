import assert from "node:assert/strict";
import { test } from "node:test";

import type { RedPullWire } from "./api.ts";
import { redCardsOf, redFixedText } from "./redpullsmodel.ts";

const red = (extra: Partial<RedPullWire> = {}): RedPullWire => ({ address: "https://github.com/acme/shop/pull/12", repo: "acme/shop", number: 12, title: "Add a cache", tries: 0, reason: "host_off", ...extra });

test("a card names the pull request and says its checks are failing", () => {
  assert.deepEqual(redCardsOf([red()]), [{ address: "https://github.com/acme/shop/pull/12", title: "Add a cache", ref: "acme/shop#12", chip: "Checks failing", tone: "interrupted" }]);
});

test("a card for spent tries says how many fixes failed", () => {
  const [card] = redCardsOf([red({ reason: "tries_spent", tries: 2 })]);

  assert.equal(card!.chip, "2 fixes failed");
  assert.equal(card!.tone, "danger");
});

test("the toast says which pull request is being fixed", () => {
  assert.equal(redFixedText("acme/shop#12"), "Fix started for acme/shop#12.");
});

test("a card for checks that did not finish warns, and a reason this page does not know reads as failing", () => {
  const [waiting, unknown] = redCardsOf([red({ reason: "not_finished" }), red({ reason: "brand_new" as RedPullWire["reason"] })]);

  assert.deepEqual([waiting!.chip, waiting!.tone], ["Checks not finished", "warning"]);
  assert.deepEqual([unknown!.chip, unknown!.tone], ["Checks failing", "interrupted"]);
});
