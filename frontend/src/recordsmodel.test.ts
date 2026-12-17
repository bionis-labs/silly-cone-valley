import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { onceKey } from "./idempotency.ts";

import type { RecordDetail, RecordDiff, RecordEntry, RecordHeader, RecordsListing, RecordsQuery } from "./api.ts";
import {
  authorLabel, authorOptions, bodySegments, emptyQuery, headerStrip, historyView, isFiltered, listView, nextQuery, recordBody, recordFailedText, refreshDelaysAfter,
  recordsQueryString, recordStatusLabel, recordTypeLabel, revisionSubject, showsStandupNow, snippetParts, standupButton, standupDoneText, standupFollowUp, standupWriter, type StandupResult, titleOf, typeTabs, unreadableText, vaultNotices, vaultProblemKeys, vaultProblemPatternList, vaultProblemText, LIST_LIMIT, type Resolvers, type Segment,
} from "./recordsmodel.ts";

const entry = (over: Partial<RecordEntry> = {}): RecordEntry => ({
  id: "personas/dinesh/notes/20261127-093000-cache-keys", type: "note", title: "Cache keys", author: "dinesh", item: "", project: "", status: "accepted",
  created: "2026-11-27T09:30:00Z", updated: "2026-11-27T09:30:00Z", readable: true, problem: "", snippet: "", snippet_start: 0, snippet_end: 0, ...over,
});
const listing = (over: Partial<RecordsListing> = {}): RecordsListing => ({
  indexing: false, vault: "/data/vault", state: { problem: "", waiting: 0 }, counts: { note: 1, decision: 0, standup: 0, research: 0, knowledge: 0 }, not_records: 0, partial: false, records: [entry()], ...over,
});
const header = (over: Partial<RecordHeader> = {}): RecordHeader => ({
  id: "decisions/2026-11-27-rate-limit", type: "decision", title: "Plan approved: rate limit", author: "erlich", decided_by: "owner", item: "g1", run: "", project: "p1",
  status: "accepted", created: "2026-11-27T12:04:31Z", updated: "2026-11-27T12:04:31Z", readable: true, problem: "", untrusted: false, ...over,
});
const detail = (over: Partial<RecordDetail> = {}): RecordDetail => ({ record: header(), body: "", base_hash: "a".repeat(64), editable: true, links: [], backlinks: [], history: [], history_problem: "", sources: [], ...over });
const query = (over: Partial<RecordsQuery> = {}): RecordsQuery => ({ ...emptyQuery(), ...over });
const link = (target: string, id: string, title = ""): { target: string; id: string; title: string } => ({ target, id, title });

const genericText = () => vaultProblemText("something no one has heard of");

const text = (value: string): Segment => ({ kind: "text", text: value });

test("a body with no links is one piece of text, and an empty body has no pieces", () => {
  assert.deepEqual(bodySegments("Keys carry the tenant.\n\nSecond paragraph.", []), [text("Keys carry the tenant.\n\nSecond paragraph.")]);
  assert.deepEqual(bodySegments("", []), []);
});

test("a link that the catalogue resolves becomes a link to its record, labelled with the record's title when the text gives no label", () => {
  const segments = bodySegments("See [[decisions/2026-11-27-rate-limit]] for why.", [link("decisions/2026-11-27-rate-limit", "decisions/2026-11-27-rate-limit", "Plan approved: rate limit")]);

  assert.deepEqual(segments, [
    text("See "),
    { kind: "link", id: "decisions/2026-11-27-rate-limit", target: "decisions/2026-11-27-rate-limit", text: "Plan approved: rate limit" },
    text(" for why."),
  ]);
});

test("a link written with a label shows that label and still points at the target", () => {
  const segments = bodySegments("Read [[standups/2026-11-27|today's standup]].", [link("standups/2026-11-27", "standups/2026-11-27", "Standup")]);

  assert.deepEqual(segments[1], { kind: "link", id: "standups/2026-11-27", target: "standups/2026-11-27", text: "today's standup" });
  assert.equal(segments.length, 3);
});

test("a link with a heading keeps the target as written to find the record the server resolved, and an empty label falls back", () => {
  const links = [link("standups/2026-11-27#shipped", "standups/2026-11-27", "Standup")];

  assert.deepEqual(bodySegments("[[standups/2026-11-27#shipped|]]", links), [{ kind: "link", id: "standups/2026-11-27", target: "standups/2026-11-27#shipped", text: "Standup" }]);
});

test("a link no record answers to is left as the text that was written, brackets and all, and is never a link", () => {
  const segments = bodySegments("Maybe [[no-such-note]] or [[nope|a label]].", []);

  assert.deepEqual(segments, [text("Maybe "), { kind: "unresolved", text: "[[no-such-note]]" }, text(" or "), { kind: "unresolved", text: "[[nope|a label]]" }, text(".")]);
  assert.equal(segments.some((segment) => segment.kind === "link"), false);
});

test("a link the server did not resolve stays text even when another record shares the target spelling", () => {
  const segments = bodySegments("[[a]] and [[b]]", [link("a", "personas/x/notes/a", "A"), link("b", "")]);

  assert.deepEqual(segments.map((s) => s.kind), ["link", "text", "unresolved"]);
});

test("a body that holds markup stays literal text in every piece, including inside an unresolved link", () => {
  const body = `<script>alert(1)</script> <img src=x onerror=alert(2)> [[<b>x</b>]] [[a|<i onclick=y>go</i>]]`;
  const segments = bodySegments(body, [link("a", "decisions/a", "A")]);

  assert.equal(segments.map((s) => (s.kind === "link" ? s.text : s.text)).join("|"), `<script>alert(1)</script> <img src=x onerror=alert(2)> |[[<b>x</b>]]| |<i onclick=y>go</i>`);
  assert.deepEqual(segments[0], text("<script>alert(1)</script> <img src=x onerror=alert(2)> "));
  assert.equal(segments[1].kind, "unresolved");
  assert.equal(segments[3].kind === "link" && segments[3].text, "<i onclick=y>go</i>");
});

test("a link that is broken the way the server reads it is text: no close, an empty target, a line break or an open bracket inside", () => {
  assert.deepEqual(bodySegments("a [[open and never closed", []), [text("a [[open and never closed")]);
  assert.deepEqual(bodySegments("[[]] [[ ]]", []), [text("[[]] [[ ]]")]);
  assert.deepEqual(bodySegments("[[two\nlines]]", []), [text("[[two\nlines]]")]);
  assert.deepEqual(bodySegments("[[a [[b]]", [link("b", "decisions/b", "B")]), [text("[[a "), { kind: "link", id: "decisions/b", target: "b", text: "B" }]);
});

test("a body full of broken openers is read in linear time", () => {
  const body = `${"[[ ".repeat(400000)}[[last]]`;
  const started = performance.now();

  const segments = bodySegments(body, [link("last", "decisions/last", "Last")]);

  assert.equal(segments.at(-1)?.kind, "link");
  assert.ok(performance.now() - started < 1000, "a scan that starts over at every opener takes seconds here");
});

const timed = (body: string, links: { target: string; id: string; title: string }[] = []) => {
  const started = performance.now();
  const segments = bodySegments(body, links);
  return { segments, ms: performance.now() - started };
};

test("openers followed by trailing spaces before the closing brackets are read in linear time, with or without a label", () => {
  const k = 80000;

  assert.ok(timed(`${"[[a".repeat(k)}${" ".repeat(k)}]]`).ms < 300);
  assert.ok(timed(`${"[[a".repeat(k)}${" ".repeat(k)}|x]]`).ms < 300);
  assert.ok(timed(`${"[[ ]".repeat(100000)}]]`).ms < 300);
  assert.ok(timed(`${"[[|".repeat(100000)}]]`).ms < 300);
});

test("a link with spaces around its target still resolves and a target of only line breaks still does not", () => {
  const found = timed("[[  a  ]] [[\n\n]] [[ b\n ]]", [link("a", "decisions/a", "A"), link("b", "decisions/b", "B")]).segments;

  assert.deepEqual(found.filter((segment) => segment.kind === "link").map((segment) => segment.kind === "link" && segment.id), ["decisions/a", "decisions/b"]);
  assert.equal(found.some((segment) => segment.kind === "unresolved"), false);
  assert.ok(found.some((segment) => segment.kind === "text" && segment.text.includes("[[\n\n]]")));
});

test("a label is trimmed", () => {
  assert.deepEqual(bodySegments("[[a|   so   ]]", [link("a", "decisions/a", "A")]), [{ kind: "link", id: "decisions/a", target: "a", text: "so" }]);
});

test("links beside emoji and other astral characters are cut at the brackets, not inside a character", () => {
  const segments = bodySegments("😀 [[a]] 🧡[[b|😀]]", [link("a", "decisions/a", "A"), link("b", "decisions/b", "B")]);

  assert.deepEqual(segments, [text("😀 "), { kind: "link", id: "decisions/a", target: "a", text: "A" }, text(" 🧡"), { kind: "link", id: "decisions/b", target: "b", text: "😀" }]);
});

test("snippet marks are cut by rune offsets, so a match after astral characters lands on the right letters", () => {
  const snippet = "😀😀 the rate limit is 100 😀";
  const start = Array.from("😀😀 the ").length;
  const end = start + Array.from("rate limit").length;

  assert.deepEqual(snippetParts({ snippet, snippet_start: start, snippet_end: end }), { before: "😀😀 the ", match: "rate limit", after: " is 100 😀" });
  const naive = snippet.slice(start, end);
  assert.notEqual(naive, "rate limit", "UTF-16 offsets would have cut at the wrong place");
});

test("a match made of astral characters is marked whole", () => {
  assert.deepEqual(snippetParts({ snippet: "a 😀🧡 b", snippet_start: 2, snippet_end: 4 }), { before: "a ", match: "😀🧡", after: " b" });
});

test("snippet offsets that cannot be right mark nothing and keep all the text", () => {
  const whole = (snippet: string, snippet_start: number, snippet_end: number) => snippetParts({ snippet, snippet_start, snippet_end });

  assert.deepEqual(whole("abc", 0, 0), { before: "abc", match: "", after: "" });
  assert.deepEqual(whole("abc", 2, 1), { before: "abc", match: "", after: "" });
  assert.deepEqual(whole("abc", -1, 2), { before: "abc", match: "", after: "" });
  assert.deepEqual(whole("abc", 1, 9), { before: "abc", match: "", after: "" });
  assert.deepEqual(whole("abc", 0.5, 2), { before: "abc", match: "", after: "" });
  assert.deepEqual(whole("", 0, 0), { before: "", match: "", after: "" });
  assert.deepEqual(whole("abc", 0, 3), { before: "", match: "abc", after: "" });
});

const resolve: Resolvers = {
  nameOf: (id) => ({ erlich: "Erlich", dinesh: "Dinesh" })[id] ?? id,
  projectName: (id) => (id === "p1" ? "Pied Piper" : null),
  goal: (id) => (id === "g1" ? "Add a rate limit to the public API" : null),
  task: (id) => (id === "t1" ? "Write the limiter" : null),
  room: (id) => (id === "r1" ? "Who owns the limiter" : null),
};

test("the header strip of a decision names who wrote it and who decided, links the goal and shows the dates, and leaves the type to the chip", () => {
  const strip = headerStrip(header(), resolve);

  assert.deepEqual(strip.map((i) => i.label), ["Status", "Written by", "Decided by", "Goal", "Project", "Created"]);
  assert.deepEqual(strip[0], { label: "Status", text: "Accepted", tone: "ok" });
  assert.deepEqual(strip[1], { label: "Written by", text: "Erlich" });
  assert.deepEqual(strip[2], { label: "Decided by", text: "You" });
  assert.deepEqual(strip[3], { label: "Goal", text: "Add a rate limit to the public API", href: "#/goals/g1" });
  assert.deepEqual(strip[4], { label: "Project", text: "Pied Piper" });
  assert.deepEqual(strip[5], { label: "Created", text: "", time: "2026-11-27T12:04:31Z" });
});

test("the header strip links a note's run, shows a task item, leaves out what is empty and shows Updated only when it differs", () => {
  const note = header({ type: "note", author: "dinesh", decided_by: "", item: "t1", run: "7d0b1a52-6c1f-4f5e-9d0e-3b1c2a4f8e61", project: "", updated: "2026-11-27T13:00:00Z" });
  const strip = headerStrip(note, resolve);

  assert.deepEqual(strip.map((i) => i.label), ["Status", "Written by", "Task", "Run", "Created", "Updated"]);
  assert.deepEqual(strip[2], { label: "Task", text: "Write the limiter", href: "#/tasks/t1" });
  assert.deepEqual(strip[3], { label: "Run", text: "7d0b1a52", href: "#/runs/7d0b1a52-6c1f-4f5e-9d0e-3b1c2a4f8e61", mono: true });
});

test("an item or a project the app does not know is shown as plain text or left out, never as a link", () => {
  const strip = headerStrip(header({ item: "gone", project: "gone" }), resolve);

  assert.deepEqual(strip.find((i) => i.label === "Item"), { label: "Item", text: "gone" });
  assert.equal(strip.some((i) => i.href !== undefined), false);
  assert.equal(strip.some((i) => i.label === "Project"), false);
});

test("the header strip of a war room's decision links the room by its topic, and a goal or a task of the same id still wins", () => {
  const strip = headerStrip(header({ item: "r1" }), resolve);

  assert.deepEqual(strip.find((i) => i.label === "War room"), { label: "War room", text: "Who owns the limiter", href: "#/rooms/r1" });
  assert.equal(strip.some((i) => i.label === "Item"), false);
  assert.equal(headerStrip(header({ item: "g1" }), { ...resolve, room: () => "A room" }).some((i) => i.label === "War room"), false);
  assert.equal(headerStrip(header({ item: "t1" }), { ...resolve, room: () => "A room" }).some((i) => i.label === "War room"), false);
});

test("the header strip of an unreadable record with nothing in its header is empty", () => {
  const strip = headerStrip(header({ type: "note", title: "", author: "", decided_by: "", item: "", run: "", project: "", status: "", created: "", updated: "", readable: false }), resolve);

  assert.deepEqual(strip, []);
});

test("authors read as people: you, the engine, or the persona's current name", () => {
  const nameOf = resolve.nameOf;

  assert.equal(authorLabel("owner", nameOf), "You");
  assert.equal(authorLabel("engine", nameOf), "The engine");
  assert.equal(authorLabel("dinesh", nameOf), "Dinesh");
});

test("a revision's subject drops the author it starts with, since the history line already names them", () => {
  assert.equal(revisionSubject({ author: "dinesh", subject: "dinesh: kept knowledge API tests need Postgres" }), "kept knowledge API tests need Postgres");
  assert.equal(revisionSubject({ author: "owner", subject: "owner: edited Limits" }), "edited Limits");
  assert.equal(revisionSubject({ author: "dinesh", subject: "note: Cache keys" }), "note: Cache keys");
  assert.equal(revisionSubject({ author: "", subject: ": odd" }), ": odd");
});

test("a research record is labelled Research and a type the client does not know is shown as it came", () => {
  assert.equal(recordTypeLabel("research"), "Research");
  assert.equal(recordTypeLabel("memo"), "memo");
});

test("the type tabs carry the counts, add them up for All and press only the chosen one", () => {
  const tabs = typeTabs({ note: 12, decision: 3, standup: 1, research: 2, knowledge: 0 }, "decision");

  assert.deepEqual(tabs.map((t) => [t.label, t.count, t.pressed]), [["All", 18, false], ["Notes", 12, false], ["Decisions", 3, true], ["Standups", 1, false], ["Research", 2, false]]);
  assert.equal(typeTabs(null, "")[0].pressed, true);
  assert.deepEqual(typeTabs(null, "").map((t) => t.count), [0, 0, 0, 0, 0]);
  assert.equal(typeTabs({ note: 0, decision: 0, standup: 0, research: 1, knowledge: 0 }, "research")[4].pressed, true);
});

test("the author choices are everyone in the roster, then you and the engine", () => {
  assert.deepEqual(authorOptions([{ id: "erlich", name: "Erlich" }]), [
    { value: "", label: "Anyone" }, { value: "erlich", label: "Erlich" }, { value: "owner", label: "You" }, { value: "engine", label: "The engine" },
  ]);
});

test("the query string carries only the filters that are set and trims the search", () => {
  assert.equal(recordsQueryString(emptyQuery()), "");
  assert.equal(recordsQueryString(query({ type: "note", author: "dinesh", q: "  rate limit " })), "?type=note&author=dinesh&q=rate+limit");
  assert.equal(recordsQueryString(query({ item: "g1", status: "draft", q: "a&b=c" })), "?item=g1&status=draft&q=a%26b%3Dc");
  assert.equal(recordsQueryString(query({ q: "   " })), "");
});

test("a page that has not heard back yet is loading, and one whose first read failed says so", () => {
  assert.equal(listView({ listing: null, failed: false, query: query() }).body, "loading");
  assert.equal(listView({ listing: null, failed: true, query: query() }).body, "failed");
});

test("a vault that is still indexing says so and lists nothing", () => {
  const view = listView({ listing: listing({ indexing: true, records: [] }), failed: false, query: query() });

  assert.deepEqual([view.body, view.summary], ["indexing", "Indexing records"]);
});

test("a vault with no records and no filter is empty, and the same vault under a filter or a search has no results", () => {
  const none = listing({ records: [], counts: { note: 0, decision: 0, standup: 0, research: 0, knowledge: 0 } });

  assert.deepEqual(listView({ listing: none, failed: false, query: query() }), { body: "empty", summary: "No records yet", notices: [] });
  assert.deepEqual(listView({ listing: none, failed: false, query: query({ type: "decision" }) }).body, "none");
  assert.equal(listView({ listing: none, failed: false, query: query({ q: "rate" }) }).summary, "No records match “rate”.");
  assert.equal(listView({ listing: none, failed: false, query: query({ author: "owner" }) }).summary, "No records match these filters.");
});

test("results are counted as records, or as results for the search", () => {
  const two = listing({ records: [entry(), entry({ id: "personas/dinesh/notes/b" })] });

  assert.equal(listView({ listing: two, failed: false, query: query() }).summary, "2 records");
  assert.equal(listView({ listing: listing(), failed: false, query: query() }).summary, "1 record");
  assert.equal(listView({ listing: two, failed: false, query: query({ q: " rate " }) }).summary, "2 results for “rate”");
  assert.equal(listView({ listing: listing(), failed: false, query: query({ q: "rate" }) }).summary, "1 result for “rate”");
});

test("a search that stopped early says there may be more, and a plain list at its limit says it shows the newest", () => {
  const partial = listView({ listing: listing({ partial: true }), failed: false, query: query({ q: "x" }) });
  const full = listView({ listing: listing({ records: Array.from({ length: LIST_LIMIT }, (_, i) => entry({ id: `personas/a/notes/${i}` })) }), failed: false, query: query() });
  const fullSearch = listView({ listing: listing({ records: Array.from({ length: LIST_LIMIT }, (_, i) => entry({ id: `personas/a/notes/${i}` })) }), failed: false, query: query({ q: "x" }) });

  assert.match(partial.notices[0].text, /may be more/);
  assert.equal(partial.notices[0].tone, "warn");
  assert.match(full.notices[0].text, /newest 100/);
  assert.equal(fullSearch.notices.length, 0);
});

test("a vault problem and writes waiting for git are notices, in plain words and not git's text", () => {
  const notices = vaultNotices(listing({ state: { problem: "git is busy", waiting: 2 } }));

  assert.deepEqual(notices.map((n) => n.tone), ["warn", "info"]);
  assert.match(notices[0].text, /Git is busy in the vault/);
  assert.equal(notices[1].text, "2 records are saved and not committed to git yet.");
  assert.equal(vaultNotices(listing({ state: { problem: "", waiting: 1 } }))[0].text, "1 record is saved and not committed to git yet.");
  assert.equal(vaultNotices(listing()).length, 0);
  assert.equal(vaultNotices(listing({ state: { problem: "something new", waiting: 0 } }))[0].text, genericText());
});

test("a vault problem shows even while indexing, and files that are not records are counted without being listed", () => {
  const view = listView({ listing: listing({ indexing: true, records: [], state: { problem: "git failed", waiting: 0 }, not_records: 2 }), failed: false, query: query() });

  assert.equal(view.body, "indexing");
  assert.equal(view.notices.length, 2);
  assert.match(view.notices[1].text, /2 Markdown files in the vault are not records/);
  assert.match(listView({ listing: listing({ not_records: 1 }), failed: false, query: query() }).notices[0].text, /1 Markdown file in the vault is not a record/);
});

test("a search that stopped early with no hit still says there may be more", () => {
  const view = listView({ listing: listing({ records: [], partial: true }), failed: false, query: query({ q: "slow" }) });

  assert.equal(view.body, "none");
  assert.match(view.notices.map((n) => n.text).join(" "), /may be more/);
});

test("each filter, on its own, makes an empty list a list with no results, and a blank search does not", () => {
  const none = listing({ records: [] });

  for (const filter of [{ type: "note" as const }, { author: "owner" }, { item: "g1" }, { status: "draft" }, { q: "x" }]) {
    assert.equal(isFiltered(query(filter)), true, JSON.stringify(filter));
    assert.equal(listView({ listing: none, failed: false, query: query(filter) }).body, "none", JSON.stringify(filter));
  }
  assert.equal(isFiltered(query({ q: "   " })), false);
  assert.equal(isFiltered(emptyQuery()), false);
});

test("what was typed in the search box travels with every change of a filter, and a change of the search wins over it", () => {
  const current = query({ type: "note", q: "old" });

  assert.deepEqual(nextQuery(current, "target", { type: "decision" }), query({ type: "decision", q: "target" }));
  assert.deepEqual(nextQuery(current, "target", {}), query({ type: "note", q: "target" }));
  assert.deepEqual(nextQuery(current, "typed", emptyQuery()), emptyQuery());
  assert.equal(nextQuery(current, "", { author: "owner" }).q, "");
});

test("the status of a record reads as a word", () => {
  assert.deepEqual(["accepted", "draft", "superseded", "other"].map(recordStatusLabel), ["Accepted", "Draft", "Superseded", "other"]);
});

test("files that are not records are counted in the singular and the plural", () => {
  const one = listView({ listing: listing({ not_records: 1 }), failed: false, query: query() }).notices[0].text;
  const many = listView({ listing: listing({ not_records: 3 }), failed: false, query: query() }).notices[0].text;

  assert.equal(one, "1 Markdown file in the vault is not a record (the path is not a valid record name), so it is not listed.");
  assert.equal(many, "3 Markdown files in the vault are not records (the path is not a valid record name), so they are not listed.");
});

function reasonsOfTheEngine(kind: "vault" | "vault-pattern" | "history"): string[] {
  return readFileSync(new URL("../../drivers/vaultfs/testdata/problem_reasons.txt", import.meta.url), "utf8")
    .split("\n")
    .filter((line) => line.startsWith(`${kind} `))
    .map((line) => line.slice(kind.length + 1));
}

test("every reason the engine can give for a vault problem has a sentence of its own, and the client has no sentence for a reason the engine does not give", () => {
  const reasons = reasonsOfTheEngine("vault");

  assert.ok(reasons.length >= 11);
  for (const reason of reasons) {
    assert.notEqual(vaultProblemText(reason), reason, `no sentence for "${reason}"`);
    assert.match(vaultNotices(listing({ state: { problem: reason, waiting: 0 } }))[0].text, /\.$/);
    assert.notEqual(vaultProblemText(reason), genericText());
  }
  assert.deepEqual(vaultProblemKeys().filter((key) => !reasons.includes(key)), []);
});

test("the folder problems of the engine are pinned as patterns the client has too, in both directions", () => {
  const patterns = reasonsOfTheEngine("vault-pattern");

  assert.equal(patterns.length, 4);
  assert.deepEqual([...patterns].sort(), vaultProblemPatternList().sort());
});

test("a message about one blocked folder, a capitalised one, a folder that could not be made and several blocked folders each read as a sentence", () => {
  const messages = [
    "the folder decisions is a link or a file, so no record can be kept there. Replace it with a folder",
    "the folder decisions is named Decisions, so its records are not listed. Rename it to decisions",
    "the folder standups could not be made",
    "the folder research is a link or a file, so no record can be kept there. Replace it with a folder",
    "the folder research is named Research, so its records are not listed. Rename it to research",
    "the folders personas and decisions cannot hold records. Replace them with plain folders named in lower case",
    "the folders personas, decisions and standups cannot hold records. Replace them with plain folders named in lower case",
    "the folders personas, decisions, standups and research cannot hold records. Replace them with plain folders named in lower case",
  ];

  for (const message of messages) {
    const text = vaultProblemText(message);

    assert.equal(text, `${message.charAt(0).toUpperCase()}${message.slice(1)}.`);
    assert.notEqual(text, genericText());
  }
  assert.equal(vaultNotices(listing({ state: { problem: messages[4], waiting: 0 } }))[0].text, vaultProblemText(messages[4]));
});

test("a problem the client has no words for is shown as a generic sentence, never blank and never the raw text", () => {
  for (const raw of ["fatal: not a git repository: /Users/u/vault/.git", "", "the folder  is odd", "the folders  cannot hold records. Replace them with plain folders named in lower case", "the folder  could not be made"]) {
    const text = vaultProblemText(raw);

    assert.notEqual(text, "");
    assert.equal(text, genericText());
    assert.equal(text.includes("fatal"), false);
  }
  assert.equal(vaultNotices(listing({ state: { problem: "fatal: boom", waiting: 0 } }))[0].text, genericText());
});

test("the history reasons of the engine are the ones the history view knows", () => {
  const [busy, unreadable] = reasonsOfTheEngine("history");

  assert.equal(historyView(detail({ history_problem: busy })).kind, "problem");
  assert.match((historyView(detail({ history_problem: busy })) as { text: string }).text, /busy/);
  assert.equal((historyView(detail({ history_problem: unreadable })) as { text: string }).text, "The history could not be read.");
});

test("a failed list and a failed record say how often they try again", () => {
  assert.equal(listView({ listing: null, failed: true, query: query() }).summary, "Unable to load records. Retrying every 15 seconds.");
  assert.equal(recordFailedText, "Unable to load this record. Retrying every 15 seconds.");
});

test("a record with no title is shown by its id", () => {
  assert.equal(titleOf(entry({ title: "" })), "personas/dinesh/notes/20261127-093000-cache-keys");
  assert.equal(titleOf(entry()), "Cache keys");
});

test("every outcome of opening a record has its own page: loading, failed, not found, unreadable and the record itself", () => {
  assert.equal(recordBody(null, "loading"), "loading");
  assert.equal(recordBody(null, "failed"), "failed");
  assert.equal(recordBody(null, "notfound"), "notfound");
  assert.equal(recordBody(detail(), "ok"), "record");
  assert.equal(recordBody(detail({ record: header({ readable: false }) }), "ok"), "unreadable");
  assert.equal(recordBody(detail(), "notfound"), "notfound", "a record that went away is gone even if an older copy is held");
  assert.equal(recordBody(detail(), "failed"), "record", "a failed refresh keeps the last copy");
  assert.match(unreadableText, /frontmatter can't be read/);
});

test("the history says git is busy, says it could not be read, says it is empty, or is the list", () => {
  const revision = { commit: "abc", at: "2026-11-27T09:30:00Z", author: "dinesh", subject: "note: Cache keys" };

  assert.match((historyView(detail({ history_problem: "git is busy" })) as { text: string }).text, /git is busy/);
  assert.deepEqual(historyView(detail({ history_problem: "the history could not be read" })), { kind: "problem", text: "The history could not be read." });
  assert.equal(historyView(detail()).kind, "empty");
  assert.equal(historyView(detail({ history: [revision] })).kind, "list");
});

test("a finished turn refreshes the page soon, an approved plan refreshes it again after the decision has had time to be written, and other events do not", () => {
  assert.deepEqual(refreshDelaysAfter({ type: "run.turn.completed" }), [250]);
  assert.deepEqual(refreshDelaysAfter({ type: "goal.approved" }), [250, 2000]);
  assert.deepEqual(refreshDelaysAfter({ type: "run.message" }), []);
  assert.deepEqual(refreshDelaysAfter({ type: "task.ready" }), []);
});

function shapeOf(value: unknown, path = ""): string[] {
  if (Array.isArray(value)) return value.length === 0 ? [`${path}[] empty`] : [...new Set(value.flatMap((item) => shapeOf(item, `${path}[]`)))];
  if (typeof value === "object" && value !== null) return Object.entries(value).flatMap(([key, item]) => shapeOf(item, `${path}.${key}`));
  return [`${path} ${typeof value === "boolean" ? "bool" : typeof value}`];
}

function goldenShape(group: "record" | "records" | "revision diff"): string[] {
  const lines = readFileSync(new URL("../../drivers/httpapi/testdata/snapshot_shapes.txt", import.meta.url), "utf8").split("\n");
  const found = new Set<string>();
  for (const line of lines) {
    const parts = /^(.+?) (\.\S+) (\S+)$/.exec(line);
    if (!parts || parts[3] === "empty") continue;
    const name = parts[1];
    if (name === group || name.startsWith(`${group} `)) found.add(`${parts[2]} ${parts[3]}`);
  }
  return [...found].sort();
}

test("the client's record types are the shapes the engine pins in its golden file", () => {
  const fullListing = listing({ records: [entry()] });
  const fullDetail = detail({
    links: [link("a", "decisions/a", "A")],
    backlinks: [{ id: "standups/2026-11-27", type: "standup", title: "Standup" }],
    history: [{ commit: "abc", at: "2026-11-27T09:30:00Z", author: "dinesh", subject: "note: Cache keys" }],
    sources: [{ id: "s1", url: "https://example.org/a", title: "A", opened: true, record: "" }],
  });

  assert.deepEqual([...new Set(shapeOf(fullListing).filter((line) => !line.endsWith(" empty")))].sort(), goldenShape("records"));
  assert.deepEqual([...new Set(shapeOf(fullDetail))].sort(), goldenShape("record"));
});

test("the client's record diff type is the shape the engine pins in its golden file", () => {
  const full: RecordDiff = { commit: "abc", text: "diff --git a/x b/x\n", truncated: false };

  assert.deepEqual([...new Set(shapeOf(full))].sort(), goldenShape("revision diff"));
});

test("Standup now shows on the Standups list only, so no other tab asks for a standup", () => {
  assert.equal(showsStandupNow(query({ type: "standup" })), true);
  for (const type of ["", "note", "decision"] as const) assert.equal(showsStandupNow(query({ type })), false, type);
  assert.equal(showsStandupNow(query({ type: "standup", q: "rate limit", author: "engine" })), true);
});

test("the Standup now button names its verb, goes busy while the standup is written and stays reachable for focus", () => {
  assert.deepEqual(standupButton("idle", true), { label: "Standup now", busy: false, unavailable: false });
  assert.deepEqual(standupButton("writing", true), { label: "Writing the standup…", busy: true, unavailable: false });
});

test("the Standup now button is unavailable when the engine does not offer the command, whatever the phase", () => {
  assert.equal(standupButton("idle", false).unavailable, true);
  assert.equal(standupButton("writing", false).unavailable, true);
});

test("a second click while the standup is being written issues no second command and the button stays busy until the answer", async () => {
  const keys: string[] = [];
  let finish: (value: { record_id: string }) => void = () => {};
  const writer = standupWriter((key) => {
    keys.push(key);
    return new Promise((resolve) => (finish = resolve));
  });
  assert.equal(writer.phase, "idle");

  const first = writer.click();
  assert.equal(writer.phase, "writing");
  assert.deepEqual(standupButton(writer.phase, true), { label: "Writing the standup…", busy: true, unavailable: false });
  const impatient = (click: Promise<StandupResult>) => Promise.race([click, new Promise<StandupResult>((resolve) => setTimeout(() => resolve({ kind: "failed", error: "waited" }), 200))]);
  const second = await impatient(writer.click());
  const third = await impatient(writer.click());
  finish({ record_id: "standups/2026-11-27" });

  assert.deepEqual(second, { kind: "busy" });
  assert.deepEqual(third, { kind: "busy" });
  assert.deepEqual(await first, { kind: "written", id: "standups/2026-11-27" });
  assert.equal(keys.length, 1);
  assert.equal(writer.phase, "idle");
});

test("a failed standup keeps its idempotency key for the retry and a written one starts the next click with a new key", async () => {
  const keys: string[] = [];
  const answers: Array<() => Promise<{ record_id: string }>> = [
    () => Promise.reject(new Error("the line dropped")),
    () => Promise.resolve({ record_id: "standups/2026-11-27" }),
    () => Promise.resolve({ record_id: "standups/2026-11-27-2" }),
  ];
  let n = 0;
  const writer = standupWriter((key) => {
    keys.push(key);
    return answers[n++]();
  }, onceKey(() => `key-${keys.length}`));

  const failed = await writer.click();
  const retried = await writer.click();
  const next = await writer.click();

  assert.equal(failed.kind, "failed");
  assert.equal(writer.phase, "idle");
  assert.deepEqual(retried, { kind: "written", id: "standups/2026-11-27" });
  assert.deepEqual(next, { kind: "written", id: "standups/2026-11-27-2" });
  assert.equal(keys[0], keys[1], "the retry of a failed click carries the same key, so a lost answer replays instead of writing twice");
  assert.notEqual(keys[1], keys[2], "a new click after a written standup is a new standup");
});

test("the success sentence is the one a screen reader hears before the new standup opens", () => {
  assert.equal(standupDoneText, "Standup written.");
});

test("a standup that was written opens only while the page is still there, a failure shows only while it is, and a busy click does nothing", () => {
  const written: StandupResult = { kind: "written", id: "standups/2026-11-27" };
  const failed: StandupResult = { kind: "failed", error: "nope" };

  assert.deepEqual(standupFollowUp(written, false), { kind: "navigate", id: "standups/2026-11-27" });
  assert.deepEqual(standupFollowUp(written, true), { kind: "none" });
  assert.deepEqual(standupFollowUp(failed, false), { kind: "show-failure", error: "nope" });
  assert.deepEqual(standupFollowUp(failed, true), { kind: "none" });
  assert.deepEqual(standupFollowUp({ kind: "busy" }, false), { kind: "none" });
});
