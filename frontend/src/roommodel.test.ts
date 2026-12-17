import assert from "node:assert/strict";
import { test } from "node:test";

import type { RoomDetail, RoomState, RoomStatement } from "./api.ts";
import {
  announcementFor, canClose, canDecide, decideLabel, decideSendLabel, endingLine, holdOf, inboxRooms, isLive, liveRoomsOf, nextSpeakers, openProblem, partiesLine, pickablePersonas, roleIn, roomNeedingYouFor,
  roomsNeedingYou, roomsOfTask, roomStateLabel, roomStateTone, speakerOf, noRoomsUsageText, roomsUsageFacts, waitingLine, whyOpened, withWhom, writingNow, ENDED_WINDOW_MS, INBOX_ROOMS,
} from "./roommodel.ts";
import { hrefOf, parse } from "./router.ts";
import { room } from "./testing/floorkit.ts";

const NOW = Date.parse("2026-12-01T12:00:00Z");
const hoursAgo = (hours: number) => new Date(NOW - hours * 3600_000).toISOString();

const said = (turn: number, part: RoomStatement["part"] = "statement", extra: Partial<RoomStatement> = {}): RoomStatement => ({
  turn, part, persona_id: "dinesh", name: "Dinesh", run_id: "", round: 1, stance: "propose", text: "t", rationale: "", refs: [], at: "2026-12-01T12:00:00Z", ...extra,
});

const detail = (extra: Partial<RoomDetail> = {}): RoomDetail => ({ ...room("r1"), facts: "", said: [], decision: null, ...extra });

test("every state has its word and its tone", () => {
  const words: [RoomState, string, string][] = [
    ["open", "Talking", "live"], ["deciding", "Deciding", "live"], ["decided", "Decided", "ok"], ["escalated", "Needs you", "signal"], ["closed", "Closed", "idle"],
  ];
  for (const [state, word, tone] of words) assert.deepEqual([roomStateLabel(state), roomStateTone(state)], [word, tone], state);
  assert.deepEqual((["open", "deciding", "decided", "escalated", "closed"] as RoomState[]).map((state) => isLive({ state })), [true, true, false, false, false]);
});

test("only an escalated room with no task is a need of its own; a task room's need is counted through its task", () => {
  const rooms = [
    room("owner-esc", { state: "escalated" }),
    room("task-esc", { state: "escalated", kind: "review_pingpong", task_id: "t1" }),
    room("owner-open", { state: "open" }),
    room("owner-closed", { state: "closed", closed_by: "owner" }),
  ];

  assert.deepEqual(roomsNeedingYou(rooms).map((r) => r.id), ["owner-esc"]);
});

test("a task's need is the escalated room, or the room the owner closed, of the attempt the task is on", () => {
  const task = { id: "t1", attempts: 2 };
  const base = { kind: "review_pingpong" as const, task_id: "t1", attempt: 2 };

  assert.equal(roomNeedingYouFor([room("a", { ...base, state: "escalated" })], task)?.id, "a");
  assert.equal(roomNeedingYouFor([room("b", { ...base, state: "closed", closed_by: "owner" })], task)?.id, "b");
  assert.equal(roomNeedingYouFor([room("c", { ...base, state: "closed", closed_by: "engine" })], task), undefined);
  assert.equal(roomNeedingYouFor([room("d", { ...base, state: "open" })], task), undefined);
  assert.equal(roomNeedingYouFor([room("e", { ...base, state: "escalated", attempt: 1 })], task), undefined, "a room of an earlier attempt holds nothing");
  assert.equal(roomNeedingYouFor([room("f", { ...base, state: "escalated", task_id: "t2" })], task), undefined);
  assert.deepEqual(roomsOfTask([room("a", base), room("f", { ...base, task_id: "t2" })], "t1").map((r) => r.id), ["a"]);
});

test("the hold of a room on its task mirrors the engine: wait while it talks, a need when it needs you or you closed it, nothing otherwise", () => {
  const task = { id: "t1", attempts: 2 };
  const on = (extra: Partial<ReturnType<typeof room>>) => holdOf(room("r", { kind: "review_pingpong", task_id: "t1", attempt: 2, topic: "Tests", ending: "Gilfoyle objected.", ...extra }), task);

  assert.deepEqual(on({ state: "open" }), { kind: "wait", text: "in a war room: Tests" });
  assert.deepEqual(on({ state: "deciding" }), { kind: "wait", text: "in a war room: Tests" });
  assert.deepEqual(on({ state: "escalated" }), { kind: "need", text: "needs you: Gilfoyle objected." });
  assert.deepEqual(on({ state: "closed", closed_by: "owner" }), { kind: "need", text: "needs you: you closed the war room" });
  assert.deepEqual(on({ state: "closed", closed_by: "engine" }), { kind: "none", text: "" });
  assert.deepEqual(on({ state: "decided" }), { kind: "none", text: "" });
  assert.deepEqual(on({ state: "open", attempt: 1 }), { kind: "none", text: "" }, "the task's attempts moved on, so the hold ended");
  assert.deepEqual(on({ state: "open", kind: "owner" }), { kind: "none", text: "" });
  assert.deepEqual(holdOf(room("r", { state: "open", task_id: "t9", attempt: 2, kind: "review_pingpong" }), task), { kind: "none", text: "" });
});

test("the Inbox lists every live and escalated room and every room that ended in the last day, newest first, at most ten", () => {
  const rooms = [
    room("old", { state: "decided", opened_at: hoursAgo(40), ended_at: hoursAgo(30) }),
    room("fresh", { state: "decided", opened_at: hoursAgo(5), ended_at: hoursAgo(2) }),
    room("edge", { state: "closed", opened_at: hoursAgo(30), ended_at: new Date(NOW - ENDED_WINDOW_MS).toISOString() }),
    room("talking", { state: "open", opened_at: hoursAgo(1) }),
    room("waiting", { state: "escalated", opened_at: hoursAgo(50) }),
    room("deciding", { state: "deciding", opened_at: hoursAgo(3) }),
  ];

  assert.deepEqual(inboxRooms(rooms, NOW).map((r) => r.id), ["waiting", "talking", "fresh", "deciding"]);
  const many = Array.from({ length: 14 }, (_, i) => room(`m${i}`, { state: "open", opened_at: hoursAgo(i) }));
  const shown = inboxRooms(many, NOW);
  assert.equal(shown.length, INBOX_ROOMS);
  assert.deepEqual([shown[0].id, shown.at(-1)?.id], ["m0", "m9"]);
});

test("a room that needs you is never cut from the Inbox: the needs come first and the rest fill what is left of ten", () => {
  const needing = room("old-needs-you", { state: "escalated", opened_at: hoursAgo(90) });
  const later = Array.from({ length: 12 }, (_, i) => room(`d${i}`, { state: "decided", opened_at: hoursAgo(i + 1), ended_at: hoursAgo(i + 1) }));
  const shown = inboxRooms([...later, needing], NOW).map((r) => r.id);

  assert.equal(shown.length, INBOX_ROOMS);
  assert.equal(shown[0], "old-needs-you");
  assert.deepEqual(shown.slice(1), later.slice(0, 9).map((r) => r.id));
  const many = Array.from({ length: 12 }, (_, i) => room(`n${i}`, { state: "escalated", opened_at: hoursAgo(i + 1) }));
  assert.equal(inboxRooms([...many, ...later], NOW).length, 12, "twelve needs are all shown, and nothing else is");
});

test("a room's people: who is a party, who moderates, and what the others are called", () => {
  const r = room("r");

  assert.deepEqual(["dinesh", "gilfoyle", "erlich", "carla"].map((id) => roleIn(r, id)), ["party", "party", "moderator", null]);
  assert.deepEqual(liveRoomsOf([r, room("c", { state: "closed" })], "dinesh").map((x) => x.id), ["r"]);
  assert.equal(partiesLine(r), "Dinesh and Gilfoyle");
  assert.equal(withWhom(r, "dinesh", (p) => p.name), "Gilfoyle");
  assert.equal(withWhom(r, "erlich", (p) => p.name), "Dinesh and Gilfoyle");
});

test("why a room opened says who opened it and, for a room that never talked, why it came straight to you", () => {
  assert.equal(whyOpened(room("r")), "You opened this war room.");
  assert.match(whyOpened(room("r", { kind: "review_pingpong" })), /^It opened by itself: the reviewer asked for changes twice/);
  assert.match(whyOpened(room("r", { kind: "work_block" })), /names another task/);
  assert.match(whyOpened(room("r", { kind: "merge_conflict" })), /two merges in a row conflicted/);
  const sent = whyOpened(room("r", { kind: "review_pingpong", conversed: false, ending: "This goal already had 3 war rooms." }));
  assert.match(sent, /It opened sent to you, with no turns\. This goal already had 3 war rooms\.$/);
});

test("an ending reads as a sentence for a room sent to you or closed, and as nothing otherwise", () => {
  assert.equal(endingLine({ state: "escalated", ending: "Gilfoyle objected: no.", closed_by: "" }), "Sent to you: Gilfoyle objected: no.");
  assert.equal(endingLine({ state: "closed", ending: "you deferred the task", closed_by: "engine" }), "Closed by the engine: you deferred the task");
  assert.equal(endingLine({ state: "closed", ending: "", closed_by: "owner" }), "You closed the war room.");
  assert.equal(endingLine({ state: "closed", ending: "you closed the war room", closed_by: "owner" }), "You closed the war room.");
  assert.equal(endingLine({ state: "closed", ending: "", closed_by: "engine" }), "Closed by the engine.");
  assert.equal(endingLine({ state: "open", ending: "", closed_by: "" }), "");
  assert.equal(endingLine({ state: "decided", ending: "", closed_by: "" }), "");
});

test("a statement is labelled by its speaker, round and stance; a summary, a proposal and an answer by their part; your post by You", () => {
  const label = (s: RoomStatement) => {
    const speaker = speakerOf(s);
    return `${speaker.name}${speaker.detail}`;
  };

  assert.equal(label(said(1)), "Dinesh, round 1, proposes");
  assert.equal(label(said(4, "statement", { round: 2, stance: "object" })), "Dinesh, round 2, objects");
  assert.equal(label(said(2, "statement", { stance: "support" })), "Dinesh, round 1, supports");
  assert.equal(label(said(2, "statement", { stance: "question" })), "Dinesh, round 1, asks");
  assert.equal(label(said(3, "summary", { name: "Erlich", stance: "" })), "Erlich, summary of round 1");
  assert.equal(label(said(6, "proposal", { name: "Erlich", stance: "" })), "Erlich, proposed decision");
  assert.equal(label(said(6, "no_agreement", { name: "Erlich", stance: "" })), "Erlich, found no agreement");
  assert.equal(label(said(7, "answer", { round: 0, stance: "agree" })), "Dinesh, answer, agrees");
  assert.deepEqual(speakerOf(said(0, "owner", { name: "" })), { name: "You", detail: "", mine: true });
});

test("the next speaker follows the protocol on every prefix of the transcript, and your posts add no turn", () => {
  const dinesh = { id: "dinesh", name: "Dinesh", role: "builder" };
  const gilfoyle = { id: "gilfoyle", name: "Gilfoyle", role: "reviewer" };
  const erlich = { id: "erlich", name: "Erlich", role: "host" };
  const turnOrder = [dinesh, gilfoyle, erlich, gilfoyle, dinesh, erlich];
  const spoken: RoomStatement[] = [];
  for (let turn = 1; turn <= 6; turn++) {
    assert.deepEqual(nextSpeakers(detail({ said: spoken })).map((p) => p.id), [turnOrder[turn - 1].id], `turn ${turn}`);
    spoken.push(said(turn));
    spoken.push(said(0, "owner"));
  }
  assert.deepEqual(nextSpeakers(detail({ state: "deciding", said: spoken })).map((p) => p.id), ["dinesh", "gilfoyle"]);
  assert.deepEqual(nextSpeakers(detail({ state: "deciding", said: [...spoken, said(7, "answer")] })).map((p) => p.id), ["gilfoyle"]);
  assert.deepEqual(nextSpeakers(detail({ state: "deciding", said: [...spoken, said(8, "answer")] })).map((p) => p.id), ["dinesh"]);
  for (const state of ["decided", "escalated", "closed"] as RoomState[]) assert.deepEqual(nextSpeakers(detail({ state })), [], state);
});

test("why a turn waits is one plain line with no countdown, and a live turn says who is writing", () => {
  const talking = (extra: Partial<RoomDetail>) => detail({ state: "open", ...extra });
  const none = null;

  assert.equal(waitingLine(talking({}), none), "");
  assert.equal(waitingLine(talking({ waiting: "persona" }), none), "Waiting for Dinesh, who has another run live.");
  assert.equal(waitingLine(talking({ waiting: "persona", said: [said(1)] }), none), "Waiting for Gilfoyle, who has another run live.");
  assert.equal(waitingLine(talking({ waiting: "slots" }), none), "Waiting: every run slot is in use. The next turn starts when one frees up.");
  assert.equal(waitingLine(talking({ waiting: "answer" }), none), "Waiting for your answer to Dinesh's question. The turn starts again when you answer.");
  assert.equal(waitingLine(talking({ waiting: "runtime" }), none), "Waiting: Claude Code cannot be used. Fix it on the Floor and the room goes on by itself.");
  assert.equal(waitingLine(talking({ waiting: "paused" }), none), "Waiting: runs are paused. The room goes on when they resume.");
  const limit = { paused: true, reason: "usage_limit" as const, resumes_at: "2026-12-01T21:40:00Z", detail: "" };
  assert.match(waitingLine(talking({ waiting: "paused" }), limit), /^Waiting: the usage limit resets at /);
  assert.equal(waitingLine(talking({ waiting: "other" }), none), "Waiting for a free place to run the next turn.");
  assert.equal(waitingLine(talking({ turn_run_id: "run-1" }), none), "Dinesh is writing now.");
  const answering = detail({ state: "deciding", turn_run_id: "run-1", said: Array.from({ length: 6 }, (_, i) => said(i + 1)) });
  assert.equal(waitingLine(answering, none), "Waiting for both answers.", "two answers are pending and one run is live: the snapshot cannot say whose, so the page claims nobody");
  assert.equal(waitingLine(answering, none, "gilfoyle"), "Gilfoyle is writing now.");
  assert.equal(waitingLine(answering, none, "carla"), "Waiting for both answers.");
  assert.deepEqual(writingNow(answering, "").map((p) => p.id), []);
  assert.deepEqual(writingNow(answering, "dinesh").map((p) => p.id), ["dinesh"]);
  assert.deepEqual(writingNow(talking({ turn_run_id: "run-1" }), "").map((p) => p.id), ["dinesh"], "one pending turn needs no run persona");
  assert.deepEqual(writingNow(talking({ turn_run_id: "" }), "dinesh"), []);
  assert.equal(waitingLine({ ...answering, turn_run_id: "", waiting: "persona" }, none), "Waiting for a persona who has another run live.", "with two pending the line does not name one of them");
  for (const state of ["decided", "escalated", "closed"] as RoomState[]) assert.equal(waitingLine(detail({ state, waiting: "slots" }), none), "", state);
  for (const waiting of ["persona", "slots", "answer", "runtime", "paused", "other", ""]) assert.doesNotMatch(waitingLine(talking({ waiting }), limit), /\d+ ?(seconds?|minutes?|s\b)|in \d/i, waiting);
});

test("a state change has one sentence to announce, and each state has its own", () => {
  const sentences = (["open", "deciding", "decided", "escalated", "closed"] as RoomState[]).map((state) => announcementFor({ state, ending: "It stalled.", closed_by: "owner", topic: "t" }));

  assert.equal(new Set(sentences).size, 5);
  assert.equal(sentences[3], "The war room needs you. It stalled.");
  assert.equal(announcementFor({ state: "closed", ending: "", closed_by: "engine", topic: "t" }), "The war room was closed.");
});

test("Decide is there until the room is closed, Close until it is decided or closed, and a decided room reads Overrule", () => {
  const table = (["open", "deciding", "decided", "escalated", "closed"] as RoomState[]).map((state) => [state, canDecide({ state }), canClose({ state }), decideLabel({ state }), decideSendLabel({ state })]);

  assert.deepEqual(table, [
    ["open", true, true, "Decide", "Send decision"], ["deciding", true, true, "Decide", "Send decision"], ["decided", true, false, "Overrule", "Send overrule"], ["escalated", true, true, "Decide", "Send decision"], ["closed", false, false, "Decide", "Send decision"],
  ]);
});

test("the usage facts count the rooms and their turns, have no money, and are empty when nothing opened", () => {
  const rooms = { opened: 3, decided: 1, to_you: 1, closed: 1, runs: 12, turns: 14, input_tokens: 1200, output_tokens: 340, cache_read_tokens: 9, cache_write_tokens: 8 };

  assert.deepEqual(roomsUsageFacts(rooms).map(({ label, value }) => `${label}: ${value}`), ["Opened: 3", "Decided: 1", "Sent to you: 1", "Closed: 1", "Runs used: 12", "Tokens in: 1,200", "Tokens out: 340"]);
  assert.doesNotMatch(JSON.stringify(roomsUsageFacts(rooms)), /[$€£]|dollar|cost|price/i);
  assert.deepEqual(roomsUsageFacts({ ...rooms, opened: 0, runs: 0 }), []);
  assert.equal(noRoomsUsageText, "No war room opened in this period.");
  assert.equal(roomsUsageFacts({ ...rooms, opened: 0 })[0].value, "0", "a room opened earlier whose turns ran in this period still shows its runs and tokens");
});

test("the new room form needs two different personas that are not the host, and a topic", () => {
  assert.equal(openProblem("", "gilfoyle", "x"), "Pick two personas.");
  assert.equal(openProblem("dinesh", "", "x"), "Pick two personas.");
  assert.equal(openProblem("dinesh", "dinesh", "x"), "Pick two different personas.");
  assert.equal(openProblem("dinesh", "gilfoyle", "  "), "Write the topic they should settle.");
  assert.equal(openProblem("dinesh", "gilfoyle", "Who owns it"), "");
  assert.deepEqual(pickablePersonas([{ id: "erlich", role: "host" }, { id: "dinesh", role: "builder" }]).map((p) => p.id), ["dinesh"]);
});

test("the room routes parse and build, and a persona id is carried to the new room page", () => {
  assert.deepEqual(parse(hrefOf.room("abc-1")), { name: "room", id: "abc-1" });
  assert.deepEqual(parse("#/rooms/new"), { name: "roomnew", persona: "" });
  assert.deepEqual(parse(hrefOf.roomNew("dinesh")), { name: "roomnew", persona: "dinesh" });
  assert.deepEqual(parse(hrefOf.roomNew("a/b c")), { name: "roomnew", persona: "a/b c" });
  assert.equal(hrefOf.roomNew(), "#/rooms/new");
  assert.deepEqual(parse("#/rooms"), { name: "floor" });
});
