import assert from "node:assert/strict";
import { test } from "node:test";

import type { Board, KnowledgeCount, KnowledgeDetail, KnowledgeEntry, KnowledgeListing } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobileEntry } from "./mobileentry.ts";
import { createMobileEntryEdit } from "./mobileentryedit.ts";
import { createMobileKnowledge } from "./mobileknowledge.ts";

const page = installPage();

const entry = (over: Partial<KnowledgeEntry> = {}): KnowledgeEntry => ({
  id: "knowledge/p1/api/pg", level: "root", project_id: "p1", root_id: "api", title: "API tests need Postgres on port 5433", when: "Running the API tests", text: "Use the `pg-test` container.", status: "accepted",
  author: "jared", updated_by: "jared", retired_by: "", retired_reason: "", item: "", run: "", created: "2026-12-01T10:00:00Z", updated: "2026-12-02T10:00:00Z", stale: false, base_hash: "a".repeat(64), ...over,
});
const counts: KnowledgeCount[] = [{ level: "global", project_id: "", root_id: "", count: 1 }, { level: "root", project_id: "p1", root_id: "api", count: 2 }];
const listing = (entries: KnowledgeEntry[], over: Partial<KnowledgeListing> = {}): KnowledgeListing => ({ entries, matched: entries.length, counts, retired: 0, stale: 0, unreadable: 0, ...over });
const detail = (e: KnowledgeEntry): KnowledgeDetail => ({ entry: e, history: [], history_problem: "" });
const board = { as_of_seq: 1, projects: [{ id: "p1", name: "Billing", auto_approval: {}, last_check: null, roots: [{ id: "api", kind: "repository", path: "/r", branch: "main" }] }], tasks: [] } as unknown as Board;
const failure = (status: number, code: string, message: string) => ({ status, body: { error: { code, message } } });

const makeStore = (capabilities = ["knowledge.save"]): Store => {
  const store = new Store();
  store.setCapabilities(capabilities);
  store.board = board;
  return store;
};

const el = (node: unknown) => node as TestElement;
const buttonNamed = (node: unknown, label: string) => el(node).find("button").find((candidate) => candidate.textContent.startsWith(label));
const sent = () => page.commands().map((call) => ({ ...(JSON.parse(call.body) as { type: string; payload: Record<string, unknown> }), key: call.key }));
const hash = () => (globalThis as unknown as { window: { location: { hash: string } } }).window.location.hash;

const openList = async (entries: KnowledgeEntry[], route: string | null = null, over: Partial<KnowledgeListing> = {}, store = makeStore()) => {
  const asked: string[] = [];
  page.reset({});
  const screen = createMobileKnowledge(store, route, async (query) => {
    asked.push(query);
    return listing(entries, over);
  });
  screen.render();
  await page.settle();
  return { screen, asked, store };
};

test("the Knowledge list has a back link to More, level buttons with counts and a row per entry that opens the entry", async () => {
  const { screen } = await openList([entry(), entry({ id: "knowledge/global/x", level: "global", project_id: "", root_id: "", title: "Keep it short", when: "", author: "owner" })]);
  const node = el(screen.node);
  assert.equal(node.find("h1")[0]!.textContent, "Knowledge");
  assert.equal(node.find("a").find((link) => link.textContent === "Back to More")!.getAttribute("href"), "#/more");
  const levels = node.find("button").filter((candidate) => candidate.getAttribute("aria-pressed") !== undefined && candidate.getAttribute("aria-pressed") !== null);
  assert.deepEqual(levels.map((candidate) => candidate.textContent), ["Everything 3", "All projects 1", "Billing 2"]);
  assert.equal(levels[0]!.getAttribute("aria-pressed"), "true");
  const rows = node.find("a").filter((link) => link.className.includes("work-row"));
  assert.equal(rows.length, 2);
  assert.equal(rows[0]!.getAttribute("href"), "#/knowledge/knowledge/p1/api/pg");
  assert.match(rows[0]!.textContent, /API tests need Postgres on port 5433/);
  assert.match(rows[0]!.textContent, /Running the API tests/);
  screen.stop();
});

test("a level button asks the engine for that level and the list reflects it", async () => {
  const { screen, asked } = await openList([entry()]);
  const node = el(screen.node);
  buttonNamed(node, "All projects")!.fire("click");
  await page.settle();
  assert.equal(asked.length, 2);
  assert.match(asked[1]!, /level=global/);
  screen.stop();
});

test("the retired and stale switches ask for more and show their counts", async () => {
  const { screen, asked } = await openList([entry()], null, { retired: 2, stale: 1 });
  const node = el(screen.node);
  assert.match(node.textContent, /Show retired \(2\)/);
  assert.match(node.textContent, /Not changed in 60 days \(1\)/);
  const retired = node.find("input").find((input) => input.getAttribute("id") === "knowledge-retired") as TestElement & { checked: boolean };
  retired.checked = true;
  retired.fire("change");
  await page.settle();
  assert.match(asked[asked.length - 1]!, /retired=1/);
  screen.stop();
});

test("an author filter from the route is named and Show everyone drops it", async () => {
  const { screen, asked } = await openList([entry()], "author=jared");
  const node = el(screen.node);
  assert.match(asked[0]!, /author=jared/);
  assert.match(node.textContent, /Kept by/);
  buttonNamed(node, "Show everyone")!.fire("click");
  await page.settle();
  assert.doesNotMatch(asked[asked.length - 1]!, /author=/);
  screen.stop();
});

test("an empty library says so, and a listing that fails says it could not load", async () => {
  const { screen } = await openList([], null, { counts: [] });
  assert.match(el(screen.node).textContent, /No knowledge kept yet/);
  screen.stop();

  page.reset({});
  const broken = createMobileKnowledge(makeStore(), null, async () => {
    throw new Error("down");
  });
  broken.render();
  await page.settle();
  assert.match(el(broken.node).textContent, /Knowledge could not be loaded/);
  broken.stop();
});

test("New entry goes to the new-entry screen and is hidden without the capability", async () => {
  const { screen } = await openList([entry()]);
  const add = el(screen.node).find("button").find((candidate) => candidate.getAttribute("id") === "mobile-knowledge-new")!;
  assert.equal(add.hidden, false);
  add.fire("click");
  assert.equal(hash(), "#/new/entry");
  screen.stop();

  const { screen: readonly } = await openList([entry()], null, {}, makeStore([]));
  assert.equal(el(readonly.node).find("button").find((candidate) => candidate.getAttribute("id") === "mobile-knowledge-new")!.hidden, true);
  readonly.stop();
});

const openEntry = async (e: KnowledgeEntry, command: () => { status: number; body: unknown } = () => ({ status: 200, body: { accepted: true, result: {} } }), store = makeStore()) => {
  page.reset({ "/api/v1/commands": command });
  const screen = createMobileEntry(store, e.id, async () => detail(e));
  screen.render();
  await page.settle();
  return screen;
};

test("the entry shows its title, text, facts and an Edit button that opens the editor", async () => {
  const screen = await openEntry(entry({ stale: true }));
  const node = el(screen.node);
  assert.equal(node.find("h1")[0]!.textContent, "API tests need Postgres on port 5433");
  assert.equal(node.find("a").find((link) => link.textContent === "Back to Knowledge")!.getAttribute("href"), "#/knowledge");
  assert.match(node.textContent, /pg-test/);
  assert.match(node.textContent, /Running the API tests/);
  buttonNamed(node, "Edit")!.fire("click");
  assert.equal(hash(), "#/edit/entry/knowledge/p1/api/pg");
  screen.stop();
});

test("a fact for a task or a run links to it", async () => {
  const screen = await openEntry(entry({ item: "t1", run: "r1" }));
  const links = el(screen.node).find("a").map((link) => link.getAttribute("href"));
  assert.ok(links.includes("#/task/t1"));
  assert.ok(links.includes("#/run/r1"));
  screen.stop();
});

test("Still right sends the entry's own fields and its base hash", async () => {
  const screen = await openEntry(entry({ stale: true }));
  buttonNamed(screen.node, "Still right")!.fire("click");
  await page.settle();
  const [command] = sent();
  assert.equal(command!.type, "knowledge.save");
  assert.equal(command!.payload.base_hash, "a".repeat(64));
  screen.stop();
});

test("Retire asks for an optional reason in place and sends it", async () => {
  const screen = await openEntry(entry());
  buttonNamed(screen.node, "Retire")!.fire("click");
  const reason = el(screen.node).find("input").find((input) => input.getAttribute("id") === "knowledge-retire-reason") as TestElement & { value: string };
  reason.value = "Moved to the CI image";
  reason.fire("input");
  el(screen.node).find("form")[0]!.fire("submit");
  await page.settle();
  assert.equal(sent()[0]!.type, "knowledge.retire");
  assert.deepEqual(sent()[0]!.payload, { id: "knowledge/p1/api/pg", reason: "Moved to the CI image" });
  screen.stop();
});

test("a retired entry offers Restore, not Retire or Still right", async () => {
  const screen = await openEntry(entry({ status: "retired", stale: true, retired_by: "owner", retired_reason: "Old" }));
  assert.ok(buttonNamed(screen.node, "Restore"));
  assert.equal(buttonNamed(screen.node, "Retire"), undefined);
  assert.equal(buttonNamed(screen.node, "Still right"), undefined);
  screen.stop();
});

test("Delete sends at once, says what was deleted, and Undo restores it", async () => {
  const screen = await openEntry(entry());
  buttonNamed(screen.node, "Delete")!.fire("click");
  await page.settle();
  assert.equal(sent()[0]!.type, "knowledge.delete");
  assert.match(el(screen.node).textContent, /Deleted "API tests need Postgres on port 5433"\./);
  buttonNamed(screen.node, "Undo")!.fire("click");
  await page.settle();
  assert.equal(sent()[1]!.type, "knowledge.restore");
  assert.deepEqual(sent()[1]!.payload, { id: "knowledge/p1/api/pg" });
  assert.equal(buttonNamed(screen.node, "Undo"), undefined);
  screen.stop();
});

test("a read-only owner sees the entry with no action", async () => {
  const screen = await openEntry(entry({ stale: true }), undefined, makeStore([]));
  assert.equal(el(screen.node).find("button").length, 0);
  screen.stop();
});

test("a missing entry says it doesn't exist and a failed load says it could not be loaded", async () => {
  page.reset({});
  const store = makeStore();
  const { ApiError } = await import("../api.ts");
  const gone = createMobileEntry(store, "knowledge/x", async () => {
    throw new ApiError(404, "not_found", "no such entry");
  });
  gone.render();
  await page.settle();
  assert.match(el(gone.node).textContent, /That entry doesn't exist/);
  gone.stop();
  const broken = createMobileEntry(store, "knowledge/x", async () => {
    throw new Error("down");
  });
  broken.render();
  await page.settle();
  assert.match(el(broken.node).textContent, /Entry unavailable/);
  broken.stop();
});

test("the new-entry screen uses the shared editor, saves, and goes to the saved entry", async () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: { entry: entry({ id: "knowledge/global/use-pg" }), change: "created", from: "", uncommitted: "" } } }) });
  const screen = createMobileEntryEdit(makeStore(), null);
  screen.render();
  const node = el(screen.node);
  assert.equal(node.find("h1")[0]!.textContent, "New entry");
  assert.equal(node.find("a").find((link) => link.textContent === "Back to Knowledge")!.getAttribute("href"), "#/knowledge");
  const title = node.byId("knowledge-edit-title") as TestElement & { value: string };
  title.value = "Use pg-test";
  title.fire("input");
  const text = node.byId("knowledge-edit-text") as TestElement & { value: string };
  text.value = "Run it with docker.";
  text.fire("input");
  node.byId("knowledge-edit-save")!.fire("click");
  await page.settle();
  assert.equal(sent()[0]!.type, "knowledge.save");
  assert.equal(hash(), "#/knowledge/knowledge/global/use-pg");
  screen.stop();
});

test("the edit screen loads the entry, and one that can't be saved says so", async () => {
  page.reset({});
  const screen = createMobileEntryEdit(makeStore(), "knowledge/p1/api/pg", async () => detail(entry()));
  await page.settle();
  const node = el(screen.node);
  assert.equal(node.find("h1")[0]!.textContent, "API tests need Postgres on port 5433");
  assert.equal(node.find("a").find((link) => link.textContent === "Back to the entry")!.getAttribute("href"), "#/knowledge/knowledge/p1/api/pg");
  assert.ok(node.byId("knowledge-edit-title"));
  screen.stop();

  const locked = createMobileEntryEdit(makeStore([]), "knowledge/p1/api/pg", async () => detail(entry()));
  await page.settle();
  assert.match(el(locked.node).textContent, /This entry can't be edited/);
  assert.equal(el(locked.node).byId("knowledge-edit-title"), null);
  locked.stop();
});
