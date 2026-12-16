import assert from "node:assert/strict";
import { test } from "node:test";

import type { NoteProposal } from "./api.ts";
import { decodeEvent } from "./events.ts";
import {
  acceptedText,
  decidedLine,
  decidedOf,
  decisionFailure,
  leftWaitingNote,
  pendingOf,
  proposalsScope,
  proposalsHelp,
  proposalsSavedText,
  reasonCount,
  rejectedText,
  titleOf,
  oneLine,
  toAcceptText,
} from "./proposalsmodel.ts";
import { Store } from "./store.ts";
import { installPage } from "./testing/pageenv.ts";

const page = installPage();

const proposal = (id: string, extra: Partial<NoteProposal> = {}): NoteProposal => ({
  id, persona_id: "gilfoyle", run_id: "", title: "Reviews", text: "x", state: "pending", proposed_at: "2026-12-03T10:00:00Z", decided_at: null, record_id: "", reason: "", ...extra,
});

test("pending proposals are filtered by persona and sorted oldest first, and decided ones newest first", () => {
  const list = [
    proposal("b", { proposed_at: "2026-12-03T11:00:00Z" }),
    proposal("a"),
    proposal("c", { persona_id: "dinesh" }),
    proposal("d", { state: "accepted", decided_at: "2026-12-03T12:00:00Z" }),
    proposal("e", { state: "rejected", decided_at: "2026-12-03T13:00:00Z" }),
  ];

  assert.deepEqual(pendingOf(list).map((p) => p.id), ["a", "c", "b"]);
  assert.deepEqual(pendingOf(list, "gilfoyle").map((p) => p.id), ["a", "b"]);
  assert.deepEqual(decidedOf(list).map((p) => p.id), ["e", "d"]);
});

test("the words count one note and many, and never show a hidden character", () => {
  assert.equal(toAcceptText(1), "1 note to accept");
  assert.equal(toAcceptText(3), "3 notes to accept");
  assert.equal(leftWaitingNote(0), "");
  assert.equal(leftWaitingNote(1), "1 note is still to accept and stays there until you decide.");
  assert.equal(leftWaitingNote(2), "2 notes are still to accept and stay there until you decide.");
  assert.equal(titleOf({ title: "a‮b" }), "a<U+202E>b");
  assert.equal(acceptedText("a‮b"), "Accepted “a<U+202E>b”. It is now a note in Records.");
  assert.equal(rejectedText("t"), "Rejected “t”. Nothing was written.");
  assert.equal(decidedLine(proposal("x", { state: "rejected", reason: "no‮" })), "Rejected: no<U+202E>");
  assert.equal(decidedLine(proposal("x", { state: "rejected" })), "Rejected.");
  assert.equal(decidedLine(proposal("x", { state: "accepted" })), "Accepted, now a note in Records.");
  assert.equal(reasonCount("héé"), "3 of 300 characters");
});

test("the switch's help says what changes in each state, and that a remembered choice comes back", () => {
  assert.match(proposalsHelp("Dinesh", true, true), /waits in your Inbox as a proposal/);
  assert.match(proposalsHelp("Dinesh", false, true), /saved at once/);
  assert.match(proposalsHelp("Dinesh", true, false), /switched off.*turning notes on again restores it.*waits in your Inbox.*stay waiting/);
  assert.match(proposalsHelp("Dinesh", false, false), /turning notes on again restores it.*saved at once/);
  assert.match(proposalsScope("Dinesh"), /only the notes Dinesh saves with the memory tool.*task note or a blocker, still reaches their recall\..*Claude Code's own memory follows your Claude settings and is not held\.$/);
  assert.equal(oneLine("a\tb\nc"), "a b c");
  assert.equal([...oneLine("😀".repeat(400))].length, 300);
  assert.equal(proposalsSavedText("Dinesh", true), "Dinesh's new notes will wait for you.");
  assert.equal(proposalsSavedText("Dinesh", false), "Dinesh's new notes are saved at once.");
});

test("a conflict and a missing note read as plain sentences, anything else passes through", () => {
  assert.equal(decisionFailure("conflict", "conflict: This note was accepted, so it cannot be rejected."), "This note was accepted, so it cannot be rejected.");
  assert.match(decisionFailure("not_found", "x"), /no longer waiting/);
  assert.equal(decisionFailure("internal", "The vault is blocked."), "The vault is blocked.");
});

test("the client knows the three events and refuses a shape that is wrong", () => {
  const at = "2026-12-03T10:00:00Z";
  assert.ok(decodeEvent({ seq: 1, type: "memory.proposed", v: 1, at, data: { proposal_id: "p", persona_id: "gilfoyle", run_id: "", title: "t" } }));
  assert.ok(decodeEvent({ seq: 2, type: "memory.accepted", v: 1, at, data: { proposal_id: "p", persona_id: "gilfoyle", record_id: "personas/gilfoyle/notes/x" } }));
  assert.ok(decodeEvent({ seq: 3, type: "memory.rejected", v: 1, at, data: { proposal_id: "p", persona_id: "gilfoyle", reason: "" } }));
  assert.ok(decodeEvent({ seq: 4, type: "persona.memory_set", v: 1, at, data: { persona_id: "gilfoyle", notes_enabled: true, proposals: true } }));
  assert.throws(() => decodeEvent({ seq: 5, type: "memory.accepted", v: 1, at, data: { proposal_id: "p", persona_id: "gilfoyle", record_id: 3 } }), /record_id is not a string/);
});

test("a proposal event makes the store read the list again, and an older answer never replaces a newer one", async () => {
  const answers: { as_of_seq: number; proposals: NoteProposal[] }[] = [
    { as_of_seq: 10, proposals: [proposal("a")] },
    { as_of_seq: 12, proposals: [proposal("a"), proposal("b")] },
  ];
  let served = 0;
  page.reset({ "/api/v1/snapshot/note-proposals": () => ({ status: 200, body: { ...answers[Math.min(served++, 1)], limits: { per_persona: 20, total: 100 } } }) });
  const store = new Store();
  store.setPersonas([{ id: "gilfoyle", name: "Gilfoyle", role: "reviewer" }]);
  assert.deepEqual(pendingOf(store.proposals ?? []), []);

  store.ingest(decodeEvent({ seq: 1, type: "memory.proposed", v: 1, at: "2026-12-03T10:00:00Z", data: { proposal_id: "a", persona_id: "gilfoyle", run_id: "", title: "t" } })!);
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.deepEqual(pendingOf(store.proposals ?? []).map((p) => p.id), ["a"]);

  store.ingest(decodeEvent({ seq: 2, type: "memory.accepted", v: 1, at: "2026-12-03T10:00:00Z", data: { proposal_id: "a", persona_id: "gilfoyle", record_id: "personas/gilfoyle/notes/x" } })!);
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.deepEqual(pendingOf(store.proposals ?? []).map((p) => p.id), ["a", "b"]);
  assert.equal(served, 2);
});
