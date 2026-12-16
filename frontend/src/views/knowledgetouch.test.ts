import assert from "node:assert/strict";
import { test } from "node:test";

import type { Board, KnowledgeEntry, KnowledgeListing } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createPersonaKnowledge } from "./personaknowledge.ts";
import { createProjectKnowledge, newestOf } from "./projectknowledge.ts";
import { createTaskKnowledge } from "./taskknowledge.ts";

const page = installPage();

const entry = (n: number, over: Partial<KnowledgeEntry> = {}): KnowledgeEntry => ({
  id: `knowledge/p1/e${n}`, level: "project", project_id: "p1", root_id: "", title: `Entry ${n}`, when: "", text: "t", status: "accepted", author: "jared", updated_by: "jared", retired_by: "", retired_reason: "",
  item: "t1", run: "", created: "2026-12-01T10:00:00Z", updated: `2026-12-0${n}T10:00:00Z`, stale: false, base_hash: "a".repeat(64), ...over,
});
const listing = (entries: KnowledgeEntry[], over: Partial<KnowledgeListing> = {}): KnowledgeListing => ({
  entries, matched: entries.length, counts: [{ level: "project", project_id: "p1", root_id: "", count: entries.length }, { level: "root", project_id: "p1", root_id: "api", count: 2 }], retired: 0, stale: 0, unreadable: 0, ...over,
});
const board = { as_of_seq: 1, projects: [{ id: "p1", name: "Billing", auto_approval: {}, last_check: null, roots: [{ id: "api", kind: "repository", path: "/r", branch: "main" }] }], tasks: [] } as unknown as Board;
const paths = () => page.calls.map((call) => call.path);

test("the project page lists counts per level, the five newest titles as links, and the two links into Knowledge", async () => {
  const entries = [1, 2, 3, 4, 5, 6].map((n) => entry(n));
  page.reset({ "/api/v1/snapshot/knowledge?": () => ({ status: 200, body: listing(entries) }) });
  const store = new Store();
  store.board = board;
  store.setCapabilities(["knowledge.save"]);
  const section = createProjectKnowledge(store, "p1");
  await page.settle();
  const host = section.node as unknown as TestElement;

  assert.match(host.textContent, /Whole project: 6/);
  assert.match(host.textContent, /Root api: 2/);
  const titles = host.find("li").map((li) => li.textContent).filter((text) => text.startsWith("Entry"));
  assert.deepEqual(titles, ["Entry 6", "Entry 5", "Entry 4", "Entry 3", "Entry 2"]);
  assert.equal(host.byId("project-knowledge-new")!.getAttribute("href"), "#/knowledge?project=p1&new=1");
  assert.equal(host.byId("project-knowledge-open")!.getAttribute("href"), "#/knowledge?project=p1");
  assert.ok(paths().some((path) => path.includes("project=p1")));
  section.close();
});

test("newest entries leave retired ones out", () => {
  const all = listing([entry(1), entry(2, { status: "retired" }), entry(3)]);
  assert.deepEqual(newestOf(all).map((e) => e.title), ["Entry 3", "Entry 1"]);
});

test("the task page lists what its runs kept, retired ones included, and hides the section when nothing was kept", async () => {
  page.reset({ "/api/v1/snapshot/knowledge?": () => ({ status: 200, body: listing([entry(1), entry(2, { status: "retired" })]) }) });
  const store = new Store();
  const section = createTaskKnowledge(store, "t1");
  section.reload();
  await page.settle();
  const host = section.node as unknown as TestElement;

  assert.equal(host.hidden, false);
  assert.match(host.textContent, /Knowledge this task kept/);
  assert.equal(host.find("a").length, 2);
  assert.ok(paths().some((path) => path.includes("item=t1") && path.includes("retired=1")));
  page.answers["/api/v1/snapshot/knowledge?"] = () => ({ status: 200, body: listing([]) });
  section.reload();
  await page.settle();
  assert.equal(host.hidden, true);
  section.close();
});

test("the persona page says how many entries they kept and links to them, and says nothing for none", async () => {
  page.reset({ "/api/v1/snapshot/knowledge?": () => ({ status: 200, body: listing([entry(1)], { matched: 7 }) }) });
  const store = new Store();
  const line = createPersonaKnowledge(store, "jared");
  await page.settle();
  const host = line.node as unknown as TestElement;

  assert.equal(host.hidden, false);
  assert.equal(host.textContent, "Kept 7 knowledge entries");
  assert.equal(host.find("a")[0].getAttribute("href"), "#/knowledge?author=jared");
  assert.ok(paths().some((path) => path.includes("author=jared") && path.includes("limit=1")));
  line.close();

  page.reset({ "/api/v1/snapshot/knowledge?": () => ({ status: 200, body: listing([], { matched: 0 }) }) });
  const none = createPersonaKnowledge(store, "jared");
  await page.settle();
  assert.equal((none.node as unknown as TestElement).hidden, true);
  none.close();
});
