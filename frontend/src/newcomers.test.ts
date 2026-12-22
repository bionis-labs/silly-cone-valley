import assert from "node:assert/strict";
import { afterEach, test } from "node:test";

import { newcomerNews } from "./newcomers.ts";
import { Store } from "./store.ts";
import { boardOf, deskOf } from "./testing/floorkit.ts";
import { installPage } from "./testing/pageenv.ts";
import { noon, snoozedEvent } from "./testing/snoozekit.ts";

const page = installPage();

const stops: (() => void)[] = [];
afterEach(() => {
  for (const stop of stops.splice(0)) stop();
});

const suggestion = (id: string, brief: string) => ({ id, brief, at: null });
const note = (id: string, persona_id: string, title: string) => ({ id, persona_id, title, text: "x", state: "pending" as const, proposed_at: "2026-12-03T10:00:00Z" });

type Notes = ReturnType<typeof note>[];

function open(suggestions: ReturnType<typeof suggestion>[] = []) {
  page.reset({});
  const store = new Store();
  store.now = () => noon;
  const said: string[] = [];
  const news = newcomerNews(store, (text) => void said.push(text));
  stops.push(store.subscribe(news), () => store.stopSnoozeTimer());
  const roster = (waiting: ReturnType<typeof suggestion>[]) =>
    store.setPersonas([{ id: "erlich", name: "Erlich", role: "host", suggestions: waiting }, { id: "dinesh", name: "Dinesh", role: "builder" }]);
  const notes = async (proposals: Notes) => {
    page.answers = { "/api/v1/snapshot/note-proposals": () => ({ status: 200, body: { as_of_seq: 1, proposals, limits: { per_persona: 5, total: 20 } } }) };
    await store.refreshProposals();
  };
  const load = () => store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  roster(suggestions);
  load();
  return { store, said, roster, notes };
}

test("what already waits when the page loads is not announced", async () => {
  const { said, notes } = open([suggestion("s1", "Add a logo")]);

  await notes([note("a", "dinesh", "Reviews")]);

  assert.deepEqual(said, []);
});

test("a new suggestion is announced once, in the host's name", () => {
  const { said, roster } = open();

  roster([suggestion("s1", "Add a logo.")]);
  roster([suggestion("s1", "Add a logo.")]);

  assert.deepEqual(said, ["Erlich suggests a goal: Add a logo."]);
});

test("a new note is announced once, with its author's name or without one", async () => {
  const { said, notes } = open();
  await notes([]);

  await notes([note("a", "dinesh", "Reviews")]);
  await notes([note("a", "dinesh", "Reviews")]);
  await notes([note("a", "dinesh", "Reviews"), note("b", "gone", "Deploys on Friday")]);

  assert.deepEqual(said, ["Dinesh has a note for you to accept: Reviews.", "A note waits for you to accept: Deploys on Friday."]);
});

test("a snoozed suggestion or note is not announced", async () => {
  const { store, said, roster, notes } = open();
  await notes([]);
  store.ingest(snoozedEvent("suggestion:s1"));
  store.ingest(snoozedEvent("note:a", 3));

  roster([suggestion("s1", "Add a logo")]);
  await notes([note("a", "dinesh", "Reviews")]);

  assert.deepEqual(said, []);
});
