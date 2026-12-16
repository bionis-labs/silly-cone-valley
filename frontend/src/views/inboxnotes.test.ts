import assert from "node:assert/strict";
import { test } from "node:test";

import type { NoteProposal, Thread } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountInbox } from "./inbox.ts";
import { mountPersona } from "./persona.ts";
import { createRecordsNotes } from "./recordsnotes.ts";

const page = installPage();
const { fake } = page;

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
  assert.ok(root.textContent.includes("Nothing is written to the vault until you accept a note"));
  stop();
});

test("with no proposals the section is hidden and the Inbox still says nothing needs you", () => {
  const { root, stop } = openInbox([]);

  assert.equal(titleOf(root).hidden, true);
  assert.equal(root.find("div").find((node) => node.className.includes("empty-state"))!.hidden, false);
  stop();
});

test("a waiting note stops the Inbox from saying nothing needs you, but it is not counted as a need", () => {
  const { root, store, stop } = openInbox([proposal("a")]);

  assert.equal(root.find("div").find((node) => node.className.includes("empty-state"))!.hidden, true);
  assert.equal(store.waitingCount, 0, "a note is not one of the needs the notifications and the Floor count");
  assert.equal(store.attentionCount, 0);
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

test("a persona's page says how many notes are to accept and links to the Inbox", async () => {
  const thread: Thread = {
    persona_id: "gilfoyle", role: "reviewer", conversation: "c1", live: false, live_run_id: "", chat: false, turn_running: false,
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
