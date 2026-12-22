import assert from "node:assert/strict";
import { afterEach, test } from "node:test";

import { Store } from "../store.ts";
import { boardOf, deskOf, projectAt } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { noon, snoozedEvent } from "../testing/snoozekit.ts";
import { installPopovers, TestElement } from "../testing/testdom.ts";
import { createSuggestionCards } from "./suggestioncards.ts";

const page = installPage();
installPopovers();

type Control = TestElement & { value: string; disabled: boolean };
type Answer = () => { status: number; body: unknown };

const suggestions = [
  { id: "s1", brief: "Redo the header", at: null, from: "dinesh", project_id: "p2" },
  { id: "s2", brief: "Add a logo", at: null },
];

const stops: (() => void)[] = [];
afterEach(() => {
  for (const stop of stops.splice(0)) stop();
});

function open(options: { command?: Answer; phone?: boolean } = {}) {
  page.reset({ "/api/v1/commands": options.command ?? (() => ({ status: 200, body: { accepted: true, result: {} } })) });
  const store = new Store();
  store.now = () => noon;
  store.setPersonas([{ id: "erlich", name: "Erlich", role: "host", suggestions }, { id: "dinesh", name: "Dinesh", role: "builder" }]);
  store.setCapabilities(["suggestion.accept", "suggestion.dismiss"]);
  store.load(deskOf([]), null, { board: { ...boardOf([]), projects: [projectAt("p1", "Portfolio"), projectAt("p2", "Shop")] }, usage: {} as never, goals: [] });
  const away = new TestElement("h1", page.fake);
  away.setAttribute("tabindex", "-1");
  const cards = createSuggestionCards(store, { prefix: "t", away: () => away as unknown as HTMLElement, phone: options.phone === true });
  const root = cards.list as unknown as TestElement;
  page.body.append(away, root);
  cards.render();
  stops.push(store.subscribe(cards.render), () => store.stopSnoozeTimer());
  return { store, cards, root, away };
}

const cardsIn = (root: TestElement) => root.find("div").filter((node) => node.getAttribute("data-kind") === "suggestion");
const control = (root: TestElement, id: string) => root.byId(id) as Control;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, unknown> });

test("each card says who suggests it, the brief, the suggested project, Start goal, Dismiss and Snooze", () => {
  const { root, cards } = open();

  assert.equal(cards.render(), 2);
  const [asked, own] = cardsIn(root);
  assert.ok(asked!.textContent.includes("Dinesh asks Erlich for work"));
  assert.ok(asked!.textContent.includes("Redo the header"));
  assert.ok(own!.textContent.includes("Erlich suggests a goal"));
  assert.equal(control(root, "t-project-s1").value, "p2");
  assert.equal(control(root, "t-start-s1").disabled, false);
  assert.equal(control(root, "t-project-s2").value, "");
  assert.equal(control(root, "t-start-s2").disabled, true);
  assert.equal(control(root, "t-dismiss-s2").textContent, "Dismiss");
  assert.equal(root.find("button").find((button) => button.id === "snooze-suggestion-suggestion:s1-button")!.getAttribute("aria-label"), "Snooze Redo the header");
});

test("on the phone the Snooze button has a row of its own", () => {
  const { root } = open({ phone: true });

  assert.equal(root.find("div").filter((node) => node.className === "actions snooze-row").length, 2);
});

test("Start goal sends suggestion.accept with the chosen project, and Dismiss sends suggestion.dismiss", async () => {
  const { root } = open();
  const pick = control(root, "t-project-s2");
  pick.value = "p1";
  pick.fire("change");

  control(root, "t-start-s2").fire("click");
  control(root, "t-dismiss-s1").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [
    { type: "suggestion.accept", payload: { persona_id: "erlich", suggestion_id: "s2", project_id: "p1" } },
    { type: "suggestion.dismiss", payload: { persona_id: "erlich", suggestion_id: "s1" } },
  ]);
  control(root, "t-start-s2").fire("click");
  await page.settle();
  assert.equal(page.commands().length, 2, "an answered card waits to leave");
  assert.equal(control(root, "t-start-s2").getAttribute("aria-disabled"), "true");
});

test("a refusal shows beside the buttons and the card stays", async () => {
  const { root } = open({ command: () => ({ status: 409, body: { error: { code: "conflict", message: "that project is gone" } } }) });

  control(root, "t-start-s1").fire("click");
  await page.settle();

  const [card] = cardsIn(root);
  assert.equal(cardsIn(root).length, 2);
  assert.ok(card!.find("p").some((node) => node.getAttribute("role") === "alert" && node.textContent === "Not started. That project is gone."));
  assert.equal(control(root, "t-start-s1").getAttribute("aria-disabled"), null);
});

test("the chosen project and the focus survive a repaint caused by another event", () => {
  const { store, root } = open();
  const before = control(root, "t-project-s2");
  before.value = "p1";
  before.fire("change");
  before.focus();

  store.upsertPersona({ id: "dinesh", name: "Dinesh Chugtai", role: "builder" });

  const after = control(root, "t-project-s2");
  assert.notEqual(after, before, "the list was drawn again");
  assert.equal(after.value, "p1");
  assert.equal(page.fake.activeElement, after);
});

test("a snoozed suggestion leaves the list, and focus moves off its button", () => {
  const { store, root, cards, away } = open();
  control(root, "t-dismiss-s1").focus();

  store.ingest(snoozedEvent("suggestion:s1"));
  assert.equal(cards.render(), 1);
  assert.equal(root.byId("t-dismiss-s1"), null);
  assert.ok((page.fake.activeElement as TestElement).id.startsWith("t-"));

  store.ingest(snoozedEvent("suggestion:s2", 3));
  assert.equal(cards.render(), 0);
  assert.equal(page.fake.activeElement, away);
});

test("when a card leaves and the next one cannot be started yet, focus goes to its project select", () => {
  const { store, root } = open();
  control(root, "t-start-s1").focus();

  store.upsertPersona({ id: "erlich", name: "Erlich", role: "host", suggestions: [suggestions[1]!] });

  assert.equal(page.fake.activeElement, control(root, "t-project-s2"));
});

test("an answer refused by an ended session leaves the card's buttons usable", async () => {
  const { root } = open({ command: () => ({ status: 401, body: { error: { code: "unauthorized", message: "no session" } } }) });

  control(root, "t-start-s1").fire("click");
  await page.settle();

  assert.equal(control(root, "t-start-s1").getAttribute("aria-disabled"), null);
  assert.equal(control(root, "t-dismiss-s1").getAttribute("aria-disabled"), null);
});

test("each card's controls are named after their own suggestion", () => {
  const { root } = open();

  assert.equal(control(root, "t-start-s1").getAttribute("aria-label"), "Start goal: Redo the header");
  assert.equal(control(root, "t-dismiss-s2").getAttribute("aria-label"), "Dismiss: Add a logo");
  assert.equal(control(root, "t-project-s2").getAttribute("aria-label"), "Project for this goal: Add a logo");
});

for (const phone of [false, true]) {
  test(`an answer is announced once, on the ${phone ? "phone" : "Mac"}`, async () => {
    const { root } = open({ phone });
    const said: string[] = [];
    Object.defineProperty(page.region, "textContent", { configurable: true, get: () => said.at(-1) ?? "", set: (text: string) => void (text !== "" && said.push(text)) });

    control(root, "t-start-s1").fire("click");
    control(root, "t-start-s1").fire("click");
    await page.settle();
    control(root, "t-dismiss-s2").fire("click");
    await page.settle();
    delete (page.region as unknown as { textContent?: string }).textContent;

    assert.deepEqual(said, ["Goal started: Redo the header.", "Suggestion dismissed: Add a logo."]);
  });
}

test("a refused answer is not announced", async () => {
  const { root } = open({ command: () => ({ status: 409, body: { error: { code: "conflict", message: "that project is gone" } } }) });

  control(root, "t-start-s1").fire("click");
  await page.settle();

  assert.equal(page.region.textContent, "");
});
