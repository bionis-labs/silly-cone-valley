import assert from "node:assert/strict";
import { test } from "node:test";

import { ApiError } from "./api.ts";
import { taskFailure } from "./views/shared.ts";

test("a task refused because its CLI is being updated does not blame a busy persona", () => {
  assert.equal(taskFailure(new ApiError(409, "being_updated", "conflict: Codex is being updated")), "The CLI is being updated. Try again in a moment.");
});
