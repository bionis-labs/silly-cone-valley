import assert from "node:assert/strict";
import { test } from "node:test";
import { ApiError, inputMessage } from "./api.ts";

test("an input mistake is shown without the engine's invalid prefix, and other errors keep their words", () => {
  assert.equal(inputMessage(new ApiError(400, "invalid", "invalid: the name is empty")), "the name is empty");
  assert.equal(inputMessage(new ApiError(409, "conflict", "invalid: not stripped here")), "invalid: not stripped here");
  assert.equal(inputMessage(new ApiError(500, "internal", "Something went wrong.")), "Something went wrong.");
});

test("an error that did not come from the engine says it could not be reached", () => {
  assert.match(inputMessage(new TypeError("fetch failed")), /Can't reach the engine/);
});
