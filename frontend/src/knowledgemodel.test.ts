import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { ApiError, type KnowledgeCount, type KnowledgeEntry, type KnowledgeListing } from "./api.ts";
import {
  actionsOf, canSave, counterOf, deletedOf, deletedText, factsOf, failed, groupsOf, inOrder, isDirty, levelOptions, levelWords, listView, newDraft, openEdit, payloadOf, presetOf, problemOf,
  queryOf, queryString, retiredLine, rootChipsOf, rowOf, saveButton, stillRightPayload, tabsOf, takeTheirBase, tallyFor, typed, useTheirs, withoutAuthor, type Place,
} from "./knowledgemodel.ts";
import { noKnowledgeFilter } from "./router.ts";

type Case = { name: string; title: string; when: string; text: string; pad_title?: number; pad_when?: number; pad_text?: number; field?: string; refused?: string; stored_runes?: Record<string, number> };

const golden = JSON.parse(readFileSync(new URL("../../domain/testdata/knowledge_cases.json", import.meta.url), "utf8")) as Case[];

const names = (id: string) => ({ jared: "Jared", erlich: "Erlich" })[id] ?? id;
const projectName = (id: string) => ({ p1: "Billing", p2: "Site" })[id] ?? "Unknown project";

const entry = (over: Partial<KnowledgeEntry> = {}): KnowledgeEntry => ({
  id: "knowledge/p1/api/pg", level: "root", project_id: "p1", root_id: "api", title: "API tests need Postgres on port 5433", when: "Running the API tests", text: "Use the `pg-test` container.", status: "accepted",
  author: "jared", updated_by: "jared", retired_by: "", retired_reason: "", item: "t1", run: "run-12345678", created: "2026-12-01T10:00:00Z", updated: "2026-12-02T10:00:00Z", stale: false, base_hash: "a".repeat(64), ...over,
});

const places: Place[] = [{ id: "p1", name: "Billing", roots: ["api", "web"] }, { id: "p2", name: "Site", roots: ["site"] }];
const counts: KnowledgeCount[] = [
  { level: "global", project_id: "", root_id: "", count: 2 },
  { level: "project", project_id: "p1", root_id: "", count: 3 },
  { level: "root", project_id: "p1", root_id: "api", count: 4 },
  { level: "root", project_id: "p2", root_id: "site", count: 1 },
];

test("the live checks give the engine's own sentence, with the count, for every case of the shared golden", () => {
  for (const c of golden) {
    const title = c.title + "é".repeat(c.pad_title ?? 0);
    const when = c.when + "é".repeat(c.pad_when ?? 0);
    const text = c.text + "é".repeat(c.pad_text ?? 0);
    const found = problemOf({ title, when, text });
    if (c.refused !== undefined) {
      assert.deepEqual(found, { field: c.field, text: c.refused }, c.name);
      continue;
    }
    assert.equal(found, null, c.name);
    for (const [field, runes] of Object.entries(c.stored_runes ?? {})) {
      const value = field === "title" ? title : field === "when" ? when : text;
      assert.equal([...value.trim()].length, runes, c.name);
    }
  }
});

test("the counters count characters, not bytes, and go over at one past the limit", () => {
  assert.deepEqual(counterOf("é".repeat(80), 80), { text: "80 of 80", over: false });
  assert.deepEqual(counterOf("é".repeat(81), 80), { text: "81 of 80", over: true });
  assert.deepEqual(counterOf("😀".repeat(1500), 1500), { text: "1,500 of 1,500", over: false });
  assert.deepEqual(counterOf("  a\r\nb  ", 80), { text: "3 of 80", over: false });
});

test("tabs: Everything, All projects, then one per project, with counts over every level of it", () => {
  const filter = noKnowledgeFilter();
  const tabs = tabsOf(counts, places, filter, projectName);
  assert.deepEqual(tabs.map((tab) => [tab.label, tab.count, tab.current]), [["Everything", 10, true], ["All projects", 2, false], ["Billing", 7, false], ["Site", 1, false]]);
  assert.equal(tabs[2].href, "#/knowledge?project=p1");
  assert.equal(tabs[1].href, "#/knowledge?level=global");
  assert.equal(tabsOf(counts, places, { ...filter, project: "p1" }, projectName).find((tab) => tab.current)?.label, "Billing");
  assert.equal(tabsOf(counts, places, { ...filter, level: "global" }, projectName).find((tab) => tab.current)?.label, "All projects");
  assert.equal(tabsOf(counts, places, { ...filter, author: "jared" }, projectName)[2].href, "#/knowledge?project=p1&author=jared");
});

test("a project that is gone but still holds entries keeps a tab under a plain name", () => {
  const stray: KnowledgeCount[] = [...counts, { level: "project", project_id: "gone", root_id: "", count: 2 }];
  assert.deepEqual(tabsOf(stray, places, noKnowledgeFilter(), projectName).map((tab) => tab.label), ["Everything", "All projects", "Billing", "Site", "Unknown project"]);
});

test("root chips narrow a project to its whole-project entries or one root, and list roots with no entries yet", () => {
  const filter = { ...noKnowledgeFilter(), project: "p1" };
  const chips = rootChipsOf(counts, places[0], filter);
  assert.deepEqual(chips.map((chip) => [chip.label, chip.count, chip.current]), [["Everything here", 7, true], ["Whole project", 3, false], ["Root api", 4, false], ["Root web", 0, false]]);
  assert.equal(chips[1].href, "#/knowledge?level=project&project=p1");
  assert.equal(chips[2].href, "#/knowledge?project=p1&root=api");
  assert.equal(rootChipsOf(counts, places[0], { ...filter, level: "project" }).find((chip) => chip.current)?.label, "Whole project");
  assert.equal(rootChipsOf(counts, places[0], { ...filter, root: "api" }).find((chip) => chip.current)?.label, "Root api");
  assert.deepEqual(rootChipsOf(counts, null, filter), []);
});

test("a project tab groups its entries under Whole project and each root, oldest group order by roots, and drops empty groups", () => {
  const whole = entry({ id: "knowledge/p1/a", level: "project", root_id: "" });
  const api = entry({ id: "knowledge/p1/api/b" });
  const web = entry({ id: "knowledge/p1/web/c", root_id: "web" });
  const filter = { ...noKnowledgeFilter(), project: "p1" };
  const groups = groupsOf([api, web, whole], filter, places[0]);
  assert.deepEqual(groups.map((group) => [group.label, group.entries.length]), [["Whole project", 1], ["Root api", 1], ["Root web", 1]]);
  assert.deepEqual(groupsOf([api], filter, places[0]).map((group) => group.label), ["Root api"]);
  assert.deepEqual(groupsOf([api, web], { ...filter, root: "api" }, places[0]).map((group) => [group.label, group.entries.length]), [["", 2]]);
  assert.deepEqual(groupsOf([api], noKnowledgeFilter(), null).map((group) => group.label), [""]);
  assert.deepEqual(groupsOf([], filter, places[0]), []);
});

test("the request asks for the tab, the root, the author, the words and the switches, and for the largest page", () => {
  const filter = { ...noKnowledgeFilter(), project: "p1", root: "api", author: "jared" };
  assert.equal(queryString(queryOf(noKnowledgeFilter())), "?limit=500");
  assert.equal(queryString({ ...queryOf(filter), text: " postgres ", stale: true, retired: true }), "?project=p1&root=api&author=jared&query=postgres&retired=1&stale=1&limit=500");
  assert.equal(queryString(queryOf({ ...noKnowledgeFilter(), level: "global" })), "?level=global&limit=500");
  assert.equal(queryString(queryOf({ ...noKnowledgeFilter(), level: "project", project: "p1" })), "?project=p1&level=project&limit=500");
  assert.equal(withoutAuthor(filter), "#/knowledge?project=p1&root=api");
});

test("the stale list is oldest first and the other lists keep the engine's order", () => {
  const old = entry({ id: "old", updated: "2026-01-01T00:00:00Z", stale: true });
  const mid = entry({ id: "mid", updated: "2026-06-01T00:00:00Z", stale: true });
  const fresh = entry({ id: "fresh", updated: "2026-12-01T00:00:00Z" });
  const list = [fresh, old, mid];
  assert.deepEqual(inOrder(list, { ...queryOf(noKnowledgeFilter()), stale: true }).map((e) => e.id), ["old", "mid", "fresh"]);
  assert.deepEqual(inOrder(list, queryOf(noKnowledgeFilter())).map((e) => e.id), ["fresh", "old", "mid"]);
});

test("a row says its level in words, shows the when line, who kept it and when, and marks stale and retired ones", () => {
  const row = rowOf(entry({ stale: true }), names, projectName, true);
  assert.deepEqual([row.title, row.level, row.when, row.author, row.stale, row.retired, row.dimmed], ["API tests need Postgres on port 5433", "Root api", "Running the API tests", "Jared", "Not changed in 60 days", "", false]);
  assert.equal(rowOf(entry({ level: "global", project_id: "", root_id: "" }), names, projectName, false).level, "All projects");
  assert.equal(rowOf(entry({ level: "project", root_id: "" }), names, projectName, false).level, "Billing");
  assert.equal(rowOf(entry({ level: "project", root_id: "" }), names, projectName, true).level, "Whole project");
  assert.equal(levelWords(entry(), projectName, false), "Billing, root api");
  const gone = rowOf(entry({ status: "retired", stale: true, retired_by: "erlich", retired_reason: "Moved to the CI image" }), names, projectName, true);
  assert.deepEqual([gone.dimmed, gone.stale, gone.retired], [true, "", "Retired by Erlich: Moved to the CI image"]);
  assert.equal(retiredLine({ retired_by: "owner", retired_reason: "  " }, names), "Retired by You.");
  assert.equal(rowOf(entry({ author: "owner" }), names, projectName, true).author, "You");
});

test("the list says loading, failed, empty, none and results, and names what it did not show", () => {
  const listing = (over: Partial<KnowledgeListing> = {}): KnowledgeListing => ({ entries: [], matched: 0, counts: [], retired: 0, stale: 0, unreadable: 0, ...over });
  const query = queryOf(noKnowledgeFilter());
  assert.equal(listView({ listing: null, failed: false, query }).body, "loading");
  assert.equal(listView({ listing: null, failed: true, query }).body, "failed");
  assert.equal(listView({ listing: listing(), failed: false, query }).body, "empty");
  assert.equal(listView({ listing: listing({ retired: 2 }), failed: false, query }).body, "none");
  assert.equal(listView({ listing: listing({ counts }), failed: false, query: { ...query, stale: true } }).body, "none");
  assert.equal(listView({ listing: listing(), failed: false, query: { ...query, text: "nothing" } }).summary, "No entries match “nothing”.");
  const some = listing({ entries: [entry()], matched: 1, counts });
  assert.deepEqual(listView({ listing: some, failed: false, query }), { body: "results", summary: "1 entry", notices: [] });
  assert.equal(listView({ listing: some, failed: false, query: { ...query, text: "pg" } }).summary, "1 result for “pg”");
  assert.deepEqual(listView({ listing: { ...some, matched: 600, unreadable: 2 }, failed: false, query }).notices, ["2 entry files could not be read, so they are not listed.", "Showing 1 of 600. Search or open a narrower tab to find the rest."]);
});

test("the level select offers All projects, each project and each root of each project, and keeps an unknown current place", () => {
  assert.deepEqual(levelOptions(places, null).map((option) => option.label), ["All projects", "Billing: whole project", "Billing: root api", "Billing: root web", "Site: whole project", "Site: root site"]);
  const lost = levelOptions(places, { level: "project", project_id: "gone", root_id: "" });
  assert.equal(lost[lost.length - 1].label, "Unknown project: whole project");
  assert.deepEqual(presetOf({ ...noKnowledgeFilter(), project: "p1", root: "api" }), { level: "root", project_id: "p1", root_id: "api" });
  assert.deepEqual(presetOf({ ...noKnowledgeFilter(), project: "p1" }), { level: "project", project_id: "p1", root_id: "" });
  assert.deepEqual(presetOf(noKnowledgeFilter()), { level: "global", project_id: "", root_id: "" });
});

test("a new entry saves only when it is valid; an edit saves only when something changed or the base was taken over", () => {
  let state = newDraft(presetOf({ ...noKnowledgeFilter(), project: "p1" }));
  assert.equal(canSave(state), false);
  state = typed(typed(state, { title: "Use pg-test" }), { text: "Run it with docker." });
  assert.equal(canSave(state), true);
  assert.deepEqual(payloadOf(state), { level: "project", project_id: "p1", title: "Use pg-test", text: "Run it with docker." });
  state = typed(state, { when: "  Running tests  " });
  assert.equal(payloadOf(state).when, "Running tests");

  const open = openEdit(entry());
  assert.equal(isDirty(open), false);
  assert.equal(canSave(open), false);
  assert.equal(saveButton(open).enabled, false);
  const changed = typed(open, { text: "Use port 5433." });
  assert.equal(canSave(changed), true);
  assert.deepEqual(payloadOf(changed), { id: "knowledge/p1/api/pg", base_hash: "a".repeat(64), level: "root", project_id: "p1", root_id: "api", title: "API tests need Postgres on port 5433", when: "Running the API tests", text: "Use port 5433." });
  assert.equal(canSave(typed(open, { title: "x".repeat(81) })), false);
});

test("a stale base hash shows their entry beside Save; keeping my text takes their hash and turns Save into save over theirs; using theirs starts again from it", () => {
  const mine = typed(openEdit(entry()), { text: "Mine." });
  const theirs = entry({ text: "Theirs.", base_hash: "b".repeat(64) });
  const conflict = failed(mine, new ApiError(409, "conflict", "The owner changed this entry at 10:12 after you opened it. This is the current text; save again with your change on top of it.", undefined, undefined, theirs));
  assert.equal(conflict.phase, "conflict");
  assert.equal(conflict.problem?.text.startsWith("The owner changed this entry"), true);
  assert.equal(conflict.theirs, theirs);
  const kept = takeTheirBase(conflict);
  assert.equal(kept.phase, "editing");
  assert.equal(kept.base.hash, "b".repeat(64));
  assert.equal(kept.draft.text, "Mine.");
  assert.equal(saveButton(kept).label, "Save mine over theirs");
  assert.equal(payloadOf(kept).base_hash, "b".repeat(64));
  const used = useTheirs(conflict);
  assert.equal(used.draft.text, "Theirs.");
  assert.equal(isDirty(used), false);
});

test("a title that another entry holds is a problem on the title with a link to that entry, not a conflict", () => {
  const other = entry({ id: "knowledge/p1/api/other" });
  const state = failed(newDraft(presetOf(noKnowledgeFilter())), new ApiError(409, "conflict", "An entry with this title is already kept there.", undefined, undefined, other));
  assert.equal(state.phase, "editing");
  assert.deepEqual(state.problem, { field: "title", text: "An entry with this title is already kept there.", retry: false, existing: "knowledge/p1/api/other" });
  const refused = failed(openEdit(entry()), new ApiError(400, "invalid", "invalid: The title must be one line.", "title"));
  assert.deepEqual(refused.problem, { field: "title", text: "The title must be one line.", retry: false, existing: "" });
  assert.equal(failed(openEdit(entry()), new Error("offline")).problem?.retry, true);
});

test("the facts name the level, who kept it and who changed it last, the task and the run, and the state", () => {
  const facts = factsOf(entry({ updated_by: "erlich", stale: true }), { nameOf: names, projectName, taskTitle: (id) => (id === "t1" ? "Fix the seed" : null) });
  assert.deepEqual(
    facts.map((fact) => [fact.label, fact.text, fact.href ?? ""]),
    [["Level", "Billing, root api", ""], ["When", "Running the API tests", ""], ["Kept by", "Jared", ""], ["Last changed by", "Erlich", ""], ["Task", "Fix the seed", "#/tasks/t1"], ["Run", "run-1234", "#/runs/run-12345678"], ["Created", "", ""], ["Changed", "", ""], ["Status", "Not changed in 60 days", ""]],
  );
});

test("the actions follow the state and the capability", () => {
  assert.deepEqual(actionsOf(entry(), true), { edit: true, stillRight: false, retire: true, restore: false, remove: true });
  assert.deepEqual(actionsOf(entry({ stale: true }), true), { edit: true, stillRight: true, retire: true, restore: false, remove: true });
  assert.deepEqual(actionsOf(entry({ status: "retired", stale: true }), true), { edit: true, stillRight: false, retire: false, restore: true, remove: true });
  assert.deepEqual(actionsOf(entry(), false), { edit: false, stillRight: false, retire: false, restore: false, remove: false });
});

test("Still right sends the entry's own fields with its base hash and nothing else", () => {
  assert.deepEqual(stillRightPayload(entry({ when: "" })), { id: "knowledge/p1/api/pg", base_hash: "a".repeat(64), level: "root", project_id: "p1", root_id: "api", title: "API tests need Postgres on port 5433", text: "Use the `pg-test` container." });
});

test("Delete leaves a sentence with the title spelled safely, for Undo to hang on", () => {
  assert.equal(deletedText("API tests need Postgres on port 5433"), 'Deleted "API tests need Postgres on port 5433".');
  assert.equal(deletedText("a‮b"), 'Deleted "a<U+202E>b".');
  assert.deepEqual(deletedOf(entry()), { id: "knowledge/p1/api/pg", title: "API tests need Postgres on port 5433", restoring: false, problem: "" });
});

test("the project page tally lists the whole project and each root with its count", () => {
  assert.deepEqual(tallyFor(counts, places[0]), [{ label: "Whole project", count: 3 }, { label: "Root api", count: 4 }, { label: "Root web", count: 0 }]);
});
