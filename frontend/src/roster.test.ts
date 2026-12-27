import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Persona } from "./api.ts";
import type { PersonaEvent } from "./roster.ts";
import { createRoster } from "./roster.ts";
import { withCanvases } from "./testing/canvas.ts";
import { team } from "./testing/floorkit.ts";
import { installDocument, TestElement } from "./testing/testdom.ts";
import { bustUrl } from "./bust.ts";
import { showPack } from "./pack.ts";
import type { Look } from "./voxel.js";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

function open(personas: Persona[]) {
  const list = new TestElement("ul", fake);
  const empty = new TestElement("p", fake);
  const created = createRoster(list as unknown as HTMLElement, empty as unknown as HTMLElement, { rename: async (_id, name) => ({ id: _id, name, role: "" }), onError: () => {}, makeHost: async () => "", sendHome: async () => "" });
  created.replace(personas, 1);
  return { list, empty, created };
}

const cards = (list: TestElement) => list.children as TestElement[];
const plateOf = (card: TestElement) => (card.children[0] as TestElement).children[0] as TestElement;
const srcOf = (card: TestElement) => plateOf(card).find("img")[0].getAttribute("src");

test("each Team card starts with a medium bust, hidden from assistive technology, and the name stays the card's heading", () => {
  const restore = withCanvases(fake);
  const { list } = open(roster);
  restore();

  assert.equal(cards(list).length, 17);
  for (const card of cards(list)) {
    const plate = plateOf(card);
    assert.equal(plate.className, "bust");
    assert.equal(plate.getAttribute("aria-hidden"), "true");
    assert.equal(plate.getAttribute("data-state"), "idle");
    assert.equal(plate.find("img")[0].getAttribute("alt"), "");
    assert.match(srcOf(card)!, /^data:image\/png/);
    assert.equal(card.find("h2").length, 1);
    assert.equal(((card.children[0] as TestElement).children[1] as TestElement).children[0], card.find("h2")[0]);
  }
});

test("seventeen personas have seventeen different busts", () => {
  const restore = withCanvases(fake);
  const { list } = open(roster);
  restore();

  assert.equal(new Set(cards(list).map(srcOf)).size, 17);
});

test("a rename changes the name and keeps the bust", () => {
  const restore = withCanvases(fake);
  const { list, created } = open(roster);
  const gilfoyle = () => cards(list).find((card) => card.find("h2")[0].textContent === "Gilfoyle" || card.find("h2")[0].textContent === "Renamed")!;
  const before = srcOf(gilfoyle());
  const gilfoyleId = roster.find((persona) => persona.name === "Gilfoyle")!.id;
  const event = { type: "persona.updated", seq: 2, data: { persona_id: gilfoyleId, to: "Renamed" } } as unknown as PersonaEvent;
  created.apply(event);
  restore();

  assert.equal(gilfoyle().find("h2")[0].textContent, "Renamed");
  assert.equal(srcOf(gilfoyle()), before);
});

test("a persona created later gets a bust, and one the pack does not know gets the plain one", () => {
  const restore = withCanvases(fake);
  const { list, created } = open(roster);
  created.apply({ type: "persona.created", seq: 2, data: { persona_id: "newhire", name: "Newhire", role: "builder" } } as unknown as PersonaEvent);
  restore();

  assert.equal(cards(list).length, 18);
  const stranger = cards(list).at(-1)!;
  assert.equal(plateOf(stranger).className, "bust");
  assert.match(srcOf(stranger)!, /^data:image\/png/);
  assert.equal(new Set(cards(list).map(srcOf)).size, 18);
});

test("a hostile name reaches the card as text only, and not the bust at all", () => {
  const restore = withCanvases(fake);
  const hostile = '"><img src=x onerror=alert(1)>';
  const { list } = open(roster.map((persona, i) => (i === 0 ? { ...persona, name: hostile } : persona)));
  restore();

  const card = cards(list)[0];
  assert.equal(card.find("h2")[0].textContent, hostile);
  assert.equal(card.find("img").length, 1);
  assert.equal(plateOf(card).textContent, "");
  for (const element of [plateOf(card), ...plateOf(card).find("img")]) for (const value of element.attributes.values()) assert.doesNotMatch(value, /onerror|<|"/);
  assert.equal(cards(list).flatMap((item) => item.find("img")).length, 17);
});

test("with no canvas the cards still show the plate and the name", () => {
  const { list } = open(roster);

  assert.equal(cards(list).length, 17);
  for (const card of cards(list)) assert.equal(plateOf(card).find("img").length, 1);
});

test("each Team card links its conversation and its profile, and each link is named by its own words and the persona's heading, so the name follows a rename", () => {
  const restore = withCanvases(fake);
  const { list } = open(roster);
  restore();

  for (const card of cards(list)) {
    const [conversation, profile] = card.find("a");
    const id = conversation.getAttribute("href")!.slice("#/team/".length);
    assert.equal(profile.getAttribute("href"), `#/team/${id}/profile`);
    assert.equal(profile.textContent, "Open profile");
    const title = card.find("h2")[0];
    assert.equal(conversation.getAttribute("aria-labelledby"), `${conversation.id} ${title.id}`);
    assert.equal(profile.getAttribute("aria-labelledby"), `${profile.id} ${title.id}`);
    assert.equal(profile.getAttribute("aria-label"), null);
    assert.equal(conversation.getAttribute("aria-label"), null);
    assert.equal(conversation.id, `thread-link-${id}`);
    assert.equal(profile.id, `profile-link-${id}`);
  }
});

test("a rename from the card goes through the hook with the typed name, shows busy while it waits and fills in the saved name", async () => {
  const restore = withCanvases(fake);
  const list = new TestElement("ul", fake);
  const empty = new TestElement("p", fake);
  const sent: string[] = [];
  let release: (name: string) => void = () => {};
  const created = createRoster(list as unknown as HTMLElement, empty as unknown as HTMLElement, {
    rename: (id, name) => {
      sent.push(`${id}:${name}`);
      return new Promise((resolve) => void (release = (saved) => resolve({ id, name: saved, role: "host" })));
    },
    onError: () => {},
    makeHost: async () => "",
    sendHome: async () => "",
  });
  created.replace([roster[0]], 1);
  restore();

  const card = cards(list)[0];
  const input = card.find("input")[0] as unknown as { value: string };
  input.value = "Erlich B";
  card.find("form")[0].fire("submit");
  assert.deepEqual(sent, [`${roster[0].id}:Erlich B`]);
  assert.equal(card.getAttribute("aria-busy"), "true");
  const rename = card.find("form")[0].find("button")[0];
  assert.equal(rename.textContent, "Renaming…");

  release("Erlich Bachman");
  await new Promise((resolve) => setTimeout(resolve, 1));
  assert.equal(card.getAttribute("aria-busy"), "false");
  assert.equal(rename.textContent, "Rename");
  assert.equal(input.value, "Erlich Bachman");
});

test("a card's rename field stays folded until its Rename button opens it, and Escape folds it back onto the button", () => {
  const restore = withCanvases(fake);
  const { list } = open(roster);
  restore();

  const card = cards(list)[1];
  const form = card.find("form")[0];
  const toggle = card.find("button").find((button) => button.className.includes("rename-toggle"))!;
  const title = card.find("h2")[0];
  assert.equal(form.hidden, true);
  assert.equal(toggle.textContent, "Rename");
  assert.equal(toggle.getAttribute("aria-expanded"), "false");
  assert.equal(toggle.getAttribute("aria-controls"), form.id);
  assert.equal(toggle.getAttribute("aria-labelledby"), `${toggle.id} ${title.id}`);

  toggle.fire("click");
  assert.equal(form.hidden, false);
  assert.equal(toggle.getAttribute("aria-expanded"), "true");
  assert.equal(fake.activeElement, form.find("input")[0]);

  form.fire("keydown", { key: "Escape" });
  assert.equal(form.hidden, true);
  assert.equal(toggle.getAttribute("aria-expanded"), "false");
  assert.equal(fake.activeElement, toggle);
});

const makeHostButton = (card: TestElement) => card.find("button").find((button) => button.className === "make-host")!;

test("every card but the host's has a Make host button, named by its own words and the persona's heading, and the host's is hidden", () => {
  const restore = withCanvases(fake);
  const { list } = open(roster);
  restore();

  for (const card of cards(list)) {
    const button = makeHostButton(card);
    const title = card.find("h2")[0];
    assert.equal(button.tag, "button");
    assert.equal(button.getAttribute("type"), "button");
    assert.equal(button.textContent, "Make host");
    assert.equal(button.getAttribute("aria-labelledby"), `${button.id} ${title.id}`);
    assert.equal(button.hidden, title.textContent === "Erlich");
  }
});

function openWith(hooks: { makeHost?: (persona: Persona) => Promise<string>; sendHome?: (persona: Persona) => Promise<string> }) {
  const restore = withCanvases(fake);
  const list = new TestElement("ul", fake);
  const created = createRoster(list as unknown as HTMLElement, new TestElement("p", fake) as unknown as HTMLElement, {
    rename: async (id, name) => ({ id, name, role: "" }),
    onError: () => {},
    makeHost: hooks.makeHost ?? (async () => ""),
    sendHome: hooks.sendHome ?? (async () => ""),
  });
  created.replace(roster, 1);
  restore();
  const cardOf = (name: string) => cards(list).find((card) => card.find("h2")[0].textContent === name)!;
  return { list, created, cardOf };
}

const problemOf = (card: TestElement, prefix: string) => card.find("p").find((node) => node.id.startsWith(prefix))!;

test("Make host hands the persona to the hook at once, with no dialog in between, and keeps the button usable while it runs", async () => {
  const asked: Persona[] = [];
  let release: (failure: string) => void = () => {};
  const { cardOf } = openWith({ makeHost: (persona) => new Promise((resolve) => void ((release = resolve), asked.push(persona))) });
  const button = makeHostButton(cardOf("Richard"));

  button.fire("click");
  button.fire("click");

  assert.equal(asked.length, 1);
  assert.equal(asked[0].id, "richard");
  assert.equal(button.getAttribute("aria-disabled"), "true", "marked busy, not disabled, so focus stays");
  release("");
  await new Promise((resolve) => setTimeout(resolve, 1));
  assert.equal(button.getAttribute("aria-disabled"), null);
});

test("a refusal from Make host shows beside the button, is tied to it, and goes at the next try", async () => {
  let answer = "Erlich is busy with a goal. Try again when it is approved or cancelled.";
  const { cardOf } = openWith({ makeHost: async () => answer });
  const card = cardOf("Richard");
  const button = makeHostButton(card);

  button.fire("click");
  await new Promise((resolve) => setTimeout(resolve, 1));

  const problem = problemOf(card, "make-host-problem-");
  assert.equal(problem.textContent, answer);
  assert.equal(problem.hidden, false);
  assert.equal(button.getAttribute("aria-describedby"), problem.id);
  answer = "";
  button.fire("click");
  await new Promise((resolve) => setTimeout(resolve, 1));
  assert.equal(problem.hidden, true);
  assert.equal(button.getAttribute("aria-describedby"), null);
});

test("when Make host succeeds and the card's button goes, focus lands on that card's heading", async () => {
  const { cardOf, created } = openWith({
    makeHost: async (persona) => {
      created.update({ ...persona, role: "host" });
      return "";
    },
  });
  const card = cardOf("Richard");

  makeHostButton(card).fire("click");
  await new Promise((resolve) => setTimeout(resolve, 1));

  assert.equal(makeHostButton(card).hidden, true);
  assert.equal(card.find("h2")[0].getAttribute("tabindex"), "-1");
  assert.equal(fake.activeElement, card.find("h2")[0]);
});

test("a role change moves the Make host button from the new host's card to the old host's", () => {
  const restore = withCanvases(fake);
  const { list, created } = open(roster);
  const cardOf = (name: string) => cards(list).find((card) => card.find("h2")[0].textContent === name)!;
  created.apply({ type: "persona.role_changed", seq: 2, data: { persona_id: "erlich", from: "host", to: "pm" } } as unknown as PersonaEvent);
  created.apply({ type: "persona.role_changed", seq: 3, data: { persona_id: "richard", from: "architect", to: "host" } } as unknown as PersonaEvent);
  restore();

  assert.equal(makeHostButton(cardOf("Erlich")).hidden, false);
  assert.equal(makeHostButton(cardOf("Richard")).hidden, true);
  assert.equal(cardOf("Erlich").find("p").find((node) => node.className === "role")!.textContent, "pm");
  assert.equal(cardOf("Richard").find("p").find((node) => node.className === "role")!.textContent, "host");
});

test("a persona the owner added is created and says so on its card", () => {
  const restore = withCanvases(fake);
  const { list, created } = open(roster);
  created.apply({ type: "persona.created", seq: 2, data: { persona_id: "celeste", name: "Celeste", role: "pm", custom: true } } as unknown as PersonaEvent);
  restore();

  assert.equal(cards(list).length, 18);
  const card = cards(list).at(-1)!;
  assert.equal(card.find("p").find((node) => node.className === "role")!.textContent, "pm, added by you");
  assert.equal(makeHostButton(card).hidden, false);
});

test("a custom persona's card is drawn with her own look, a pack card keeps the pack's, and a look set or cleared later swaps the bust in place", () => {
  const own: Look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", acc: ["headset"] };
  const restore = withCanvases(fake);
  const { list, created } = open([...roster, { id: "celeste", name: "Celeste", role: "pm", custom: true, look: own }]);
  const celeste = () => cards(list).find((card) => card.find("h2")[0].textContent === "Celeste")!;
  const initial = srcOf(celeste());
  const first = plateOf(celeste());
  created.apply({ type: "persona.look_set", seq: 2, data: { persona_id: "celeste", look: null } } as unknown as PersonaEvent);
  const cleared = srcOf(celeste());
  created.apply({ type: "persona.look_set", seq: 3, data: { persona_id: "celeste", look: own } } as unknown as PersonaEvent);
  const again = srcOf(celeste());
  created.apply({ type: "persona.look_set", seq: 4, data: { persona_id: "ghost", look: own } } as unknown as PersonaEvent);
  const expected = { own: bustUrl(own, "md"), plain: bustUrl(showPack.fallbackLook, "md"), gilfoyle: bustUrl(showPack.looks.gilfoyle, "md") };
  restore();

  assert.equal(initial, expected.own);
  assert.equal(cleared, expected.plain);
  assert.equal(again, expected.own);
  assert.notEqual(plateOf(celeste()), first, "the bust element was replaced");
  assert.equal(((celeste().children[0] as TestElement).children[1] as TestElement).children[0], celeste().find("h2")[0], "and it still sits before the name");
  assert.equal(cards(list).length, 18);
  assert.equal(srcOf(cards(list).find((card) => card.find("h2")[0].textContent === "Gilfoyle")!), expected.gilfoyle);
});

test("a pack card dressed by the owner is redrawn in place with the override, and clearing it returns to the show's look", () => {
  const own: Look = { skin: "#f0d6c2", hair: "#8fb4d9", style: "long", shirt: "#eef1f8", acc: ["headset"] };
  const restore = withCanvases(fake);
  const { list, created } = open(roster);
  const richard = () => cards(list).find((card) => card.find("h2")[0].textContent === "Richard")!;
  const shows = srcOf(richard());
  created.apply({ type: "persona.look_set", seq: 2, data: { persona_id: "richard", look: own } } as unknown as PersonaEvent);
  const dressed = srcOf(richard());
  created.apply({ type: "persona.look_set", seq: 3, data: { persona_id: "richard", look: null } } as unknown as PersonaEvent);
  const back = srcOf(richard());
  const expected = { show: bustUrl(showPack.looks.richard, "md"), own: bustUrl(own, "md") };
  restore();

  assert.equal(shows, expected.show);
  assert.equal(dressed, expected.own);
  assert.equal(back, expected.show);
  assert.equal(richard().find("h2")[0].textContent, "Richard", "the name is the show's");
});

test("the roster writes no markup", () => {
  assert.doesNotMatch(readFileSync(new URL("./roster.ts", import.meta.url), "utf8"), /innerHTML|outerHTML|insertAdjacentHTML/);
});

const sendHomeButton = (card: TestElement) => card.find("button").find((button) => button.className.includes("send-home"))!;

test("every card but the host's has a Send home button named by its own words and the persona's heading, and the host's says why it has none", () => {
  const restore = withCanvases(fake);
  const { list } = open(roster);
  restore();

  for (const card of cards(list)) {
    const button = sendHomeButton(card);
    const title = card.find("h2")[0];
    const note = card.find("p").find((node) => node.className === "hint host-note")!;
    const isHost = title.textContent === "Erlich";
    assert.equal(button.textContent, "Send home");
    assert.equal(button.getAttribute("aria-labelledby"), `${button.id} ${title.id}`);
    assert.equal(button.hidden, isHost);
    assert.equal(note.hidden, !isHost);
    assert.equal(note.textContent, isHost ? "Erlich is the host and stays on the floor. Make another persona host first to send Erlich home." : "");
  }
});

test("a role change moves the Send home button and the host's note from card to card", () => {
  const restore = withCanvases(fake);
  const { list, created } = open(roster);
  const cardOf = (name: string) => cards(list).find((card) => card.find("h2")[0].textContent === name)!;
  created.apply({ type: "persona.role_changed", seq: 2, data: { persona_id: "erlich", from: "host", to: "pm" } } as unknown as PersonaEvent);
  created.apply({ type: "persona.role_changed", seq: 3, data: { persona_id: "richard", from: "architect", to: "host" } } as unknown as PersonaEvent);
  restore();

  assert.equal(sendHomeButton(cardOf("Erlich")).hidden, false);
  assert.equal(sendHomeButton(cardOf("Richard")).hidden, true);
  assert.equal(cardOf("Richard").find("p").find((node) => node.className === "hint host-note")!.textContent, "Richard is the host and stays on the floor. Make another persona host first to send Richard home.");
});

test("Send home hands the persona to the hook at once, with no dialog in between", () => {
  const asked: Persona[] = [];
  const { cardOf } = openWith({ sendHome: async (persona) => void asked.push(persona) ?? "" });

  sendHomeButton(cardOf("Dinesh")).fire("click");

  assert.equal(asked.length, 1);
  assert.equal(asked[0].id, "dinesh");
});

test("a refusal from Send home shows beside the button and the card stays", async () => {
  const sentence = "Dinesh has a live run. Stop it first.";
  const { cardOf, list } = openWith({ sendHome: async () => sentence });
  const card = cardOf("Dinesh");
  const button = sendHomeButton(card);

  button.fire("click");
  await new Promise((resolve) => setTimeout(resolve, 1));

  const problem = problemOf(card, "send-home-problem-");
  assert.equal(problem.textContent, sentence);
  assert.equal(button.getAttribute("aria-describedby"), problem.id);
  assert.equal(cards(list).length, 17);
});

test("a person sent home leaves the list at once, whether the page or the event says so, and the second report changes nothing", () => {
  const restore = withCanvases(fake);
  const { list, created, empty } = open(roster);

  created.remove("dinesh");
  assert.equal(cards(list).length, 16);
  created.apply({ type: "persona.dismissed", seq: 2, data: { persona_id: "dinesh" } } as unknown as PersonaEvent);
  created.apply({ type: "persona.dismissed", seq: 3, data: { persona_id: "carla" } } as unknown as PersonaEvent);
  restore();

  assert.equal(cards(list).length, 15);
  assert.equal(cards(list).some((card) => ["Dinesh", "Carla"].includes(card.find("h2")[0].textContent)), false);
  assert.equal(empty.hidden, true);
});

test("a Team card shows the title under the name as text, follows title events in place and hides the line when there is none", () => {
  const { list, created } = open(roster.slice(0, 2).map((person, i) => (i === 0 ? { ...person, title: "<b>Chief of Vibes</b>" } : person)));
  const jobTitle = (card: TestElement) => card.find("p").find((node) => node.className === "card-job-title")!;
  const first = cards(list)[0];
  const second = cards(list)[1];

  assert.equal(jobTitle(first).hidden, false);
  assert.equal(jobTitle(first).textContent, "<b>Chief of Vibes</b>", "text, never markup");
  assert.equal(first.find("b").length, 0);
  const who = (first.children[0] as TestElement).children[1] as TestElement;
  assert.equal(who.children[0], first.find("h2")[0]);
  assert.equal(who.children[1], jobTitle(first), "right under the name");
  assert.equal(jobTitle(second).hidden, true);

  const id = roster[1].id;
  created.apply({ type: "persona.title_set", seq: 2, data: { persona_id: id, title: "Head of Snacks" } } as unknown as PersonaEvent);
  assert.equal(jobTitle(second).textContent, "Head of Snacks");
  assert.equal(jobTitle(second).hidden, false);
  created.apply({ type: "persona.title_set", seq: 3, data: { persona_id: id, title: null } } as unknown as PersonaEvent);
  assert.equal(jobTitle(second).hidden, true);
  created.apply({ type: "persona.props_set", seq: 4, data: { persona_id: id, props: ["mug"] } } as unknown as PersonaEvent);
  assert.equal(jobTitle(second).hidden, true, "props are not a line on the card");
  assert.equal(second.find("h2")[0].textContent, roster[1].name, "a title never replaces the name");
});
