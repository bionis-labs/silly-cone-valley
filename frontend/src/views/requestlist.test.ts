import assert from "node:assert/strict";
import { test } from "node:test";

import type { Run } from "../api.ts";
import { parseConfirmation } from "../confirmmodel.ts";
import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
import { confirmationWire, parked } from "../testing/confirmkit.ts";
import { approval, deskOf, run, team } from "../testing/floorkit.ts";
import { TestElement } from "../testing/testdom.ts";
import { createRequestList } from "./requestlist.ts";

const page = installPage();
const roster = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder\ngilfoyle\tGilfoyle\tbuilder");
const two = [run("r1", "dinesh", { approvals: [approval("a1"), approval("a2")] }), run("r2", "gilfoyle", { approvals: [approval("g1")] })];

function open(runs: Run[] = two) {
  page.reset({ "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: {} } }) });
  page.fake.activeElement = null;
  const store = new Store();
  store.setPersonas(roster);
  const load = (next: Run[]) => store.load(deskOf(next), null);
  load(runs);
  const away = new TestElement("h2", page.fake);
  const list = createRequestList(store, { away: () => away as unknown as HTMLElement });
  const element = list.element as unknown as TestElement;
  const cards = () => element.find("article");
  const ids = () => cards().map((card) => card.getAttribute("data-approval"));
  const cardOf = (id: string) => cards().find((card) => card.getAttribute("data-approval") === id)!;
  const headingOf = (id: string) => cardOf(id).find("h3")[0];
  const allow = (id: string) => cardOf(id).find("button").find((button) => button.textContent === "Allow once")!;
  return { store, list, element, away, load, cards, ids, cardOf, headingOf, allow };
}

test("a person with two requests shows two cards and nobody else's", () => {
  const h = open();
  assert.equal(h.list.render("dinesh"), 2);
  assert.deepEqual(h.ids(), ["a1", "a2"]);
  assert.equal(h.element.hidden, false);
  h.list.stop();
});

test("a change to something else keeps the same card, the typed note and the focus", () => {
  const h = open();
  h.list.render("dinesh");
  const card = h.cardOf("a1");
  const note = card.find("textarea")[0];
  note.value = "only this once";
  note.focus();
  h.load([two[0], run("r2", "gilfoyle", { approvals: [] })]);
  h.list.render("dinesh");
  assert.equal(h.cardOf("a1"), card);
  assert.equal(note.value, "only this once");
  assert.equal(page.fake.activeElement, note);
  h.list.stop();
});

test("a card answered elsewhere leaves, and focus inside it moves to the next card and then away", () => {
  const h = open();
  h.list.render("dinesh");
  h.cardOf("a1").find("textarea")[0].focus();
  h.load([run("r1", "dinesh", { approvals: [approval("a2")] })]);
  assert.equal(h.list.render("dinesh"), 1);
  assert.deepEqual(h.ids(), ["a2"]);
  assert.equal(page.fake.activeElement, h.headingOf("a2"));
  h.load([]);
  assert.equal(h.list.render("dinesh"), 0);
  assert.equal(page.fake.activeElement, h.away);
  assert.equal(h.element.hidden, true);
  h.list.stop();
});

test("after a decision the focus goes to the next card, then away", async () => {
  const h = open();
  h.list.render("dinesh");
  h.allow("a1").fire("click");
  await page.settle();
  assert.equal(page.fake.activeElement, h.headingOf("a2"));
  assert.equal(h.headingOf("a2").getAttribute("tabindex"), "-1");
  h.load([run("r1", "dinesh", { approvals: [approval("a2")] })]);
  h.list.render("dinesh");
  h.allow("a2").fire("click");
  await page.settle();
  assert.equal(page.fake.activeElement, h.away);
  h.list.stop();
});

test("a decision does not take the focus from somewhere else", async () => {
  const h = open();
  h.list.render("dinesh");
  const elsewhere = new TestElement("input", page.fake);
  h.allow("a1").fire("click");
  elsewhere.focus();
  await page.settle();
  assert.equal(page.fake.activeElement, elsewhere);
  h.list.stop();
});

test("switching person replaces the cards without moving the focus, and nobody empties the list", () => {
  const h = open();
  h.list.render("dinesh");
  h.cardOf("a1").find("textarea")[0].focus();
  h.list.render("gilfoyle");
  assert.deepEqual(h.ids(), ["g1"]);
  assert.notEqual(page.fake.activeElement, h.away);
  assert.equal(h.list.render(null), 0);
  assert.equal(h.cards().length, 0);
  assert.equal(h.element.hidden, true);
  h.list.stop();
});

test("the expiry timer runs only while there are cards", (t) => {
  const live = new Set<number>();
  let made = 0;
  t.mock.method(window, "setInterval", () => {
    live.add((made += 1));
    return made;
  });
  t.mock.method(window, "clearInterval", (id: number) => void live.delete(id));
  const h = open();
  h.list.render("erlich");
  assert.equal(live.size, 0);
  h.list.render("dinesh");
  h.list.render("dinesh");
  assert.equal(live.size, 1);
  h.list.render(null);
  assert.equal(live.size, 0);
  h.list.render("dinesh");
  h.list.stop();
  assert.equal(live.size, 0);
});

test("a request that already waits for a confirmation is not shown twice", () => {
  const h = open();
  h.store.confirmations = { asOfSeq: 1, open: [{ id: "c1", approvalId: "a1", personaId: "dinesh", command: "approval.decide", text: "Push.", state: "open" } as never], recent: [] };
  assert.equal(h.list.render("dinesh"), 1);
  assert.deepEqual(h.ids(), ["a2"]);
  h.list.stop();
});

test("cards fold only where the owner of the list asks for it", () => {
  const h = open();
  h.list.render("dinesh");
  assert.equal(h.element.find("button").some((button) => button.className === "fold-bar"), false);
  h.list.stop();
  const folding = createRequestList(h.store, { folding: true, away: () => null });
  folding.render("dinesh");
  assert.equal((folding.element as unknown as TestElement).find("button").filter((button) => button.className === "fold-bar").length, 2);
  folding.stop();
});

async function pressUntilConfirmation(h: ReturnType<typeof open>, label: string) {
  const extra = { command: "approval.decide", text: "Push.", persona_id: "dinesh", approval_id: "a1" };
  page.answers["/api/v1/commands"] = () => (JSON.parse(page.calls.at(-1)!.body).type === "approval.decide" ? parked(extra)() : { status: 200, body: { accepted: true, result: {} } });
  page.answers["/api/v1/snapshot/confirmations"] = () => ({ status: 200, body: { as_of_seq: 2, open: [], recent: [] } });
  h.store.confirmations = { asOfSeq: 1, open: [], recent: [] };
  h.store.subscribe(() => void h.list.render("dinesh"));
  h.list.render("dinesh");
  h.cardOf("a1").find("textarea")[0].value = "only this once";
  h.cardOf("a1").find("button").find((button) => button.textContent === label)!.fire("click");
  await page.settle();
  h.store.confirmations = { asOfSeq: 1, open: [parseConfirmation(confirmationWire(extra))!], recent: [] };
  const count = h.list.render("dinesh");
  const dialog = page.body.find("dialog")[0];
  const answer = async (text: string) => {
    dialog.find("button").find((button) => button.textContent === text)!.fire("click");
    await page.settle();
  };
  return { count, answer };
}

test("while a confirmation is open the request's card is hidden and leaves the count, and Allow keeps that card and moves on", async () => {
  const h = open();
  h.list.render("dinesh");
  const card = h.cardOf("a1");
  const { count, answer } = await pressUntilConfirmation(h, "Allow once");
  assert.equal(h.cardOf("a1"), card);
  assert.equal(card.hidden, true);
  assert.equal(count, 1);
  await answer("Allow");
  assert.equal(h.cardOf("a1"), card);
  assert.equal(h.allow("a1").disabled, true);
  assert.equal(page.fake.activeElement, h.headingOf("a2"));
  h.list.stop();
});

test("Deny in the confirmation brings the same card back with its note and buttons that work", async () => {
  const h = open();
  h.list.render("dinesh");
  const card = h.cardOf("a1");
  const { answer } = await pressUntilConfirmation(h, "Allow once");
  await answer("Deny");
  assert.equal(h.cardOf("a1"), card);
  assert.equal(card.hidden, false);
  assert.equal(card.find("textarea")[0].value, "only this once");
  assert.equal(h.allow("a1").disabled, false);
  h.list.stop();
});

test("a late answer leaves the focus in the note being typed on another card", async () => {
  const h = open();
  h.list.render("dinesh");
  h.allow("a1").fire("click");
  const note = h.cardOf("a2").find("textarea")[0];
  note.focus();
  await page.settle();
  assert.equal(page.fake.activeElement, note);
  h.list.stop();
});

test("a late answer for a person no longer shown leaves the focus where it is", async () => {
  const h = open();
  h.list.render("dinesh");
  h.allow("a1").fire("click");
  h.list.render("gilfoyle");
  page.fake.activeElement = null;
  await page.settle();
  assert.equal(page.fake.activeElement, null);
  h.list.stop();
});

test("a paused list stops its timer, keeps its cards and starts the timer again when it is drawn", (t) => {
  const live = new Set<number>();
  let made = 0;
  t.mock.method(window, "setInterval", () => {
    live.add((made += 1));
    return made;
  });
  t.mock.method(window, "clearInterval", (id: number) => void live.delete(id));
  const h = open();
  h.list.render("dinesh");
  const card = h.cardOf("a1");
  h.list.pause();
  assert.equal(live.size, 0);
  h.list.render("dinesh");
  assert.equal(live.size, 1);
  assert.equal(h.cardOf("a1"), card);
  h.list.stop();
});
