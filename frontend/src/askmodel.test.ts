import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import {
  AskDrafts,
  checkAnswer,
  colleagueWord,
  deadlineText,
  forOwner,
  freshText,
  groupByPersona,
  groupLabel,
  headingParts,
  initialDraft,
  isWaiting,
  markerText,
  needText,
  outcomeOf,
  parseAsk,
  parseAskCard,
  parseAskList,
  routeHint,
  sentText,
  statusText,
  tagDescription,
  tagLine,
  type Ask,
  type AskList,
} from "./askmodel.ts";

const wire: unknown = JSON.parse(readFileSync(new URL("./testdata/asks_wire.json", import.meta.url), "utf8"));
const list = parseAskList(wire) as AskList;
const byId = (id: string): Ask => [...list.open, ...list.recent].find((ask) => ask.id === id) as Ask;
const now = Date.parse("2026-12-08T14:30:00Z");
const hidden = /[\u200b-\u200f\u202a-\u202e\u2066-\u2069]/;

test("the snapshot is read with past-deadline asks kept open", () => {
  assert.equal(list.asOfSeq, 412);
  assert.deepEqual(list.open.map((ask) => ask.id), ["ask-db", "ask-plan", "ask-name", "ask-hostile", "ask-late"]);
  assert.deepEqual(list.recent.map((ask) => ask.id), ["ask-old", "ask-gone"]);
  const plan = byId("ask-plan");
  assert.equal(plan.body.kind, "plan");
  assert.equal(plan.decideBy, "2026-12-08T15:20:00Z");
  assert.equal(byId("ask-db").decideBy, null);
  assert.equal(byId("ask-gone").withdrawnReason, "found it in the README.");
});

test("malformed asks are dropped at the boundary", () => {
  const good = (wire as { open: Record<string, unknown>[] }).open[0];
  assert.equal(parseAsk({ ...good, state: "maybe" }), null);
  assert.equal(parseAsk({ ...good, kind: "poll" }), null);
  assert.equal(parseAsk({ ...good, body: { questions: [] } }), null);
  assert.equal(parseAsk({ ...good, body: { questions: [{ question: "Which?", options: [{ label: "" }] }] } }), null);
  assert.equal(parseAsk({ ...good, persona_id: 7 }), null);
  assert.equal(parseAsk({ ...good, asked_in: "garden" })?.askedIn, "conversation");
  assert.equal(parseAskList({ open: [] }), null);
  assert.deepEqual(parseAskList({ as_of_seq: 1, open: [good, null, { id: "x" }] })?.open.map((ask) => ask.id), ["ask-db"]);
});

test("thread markers are read from their own shape", () => {
  assert.deepEqual(parseAskCard({ id: "ask-db", kind: "question", title: "Database", state: "answered" }), { id: "ask-db", kind: "question", title: "Database", state: "answered", to: "", from: "" });
  assert.deepEqual(parseAskCard({ id: "ask-c", kind: "question", title: "Scope", state: "open", to: "pm", from: "dinesh" }), { id: "ask-c", kind: "question", title: "Scope", state: "open", to: "pm", from: "dinesh" });
  assert.equal(parseAskCard({ id: "ask-db", kind: "poll" }), null);
  assert.equal(parseAskCard({ id: "ask-db", kind: "plan", title: "Cache" })?.state, "open");
});

test("asks group by persona, blocking first, then oldest", () => {
  const groups = groupByPersona(list.open);
  assert.deepEqual(
    groups.map((group) => [group.personaId, group.asks.map((ask) => ask.id)]),
    [
      ["dinesh", ["ask-db", "ask-name"]],
      ["jared", ["ask-late"]],
      ["laurie", ["ask-hostile"]],
      ["gilfoyle", ["ask-plan"]],
    ],
  );
  assert.equal(groupLabel("Dinesh", 2), "Dinesh, 2 open");
});

test("a recommendation is preselected and never more than one for a single choice", () => {
  assert.deepEqual(initialDraft(byId("ask-db")).items, [
    { picked: ["Postgres"], other: false, otherText: "" },
    { picked: ["On write", "After 5 minutes"], other: false, otherText: "" },
  ]);
  assert.deepEqual(initialDraft(byId("ask-name")).items, [{ picked: [], other: false, otherText: "" }]);
  const raw = (wire as { open: { id: string; body: { questions: Record<string, unknown>[] } }[] }).open.find((ask) => ask.id === "ask-name");
  const odd = parseAsk({ ...raw, body: { questions: [{ ...raw?.body.questions[0], recommended: ["ghost", "memo", "cache"] }] } }) as Ask;
  assert.deepEqual(initialDraft(odd).items[0].picked, ["memo"]);
  assert.deepEqual(initialDraft(byId("ask-plan")), { items: [], note: "" });
});

test("the preselected answer sends as it is", () => {
  const ask = byId("ask-db");
  assert.deepEqual(checkAnswer(ask, initialDraft(ask)), {
    payload: {
      ask_id: "ask-db",
      answers: [
        { picked: ["Postgres"], other: "" },
        { picked: ["On write", "After 5 minutes"], other: "" },
      ],
    },
  });
});

test("every question needs an answer, an option or the owner's own words", () => {
  const ask = byId("ask-name");
  assert.deepEqual(checkAnswer(ask, initialDraft(ask)), { problem: "Choose an answer to “What should the cache package be called?”, or write your own.", item: 0 });
  assert.deepEqual(checkAnswer(ask, { items: [{ picked: [], other: true, otherText: "  " }], note: "" }), { problem: "Write your own answer to “What should the cache package be called?”, or choose an option.", item: 0 });
  assert.deepEqual(checkAnswer(ask, { items: [{ picked: ["cache"], other: true, otherText: "kv" }], note: " thanks " }), { payload: { ask_id: "ask-name", answers: [{ picked: [], other: "kv" }], note: "thanks" } });
  assert.deepEqual(checkAnswer(ask, { items: [{ picked: ["ghost"], other: false, otherText: "" }], note: "" }), { problem: "Choose an answer to “What should the cache package be called?”, or write your own.", item: 0 });
  const long = "é".repeat(10001);
  assert.deepEqual(checkAnswer(ask, { items: [{ picked: [], other: true, otherText: long }], note: "" }), { problem: "Your answer to “What should the cache package be called?” is over 10000 characters.", item: 0 });
  assert.ok("payload" in checkAnswer(ask, { items: [{ picked: [], other: true, otherText: long.slice(1) }], note: "" }));
});

test("a multi-select keeps its picks beside the owner's own words", () => {
  const ask = byId("ask-db");
  const draft = initialDraft(ask);
  draft.items[1] = { picked: ["On write"], other: true, otherText: "On deploy" };
  const checked = checkAnswer(ask, draft);
  assert.ok("payload" in checked);
  assert.deepEqual("answers" in checked.payload && checked.payload.answers[1], { picked: ["On write"], other: "On deploy" });
});

test("a plan is approved with no note and sent back only with one", () => {
  const plan = byId("ask-plan");
  assert.deepEqual(checkAnswer(plan, initialDraft(plan), "approve"), { payload: { ask_id: "ask-plan", verdict: "approve" } });
  assert.deepEqual(checkAnswer(plan, initialDraft(plan), "send_back"), { problem: "Write a note to send the plan back, so they know what to change.", item: -1 });
  assert.deepEqual(checkAnswer(plan, { items: [], note: "Check load too." }, "send_back"), { payload: { ask_id: "ask-plan", verdict: "send_back", note: "Check load too." } });
});

test("decided asks collapse to one line", () => {
  assert.equal(outcomeOf(byId("ask-old"), "Dinesh"), "Answered: Postgres");
  assert.equal(outcomeOf(byId("ask-gone"), "Jared"), "Jared withdrew this: found it in the README.");
  assert.equal(outcomeOf({ ...byId("ask-gone"), withdrawnReason: "" }, "Jared"), "Jared withdrew this");
  assert.equal(outcomeOf({ ...byId("ask-plan"), state: "answered", answer: { answers: [], verdict: "approve", note: "", at: "" } }, "Gilfoyle"), "Plan approved");
  assert.equal(outcomeOf({ ...byId("ask-plan"), state: "answered", answer: { answers: [], verdict: "send_back", note: "Check load too.", at: "" } }, "Gilfoyle"), "Plan sent back: “Check load too.”");
  assert.equal(outcomeOf({ ...byId("ask-plan"), state: "answered", answer: { answers: [], verdict: "send_back", note: " ", at: "" } }, "Gilfoyle"), "Plan sent back");
  assert.equal(outcomeOf({ ...byId("ask-db"), state: "dismissed" }, "Dinesh"), "Dismissed");
  const two = { ...byId("ask-db"), state: "answered" as const, answer: { answers: [{ picked: ["Redis"], other: "" }, { picked: ["On write"], other: "On deploy" }], verdict: "" as const, note: "", at: "" } };
  assert.equal(outcomeOf(two, "Dinesh"), 'Answered: Redis; On write, “On deploy”');
  const long = { ...two, answer: { ...two.answer, answers: [{ picked: [], other: "x".repeat(200) }] } };
  assert.ok(outcomeOf(long, "Dinesh").endsWith("…"));
  assert.ok(outcomeOf(long, "Dinesh").length < 100);
});

test("the transcript marker says what was asked and how it ended", () => {
  assert.equal(markerText({ id: "ask-old", kind: "question", title: "Database", state: "answered", to: "", from: "" }, "Dinesh", byId("ask-old")), "Dinesh asked you a question: Database. Answered: Postgres.");
  assert.equal(markerText({ id: "ask-x", kind: "question", title: "Database", state: "open", to: "", from: "" }, "Dinesh", undefined), "Dinesh asked you a question: Database. Not answered yet.");
  assert.equal(markerText({ id: "ask-plan", kind: "plan", title: "Cache layer", state: "open", to: "", from: "" }, "Gilfoyle", byId("ask-plan")), "Gilfoyle proposed a plan: Cache layer. Not answered yet.");
});

test("the words of the dialog's header, status and deadline", () => {
  assert.deepEqual(headingParts(byId("ask-db"), "Dinesh", "Add a cache"), [{ kind: "app", text: "Dinesh asks you" }]);
  assert.deepEqual(headingParts(byId("ask-plan"), "Gilfoyle", "Add a cache"), [
    { kind: "app", text: "Gilfoyle proposes a plan" },
    { kind: "app", text: ", reviewing " },
    { kind: "model", text: "Add a cache" },
  ]);
  assert.deepEqual(headingParts(byId("ask-old"), "Dinesh", ""), [{ kind: "app", text: "Dinesh asked you" }], "a decided ask is told in the past");
  assert.deepEqual(headingParts({ ...byId("ask-plan"), state: "dismissed" }, "Gilfoyle", "")[0], { kind: "app", text: "Gilfoyle proposed a plan" });
  assert.equal(statusText(byId("ask-db")), "Waiting for your answer");
  assert.equal(statusText(byId("ask-plan")), "Still working");
  assert.match(deadlineText(byId("ask-plan"), now), /^Decide by .+\.$/);
  assert.match(deadlineText(byId("ask-late"), now), /^Its deadline was .+\. You can still answer\.$/);
  assert.equal(deadlineText(byId("ask-db"), now), "");
});

test("a question past its deadline stays answerable but stops waiting", () => {
  assert.equal(isWaiting(byId("ask-late"), now), false);
  assert.equal(isWaiting(byId("ask-plan"), now), true);
  assert.equal(isWaiting(byId("ask-db"), now), true);
  assert.equal(isWaiting(byId("ask-old"), now), false);
});

test("the need, the tag line and the tag's description", () => {
  assert.equal(needText(byId("ask-db"), "Dinesh"), "Dinesh is waiting for your answer.");
  assert.equal(needText(byId("ask-name"), "Dinesh"), "Dinesh asks you a question.");
  assert.equal(needText(byId("ask-plan"), "Gilfoyle"), "Gilfoyle proposes a plan.");
  assert.equal(tagLine(byId("ask-db")), "Asks: Database");
  assert.equal(tagLine(byId("ask-name")), "Asks: What should the cache package be called?");
  assert.equal(tagLine(byId("ask-plan")), "Proposes: Cache layer review plan");
  assert.equal(tagDescription(byId("ask-db")), "Asks you 2 questions, waiting for your answer");
  assert.equal(tagDescription(byId("ask-name")), "Asks you a question, still working");
  assert.equal(tagDescription(byId("ask-plan")), "Proposes a plan, still working");
});

test("hostile text never reaches a line as a hidden character", () => {
  const ask = byId("ask-hostile");
  assert.equal(tagLine(ask), "Asks: Sou<U+200B>rce");
  assert.doesNotMatch(tagLine(ask), hidden);
  assert.doesNotMatch(markerText({ id: ask.id, kind: "question", title: "The\u202e blog", state: "open" }, "Laurie", undefined), hidden);
  const long = { ...ask, body: { kind: "plan" as const, title: "y".repeat(500), plan: "" } };
  assert.equal(tagLine(long), `Proposes: ${"y".repeat(60)}…`);
});

test("the routing hint follows where the answer will go", () => {
  const open = { onFloor: true, taskState: "working", roomState: "" };
  assert.equal(routeHint(byId("ask-db"), "Dinesh", open), "");
  assert.equal(routeHint(byId("ask-db"), "Dinesh", { ...open, taskState: "done" }), "Dinesh finished this task. Your answer goes to their conversation.");
  assert.equal(routeHint(byId("ask-db"), "Dinesh", { ...open, onFloor: false }), "Dinesh was sent home. Your answer waits until you hire them back.");
  assert.equal(routeHint(byId("ask-plan"), "Gilfoyle", { ...open, taskState: "verifying" }), "");
  assert.equal(routeHint(byId("ask-plan"), "Gilfoyle", { ...open, taskState: "verified" }), "This review is over. Your answer goes to Gilfoyle's conversation.");
  assert.equal(routeHint({ ...byId("ask-name"), askedIn: "room" }, "Dinesh", { ...open, roomState: "decided" }), "This war room has ended. Your answer goes to Dinesh's conversation.");
  assert.equal(routeHint(byId("ask-name"), "Dinesh", open), "");
});

test("announcements name who hears the answer", () => {
  assert.equal(sentText(byId("ask-db"), "Dinesh", "answer"), "Answer sent to Dinesh.");
  assert.equal(sentText(byId("ask-plan"), "Gilfoyle", "approve"), "Plan approved. Gilfoyle hears it next.");
  assert.equal(sentText(byId("ask-plan"), "Gilfoyle", "send_back"), "Plan sent back to Gilfoyle.");
  assert.equal(sentText(byId("ask-db"), "Dinesh", "dismiss"), "Dismissed Dinesh's question.");
  assert.equal(sentText(byId("ask-plan"), "Gilfoyle", "dismiss"), "Dismissed Gilfoyle's plan.");
  const names = (id: string) => ({ dinesh: "Dinesh", gilfoyle: "Gilfoyle" })[id] ?? id;
  assert.equal(freshText([], names), "");
  assert.equal(freshText([byId("ask-db")], names), "Dinesh is waiting for your answer.");
  assert.equal(freshText([byId("ask-db"), byId("ask-plan")], names), "Dinesh is waiting for your answer. 2 questions and plans are new.");
});

test("drafts are shared between homes and tell the others who changed them", () => {
  const drafts = new AskDrafts();
  const ask = byId("ask-db");
  const heard: [string, unknown][] = [];
  const stop = drafts.subscribe((id, source) => heard.push([id, source]));
  assert.deepEqual(drafts.get(ask), initialDraft(ask));
  const draft = { ...initialDraft(ask), note: "soon" };
  drafts.set(ask.id, draft, "inbox");
  assert.equal(drafts.get(ask).note, "soon");
  assert.deepEqual(heard, [["ask-db", "inbox"]]);
  stop();
  drafts.set(ask.id, initialDraft(ask), "dock");
  assert.equal(heard.length, 1);
  drafts.forget(ask.id);
  assert.equal(drafts.get(ask).note, "");
});

const colleagueAsk = (colleague: Record<string, unknown>, extra: Record<string, unknown> = {}): Ask => parseAsk({ ...(wire as { open: Record<string, unknown>[] }).open[0], id: "ask-c", colleague, ...extra }) as Ask;
const names = (id: string) => ({ dinesh: "Dinesh", jared: "Jared", erlich: "Erlich" })[id] ?? id;

test("a question to a colleague is read with its role, who has it and what it waits for, and only a hire makes it the owner's", () => {
  const waiting = colleagueAsk({ role: "pm", handed_to: "", handed_at: null, waits: "hire" });
  assert.deepEqual(waiting.colleague, { role: "pm", handedTo: "", waits: "hire", busy: [] });
  assert.equal(colleagueAsk({ role: "", waits: "hire" }).colleague, null, "a colleague block with no role is no colleague question");
  assert.equal(colleagueAsk({ role: "ux", waits: "soon" }).colleague?.waits, "");
  assert.equal(byId("ask-db").colleague, null);
  assert.equal(forOwner(byId("ask-db")), true);
  assert.equal(forOwner(waiting), true);
  assert.equal(forOwner(colleagueAsk({ role: "pm", handed_to: "jared", waits: "" })), false);
  assert.equal(forOwner(colleagueAsk({ role: "pm", waits: "free" })), false);
  assert.deepEqual(["host", "pm", "ux", "qa", "architect", "builder"].map(colleagueWord), ["the host", "a PM", "a UX designer", "a QA engineer", "an architect", "a builder"]);
});

test("the words of a colleague question follow who has it, and an answer names who gave it", () => {
  const hire = colleagueAsk({ role: "pm", waits: "hire" });
  const free = colleagueAsk({ role: "ux", waits: "free" });
  const handed = colleagueAsk({ role: "host", handed_to: "erlich", waits: "" });
  assert.deepEqual(headingParts(hire, "Dinesh", ""), [{ kind: "app", text: "Dinesh asks a PM" }]);
  assert.deepEqual(headingParts({ ...handed, state: "answered" }, "Dinesh", ""), [{ kind: "app", text: "Dinesh asked the host" }]);
  assert.equal(statusText(hire, names), "Waiting for you to hire a PM");
  assert.equal(statusText(free, names), "Waiting for a UX designer to be free");
  assert.equal(statusText(handed, names), "Waiting for Erlich's answer");
  assert.equal(outcomeOf(handed, "Dinesh", names), "Waiting for Erlich's answer");
  assert.equal(needText(hire, "Dinesh"), "Dinesh's question for a PM waits for you to hire one.");
  assert.equal(tagLine(hire), "Asks a PM: Database");
  assert.equal(tagDescription(hire), "Asks a PM a question that waits for you to hire one");
  const facts = { onFloor: true, taskState: "active", roomState: "" };
  assert.equal(routeHint(hire, "Dinesh", facts, names), "Nobody on the floor is a PM. Hire one and the question goes to them, or answer it yourself.");
  assert.equal(routeHint(free, "Dinesh", facts, names), "It goes to a UX designer as soon as one is free. You can answer it instead.");
  assert.equal(routeHint(handed, "Dinesh", facts, names), "Erlich has the question. You can answer it instead, and the first answer counts.");
  assert.equal(routeHint(handed, "Dinesh", { ...facts, onFloor: false }, names), "Dinesh was sent home. Your answer waits until you hire them back.");

  const byJared = colleagueAsk({ role: "pm", handed_to: "jared", waits: "" }, { state: "answered", answer: { answers: [{ picked: ["Postgres"], other: "" }], verdict: "", note: "", at: "2026-12-08T14:20:00Z", by: "jared" } });
  assert.equal(byJared.answer?.by, "jared");
  assert.equal(outcomeOf(byJared, "Dinesh", names), "Jared answered: Postgres");
  const byOwner = { ...byJared, answer: { ...(byJared.answer as NonNullable<Ask["answer"]>), by: "" } };
  assert.equal(outcomeOf(byOwner, "Dinesh", names), "Answered: Postgres");
});

test("a colleague question's card reads the same in the asker's thread and in the colleague's", () => {
  const handed = colleagueAsk({ role: "pm", handed_to: "jared", waits: "" });
  const card = { id: "ask-c", kind: "question" as const, title: "Database", state: "open" as const, to: "pm", from: "" };
  assert.equal(markerText(card, "Dinesh", handed, names), "Dinesh asked a PM a question: Database. Waiting for Jared's answer.");
  assert.equal(markerText({ ...card, from: "dinesh" }, "Jared", handed, names), "Dinesh asked a PM a question: Database. Waiting for Jared's answer.");
  assert.equal(markerText({ ...card, to: "host", from: "dinesh", state: "answered" }, "Erlich", undefined, names), "Dinesh asked the host a question: Database. Answered.");
});

test("a question waiting for a busy colleague says who and what they are on", () => {
  const one = colleagueAsk({ role: "ux", waits: "free", busy: [{ name: "Monica", doing: "Add the limit", project: "Portfolio" }] });
  const noProject = colleagueAsk({ role: "ux", waits: "free", busy: [{ name: "Monica", doing: "Add the limit", project: "" }] });
  const nothing = colleagueAsk({ role: "ux", waits: "free", busy: [{ name: "Monica", doing: "", project: "" }] });
  const two = colleagueAsk({ role: "builder", waits: "free", busy: [{ name: "Dinesh", doing: "a", project: "b" }, { name: "Gwart", doing: "c", project: "d" }] });
  const four = colleagueAsk({ role: "builder", waits: "free", busy: ["Dinesh", "Gwart", "Carla", "Gabe"].map((name) => ({ name, doing: "", project: "" })) });
  assert.equal(statusText(one, names), "Waiting for Monica, who is on Add the limit in Portfolio");
  assert.equal(statusText(noProject, names), "Waiting for Monica, who is on Add the limit");
  assert.equal(statusText(nothing, names), "Waiting for Monica, who is busy");
  assert.equal(statusText(two, names), "Waiting for Dinesh and Gwart, who are busy");
  assert.equal(statusText(four, names), "Waiting for Dinesh, Gwart and 2 more, who are busy");
  assert.equal(statusText(colleagueAsk({ role: "ux", waits: "free", busy: [{ name: "Mon\u202eica", doing: "x", project: "" }] }), names), "Waiting for Mon<U+202E>ica, who is on x");
  assert.deepEqual(colleagueAsk({ role: "ux", waits: "free", busy: "no" }).colleague?.busy, []);
});
