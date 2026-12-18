import assert from "node:assert/strict";
import { test } from "node:test";

import { downLine, visitOf } from "./floordrop.ts";
import { showPack } from "./pack.ts";

const spot = showPack.leisure.find((candidate) => candidate.id === "bar-1")!;

test("a drop on a free seat says where the person goes, and every refusal says why they walk back instead", () => {
  assert.equal(visitOf("Dinesh", spot, null).text, "Dinesh goes to the bar.");
  assert.equal(visitOf("Dinesh", spot, "busy").text, "Dinesh is busy and walks back to the desk.");
  assert.equal(visitOf("Dinesh", spot, "taken").text, "The bar is taken. Dinesh walks back to the desk.");
  assert.equal(visitOf("Dinesh", spot, "closed").text, "The bar already has a game on. Dinesh walks back to the desk.");
});

test("the line after a drop is the visit's own, or a plain walk back for the open floor", () => {
  assert.equal(downLine("Dinesh", null), "Dinesh walks back to the desk.");
  assert.equal(downLine("Dinesh", visitOf("Dinesh", spot, null)), "Dinesh goes to the bar.");
});
