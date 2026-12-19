import assert from "node:assert/strict";
import { test } from "node:test";

import type { Board, KnowledgeDetail, KnowledgeEntry, RecordDetail } from "../api.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobileEntry } from "./mobileentry.ts";
import { createMobileRecord } from "./mobilerecord.ts";

const page = installPage();

const commit = "c".repeat(40);
const entry: KnowledgeEntry = {
  id: "knowledge/global/pg", level: "global", project_id: "", root_id: "", title: "Use pg-test", when: "", text: "Run it with docker.", status: "accepted", author: "jared", updated_by: "jared", retired_by: "", retired_reason: "",
  item: "", run: "", created: "2026-12-01T10:00:00Z", updated: "2026-12-02T10:00:00Z", stale: false, base_hash: "a".repeat(64),
};
const entryDetail: KnowledgeDetail = { entry, history: [{ commit, at: "2026-12-02T10:00:00Z", author: "jared", subject: "knowledge: kept" }], history_problem: "" };
const diff = (path: string) => ({ commit, text: `diff --git a/${path} b/${path}\n--- a/${path}\n+++ b/${path}\n@@ -1,1 +1,1 @@\n-Run it with make.\n+Run it with docker.\n`, truncated: false });

const el = (node: unknown) => node as TestElement;
const open = (node: unknown) => el(node).find("button").find((button) => button.className === "changes-open")!;

const makeStore = () => {
  const store = new Store();
  store.board = { as_of_seq: 1, projects: [], tasks: [] } as unknown as Board;
  return store;
};

test("the entry lists its history and Changes opens the diff beside it", async () => {
  page.reset({ "/api/v1/snapshot/knowledge-diff/": () => ({ status: 200, body: diff("knowledge/global/pg.md") }) });
  const screen = createMobileEntry(makeStore(), entry.id, async () => entryDetail);
  screen.render();
  await page.settle();
  const node = el(screen.node);
  assert.ok(node.find("h2").some((heading) => heading.textContent === "History"));
  assert.match(node.textContent, /knowledge: kept/);
  open(screen.node).fire("click");
  await page.settle();
  assert.ok(node.byId("record-changes"));
  assert.ok(node.byId("record-changes")!.find("ins").length > 0);
  assert.equal(page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/knowledge-diff/")).length, 1);
  open(screen.node).fire("click");
  assert.equal(node.byId("record-changes"), null);
  screen.stop();
});

test("an entry whose history could not be read says so instead of listing it", async () => {
  page.reset({});
  const screen = createMobileEntry(makeStore(), entry.id, async () => ({ ...entryDetail, history: [], history_problem: "git is unavailable" }));
  screen.render();
  await page.settle();
  assert.equal(open(screen.node), undefined);
  assert.ok(el(screen.node).find("h2").some((heading) => heading.textContent === "History"));
  screen.stop();
});

test("a failed diff shows its problem with Try again", async () => {
  page.reset({ "/api/v1/snapshot/knowledge-diff/": () => ({ status: 500, body: { error: { code: "internal", message: "no diff" } } }) });
  const screen = createMobileEntry(makeStore(), entry.id, async () => entryDetail);
  screen.render();
  await page.settle();
  open(screen.node).fire("click");
  await page.settle();
  assert.ok(el(screen.node).byId("changes-retry"));
  screen.stop();
});

test("the record shows its history and Changes opens the diff", async () => {
  const recordDetail = {
    record: { id: "notes/plan", type: "note", title: "Plan", status: "", author: "erlich", readable: true, updated: "2026-12-02T10:00:00Z", item: "", run: "", source: "" },
    body: "Run it with docker.", base_hash: "b".repeat(64), editable: false, links: [], backlinks: [], history: [{ commit, at: "2026-12-02T10:00:00Z", author: "erlich", subject: "note: plan" }], history_problem: "", sources: [],
  } as unknown as RecordDetail;
  page.reset({ "/api/v1/snapshot/record-diff/": () => ({ status: 200, body: diff("notes/plan.md") }) });
  const screen = createMobileRecord(makeStore(), "notes/plan", async () => recordDetail);
  await page.settle();
  const node = el(screen.node);
  assert.ok(node.find("h2").some((heading) => heading.textContent === "History"));
  open(screen.node).fire("click");
  await page.settle();
  assert.ok(node.byId("record-changes"));
  screen.stop();
});
