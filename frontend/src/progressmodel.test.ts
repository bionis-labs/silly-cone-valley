import assert from "node:assert/strict";
import { test } from "node:test";

import { countText, currentList, doingNow, parseProgress, progressDue, progressOfTask, PROGRESS_MS, summaryParts, summaryText, type Progress } from "./progressmodel.ts";

const t0 = Date.parse("2026-12-08T12:00:00Z");
const iso = (ms: number) => new Date(ms).toISOString();

const list = (runId: string, at: number, items: [string, Progress["items"][number]["state"]][]): Progress => ({ runId, at: iso(at), items: items.map(([text, state]) => ({ text, state })) });

const facts = (lists: Progress[], conversations: [string, Progress][] = [], tasks: [string, Progress][] = []) => ({ lists: [...conversations.map(([, kept]) => kept), ...lists, ...tasks.map(([, kept]) => kept)], conversations: new Map(conversations), tasks: new Map(tasks) });

test("the wire's list is read whole or not at all", () => {
  const wire = { run_id: "r1", at: "2026-12-08T12:00:00.123456789Z", items: [{ text: "Read the store", state: "done" }, { text: "Write the cache tests", state: "doing" }] };
  assert.deepEqual(parseProgress(wire), { runId: "r1", at: wire.at, items: [{ text: "Read the store", state: "done" }, { text: "Write the cache tests", state: "doing" }] });
  assert.equal(parseProgress(null), null);
  assert.equal(parseProgress(undefined), null, "an engine without the field reads as no list");
  assert.equal(parseProgress({ ...wire, items: [] }), null, "an empty list is no list");
  assert.equal(parseProgress({ ...wire, items: [...wire.items, { text: "Ship", state: "maybe" }] }), null, "a state this page does not know drops the list instead of guessing");
  assert.equal(parseProgress({ ...wire, at: "yesterday" }), null);
  assert.equal(parseProgress({ ...wire, run_id: 7 }), null);
  assert.equal(parseProgress({ ...wire, items: [{ text: 1, state: "done" }] }), null);
});

test("the count names done out of all, and blocked items only when there are some", () => {
  assert.equal(countText(list("r", t0, [["a", "done"], ["b", "doing"], ["c", "pending"]])), "1 of 3 done");
  assert.equal(countText(list("r", t0, [["a", "done"], ["b", "blocked"], ["c", "blocked"]])), "1 of 3 done, 2 blocked");
});

test("the summary says the first item being done in the persona's own words, as model text", () => {
  const kept = list("r", t0, [["Read the store", "done"], ["Write the cache tests", "doing"], ["Wire it", "doing"], ["Ship", "blocked"]]);
  assert.deepEqual(summaryParts(kept), [{ kind: "app", text: "Progress: 1 of 4 done, 1 blocked, doing: " }, { kind: "model", text: "Write the cache tests" }]);
  assert.equal(summaryText(list("r", t0, [["a", "done"], ["b", "pending"]])), "Progress: 1 of 2 done");
  assert.equal(summaryText(list("r", t0, [["Fix \u202eevil\u202c name\u200b", "doing"]])), "Progress: 0 of 1 done, doing: Fix <U+202E>evil<U+202C> name<U+200B>", "hidden and bidi marks are shown, never obeyed");
});

test("a persona's current list is the newest one a live run of theirs set, else their task's, else their conversation's", () => {
  const conversation = list("chat", t0 - 5000, [["Answer the owner", "doing"]]);
  const older = list("r1", t0 - 3000, [["Old", "doing"]]);
  const newer = list("r1", t0 - 1000, [["New", "doing"]]);
  const someoneElse = list("r9", t0, [["Theirs", "doing"]]);
  const earlierAttempt = list("r0", t0 - 9000, [["Before the crash", "doing"]]);
  const known = facts([older, newer, someoneElse], [["dinesh", conversation]], [["t1", earlierAttempt]]);
  assert.equal(currentList(known, "dinesh", new Set(["r1"]), "t1"), newer);
  assert.equal(currentList(known, "dinesh", new Set(["r2"]), "t1"), earlierAttempt, "the task they are on keeps the list an earlier run of it left");
  assert.equal(currentList(known, "dinesh", new Set(), null), conversation, "with no live run and no task, the conversation's list stays theirs");
  assert.equal(currentList(known, "carla", new Set(), null), null);
  assert.equal(currentList(facts([older]), "dinesh", new Set(["r2"]), null), null, "a list an ended run left is not anyone's now");
});

test("the doing item is the persona's words only while the live run's newest list is under ten minutes old", () => {
  const kept = list("r1", t0, [["Read the store", "done"], ["Write the cache tests", "doing"]]);
  const live = new Set(["r1"]);
  assert.equal(doingNow([kept], live, t0), "Write the cache tests");
  assert.equal(doingNow([kept], live, t0 + PROGRESS_MS - 1), "Write the cache tests");
  assert.equal(doingNow([kept], live, t0 + PROGRESS_MS), null, "ten minutes on, the words may no longer be true");
  assert.equal(doingNow([kept], new Set(["r2"]), t0), null, "another run's list says nothing about this one");
  assert.equal(doingNow([list("r1", t0, [["a", "done"], ["b", "pending"]])], live, t0), null, "nothing is being done");
  assert.equal(doingNow([kept, list("r1", t0 + 1000, [["a", "done"]])], live, t0 + 2000), null, "the newest list wins even when it has no doing item");
});

test("the Floor is woken when the next fresh doing item gets old, and not for lists that show nothing", () => {
  const first = list("r1", t0, [["a", "doing"]]);
  const second = list("r2", t0 + 5000, [["b", "doing"]]);
  const idle = list("r3", t0 - 1000, [["c", "done"]]);
  assert.equal(progressDue([second, first, idle], t0 + 6000), t0 + PROGRESS_MS);
  assert.equal(progressDue([first], t0 + PROGRESS_MS), null);
  assert.equal(progressDue([idle], t0), null);
});

test("handing a task in closes its list, blocked items stay blocked, and a new attempt starts without the old one", () => {
  const progress = { run_id: "r1", at: iso(t0), items: [{ text: "Build it", state: "done" }, { text: "Test it", state: "doing" }, { text: "Hand it in", state: "pending" }, { text: "Ask for a key", state: "blocked" }] };
  const states = (state: string, attempts: number, run_id: string) => progressOfTask({ state, attempts, run_id, progress })?.items.map((item) => item.state) ?? null;
  const asKept = ["done", "doing", "pending", "blocked"];
  const closed = ["done", "done", "done", "blocked"];
  for (const state of ["verifying", "changes_requested", "verified", "done"]) assert.deepEqual(states(state, 1, ""), closed, state);
  assert.deepEqual(states("active", 1, "r1"), asKept);
  assert.deepEqual(states("active", 1, "r2"), asKept, "a run that carries on after a stop keeps the list");
  assert.deepEqual(states("active", 2, "r2"), null, "the list of the attempt before is not what they do now");
  assert.deepEqual(states("active", 2, "r1"), asKept);
  assert.deepEqual(states("frozen", 1, ""), asKept, "work that was never handed in is not called done");
});
