import assert from "node:assert/strict";
import { test } from "node:test";

import { guardLeaving, holdAt } from "./leaveguard.ts";
import { installPage } from "./testing/pageenv.ts";

const page = installPage();

test("a Back press away from a guarded page is held: the page's own address is put back and the navigation does not go on", () => {
  page.reset({});
  const restored: string[] = [];
  const stop = guardLeaving(() => false);

  const held = holdAt("#/records/decisions/x", "#/inbox", (hash) => restored.push(hash));

  assert.equal(held, true);
  assert.deepEqual(restored, ["#/records/decisions/x"]);
  stop();
});

test("with no guard, or a guard that lets go, the navigation goes on and nothing is put back", () => {
  page.reset({});
  const restored: string[] = [];

  assert.equal(holdAt("#/a", "#/b", (hash) => restored.push(hash)), false);
  const stop = guardLeaving(() => true);
  assert.equal(holdAt("#/a", "#/b", (hash) => restored.push(hash)), false);
  stop();
  assert.deepEqual(restored, []);
});
