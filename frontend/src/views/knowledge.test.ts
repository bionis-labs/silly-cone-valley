import assert from "node:assert/strict";
import { test } from "node:test";

import type { Board, KnowledgeCount, KnowledgeDetail, KnowledgeEntry, KnowledgeListing } from "../api.ts";
import { noKnowledgeFilter } from "../router.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountKnowledge, mountKnowledgeEntry } from "./knowledge.ts";

const page = installPage();
const { fake, region } = page;

const entry = (over: Partial<KnowledgeEntry> = {}): KnowledgeEntry => ({
  id: "knowledge/p1/api/pg", level: "root", project_id: "p1", root_id: "api", title: "API tests need Postgres on port 5433", when: "Running the API tests", text: "Use the `pg-test` container.", status: "accepted",
  author: "jared", updated_by: "jared", retired_by: "", retired_reason: "", item: "", run: "", created: "2026-12-01T10:00:00Z", updated: "2026-12-02T10:00:00Z", stale: false, base_hash: "a".repeat(64), ...over,
});
const counts: KnowledgeCount[] = [{ level: "global", project_id: "", root_id: "", count: 1 }, { level: "root", project_id: "p1", root_id: "api", count: 2 }];
const listing = (entries: KnowledgeEntry[], over: Partial<KnowledgeListing> = {}): KnowledgeListing => ({ entries, matched: entries.length, counts, retired: 0, stale: 0, unreadable: 0, ...over });
const detail = (e: KnowledgeEntry): KnowledgeDetail => ({ entry: e, history: [{ commit: "c".repeat(40), at: "2026-12-02T10:00:00Z", author: "jared", subject: "knowledge: kept" }], history_problem: "" });
const board = { as_of_seq: 1, projects: [{ id: "p1", name: "Billing", auto_approval: {}, last_check: null, roots: [{ id: "api", kind: "repository", path: "/r", branch: "main" }] }], tasks: [] } as unknown as Board;
const failure = (status: number, code: string, message: string, extra: Record<string, unknown> = {}) => ({ status, body: { error: { code, message, ...extra } } });

function makeStore(): Store {
  const store = new Store();
  store.setCapabilities(["knowledge.save"]);
  store.board = board;
  return store;
}

async function openList(entries: KnowledgeEntry[], over: Partial<KnowledgeListing> = {}, command: () => { status: number; body: unknown } = () => ({ status: 200, body: { accepted: true, result: { entry: entry(), change: "created", from: "", uncommitted: "" } } })) {
  page.reset({ "/api/v1/snapshot/knowledge?": () => ({ status: 200, body: listing(entries, over) }), "/api/v1/commands": command });
  const store = makeStore();
  const host = new TestElement("section", fake);
  const stop = mountKnowledge(host as unknown as HTMLElement, store, noKnowledgeFilter());
  await page.settle();
  return { host, stop };
}

async function openEntry(e: KnowledgeEntry, command: () => { status: number; body: unknown }) {
  let served = detail(e);
  page.reset({ "/api/v1/snapshot/knowledge/": () => ({ status: 200, body: served }), "/api/v1/commands": command });
  const store = makeStore();
  const host = new TestElement("section", fake);
  const stop = mountKnowledgeEntry(host as unknown as HTMLElement, store, e.id);
  await page.settle();
  return { host, stop, serve: (next: KnowledgeDetail) => void (served = next) };
}

type Typed = TestElement & { value: string; checked: boolean };
const byId = (host: TestElement, id: string) => host.byId(id) as Typed;
const type = (host: TestElement, id: string, text: string) => {
  const el = byId(host, id);
  el.value = text;
  el.fire("input");
};
const press = (host: TestElement, id: string) => host.byId(id)!.fire("click");
const sent = () => page.commands().map((call) => ({ ...(JSON.parse(call.body) as { type: string; payload: Record<string, unknown> }), key: call.key }));
const reads = () => page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/knowledge")).map((call) => call.path);
const hash = () => (globalThis as unknown as { window: { location: { hash: string } } }).window.location.hash;
const allowedTags = new Set(["div", "p", "h3", "h4", "h5", "strong", "em", "code", "pre", "ul", "ol", "li", "blockquote", "hr", "span", "a", "bdi", "button"]);

test("the list shows tabs with counts, a row per entry with its level, when line, author and date, and a Knowledge head with New entry", async () => {
  const { host, stop } = await openList([entry(), entry({ id: "knowledge/global/x", level: "global", project_id: "", root_id: "", title: "Keep it short", when: "", author: "owner" })]);

  assert.equal(host.find("h1")[0].textContent, "Knowledge");
  assert.equal(byId(host, "knowledge-new").textContent, "New entry");
  const tabs = host.find("nav")[0].find("a").map((tab) => tab.textContent);
  assert.deepEqual(tabs, ["Everything 3", "All projects 1", "Billing 2"]);
  assert.equal(host.find("nav")[0].find("a")[0].getAttribute("aria-current"), "page");
  const rows = host.find("li");
  assert.equal(rows.length, 2);
  assert.match(rows[0].textContent, /API tests need Postgres on port 5433/);
  assert.match(rows[0].textContent, /Billing, root api/);
  assert.match(rows[0].textContent, /Running the API tests/);
  assert.match(rows[1].textContent, /All projects/);
  assert.match(rows[1].textContent, /You/);
  stop();
});

test("an empty library says no knowledge is kept yet and how it fills, with no kind of entry named", async () => {
  const { host, stop } = await openList([], { counts: [] });

  assert.match(host.textContent, /No knowledge kept yet/);
  assert.match(host.textContent, /Agents keep entries with a tool as they work, and you can add one yourself\./);
  assert.doesNotMatch(host.textContent, /\b(tip|lesson|gotcha|convention|pattern|example|category|tag)s?\b/i);
  press(host, "knowledge-new-empty");
  assert.ok(host.byId("knowledge-editor"), "the empty state's New entry opens the editor");
  assert.equal(byId(host, "knowledge-new-empty").hidden, true);
  stop();
});

test("a title, a when line and a retired reason are spelled safely and never become markup or a link", async () => {
  const hostile = entry({ title: "a‮b<script>alert(1)</script>", when: "x​y<img src=x onerror=alert(1)>", status: "retired", retired_by: "owner", retired_reason: "[x](javascript:alert(1)) ‮" });
  const { host, stop } = await openList([hostile]);

  const row = host.find("li")[0];
  assert.match(row.textContent, /a<U\+202E>b<script>alert\(1\)<\/script>/);
  assert.match(row.textContent, /x<U\+200B>y<img src=x onerror=alert\(1\)>/);
  assert.match(row.textContent, /Retired by You: \[x\]\(javascript:alert\(1\)\) <U\+202E>/);
  assert.equal(host.find("script").length, 0);
  assert.equal(host.find("img").length, 0);
  for (const link of host.find("a")) assert.match(link.getAttribute("href") ?? "", /^#\/knowledge/);
  stop();
});

test("searching and the two switches ask the engine, and the retired switch shows its count", async () => {
  const { host, stop } = await openList([entry()], { retired: 2, stale: 1 });

  assert.match(host.byId("knowledge-retired")!.parent!.textContent, /Show retired \(2\)/);
  assert.match(host.byId("knowledge-stale")!.parent!.textContent, /Not changed in 60 days \(1\)/);
  type(host, "knowledge-search", "postgres");
  await page.settle();
  assert.ok(reads().some((path) => path.includes("query=postgres")));
  const stale = byId(host, "knowledge-stale");
  stale.checked = true;
  stale.fire("change");
  await page.settle();
  assert.ok(reads().some((path) => path.includes("stale=1")));
  const retired = byId(host, "knowledge-retired");
  retired.checked = true;
  retired.fire("change");
  await page.settle();
  assert.ok(reads().some((path) => path.includes("retired=1")));
  stop();
});

test("a stale entry has Still right on its row, which sends its own fields and its base hash", async () => {
  const { host, stop } = await openList([entry({ stale: true })]);

  assert.match(host.find("li")[0].textContent, /Not changed in 60 days/);
  const button = host.find("button").find((node) => node.textContent === "Still right")!;
  button.fire("click");
  await page.settle();
  const [command] = sent();
  assert.equal(command.type, "knowledge.save");
  assert.deepEqual(command.payload, { id: "knowledge/p1/api/pg", base_hash: "a".repeat(64), level: "root", project_id: "p1", root_id: "api", title: "API tests need Postgres on port 5433", when: "Running the API tests", text: "Use the `pg-test` container." });
  stop();
});

test("New entry opens the editor with live counts, refuses an over-long title in the engine's words and sends the entry", async () => {
  const { host, stop } = await openList([entry()]);

  press(host, "knowledge-new");
  assert.ok(host.byId("knowledge-editor"));
  assert.equal(host.byId("knowledge-edit-title-count")!.textContent, "0 of 80");
  type(host, "knowledge-edit-title", "é".repeat(81));
  assert.equal(host.byId("knowledge-edit-title-count")!.textContent, "81 of 80");
  assert.equal(host.byId("knowledge-edit-problem")!.textContent, "The title is 81 characters; it may have at most 80.");
  assert.equal(host.byId("knowledge-edit-save")!.getAttribute("aria-disabled"), "true");
  type(host, "knowledge-edit-title", "Use pg-test");
  type(host, "knowledge-edit-text", "Run it with docker.");
  assert.equal(host.byId("knowledge-edit-text-count")!.textContent, "19 of 1,500");
  press(host, "knowledge-edit-save");
  await page.settle();
  const [command] = sent();
  assert.equal(command.type, "knowledge.save");
  assert.deepEqual(command.payload, { level: "global", title: "Use pg-test", text: "Run it with docker." });
  assert.match(hash(), /^#\/knowledge\/knowledge\//);
  stop();
});

test("the reader shows the text through the safe renderer: no tag outside its set, no anchor from the text, a long hostile line in time", async () => {
  const text = `<script>alert(1)</script> [x](javascript:alert(1)) ‮ bidi\n\n${" ".repeat(90_000)}tail\n\n${"é".repeat(1500)}`;
  const { host, stop } = await openEntry(entry({ text }), () => ({ status: 200, body: { accepted: true, result: {} } }));

  const body = host.byId("knowledge-text")!;
  assert.equal(body.find("script").length, 0);
  assert.equal(body.find("a").length, 0);
  assert.match(body.textContent, /<script>alert\(1\)<\/script>/);
  assert.match(body.textContent, /<U\+202E>/);
  for (const node of body.find("*")) assert.ok(allowedTags.has(node.tag), node.tag);
  stop();
});

test("the reader names who kept the entry, the task, who changed it last and its history, and has Changes on each revision", async () => {
  const { host, stop } = await openEntry(entry({ updated_by: "erlich", item: "t1" }), () => ({ status: 200, body: {} }));

  assert.equal(host.find("h1")[0].textContent, "API tests need Postgres on port 5433");
  const facts = host.find("dl").find((list) => list.className === "record-facts")!.textContent;
  assert.match(facts, /Kept byjared/);
  assert.match(facts, /Last changed byerlich/);
  assert.ok(host.find("a").some((link) => link.getAttribute("href") === "#/tasks/t1"));
  assert.ok(host.byId("changes-open-0"));
  assert.match(host.textContent, /knowledge: kept/);
  stop();
});

test("Delete sends at once with no dialog, says what was deleted, puts focus on Undo, and Undo restores it and says so", async () => {
  const { host, stop } = await openEntry(entry(), () => ({ status: 200, body: { accepted: true, result: { id: "knowledge/p1/api/pg", title: "x", commit: "d".repeat(40), uncommitted: "" } } }));

  press(host, "knowledge-delete");
  await page.settle();
  assert.equal(sent()[0].type, "knowledge.delete");
  assert.deepEqual(sent()[0].payload, { id: "knowledge/p1/api/pg" });
  assert.equal(host.find("dialog").length, 0);
  assert.match(host.byId("knowledge-undo")!.parent!.parent!.textContent, /Deleted "API tests need Postgres on port 5433"\./);
  assert.equal(fake.activeElement, host.byId("knowledge-undo"));
  assert.equal(region.textContent, 'Deleted "API tests need Postgres on port 5433".');

  press(host, "knowledge-undo");
  await page.settle();
  assert.equal(sent()[1].type, "knowledge.restore");
  assert.deepEqual(sent()[1].payload, { id: "knowledge/p1/api/pg" });
  assert.equal(region.textContent, "Restored.");
  assert.equal(host.byId("knowledge-undo"), null);
  assert.equal(fake.activeElement, host.find("h1")[0]);
  assert.equal(host.find("h1")[0].textContent, "API tests need Postgres on port 5433");
  stop();
});

test("Retire asks for an optional one-line reason in place and sends it", async () => {
  const { host, stop } = await openEntry(entry(), () => ({ status: 200, body: { accepted: true, result: {} } }));

  press(host, "knowledge-retire");
  assert.ok(host.byId("knowledge-retire-reason"));
  type(host, "knowledge-retire-reason", "Moved to the CI image");
  host.find("form")[0].fire("submit");
  await page.settle();
  assert.equal(sent()[0].type, "knowledge.retire");
  assert.deepEqual(sent()[0].payload, { id: "knowledge/p1/api/pg", reason: "Moved to the CI image" });
  stop();
});

test("a retired entry offers Restore, not Retire or Still right", async () => {
  const { host, stop } = await openEntry(entry({ status: "retired", stale: true, retired_by: "owner", retired_reason: "Old" }), () => ({ status: 200, body: {} }));

  assert.ok(host.byId("knowledge-restore"));
  assert.equal(host.byId("knowledge-retire"), null);
  assert.equal(host.byId("knowledge-still-right"), null);
  assert.match(host.textContent, /Retired by You: Old/);
  stop();
});

test("a stale base hash shows their version beside Save, and saving on top sends their hash", async () => {
  const theirs = entry({ text: "Theirs.", base_hash: "b".repeat(64) });
  let calls = 0;
  const { host, stop } = await openEntry(entry(), () => {
    calls += 1;
    return calls === 1
      ? failure(409, "conflict", "The owner changed this entry at 10:12 after you opened it. This is the current text; save again with your change on top of it.", { entry: theirs })
      : { status: 200, body: { accepted: true, result: { entry: theirs, change: "changed", from: "", uncommitted: "" } } };
  });

  press(host, "knowledge-edit");
  type(host, "knowledge-edit-text", "Mine.");
  press(host, "knowledge-edit-save");
  await page.settle();
  const conflict = host.byId("knowledge-edit-conflict")!;
  assert.equal(conflict.hidden, false);
  assert.match(conflict.textContent, /The owner changed this entry at 10:12/);
  assert.match(conflict.textContent, /Theirs\./);
  press(host, "knowledge-edit-keep");
  assert.equal(host.byId("knowledge-edit-save")!.textContent, "Save mine over theirs");
  press(host, "knowledge-edit-save");
  await page.settle();
  assert.equal(sent()[1].payload.base_hash, "b".repeat(64));
  assert.equal(sent()[1].payload.text, "Mine.");
  stop();
});

test("an entry opened before the projects load names its project once they arrive", async () => {
  page.reset({ "/api/v1/snapshot/knowledge/": () => ({ status: 200, body: detail(entry()) }), "/api/v1/snapshot/board": () => ({ status: 200, body: board }) });
  const store = new Store();
  const host = new TestElement("section", fake);
  const stop = mountKnowledgeEntry(host as unknown as HTMLElement, store, "knowledge/p1/api/pg");
  await page.settle();
  const facts = () => host.find("dl").find((list) => list.className === "record-facts")!.textContent;
  assert.match(facts(), /Unknown project/);

  await store.refreshBoard();
  await page.settle();

  assert.match(facts(), /Billing/);
  assert.doesNotMatch(facts(), /Unknown project/);
  stop();
});

test("a read-only owner sees the entry with no action", async () => {
  page.reset({ "/api/v1/snapshot/knowledge/": () => ({ status: 200, body: detail(entry()) }) });
  const store = new Store();
  store.board = board;
  const host = new TestElement("section", fake);
  const stop = mountKnowledgeEntry(host as unknown as HTMLElement, store, "knowledge/p1/api/pg");
  await page.settle();

  assert.equal(host.byId("knowledge-edit"), null);
  assert.equal(host.byId("knowledge-delete"), null);
  stop();
});

test("on a stale entry Still right is the one primary action, Retire is quiet, and Delete is the last, red and set apart", async () => {
  const { host, stop } = await openEntry(entry({ stale: true }), () => ({ status: 200, body: {} }));

  const actions = host.find("div").find((node) => node.className === "page-actions")!;
  assert.deepEqual(actions.children.map((node) => (node as TestElement).getAttribute("id")), ["knowledge-edit", "knowledge-still-right", "knowledge-retire", "knowledge-delete"]);
  assert.equal(host.byId("knowledge-still-right")!.className, "primary");
  assert.equal(host.byId("knowledge-edit")!.className, "");
  assert.equal(host.byId("knowledge-retire")!.className, "quiet");
  assert.equal(host.byId("knowledge-delete")!.className, "quiet-danger");
  stop();
});

test("on an entry that is not stale Edit is the primary action, and on a retired one Restore is", async () => {
  const fresh = await openEntry(entry(), () => ({ status: 200, body: {} }));
  assert.equal(fresh.host.byId("knowledge-edit")!.className, "primary");
  fresh.stop();

  const retired = await openEntry(entry({ status: "retired", stale: true, retired_by: "owner", retired_reason: "Old" }), () => ({ status: 200, body: {} }));
  assert.equal(retired.host.byId("knowledge-restore")!.className, "primary");
  assert.equal(retired.host.byId("knowledge-edit")!.className, "");
  retired.stop();
});

test("a list row has its own cells for title, chips, author and time, and the title carries the full text for when it is cut short", async () => {
  const { host, stop } = await openList([entry()]);

  const row = host.find("li").find((node) => node.className.includes("record-row"))!;
  assert.deepEqual(row.children.map((node) => (node as TestElement).className.split(" ")[0]), ["row-title", "chips", "row-meta", "row-meta", "snippet"]);
  assert.equal(row.find("a")[0].getAttribute("title"), "API tests need Postgres on port 5433");
  assert.equal(row.find("time").length, 1);
  stop();
});
