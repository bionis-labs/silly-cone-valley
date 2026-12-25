import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { parseAsk, type Ask } from "./askmodel.ts";
import { decodeEvent, eventTypes } from "./events.ts";
import { Store } from "./store.ts";
import { boardOf, deskOf } from "./testing/floorkit.ts";
import { installPage } from "./testing/pageenv.ts";

const page = installPage();
const wire = JSON.parse(readFileSync(new URL("./testdata/asks_wire.json", import.meta.url), "utf8")) as { as_of_seq: number; open: Record<string, unknown>[]; past_deadline: unknown[]; recent: unknown[] };

function loaded(answers: Record<string, () => { status: number; body: unknown }> = {}) {
  page.reset({ "/api/v1/snapshot/asks": () => ({ status: 200, body: wire }), ...answers });
  const store = new Store();
  store.now = () => Date.parse("2026-12-08T14:30:00Z");
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  return store;
}

test("before the snapshot loads there are no asks, and an engine without asks leaves it so", async () => {
  const store = loaded({ "/api/v1/snapshot/asks": () => ({ status: 404, body: { error: { code: "not_found", message: "no" } } }) });

  await store.refreshAsks();
  assert.equal(store.asks, null);
  assert.deepEqual(store.openAsks, []);
  assert.equal(store.waitingCount, 0);
});

test("open asks wait for the owner until their deadline, and a late one stays answerable", async () => {
  const store = loaded();

  await store.refreshAsks();
  assert.deepEqual(store.openAsks.map((ask) => ask.id), ["ask-db", "ask-late", "ask-hostile", "ask-name", "ask-plan"]);
  assert.deepEqual(store.asksWaiting.map((ask) => ask.id), ["ask-db", "ask-hostile", "ask-name", "ask-plan"]);
  assert.deepEqual(store.pastDeadlineAsks.map((ask) => ask.id), ["ask-late"]);
  assert.equal(store.waitingCount, 4);
  assert.equal(store.attentionCount, 4);
  assert.deepEqual(store.asksOf("dinesh").map((ask) => ask.id), ["ask-db", "ask-name"]);
  assert.equal(store.askById("ask-old")?.state, "answered");
});

test("an ask event reads the snapshot again, and an older answer never replaces a newer one", async () => {
  let seq = 412;
  let open = wire.open;
  const store = loaded({ "/api/v1/snapshot/asks": () => ({ status: 200, body: { ...wire, as_of_seq: seq, open } }) });
  await store.refreshAsks();

  seq = 420;
  open = wire.open.slice(1);
  store.askEvent({ type: "ask.answered", data: { ask_id: "ask-db" } });
  await page.settle();
  assert.equal(store.askById("ask-db"), undefined);
  assert.equal(store.asks?.asOfSeq, 420);
  seq = 415;
  open = wire.open;
  await store.refreshAsks();
  assert.equal(store.asks?.asOfSeq, 420);
});

test("the stream carries the engine's five ask events and decodes each one the engine writes", () => {
  assert.deepEqual(eventTypes.filter((type) => type.startsWith("ask.")).sort(), ["ask.answered", "ask.delivered", "ask.dismissed", "ask.opened", "ask.withdrawn"]);
  const sent: Record<string, Record<string, unknown>> = {
    "ask.opened": { ask_id: "x", kind: "question", persona_id: "dinesh", run_id: "r", task_id: "", goal_id: "", room_id: "", asked_in: "task", body: { questions: [], title: "", plan: "" }, why: "", blocking: true, decide_by: null, to: "pm" },
    "ask.answered": { ask_id: "x", answers: [{ picked: ["SQLite"], other: "" }], verdict: "", note: "", by: "jared" },
    "ask.dismissed": { ask_id: "x", note: "" },
    "ask.withdrawn": { ask_id: "x", run_id: "r", reason: "Found it." },
    "ask.delivered": { ask_id: "x", run_id: "r", route: "colleague", persona_id: "jared" },
  };
  for (const [type, data] of Object.entries(sent)) assert.equal(decodeEvent({ seq: 1, type, at: "", data })?.type, type);
});

test("a settled ask leaves the open list at once and keeps its outcome", async () => {
  const store = loaded();
  await store.refreshAsks();
  const ask = store.askById("ask-db") as Ask;
  store.askDrafts.set(ask.id, { items: [], note: "half typed" }, null);

  store.askSettled({ ...ask, state: "answered", answer: { answers: [{ picked: ["Redis"], other: "" }], verdict: "", note: "", at: "", by: "" } });
  assert.equal(store.openAsks.some((open) => open.id === "ask-db"), false);
  assert.equal(store.askById("ask-db")?.state, "answered");
  assert.equal(store.askDrafts.get(ask).note, "");
});

test("an ask that is not in the snapshot is read on its own, once, and a missing one is marked unknown", async () => {
  const lone = { ...wire.open[0], id: "ask-lone", state: "dismissed" };
  const store = loaded({
    "/api/v1/snapshot/ask/ask-lone": () => ({ status: 200, body: lone }),
    "/api/v1/snapshot/ask/ask-none": () => ({ status: 404, body: { error: { code: "not_found", message: "no" } } }),
  });

  store.lookUpAsk("ask-lone");
  store.lookUpAsk("ask-lone");
  store.lookUpAsk("ask-none");
  await page.settle();
  assert.equal(page.calls.filter((call) => call.path === "/api/v1/snapshot/ask/ask-lone").length, 1);
  assert.equal(store.askById("ask-lone")?.state, "dismissed");
  assert.equal(store.askIsUnknown("ask-none"), true);
  assert.equal(store.askIsUnknown("ask-lone"), false);
});

test("a colleague question is the owner's need only while it waits for a hire, and shows with the colleague who has it and in the host's chat", async () => {
  const store = loaded();
  store.setPersonas([
    { id: "erlich", name: "Erlich", role: "host" },
    { id: "dinesh", name: "Dinesh", role: "builder" },
    { id: "jared", name: "Jared", role: "pm" },
  ]);
  await store.refreshAsks();
  const base = wire.open[0];
  const asked = (id: string, colleague: Record<string, unknown>) => parseAsk({ ...base, id, persona_id: "dinesh", decide_by: null, colleague }) as Ask;
  store.asks = {
    asOfSeq: 1,
    open: [asked("c-hire", { role: "ux", waits: "hire" }), asked("c-jared", { role: "pm", handed_to: "jared", waits: "" }), asked("c-host", { role: "host", waits: "free" })],
    recent: [],
  };

  assert.deepEqual(store.asksWaiting.map((ask) => ask.id), ["c-hire"]);
  assert.deepEqual(store.ownerAsks.map((ask) => ask.id), ["c-hire"]);
  assert.deepEqual(store.colleagueAsks.map((ask) => ask.id).sort(), ["c-host", "c-jared"]);
  assert.equal(store.waitingCount, 1);
  assert.deepEqual(store.asksOf("jared").map((ask) => ask.id), ["c-jared"]);
  assert.deepEqual(store.asksOf("erlich").map((ask) => ask.id), ["c-host"]);
  assert.equal(store.asksOf("dinesh").length, 3);
});

test("the needs are ready only once asks, confirmations and snoozes have each been read or failed", async () => {
  const store = loaded({ "/api/v1/snapshot/confirmations": () => ({ status: 500, body: { error: { code: "internal", message: "no" } } }) });
  await store.refreshAsks();
  store.snoozesRead = true;
  assert.equal(store.needsReady, false);
  await store.refreshConfirmations();
  assert.equal(store.needsReady, true);
});
