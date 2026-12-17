import assert from "node:assert/strict";
import { test } from "node:test";

import type { Footprint } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountFootprint } from "./footprint.ts";

const page = installPage();
const { fake } = page;

const footprint: Footprint = {
  app_folder: { path: "/home/z/.scv", size_bytes: 2048, last_write: "2026-12-16T10:00:00Z" },
  checked: [
    { title: "Claude Code runs", base: "/home/z/.claude", reason: "Where the claude command keeps its runs.", supported: true, expected: 4, found: 3, size_bytes: 4096, last_write: null },
    { title: "Elsewhere", base: "", reason: "Not on this system.", supported: false, expected: 0, found: 0, size_bytes: 0, last_write: null },
  ],
  unchecked: [{ path: "/home/z/Documents", reason: "Never read." }],
};

async function open() {
  page.reset({ "/api/v1/snapshot/footprint": () => ({ status: 200, body: footprint }) });
  const store = new Store();
  const host = new TestElement("section", fake);
  const stop = mountFootprint(host as unknown as HTMLElement, store);
  await page.settle();
  return { host, stop };
}

const factsOf = (list: TestElement) => list.find("div").map((pair) => [pair.find("dt")[0].textContent, pair.find("dd")[0].textContent]);

test("the app folder and each checked place show their sizes and times as labelled facts with monospace values, not as a sentence", async () => {
  const { host, stop } = await open();

  const lists = host.find("dl").filter((node) => node.className === "facts place-facts");
  assert.equal(lists.length, 2, "one for the app folder and one for the place that was checked; the unsupported one has no numbers");
  assert.deepEqual(factsOf(lists[0]).map(([label]) => label), ["Size", "Last written"]);
  assert.deepEqual(factsOf(lists[1]), [["Run folders found", "3 of 4"], ["Size", "4 KB"]]);
  assert.ok(lists.every((list) => list.find("dd").every((value) => value.className === "mono")));
  assert.ok(host.textContent.includes("Not checked on this system."));
  stop();
});
