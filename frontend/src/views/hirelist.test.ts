import assert from "node:assert/strict";
import { test } from "node:test";

import type { Hirable, Persona } from "../api.ts";
import { bustUrl } from "../bust.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { withCanvases } from "../testing/canvas.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { createHireList } from "./hirelist.ts";

const page = installPage();
const { fake, region } = page;

const host: Persona = { id: "erlich", name: "Erlich", role: "host" };
const away: Hirable[] = [
  { id: "richard", name: "Richard", role: "architect", dismissed: true },
  { id: "dinesh", name: "Dinesh", role: "builder", dismissed: false },
  { id: "gilfoyle", name: "Gilfoyle", role: "reviewer", dismissed: false },
];

type Button = TestElement & { disabled: boolean };

function open(options: { people?: Persona[]; hirable?: Hirable[]; can?: boolean; answer?: () => { status: number; body: unknown } } = {}) {
  page.reset({ "/api/v1/commands": options.answer ?? (() => ({ status: 200, body: { result: { id: "dinesh", name: "Dinesh", role: "builder" } } })) });
  const store = new Store();
  store.setPersonas(options.people ?? [host]);
  store.setHirable(options.hirable ?? away);
  store.setCapabilities(options.can === false ? [] : ["persona.hire"]);
  let fallbackFocused = 0;
  const fallback = new TestElement("h2", fake);
  fallback.addEventListener("focus", () => void fallbackFocused++);
  const list = createHireList(store, "test", () => fallback as unknown as HTMLElement);
  const root = list.root as unknown as TestElement;
  store.subscribe(list.render);
  list.render();
  return { store, list, root, fallback, focused: () => fallbackFocused };
}

const cards = (root: TestElement) => root.find("li").filter((node) => node.getAttribute("data-persona-id") !== null);
const button = (root: TestElement, id: string) => root.byId(`hire-test-${id}`) as Button;
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, string> });

test("the list shows the people sent home first, then the people never hired, each with a bust, a name, a role, a line and a verb-first Hire button", () => {
  const { root } = open();

  assert.deepEqual(cards(root).map((card) => card.getAttribute("data-persona-id")), ["richard", "dinesh", "gilfoyle"]);
  const dinesh = cards(root)[1];
  assert.equal(dinesh.find("h3")[0].textContent, "Dinesh");
  assert.equal(dinesh.find("img").length, 1);
  assert.equal(dinesh.find("img")[0].getAttribute("alt"), "");
  assert.ok(dinesh.textContent.includes("Builder"));
  assert.ok(dinesh.textContent.includes("Builders write code in a task's own git worktree, or in place in a folder."));
  assert.equal(button(root, "dinesh").textContent, "Hire Dinesh");
  assert.equal(cards(root)[1].getAttribute("data-sent-home"), "false");
});

test("only the first Hire button is primary, like the first candidate on the Inbox card", () => {
  const { root } = open();

  assert.deepEqual(cards(root).map((card) => card.find("button")[0].className), ["primary", "", ""]);
});

test("someone sent home says so in words and keeps their name and the promise that their memory is kept", () => {
  const { root } = open();
  const richard = cards(root)[0];

  assert.equal(richard.getAttribute("data-sent-home"), "true");
  assert.ok(richard.textContent.includes("Sent home"));
  assert.ok(richard.textContent.includes("Their history and memory are kept."));
  assert.equal(button(root, "richard").textContent, "Hire Richard");
});

test("a card is a plain element with the persona id in a data attribute, so a later drag can pick it up", () => {
  const { root } = open();

  for (const card of cards(root)) assert.equal(card.tag, "li");
  assert.deepEqual(cards(root).map((card) => card.getAttribute("data-persona-id")), ["richard", "dinesh", "gilfoyle"]);
});

test("a name that looks like markup stays text", () => {
  const { root } = open({ hirable: [{ id: "dinesh", name: "<img src=x onerror=alert(1)>", role: "builder", dismissed: false }] });

  assert.equal(root.find("img").filter((node) => node.getAttribute("src") === "x").length, 0);
  assert.ok(root.textContent.includes("<img src=x onerror=alert(1)>"));
});

test("Hire sends persona.hire for that person, announces them politely and the card goes", async () => {
  const { root, store } = open();

  button(root, "dinesh").fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.hire", payload: { persona_id: "dinesh" } }]);
  assert.equal(region.textContent, "Dinesh is on the floor.");
  assert.deepEqual(cards(root).map((card) => card.getAttribute("data-persona-id")), ["richard", "gilfoyle"]);
  assert.equal(store.personaOf("dinesh")?.name, "Dinesh");
});

test("bringing someone back says they are back on the floor", async () => {
  const { root } = open({ answer: () => ({ status: 200, body: { result: { id: "richard", name: "Richard", role: "architect" } } }) });

  button(root, "richard").fire("click");
  await page.settle();

  assert.equal(region.textContent, "Richard is back on the floor.");
});

test("the engine's refusal appears beside the card and in the live region, and the button works again", async () => {
  const { root } = open({ answer: () => ({ status: 409, body: { error: { code: "conflict", message: "The office has no free desk." } } }) });

  button(root, "dinesh").fire("click");
  await page.settle();

  const card = cards(root)[1];
  const failure = card.find("p").find((node) => node.className === "field-error")!;
  assert.equal(failure.textContent, "The office has no free desk.");
  assert.equal(button(root, "dinesh").getAttribute("aria-describedby"), failure.id);
  assert.equal(region.textContent, "The office has no free desk.");
  assert.equal(button(root, "dinesh").getAttribute("aria-disabled"), null);
  assert.equal(cards(root).length, 3, "nobody was hired");
  for (const other of cards(root).filter((other) => other !== card)) assert.equal(other.find("p").filter((node) => node.className === "field-error").length, 0, "the refusal sits on its own card");
});

test("a second click while the hire is running sends nothing more, and the button says it is working without losing focus", async () => {
  let release: () => void = () => {};
  const { root } = open();
  page.gate = new Promise((resolve) => void (release = resolve));
  button(root, "dinesh").focus();

  button(root, "dinesh").fire("click");
  assert.equal(button(root, "dinesh").textContent, "Hiring…");
  assert.equal(button(root, "dinesh").getAttribute("aria-disabled"), "true");
  assert.equal(fake.activeElement?.id, "hire-test-dinesh");
  button(root, "dinesh").fire("click");
  release();
  await page.settle();

  assert.equal(sent().length, 1);
});

test("an engine that says the person is already on the floor is shown as it said it", async () => {
  const { root } = open({ answer: () => ({ status: 409, body: { error: { code: "conflict", message: "Dinesh is already on the floor." } } }) });

  button(root, "dinesh").fire("click");
  await page.settle();

  assert.equal(cards(root)[1].find("p").find((node) => node.className === "field-error")!.textContent, "Dinesh is already on the floor.");
});

test("a full office offers nobody and says so in one line", () => {
  const people = Array.from({ length: 16 }, (_, index) => ({ id: `p${index}`, name: `P${index}`, role: index === 0 ? "host" : "qa" }));
  const { root } = open({ people });

  assert.equal(cards(root).length, 0);
  assert.equal(root.find("button").length, 0);
  assert.ok(root.textContent.includes("The office is full: all 16 desks are taken. Send someone home from the Team page to make room."));
});

test("when everyone is on the floor the list says that and has no cards", () => {
  const { root } = open({ hirable: [] });

  assert.equal(cards(root).length, 0);
  assert.ok(root.textContent.includes("Everyone is on the floor."));
});

test("without the capability the buttons are disabled, not hidden", () => {
  const { root } = open({ can: false });

  assert.equal(button(root, "dinesh").disabled, true);
});

test("when the focused card goes, focus lands on the next Hire button, and on the last one when the last card went", async () => {
  const three: Hirable[] = [
    { id: "dinesh", name: "Dinesh", role: "builder", dismissed: false },
    { id: "bighead", name: "Big Head", role: "builder", dismissed: false },
    { id: "carla", name: "Carla", role: "builder", dismissed: false },
  ];
  const middle = open({ hirable: three, answer: () => ({ status: 200, body: { result: { id: "bighead", name: "Big Head", role: "builder" } } }) });
  button(middle.root, "bighead").focus();
  button(middle.root, "bighead").fire("click");
  await page.settle();
  assert.deepEqual(cards(middle.root).map((card) => card.getAttribute("data-persona-id")), ["dinesh", "carla"]);
  assert.equal(fake.activeElement?.id, "hire-test-carla", "the next card, not the first");

  const last = open({ hirable: three, answer: () => ({ status: 200, body: { result: { id: "carla", name: "Carla", role: "builder" } } }) });
  button(last.root, "carla").focus();
  button(last.root, "carla").fire("click");
  await page.settle();
  assert.equal(fake.activeElement?.id, "hire-test-bighead", "the one before, since nothing follows");
});

test("when the button that had focus goes with its card, focus lands on the next Hire button, and on the fallback when none is left", async () => {
  const { root, fallback, focused } = open({ hirable: [{ id: "dinesh", name: "Dinesh", role: "builder", dismissed: false }] });
  button(root, "dinesh").focus();

  button(root, "dinesh").fire("click");
  await page.settle();

  assert.equal(cards(root).length, 0);
  assert.equal(fake.activeElement, fallback);
  assert.ok(focused() > 0);

  const again = open();
  button(again.root, "dinesh").focus();
  button(again.root, "dinesh").fire("click");
  await page.settle();
  assert.equal(fake.activeElement?.id, "hire-test-gilfoyle");
});

test("two lists on the page keep their own ids, so the tray and the Team page never share one", () => {
  page.reset({});
  const store = new Store();
  store.setPersonas([host]);
  store.setHirable(away);
  const tray = createHireList(store, "tray", () => null);
  const team = createHireList(store, "team", () => null);
  tray.render();
  team.render();

  const ids = [...(tray.root as unknown as TestElement).find("button"), ...(team.root as unknown as TestElement).find("button")].map((node) => node.id);
  assert.equal(new Set(ids).size, ids.length);
});

test("someone sent home in a look the owner gave them is drawn in it on their card, and everyone else keeps the show's look", () => {
  const restore = withCanvases(fake);
  const dressed = { ...showPack.looks.richard, style: "bun", outfit: "blazer", hair: "#c0392b" };
  const { root } = open({ hirable: [{ id: "richard", name: "Richard", role: "architect", dismissed: true, look: dressed }, ...away.slice(1)] });
  const srcOf = (id: string) => cards(root).find((card) => card.getAttribute("data-persona-id") === id)!.find("img")[0].getAttribute("src");
  const expected = { richard: bustUrl(dressed, "md"), show: bustUrl(showPack.looks.richard, "md"), dinesh: bustUrl(showPack.looks.dinesh, "md") };
  const got = { richard: srcOf("richard"), dinesh: srcOf("dinesh") };
  restore();

  assert.equal(got.richard, expected.richard);
  assert.notEqual(got.richard, expected.show);
  assert.equal(got.dinesh, expected.dinesh);
});
