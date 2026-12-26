import assert from "node:assert/strict";
import { test } from "node:test";

import type { NoteProposal, Thread } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, goal } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { noon, snoozedEvent } from "../testing/snoozekit.ts";
import { installPopovers, TestElement } from "../testing/testdom.ts";
import { mountInbox } from "./inbox.ts";
import { mountPersona } from "./persona.ts";
import { createRecordsNotes } from "./recordsnotes.ts";

const page = installPage();
const { fake } = page;
installPopovers();

class QuietEventSource {
  static readonly CLOSED = 2;
  readyState = 1;
  addEventListener() {}
  close() {
    this.readyState = QuietEventSource.CLOSED;
  }
}
(globalThis as unknown as { EventSource: typeof QuietEventSource }).EventSource = QuietEventSource;

const proposal = (id: string, extra: Partial<NoteProposal> = {}): NoteProposal => ({
  id, persona_id: "gilfoyle", run_id: "", title: `Note ${id}`, text: "Ask for a failing test first.", state: "pending", proposed_at: "2026-12-03T10:00:00Z", decided_at: null, record_id: "", reason: "", ...extra,
});

function storeWith(list: NoteProposal[]) {
  const store = new Store();
  store.now = () => noon;
  store.setPersonas([{ id: "gilfoyle", name: "Gilfoyle", role: "reviewer" }]);
  store.setCapabilities(["memory.accept", "memory.reject"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  store.proposals = list;
  return store;
}

function openInbox(list: NoteProposal[]) {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });
  const store = storeWith(list);
  const root = new TestElement("section", fake);
  const stop = mountInbox(root as unknown as HTMLElement, store);
  return { store, root, stop };
}

const titleOf = (root: TestElement) => root.find("h2").find((node) => node.id === "inbox-notes-title")!;

test("the Inbox has a Notes to accept section with a card for each pending proposal and the count in its heading", () => {
  const { root, stop } = openInbox([proposal("a"), proposal("b"), proposal("c", { state: "rejected", decided_at: "2026-12-03T11:00:00Z" })]);

  assert.equal(titleOf(root).textContent, "Notes to accept (2)");
  assert.equal(titleOf(root).hidden, false);
  assert.equal(root.find("li").filter((node) => node.className === "row note-card").length, 2);
  stop();
});

test("with no proposals the section is hidden and the Inbox still says nothing needs you", () => {
  const { root, stop } = openInbox([]);

  assert.equal(titleOf(root).hidden, true);
  assert.equal(root.find("div").find((node) => node.className.includes("empty-state"))!.hidden, false);
  stop();
});

test("a waiting note stops the Inbox from saying nothing needs you, and it is counted as a need", () => {
  const { root, store, stop } = openInbox([proposal("a")]);

  assert.equal(root.find("div").find((node) => node.className.includes("empty-state"))!.hidden, true);
  assert.equal(store.waitingCount, 1);
  assert.equal(store.attentionCount, 1);
  stop();
});

test("a proposal that arrives while the Inbox is open appears as a card without a reload", () => {
  const { root, store, stop } = openInbox([]);

  store.proposals = [proposal("a")];
  store.upsertPersona({ id: "gilfoyle", name: "Gilfoyle", role: "reviewer" });

  assert.equal(root.find("li").filter((node) => node.className === "row note-card").length, 1);
  assert.equal(titleOf(root).textContent, "Notes to accept (1)");
  stop();
});

test("the Records page lists the waiting notes and the last decided ones, an accepted one linking to its record", () => {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });
  const store = storeWith([
    proposal("a"),
    proposal("done", { state: "accepted", decided_at: "2026-12-03T11:00:00Z", record_id: "personas/gilfoyle/notes/20261203-100000-done" }),
    proposal("no", { state: "rejected", decided_at: "2026-12-03T12:00:00Z", reason: "Too vague." }),
  ]);
  const view = createRecordsNotes(store, () => null);
  const root = view.node as unknown as TestElement;

  assert.equal(root.hidden, false);
  assert.equal(root.find("h2")[0].textContent, "Notes to accept (1)");
  const decided = root.find("li").filter((node) => node.className === "row");
  assert.equal(decided.length, 2);
  assert.ok(decided[0].textContent.includes("Rejected: Too vague."));
  assert.equal(decided[1].find("a")[0].getAttribute("href"), "#/records/personas/gilfoyle/notes/20261203-100000-done");
  assert.ok(decided[1].textContent.includes("Accepted, now a note in Records."));
  view.close();
});

test("the Records section is hidden when there is nothing waiting and nothing decided", () => {
  const view = createRecordsNotes(storeWith([]), () => null);

  assert.equal((view.node as unknown as TestElement).hidden, true);
  view.close();
});

const headingTexts = (root: TestElement) => root.find("h2").filter((heading) => !heading.hidden).map((heading) => heading.textContent);
const snoozeLabels = (root: TestElement) => root.find("button").filter((button) => button.className === "snooze-button").map((button) => button.getAttribute("aria-label"));
const emptyHidden = (root: TestElement) => root.find("div").find((node) => node.className.includes("empty-state"))!.hidden;
const suggesting = { id: "erlich", name: "Erlich", role: "host", suggestions: [{ id: "s1", brief: "Add a logo", at: null }] };

test("Suggested goals follows Goals that need you, and the note cards have Snooze", () => {
  const { store, root, stop } = openInbox([proposal("a")]);
  store.goals = [goal("g1", { state: "proposed" })];
  store.upsertPersona(suggesting);

  const shown = headingTexts(root);
  assert.equal(shown.indexOf("Suggested goals (1)"), shown.indexOf("Goals that need you (1)") + 1);
  assert.ok(snoozeLabels(root).includes("Snooze Note a"));
  assert.ok(snoozeLabels(root).includes("Snooze Add a logo"));
  stop();
});

test("a suggestion alone stops the Inbox from saying nothing needs you, and once decided it is gone", () => {
  const { store, root, stop } = openInbox([]);
  store.upsertPersona(suggesting);
  assert.equal(emptyHidden(root), true);

  store.upsertPersona({ ...suggesting, suggestions: [] });

  assert.equal(emptyHidden(root), false);
  assert.ok(!headingTexts(root).some((text) => text.startsWith("Suggested goals")));
  stop();
});

test("a snoozed note and suggestion leave their sections and sit in the fold by name", () => {
  const { store, root, stop } = openInbox([proposal("a")]);
  store.upsertPersona(suggesting);

  store.ingest(snoozedEvent("note:a"));
  store.ingest(snoozedEvent("suggestion:s1", 3));

  assert.equal(root.find("li").filter((node) => node.className === "row note-card").length, 0);
  assert.equal(root.find("div").filter((node) => node.getAttribute("data-kind") === "suggestion").length, 0);
  assert.equal(titleOf(root).hidden, true);
  const fold = root.find("details")[0]!;
  assert.deepEqual(fold.find("li").map((row) => row.find("span")[0]!.textContent).sort(), ["Add a logo", "Note a"]);
  assert.equal(emptyHidden(root), false);
  store.stopSnoozeTimer();
  stop();
});

test("the Records page's note cards have no Snooze, and a snoozed note stays there", () => {
  page.reset({});
  const store = storeWith([proposal("a")]);
  store.ingest(snoozedEvent("note:a"));
  const view = createRecordsNotes(store, () => null);
  const root = view.node as unknown as TestElement;

  assert.equal(root.find("li").filter((node) => node.className === "row note-card").length, 1);
  assert.deepEqual(snoozeLabels(root), []);
  view.close();
  store.stopSnoozeTimer();
});

test("a persona's page says how many notes are to accept and links to the Inbox", async () => {
  const thread: Thread = {
    persona_id: "gilfoyle", role: "reviewer", conversation: "c1", live: false, live_run_id: "", chat: false, turn_running: false, background: [],
    context_tokens: 0, context_window: 0, suggestions: [], items: [],
  };
  page.reset({
    "/api/v1/snapshot/thread/": () => ({ status: 200, body: thread }),
    "/api/v1/snapshot/memory/": () => ({ status: 200, body: { persona_id: "gilfoyle", notes: [], log: [] } }),
  });
  const store = storeWith([proposal("a"), proposal("b"), proposal("c", { persona_id: "dinesh" })]);
  const host = new TestElement("section", fake);
  const stop = mountPersona(host as unknown as HTMLElement, store, "gilfoyle");
  await page.settle();

  const line = host.byId("persona-notes-waiting")!;
  assert.equal(line.hidden, false);
  assert.equal(line.textContent, "2 notes to accept");
  assert.equal(line.find("a")[0].getAttribute("href"), "#/inbox");
  store.proposals = [];
  store.upsertPersona({ id: "gilfoyle", name: "Gilfoyle", role: "reviewer" });
  await page.settle();
  assert.equal(line.hidden, true);
  stop();
});
