import assert from "node:assert/strict";
import { test } from "node:test";

import { ageAgo, chatSearchQuery, createSearcher, whoSaid, type ChatHit, type ChatPage, type SearchState } from "./chatsearchmodel.ts";

const hit = (seq: number, over: Partial<ChatHit> = {}): ChatHit => ({ seq, at: "2026-12-20T10:00:00Z", kind: "chat", persona: "dinesh", run: "r1", room: "", role: "persona", snippet: [], ...over });

function held() {
  const asked: { q: string; persona: string; before: string; answer: (page: ChatPage) => void; fail: (error: Error) => void }[] = [];
  const load = (q: string, persona: string, before: string) =>
    new Promise<ChatPage>((answer, fail) => asked.push({ q, persona, before, answer, fail }));
  const states: SearchState[] = [];
  const searcher = createSearcher(load, (state) => states.push(state));
  return { asked, searcher, states, last: () => searcher.state };
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 1));

test("one request runs at a time and the answer for an older query is dropped", async () => {
  const t = held();
  t.searcher.want("al", "");
  t.searcher.ask();
  t.searcher.want("alpha", "");
  t.searcher.ask();
  assert.equal(t.asked.length, 1);
  t.asked[0]!.answer({ results: [hit(1)] });
  await settle();
  assert.deepEqual(t.last().results, []);
  assert.equal(t.last().phase, "looking");
  assert.equal(t.asked.length, 2);
  assert.equal(t.asked[1]!.q, "alpha");
  t.asked[1]!.answer({ results: [hit(2)] });
  await settle();
  assert.deepEqual(t.last().results.map((row) => row.seq), [2]);
  assert.equal(t.last().phase, "results");
});

test("an answer that arrives while the owner is still typing is dropped", async () => {
  const t = held();
  t.searcher.want("al", "");
  t.searcher.ask();
  t.searcher.want("alp", "");
  t.asked[0]!.answer({ results: [hit(1)] });
  await settle();
  assert.deepEqual(t.last().results, []);
  assert.equal(t.last().phase, "looking");
});

test("Show more adds the next page from the cursor, and a failed page keeps what is shown", async () => {
  const t = held();
  t.searcher.want("alpha", "dinesh");
  t.searcher.ask();
  t.asked[0]!.answer({ results: [hit(9)], next: "9" });
  await settle();
  t.searcher.more();
  t.searcher.more();
  assert.equal(t.asked.length, 2);
  assert.deepEqual([t.asked[1]!.persona, t.asked[1]!.before], ["dinesh", "9"]);
  t.asked[1]!.fail(new Error("down"));
  await settle();
  assert.equal(t.last().phase, "results");
  assert.equal(t.last().failure, "down");
  t.searcher.ask();
  assert.equal(t.asked[2]!.before, "9");
  t.asked[2]!.answer({ results: [hit(5)] });
  await settle();
  assert.deepEqual(t.last().results.map((row) => row.seq), [9, 5]);
  assert.equal(t.last().next, "");
  assert.equal(t.last().failure, "");
});

test("nothing typed asks nothing, no results is nothing found, and a failed first page is a failure", async () => {
  const t = held();
  t.searcher.want("   ", "");
  t.searcher.ask();
  assert.equal(t.asked.length, 0);
  assert.equal(t.last().phase, "idle");
  t.searcher.want("zzz", "");
  t.searcher.ask();
  t.asked[0]!.answer({ results: [] });
  await settle();
  assert.equal(t.last().phase, "none");
  t.searcher.want("yyy", "");
  t.searcher.ask();
  t.asked[1]!.fail(new Error("down"));
  await settle();
  assert.equal(t.last().phase, "failed");
});

test("the query string, who said it and the age read plainly", () => {
  assert.equal(chatSearchQuery("a & b", "dinesh", "9"), "?q=a+%26+b&persona=dinesh&before=9");
  assert.equal(chatSearchQuery("a", "", ""), "?q=a");
  const name = () => "Dinesh";
  assert.equal(whoSaid(hit(1), name), "Dinesh");
  assert.equal(whoSaid(hit(1, { role: "owner" }), name), "You to Dinesh");
  assert.equal(whoSaid(hit(1, { role: "schedule" }), name), "A schedule to Dinesh");
  assert.equal(whoSaid(hit(1, { kind: "room", room: "x" }), name), "Dinesh in a war room");
  assert.equal(whoSaid(hit(1, { kind: "room", room: "x", role: "owner", persona: "" }), name), "You in a war room");
  const now = Date.parse("2026-12-24T12:00:00Z");
  assert.equal(ageAgo("2026-12-24T11:59:40Z", now, "en"), "now");
  assert.equal(ageAgo("2026-12-24T11:55:00Z", now, "en"), "5 minutes ago");
  assert.equal(ageAgo("2026-12-24T09:00:00Z", now, "en"), "3 hours ago");
  assert.equal(ageAgo("2026-12-22T12:00:00Z", now, "en"), "2 days ago");
});
