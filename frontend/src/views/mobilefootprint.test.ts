import assert from "node:assert/strict";
import { test } from "node:test";

import type { Footprint } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobileFootprint } from "./mobilefootprint.ts";

const page = installPage();

const footprint: Footprint = {
  app_folder: { path: "/home/z/.scv", size_bytes: 2048, last_write: "2026-12-16T10:00:00Z" },
  checked: [
    { title: "Claude Code runs", base: "/home/z/.claude", reason: "Where the claude command keeps its runs.", supported: true, expected: 4, found: 3, size_bytes: 4096, last_write: null },
    { title: "Elsewhere", base: "", reason: "Not on this system.", supported: false, expected: 0, found: 0, size_bytes: 0, last_write: null },
  ],
  unchecked: [{ path: "/home/z/Documents", reason: "Never read." }],
};

const el = (node: unknown) => node as TestElement;

test("the Footprint screen has a back link, the two counts as facts, and the app folder and each place with its numbers", async () => {
  page.reset({});
  const screen = createMobileFootprint(new Store(), async () => footprint);
  await page.settle();
  const node = el(screen.node);
  assert.equal(node.find("h1")[0]!.textContent, "Footprint");
  assert.equal(node.find("a").find((link) => link.textContent === "Back to More")!.getAttribute("href"), "#/more");
  const facts = node.find("dl").find((list) => list.className === "mobile-facts")!;
  assert.deepEqual(facts.find("dt").map((term) => term.textContent), ["Places checked", "Places not checked"]);
  assert.deepEqual(facts.find("dd").map((value) => value.textContent), ["1", "1"]);
  assert.match(node.textContent, /\/home\/z\/\.scv/);
  assert.match(node.textContent, /3 of 4/);
  assert.match(node.textContent, /Not checked on this system\./);
  assert.match(node.textContent, /Never read\./);
  assert.ok(node.byId("verify-log"), "the event log check is there");
  screen.stop();
});

test("Check again reads the footprint once more, and a failure says so", async () => {
  page.reset({});
  let calls = 0;
  const screen = createMobileFootprint(new Store(), async () => {
    calls += 1;
    if (calls === 2) throw new Error("disk is busy");
    return footprint;
  });
  await page.settle();
  el(screen.node).byId("mobile-footprint-refresh")!.fire("click");
  await page.settle();
  assert.equal(calls, 2);
  assert.match(el(screen.node).textContent, /Could not read the footprint/);
  screen.stop();
});
