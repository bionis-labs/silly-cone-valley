import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { parseWrap } from "../wrapmodel.ts";
import { createMobileBrief, type BriefLoaders } from "./mobilebrief.ts";

const page = installPage();

const wire = JSON.parse(readFileSync(new URL("../../../drivers/httpapi/testdata/wrap_wire.json", import.meta.url), "utf8")) as unknown;

const standup = {
  id: "standups/2026-12-20",
  title: "Standup 2026-12-20 08:00",
  body: ["> Two goals shipped overnight.", "", "## Shipped", "", "- Goal one", "- Goal two", "", "## Decided", "", "Nothing.", "", "## In progress", "", "- Task three"].join("\n"),
};

const loaders = (change: Partial<BriefLoaders> = {}): BriefLoaders => ({ standup: async () => standup, wrap: async () => parseWrap(wire), write: async () => ({ record_id: "standups/new" }), ...change });

const el = (node: unknown) => node as TestElement;

test("the brief shows the lede, the standup sections with their counts, a link to the record and the week's numbers", async () => {
  page.reset({});
  const screen = createMobileBrief(new Store(), loaders());
  await page.settle();
  const node = el(screen.node);

  assert.equal(node.find("h1")[0]!.textContent, "Morning brief");
  assert.equal(node.find("a").find((link) => link.textContent === "Back to More")!.getAttribute("href"), "#/more");
  assert.equal(node.find("blockquote")[0]!.textContent, "Two goals shipped overnight.");
  assert.match(node.textContent, /Nothing needs you\./);
  assert.match(node.textContent, /Goal one/);
  assert.match(node.textContent, /Task three/);
  assert.equal(node.find("a").find((link) => link.textContent.includes("Read the standup"))!.getAttribute("href"), "#/record/standups/2026-12-20");
  const facts = node.find("dl").find((list) => list.className === "mobile-facts")!;
  assert.deepEqual(facts.find("dt").map((term) => term.textContent), ["Goals shipped", "Tasks verified", "War rooms"]);
  screen.stop();
});

test("with no standup the brief offers to write one, and writing it shows the new standup", async () => {
  page.reset({});
  const store = new Store();
  store.setCapabilities(["standup.write"]);
  let written = false;
  const screen = createMobileBrief(store, loaders({ standup: async () => (written ? standup : null), write: async () => ((written = true), { record_id: standup.id }) }));
  await page.settle();
  const node = el(screen.node);
  const button = node.byId("brief-write")!;

  assert.equal(button.textContent, "Write the standup");
  button.click();
  await page.settle();
  assert.equal(node.byId("brief-write"), null);
  assert.equal(node.find("blockquote")[0]!.textContent, "Two goals shipped overnight.");
  screen.stop();
});

test("a standup that cannot be read shows the problem and a week that cannot be read says so", async () => {
  page.reset({});
  const screen = createMobileBrief(new Store(), loaders({ standup: async () => Promise.reject(new Error("the vault is closed")), wrap: async () => null }));
  await page.settle();
  const node = el(screen.node);

  assert.match(node.textContent, /Could not read the standup/);
  assert.match(node.textContent, /The week could not be read\./);
  screen.stop();
});
