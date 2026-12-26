import assert from "node:assert/strict";
import { test } from "node:test";

import type { NoteProposal } from "../api.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createNoteCards } from "./notecards.ts";

const page = installPage();
const { region, fake } = page;

type Control = TestElement & { value: string; disabled: boolean };

const proposal = (id: string, extra: Partial<NoteProposal> = {}): NoteProposal => ({
  id, persona_id: "gilfoyle", run_id: "run-1", title: "Reviews", text: "Ask for a failing test first.", state: "pending",
  proposed_at: "2026-12-03T10:00:00Z", decided_at: null, record_id: "", reason: "", ...extra,
});

type Answer = () => { status: number; body: unknown };

function open(list: NoteProposal[], options: { capabilities?: string[]; command?: Answer; after?: NoteProposal[]; fallback?: () => HTMLElement | null } = {}) {
  let current = options.after ?? [];
  page.reset({
    "/api/v1/commands": options.command ?? (() => ({ status: 200, body: { accepted: true, result: {} } })),
    "/api/v1/snapshot/note-proposals": () => ({ status: 200, body: { as_of_seq: 50, proposals: current, limits: { per_persona: 20, total: 100 } } }),
  });
  const store = new Store();
  store.setPersonas([{ id: "gilfoyle", name: "Gilfoyle", role: "reviewer" }]);
  store.setCapabilities(options.capabilities ?? ["memory.accept", "memory.reject"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  store.proposals = list;
  const cards = createNoteCards(store, options.fallback ?? (() => null), "t");
  const root = cards.list as unknown as TestElement;
  cards.render();
  return { store, cards, root, set: (next: NoteProposal[]) => void (current = next) };
}

const cardsIn = (root: TestElement) => root.find("li").filter((node) => node.className === "row note-card");
const control = (root: TestElement, id: string) => root.byId(id) as Control;
const sent = () => page.commands().map((call) => ({ ...(JSON.parse(call.body) as { type: string; payload: Record<string, unknown> }), key: call.key }));

test("a pending proposal is a card with the persona, the title, the full text, a reason field and both buttons", () => {
  const { root, cards } = open([proposal("a")]);

  assert.equal(cards.render(), 1);
  const [card] = cardsIn(root);
  assert.equal(card.find("h3")[0].textContent, "Reviews");
  assert.ok(card.textContent.includes("Gilfoyle proposed this"));
  assert.ok(card.textContent.includes("Ask for a failing test first."));
  assert.equal(card.find("a")[0].getAttribute("href"), "#/team/gilfoyle");
  assert.equal(control(root, "t-a-accept").textContent, "Accept");
  assert.equal(control(root, "t-a-accept").getAttribute("aria-label"), "Accept the note Reviews from Gilfoyle");
  assert.equal(control(root, "t-a-reject").getAttribute("aria-label"), "Reject the note Reviews from Gilfoyle");
  assert.equal(root.find("label").find((label) => label.getAttribute("for") === "t-a-reason")?.textContent, "Reason for rejecting (optional, one line)");
});

test("Accept is described by the note's own text, so a screen reader hears what it accepts", () => {
  const { root } = open([proposal("a")]);

  const target = control(root, "t-a-accept").getAttribute("aria-describedby")!;
  assert.equal(root.byId(target)?.textContent.includes("Ask for a failing test first."), true);
});

test("decided proposals are not cards and the cards come oldest first", () => {
  const { root } = open([
    proposal("late", { proposed_at: "2026-12-03T11:00:00Z", title: "Later" }),
    proposal("done", { state: "accepted", decided_at: "2026-12-03T10:30:00Z", record_id: "personas/gilfoyle/notes/x" }),
    proposal("early", { title: "Earlier" }),
  ]);

  assert.deepEqual(cardsIn(root).map((card) => card.find("h3")[0].textContent), ["Earlier", "Later"]);
});

test("hostile text is shown inert: hidden marks are spelled out and markup is plain text", () => {
  const { root } = open([proposal("a", { title: "Re‮views", text: "Do this<img src=x onerror=alert(1)>\n\nand‮that​" })]);

  const [card] = cardsIn(root);
  assert.equal(card.find("h3")[0].textContent, "Re<U+202E>views");
  assert.equal(card.find("img").length, 0, "no element is made from the text");
  assert.ok(card.textContent.includes("<img src=x onerror=alert(1)>"));
  assert.ok(card.textContent.includes("<U+202E>"));
  assert.ok(card.textContent.includes("<U+200B>"));
});

test("Accept sends exactly memory.accept, announces it and reads the list again", async () => {
  const { root, set } = open([proposal("a")]);
  set([proposal("a", { state: "accepted", decided_at: "2026-12-03T10:05:00Z", record_id: "personas/gilfoyle/notes/x" })]);

  control(root, "t-a-accept").fire("click");
  await page.settle();

  assert.deepEqual(sent().map(({ type, payload }) => ({ type, payload })), [{ type: "memory.accept", payload: { proposal_id: "a" } }]);
  assert.equal(region.textContent, "Accepted “Reviews”. It is now a note in Records.");
  assert.ok(page.calls.some((call) => call.path === "/api/v1/snapshot/note-proposals"));
  assert.equal(cardsIn(root).length, 0, "the card is gone once the list says it is decided");
});

test("Reject sends the trimmed reason and announces that nothing was written", async () => {
  const { root } = open([proposal("a")]);
  control(root, "t-a-reason").value = "  Too vague.  ";
  control(root, "t-a-reason").fire("input");

  control(root, "t-a-reject").fire("click");
  await page.settle();

  assert.deepEqual(sent().map(({ type, payload }) => ({ type, payload })), [{ type: "memory.reject", payload: { proposal_id: "a", reason: "Too vague." } }]);
  assert.equal(region.textContent, "Rejected “Reviews”. Nothing was written.");
});

test("a second click while the first is working sends nothing, and the buttons stay focusable with aria-disabled", async () => {
  const { root } = open([proposal("a")]);
  control(root, "t-a-accept").focus();

  control(root, "t-a-accept").fire("click");
  assert.equal(control(root, "t-a-accept").getAttribute("aria-disabled"), "true");
  assert.equal(control(root, "t-a-reject").getAttribute("aria-disabled"), "true");
  assert.equal(control(root, "t-a-accept").disabled, false, "a working button is not disabled, so focus is not lost");
  assert.equal(fake.activeElement, control(root, "t-a-accept"));
  control(root, "t-a-accept").fire("click");
  await page.settle();

  assert.equal(sent().length, 1);
});

test("after a card is accepted the focus lands on the next card's Accept", async () => {
  const { root, set } = open([proposal("a"), proposal("b", { title: "Other", proposed_at: "2026-12-03T10:05:00Z" })]);
  set([proposal("b", { title: "Other", proposed_at: "2026-12-03T10:05:00Z" })]);
  control(root, "t-a-accept").focus();

  control(root, "t-a-accept").fire("click");
  await page.settle();

  assert.equal(cardsIn(root).length, 1);
  assert.equal(fake.activeElement, control(root, "t-b-accept"));
});

test("after the last card is decided the focus goes to the fallback heading", async () => {
  const heading = new TestElement("h1", fake);
  const { root } = open([proposal("a")], { fallback: () => heading as unknown as HTMLElement });
  control(root, "t-a-reject").focus();

  control(root, "t-a-reject").fire("click");
  await page.settle();

  assert.equal(cardsIn(root).length, 0);
  assert.equal(fake.activeElement, heading);
});

test("a disabled element cannot take the focus", () => {
  const { root } = open([proposal("a")], { capabilities: [] });
  const before = fake.activeElement;

  control(root, "t-a-accept").focus();

  assert.equal(fake.activeElement, before);
});

test("a failure is said once, in the card's alert, and not announced a second time", async () => {
  const { root } = open([proposal("a")], { command: () => ({ status: 500, body: { error: { code: "internal", message: "The vault is blocked." } } }) });

  control(root, "t-a-accept").fire("click");
  await page.settle();

  assert.equal(cardsIn(root)[0].find("p").filter((node) => node.getAttribute("role") === "alert").length, 1);
  assert.equal(region.textContent, "");
});

test("a failed accept says so beside the card, keeps the card, and the retry uses the same key", async () => {
  let failing = true;
  const { root } = open([proposal("a")], { command: () => (failing ? { status: 500, body: { error: { code: "internal", message: "The vault is blocked." } } } : { status: 200, body: { accepted: true, result: {} } }) });

  control(root, "t-a-accept").fire("click");
  await page.settle();

  const [card] = cardsIn(root);
  assert.ok(card.textContent.includes("Not accepted. The vault is blocked."));
  assert.equal(card.find("p").find((node) => node.getAttribute("role") === "alert")?.textContent, "Not accepted. The vault is blocked.");
  failing = false;
  control(root, "t-a-accept").fire("click");
  await page.settle();
  const keys = sent().map((call) => call.key);
  assert.equal(keys.length, 2);
  assert.equal(keys[0], keys[1], "a retry of the same action reuses its key");
  assert.notEqual(keys[0], "");
});

test("a refusal reads as the engine's own sentence and refreshes the list", async () => {
  const { root } = open([proposal("a")], { after: [proposal("a")], command: () => ({ status: 409, body: { error: { code: "conflict", message: "This note was already written to the vault by an accept that did not finish. Accept it to finish, because it is not deleted from the vault." } } }) });

  control(root, "t-a-accept").fire("click");
  await page.settle();

  assert.ok(root.textContent.includes("Accept it to finish"));
  assert.ok(page.calls.some((call) => call.path === "/api/v1/snapshot/note-proposals"));
});

test("without the capability both buttons are disabled and the card says why", () => {
  const { root } = open([proposal("a")], { capabilities: [] });

  assert.equal(control(root, "t-a-accept").disabled, true);
  assert.equal(control(root, "t-a-reject").disabled, true);
  assert.ok(root.textContent.includes("This engine cannot decide notes."));
});

test("what was typed in the reason field survives a redraw", () => {
  const { root, cards, store } = open([proposal("a"), proposal("b", { title: "Other" })]);
  control(root, "t-a-reason").value = "Maybe later";
  control(root, "t-a-reason").fire("input");

  store.proposals = [...(store.proposals ?? []), proposal("c", { title: "Third" })];
  cards.render();

  assert.equal(control(root, "t-a-reason").value, "Maybe later");
  assert.equal(cardsIn(root).length, 3);
});

test("the reason is kept to one line and 2000 characters counted as people count them", () => {
  const { root } = open([proposal("a")]);

  control(root, "t-a-reason").value = `x\ty${"😀".repeat(2100)}`;
  control(root, "t-a-reason").fire("input");

  assert.equal([...control(root, "t-a-reason").value].length, 2000);
  assert.equal(control(root, "t-a-reason").value.startsWith("x y"), true);
  assert.equal(root.byId("t-a-reason-count")?.textContent, "2000 of 2000 characters");
});

test("a decision refused by an ended session leaves the card's buttons usable", async () => {
  const { root } = open([proposal("a")], { command: () => ({ status: 401, body: { error: { code: "unauthorized", message: "no session" } } }) });

  control(root, "t-a-accept").fire("click");
  await page.settle();

  assert.equal(control(root, "t-a-accept").textContent, "Accept");
  assert.equal(control(root, "t-a-accept").getAttribute("aria-disabled"), null);
});
