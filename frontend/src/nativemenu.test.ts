import assert from "node:assert/strict";
import { test } from "node:test";

import { suppressNativeMenu } from "./nativemenu.ts";

const ask = (matches: boolean) => {
  let listener: (event: { target: unknown; preventDefault(): void }) => void = () => {};
  suppressNativeMenu({ addEventListener: (_type: string, run: typeof listener) => void (listener = run) } as unknown as Document);
  let prevented = false;
  listener({ target: { closest: () => (matches ? {} : null) }, preventDefault: () => void (prevented = true) });
  return prevented;
};

test("the browser's own menu is suppressed everywhere except in a field the owner types in", () => {
  assert.equal(ask(false), true);
  assert.equal(ask(true), false);
});
