import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { kindRoles, kindsOfRole, takesLine } from "./kindroles.ts";

test("the kinds each role takes are the engine's table", () => {
  const golden = readFileSync(new URL("../../domain/testdata/kind_roles.txt", import.meta.url), "utf8").trim().split("\n");

  assert.deepEqual(
    golden,
    Object.entries(kindRoles).map(([kind, roles]) => `${kind}: ${roles.join(" ")}`),
  );
});

test("a role's line lists its kinds in the table's order", () => {
  assert.deepEqual(kindsOfRole("pm"), ["document", "research"]);
  assert.equal(takesLine("pm"), "document and research tasks");
  assert.equal(takesLine("ux"), "code, document and research tasks");
  assert.equal(takesLine("qa"), "code and document tasks");
});
