import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, test } from "node:test";

import type { Hirable, Persona, Run } from "../api.ts";
import { deskPlace } from "../deskmove.ts";
import { wheelFactor, zoomAt } from "../floorcamera.ts";
import { floorOf } from "../floormodel.ts";
import { floorKeys } from "../floornav.ts";
import { boxOf, fitCamera, layoutOf, planOf, tagsOf } from "../floorscene.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, inputOf, run, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { testStage } from "../testing/stageenv.ts";
import { TestElement, type FakeEvent } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const page = installPage();
const { fake } = page;
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const plan = planOf(showPack);
const away: Persona[] = roster.filter((person) => person.id === "gwart");
const hirable: Hirable[] = [{ id: "gwart", name: "Gwart", role: "builder", dismissed: false }];

afterEach(() => {
  page.gate = null;
});

type Options = { people?: Persona[]; runs?: Run[]; stored?: Parameters<typeof testStage>[2]; origin?: { x: number; y: number }; reduced?: boolean; hirable?: Hirable[] };

function open(options: Options = {}) {
  fake.activeElement = null;
  page.reset({
    "/api/v1/commands": () => {
      const { payload } = JSON.parse(page.commands().at(-1)!.body);
      const person = hirable.find((candidate) => candidate.id === payload.persona_id);
      return { status: 200, body: { result: { id: payload.persona_id, name: person?.name, role: person?.role, desk: payload.desk } } };
    },
  });
  const t = testStage(fake, { origin: options.origin ?? { x: 0, y: 0 }, reduced: options.reduced ?? true, narrow: false, width: 1000, height: 760 }, options.stored ?? {});
  const store = new Store();
  store.setPersonas(options.people ?? roster);
  store.setHirable(options.hirable ?? []);
  store.setCapabilities(["persona.set_desk", "persona.swap_desks", "persona.hire"]);
  store.load(deskOf(options.runs ?? []), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, store, host, stop };
}

type Harness = ReturnType<typeof open>;

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className.split(" ").includes(className));
const stageOf = (host: TestElement) => byClass(host, "div", "floor-stage")[0];
const canvasOf = (host: TestElement) => stageOf(host).find("canvas")[0];
const regionOf = (host: TestElement) => byClass(host, "section", "floor-region")[0];
const buttonOf = (host: TestElement, id: string) => host.find("button").find((node) => node.id === id)!;
const popupOf = (host: TestElement, kind: string) => host.find("*").find((node) => node.getAttribute("data-popup") === kind)!;
const menuItem = (host: TestElement, text: string) => byClass(host, "button", "floor-menu-item").find((node) => node.textContent.startsWith(text))!;
const press = (h: Harness, key: string, target: TestElement | null = fake.activeElement): FakeEvent => regionOf(h.host).fire("keydown", { key, ctrlKey: false, metaKey: false, altKey: false, target });
const positionOf = (node: TestElement) => {
  const [, x, y] = node.style.transform.match(/translate\((-?[\d.]+)px, (-?[\d.]+)px\)/)!;
  return { x: Number(x), y: Number(y) };
};
const positions = (host: TestElement) => Object.fromEntries(byClass(host, "button", "floor-tag").map((node) => [node.id, positionOf(node)]));
const sent = () => page.commands().map((call) => JSON.parse(call.body) as { type: string; payload: Record<string, string> });

test("the cone opens the needs popup, which lists what waits with the person's name and a way to it, and has Open the Inbox", () => {
  const h = open({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] });
  const needs = popupOf(h.host, "needs");
  assert.equal(needs.hidden, true);
  buttonOf(h.host, "tag-cone").fire("click", { clientX: 0, clientY: 0 });
  assert.equal(needs.hidden, false);
  assert.equal(needs.getAttribute("role"), "dialog");
  assert.equal(fake.activeElement, needs.find("h2")[0], "the focus is in the popup's heading");
  assert.equal(needs.find("h2")[0].textContent, "1 thing waits for you");
  const lines = needs.find("li");
  assert.equal(lines.length, 1);
  assert.deepEqual(lines[0].find("strong")[0].find("bdi")[0].textNodes(), ["Dinesh"]);
  assert.deepEqual(lines[0].find("button").map((button) => button.textContent), ["Open"]);
  assert.deepEqual(needs.find("a").filter((link) => link.textContent === "Open the Inbox").map((link) => link.getAttribute("href")), ["#/inbox"]);
});

test("with nothing waiting the needs popup says so, lists nothing and still has Open the Inbox", () => {
  const h = open();
  buttonOf(h.host, "tag-cone").fire("click", { clientX: 0, clientY: 0 });
  const needs = popupOf(h.host, "needs");
  assert.equal(needs.hidden, false);
  assert.equal(needs.find("h2")[0].textContent, "Nothing waits for you");
  assert.equal(needs.find("ul")[0].hidden, true);
  assert.equal(needs.find("a").filter((link) => link.textContent === "Open the Inbox").length, 1);
});

test("Open the Inbox in the needs popup is drawn as a button, not a bare link", () => {
  const h = open();
  const link = popupOf(h.host, "needs").find("a").find((node) => node.textContent === "Open the Inbox")!;
  assert.equal(link.className, "link-button");
});

test("the N key opens the needs popup, and Escape closes it and gives the focus back to the cone", () => {
  const h = open();
  const cone = buttonOf(h.host, "tag-cone");
  cone.focus();
  assert.equal(press(h, "n").defaultPrevented, true);
  assert.equal(popupOf(h.host, "needs").hidden, false);
  assert.equal(press(h, "Escape").defaultPrevented, true);
  assert.equal(popupOf(h.host, "needs").hidden, true);
  assert.equal(fake.activeElement, cone);
});

test("the console opens the office menu; Show the list switches to the list and the list's Show the map comes back", () => {
  const h = open();
  const menu = popupOf(h.host, "menu");
  assert.equal(menu.hidden, true);
  buttonOf(h.host, "tag-console").fire("click", { clientX: 0, clientY: 0 });
  assert.equal(menu.hidden, false);
  assert.equal(fake.activeElement, menu.find("h2")[0]);
  assert.equal(menu.tag, "nav");
  menuItem(h.host, "Show the list").fire("click");
  assert.equal(byClass(h.host, "div", "floor-map")[0].hidden, true);
  assert.equal(byClass(h.host, "div", "floor-list")[0].hidden, false);
  assert.equal(fake.activeElement, h.host.find("h1")[0]);
  byClass(h.host, "button", "floor-show-map")[0].fire("click");
  assert.equal(byClass(h.host, "div", "floor-map")[0].hidden, false);
  assert.equal(byClass(h.host, "div", "floor-list")[0].hidden, true);
  assert.equal(h.t.prefs.get().floorView, "map");
});

test("the Motion toggle in the menu flips the stored preference and its pressed state", () => {
  const h = open({ reduced: false });
  const toggle = byClass(h.host, "button", "floor-motion")[0];
  assert.equal(toggle.getAttribute("aria-pressed"), "true");
  toggle.fire("click");
  assert.equal(h.t.prefs.get().motion, "reduced");
  assert.equal(toggle.getAttribute("aria-pressed"), "false");
  toggle.fire("click");
  assert.equal(h.t.prefs.get().motion, "full");
  assert.equal(toggle.getAttribute("aria-pressed"), "true");
});

test("Escape closes the office menu and gives the focus back to the console", () => {
  const h = open();
  const consoleButton = buttonOf(h.host, "tag-console");
  consoleButton.fire("click", { clientX: 0, clientY: 0 });
  menuItem(h.host, "Show the list").focus();
  assert.equal(press(h, "Escape").defaultPrevented, true);
  assert.equal(popupOf(h.host, "menu").hidden, true);
  assert.equal(fake.activeElement, consoleButton);
});

test("clicking a person's tag opens Details as a popup with the focus in its heading, and Escape clears the selection, hides it and focuses the tag", () => {
  const h = open();
  const details = popupOf(h.host, "details");
  const tag = buttonOf(h.host, "tag-gwart");
  assert.equal(details.hidden, true);
  tag.fire("click");
  assert.equal(details.hidden, false);
  assert.equal(details.getAttribute("role"), "dialog");
  assert.equal(fake.activeElement, details.find("h2")[0]);
  assert.equal(details.find("h2")[0].textContent, "Gwart");
  assert.equal(tag.getAttribute("aria-pressed"), "true");
  assert.equal(press(h, "Escape").defaultPrevented, true);
  assert.equal(details.hidden, true);
  assert.equal(tag.getAttribute("aria-pressed"), "false");
  assert.equal(fake.activeElement, tag);
});

test("the close button of Details clears the selection and a click on the empty floor does too", () => {
  const h = open();
  const details = popupOf(h.host, "details");
  buttonOf(h.host, "tag-gwart").fire("click");
  byClass(details, "button", "floor-popup-close")[0].fire("click");
  assert.equal(details.hidden, true);
  assert.equal(buttonOf(h.host, "tag-gwart").getAttribute("aria-pressed"), "false");
  buttonOf(h.host, "tag-gwart").fire("click");
  stageOf(h.host).fire("pointerdown", { target: canvasOf(h.host), button: 0, clientX: 20, clientY: 20, pointerId: 1, pointerType: "mouse" });
  stageOf(h.host).fire("pointerup", { target: canvasOf(h.host), button: 0, clientX: 20, clientY: 20, pointerId: 1, pointerType: "mouse" });
  assert.equal(details.hidden, true);
  assert.equal(buttonOf(h.host, "tag-gwart").getAttribute("aria-pressed"), "false");
});

test("Enter on the host's tag calls the chat, and on anyone else's opens their page; Details has no chat button for anyone", () => {
  const h = open();
  const host = roster.find((person) => person.role === "host")!;
  assert.equal(h.store.hostId(), host.id);
  buttonOf(h.host, `tag-${host.id}`).fire("click");
  assert.equal(byClass(popupOf(h.host, "details"), "button", "floor-details-chat").length, 0);
  buttonOf(h.host, `tag-${host.id}`).fire("keydown", { key: "Enter" });
  assert.equal(h.t.chats.count, 1);
  assert.deepEqual(h.t.opened, []);
  buttonOf(h.host, "tag-gwart").fire("keydown", { key: "Enter" });
  assert.equal(h.t.chats.count, 1);
  assert.deepEqual(h.t.opened, ["#/team/gwart"]);
});

test("the lamp switches the theme preference between night and daylight and speaks one sentence each time", () => {
  const h = open({ stored: { theme: "night" } });
  const lamp = buttonOf(h.host, "tag-lamp");
  lamp.fire("click", { clientX: 0, clientY: 0 });
  assert.equal(h.t.prefs.get().theme, "daylight");
  assert.deepEqual(h.t.spoken, ["The office is set to daylight."]);
  h.t.state.dark = false;
  h.t.changed();
  lamp.fire("click", { clientX: 0, clientY: 0 });
  assert.equal(h.t.prefs.get().theme, "night");
  assert.deepEqual(h.t.spoken, ["The office is set to daylight.", "The office is set to night."]);
});

test("a hire chip opens the hire popup titled with the place, and a hire from it sends persona.hire with that desk", async () => {
  const people = roster.filter((person) => !away.includes(person));
  const h = open({ people, hirable });
  const chips = h.host.find("button").filter((node) => node.id.startsWith("hire-desk-"));
  assert.equal(chips.length, 3, "the spare desks and the desk of the person who is not hired are free");
  const chip = chips[0];
  const desk = showPack.desks.find((candidate) => `hire-desk-${candidate.id}` === chip.id)!;
  assert.equal(chip.getAttribute("aria-label"), `Hire someone at ${deskPlace(showPack, desk)}`);
  const popup = popupOf(h.host, "hire");
  assert.equal(popup.hidden, true);
  chip.fire("click");
  assert.equal(popup.hidden, false);
  assert.equal(fake.activeElement, popup.find("h2")[0]);
  assert.equal(popup.find("h2")[0].textContent, `Hire someone at ${deskPlace(showPack, desk)}`);
  const hire = popup.find("button").find((node) => node.id === "hire-floor-map-gwart")!;
  assert.equal(hire.textContent, "Hire Gwart");
  hire.fire("click");
  await page.settle();
  assert.deepEqual(sent().map((command) => [command.type, command.payload.persona_id, command.payload.desk]), [["persona.hire", "gwart", desk.id]]);
});

test("the question mark opens Keys and gestures, with the keys and the mouse and touch lines", () => {
  const h = open();
  buttonOf(h.host, "tag-gwart").focus();
  assert.equal(popupOf(h.host, "help").hidden, true);
  assert.equal(press(h, "?").defaultPrevented, true);
  const help = popupOf(h.host, "help");
  assert.equal(help.hidden, false);
  assert.equal(fake.activeElement, help.find("h2")[0]);
  assert.equal(help.find("h2")[0].textContent, "Keys and gestures");
  assert.deepEqual(help.find("dl").map((list) => list.getAttribute("aria-label")), ["Keys", "Mouse and touch"]);
  assert.ok(help.find("dt").some((term) => term.textContent === "Mouse wheel or pinch"));
  assert.equal(press(h, "Escape").defaultPrevented, true);
  assert.equal(help.hidden, true);
});

test("each key in Keys and gestures is its own kbd chip, read with the same words as the list, and the gestures are plain words", () => {
  const h = open();
  const [keys, gestures] = popupOf(h.host, "help").find("dl");
  const terms = keys.find("dt");
  assert.deepEqual(
    terms.map((term) => term.textContent),
    floorKeys.map((line) => line.keys),
  );
  for (const [index, term] of terms.entries()) {
    const chips = term.find("kbd");
    assert.deepEqual(
      chips.map((chip) => chip.textContent),
      floorKeys[index].keys.split(", "),
    );
    assert.ok(
      term.find("span").every((gap) => gap.className === "visually-hidden" && gap.textContent === ", "),
      "the comma between two keys is heard and not seen",
    );
  }
  assert.equal(gestures.find("kbd").length, 0);
});

test("a popup's close button is the app's close glyph with the popup's name, not a bare character", () => {
  const h = open();
  for (const kind of ["menu", "details", "help", "hire"]) {
    const close = byClass(popupOf(h.host, kind), "button", "floor-popup-close")[0];
    assert.equal(close.textContent, "", `${kind} has no text glyph`);
    assert.equal(close.find("svg")[0]?.getAttribute("class"), "px-icon");
    assert.match(close.getAttribute("aria-label") ?? "", /^Close /);
  }
});

test("an office of the host alone has a sign in the bullpen that says so and offers Hire people, which opens the hire popup and gives the focus back", () => {
  const people = roster.filter((person) => person.role === "host");
  const name = people[0].name;
  const h = open({ people, hirable });
  const sign = byClass(h.host, "div", "floor-empty-sign")[0];
  assert.equal(sign.hidden, false);
  assert.deepEqual(
    sign.find("p").map((line) => line.textContent),
    [`Just you and ${name} so far`, `Desks fill as you hire people. ${name} can also ask for them when a goal needs them.`],
  );
  const stageBox = { x: 0, y: 0, w: 1000, h: 760 };
  const at = positionOf(sign);
  assert.ok(at.x >= stageBox.x && at.x + 25 <= stageBox.x + stageBox.w && at.y >= stageBox.y && at.y + 25 <= stageBox.y + stageBox.h, `the sign at ${JSON.stringify(at)} is on the stage`);
  const button = sign.find("button")[0];
  assert.equal(button.textContent, "Hire people");
  assert.equal(button.getAttribute("aria-haspopup"), "dialog");
  button.fire("click");
  const popup = popupOf(h.host, "hire");
  assert.equal(popup.hidden, false);
  assert.equal(fake.activeElement, popup.find("h2")[0]);
  assert.equal(popup.find("h2")[0].textContent, "Hire people");
  assert.equal(press(h, "Escape").defaultPrevented, true);
  assert.equal(popup.hidden, true);
  assert.equal(fake.activeElement, button, "the focus goes back to the sign's button");
});

test("the sign goes once someone is hired, and the hire popup it opened then gives the focus to the office console", () => {
  const people = roster.filter((person) => person.role === "host");
  const h = open({ people, hirable });
  const sign = byClass(h.host, "div", "floor-empty-sign")[0];
  sign.find("button")[0].fire("click");
  h.store.setPersonas([...people, ...away]);
  h.t.flush();
  assert.equal(sign.hidden, true);
  const popup = popupOf(h.host, "hire");
  assert.equal(popup.hidden, false);
  press(h, "Escape");
  assert.equal(popup.hidden, true);
  assert.equal(fake.activeElement, buttonOf(h.host, "tag-console"));
});

test("an office with anyone besides the host has no sign", () => {
  assert.equal(byClass(open().host, "div", "floor-empty-sign")[0].hidden, true);
  const two = roster.filter((person) => person.role === "host" || person.id === "gwart");
  assert.equal(byClass(open({ people: two }).host, "div", "floor-empty-sign")[0].hidden, true);
});

test("the wheel zooms around the pointer, with the stage's own origin, and never zooms out past the fit", () => {
  const origin = { x: 40, y: 30 };
  const h = open({ origin });
  const view = floorOf(inputOf({ roster }));
  const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
  const begin = positions(h.host);
  const factor = wheelFactor(-300, false);
  stageOf(h.host).fire("wheel", { clientX: origin.x + 800, clientY: origin.y + 200, deltaY: -300, deltaMode: 0 });
  const camera = zoomAt(plan, layout, factor, 800, 200);
  const wanted = tagsOf(showPack, view, layoutOf(plan, 1000, 760, camera));
  const now = positions(h.host);
  assert.ok(camera.k > 1);
  for (const tag of wanted) {
    const at = now[`tag-${tag.personaId}`];
    assert.ok(Math.abs(at.x - tag.x) < 0.06 && Math.abs(at.y - tag.y) < 0.06, `${tag.personaId} at ${JSON.stringify(at)} against ${tag.x},${tag.y}`);
  }
  assert.notDeepEqual(now, begin);
  assert.equal(stageOf(h.host).fire("wheel", { clientX: origin.x + 100, clientY: origin.y + 100, deltaY: 100000, deltaMode: 0 }).defaultPrevented, true);
  for (let i = 0; i < 4; i++) stageOf(h.host).fire("wheel", { clientX: origin.x + 100, clientY: origin.y + 100, deltaY: 100000, deltaMode: 0 });
  assert.deepEqual(positions(h.host), begin, "back at the fit and no further");
  stageOf(h.host).fire("wheel", { clientX: origin.x + 500, clientY: origin.y + 300, deltaY: 100, deltaMode: 0 });
  assert.deepEqual(positions(h.host), begin, "zooming out at the fit changes nothing");
});

test("a right-button drag turns the floor while it is dragged and settles on a quarter on release, speaking the turn once", () => {
  const h = open();
  const view = floorOf(inputOf({ roster }));
  const stage = stageOf(h.host);
  const canvas = canvasOf(h.host);
  assert.equal(stage.fire("contextmenu", {}).defaultPrevented, true);
  stage.fire("pointerdown", { target: canvas, button: 2, clientX: 500, clientY: 300, pointerId: 1, pointerType: "mouse" });
  stage.fire("pointermove", { target: canvas, clientX: 500 + 300, clientY: 300, pointerId: 1, pointerType: "mouse" });
  const turned = tagsOf(showPack, view, layoutOf(plan, 1000, 760, fitCamera(plan, 300 / 220)));
  const mid = positions(h.host);
  for (const tag of turned) assert.ok(Math.abs(mid[`tag-${tag.personaId}`].x - tag.x) < 0.06 && Math.abs(mid[`tag-${tag.personaId}`].y - tag.y) < 0.06, `${tag.personaId} follows the drag`);
  assert.deepEqual(h.t.spoken, [], "nothing is said while the floor is being turned");
  stage.fire("pointerup", { target: canvas, button: 2, clientX: 800, clientY: 300, pointerId: 1, pointerType: "mouse" });
  const settled = tagsOf(showPack, view, layoutOf(plan, 1000, 760, fitCamera(plan, 1)));
  const rest = positions(h.host);
  for (const tag of settled) assert.ok(Math.abs(rest[`tag-${tag.personaId}`].x - tag.x) < 0.06 && Math.abs(rest[`tag-${tag.personaId}`].y - tag.y) < 0.06, `${tag.personaId} settles on the quarter`);
  assert.deepEqual(h.t.spoken, ["Floor turned to 90 degrees, window wall on the right."]);
  stage.fire("pointerdown", { target: canvas, button: 2, clientX: 500, clientY: 300, pointerId: 1, pointerType: "mouse" });
  stage.fire("pointermove", { target: canvas, clientX: 540, clientY: 300, pointerId: 1, pointerType: "mouse" });
  stage.fire("pointerup", { target: canvas, button: 2, clientX: 540, clientY: 300, pointerId: 1, pointerType: "mouse" });
  assert.deepEqual(positions(h.host), rest, "a drag that comes back to the same quarter leaves the floor where it was");
  assert.equal(h.t.spoken.length, 1, "and says nothing more");
});

test("a left press on a thing while zoomed does not capture the pointer until it has moved more than five pixels, and a click without that movement still acts", () => {
  const h = open({ stored: { theme: "night" } });
  stageOf(h.host).fire("wheel", { clientX: 500, clientY: 380, deltaY: -600, deltaMode: 0 });
  const stage = stageOf(h.host);
  const lamp = buttonOf(h.host, "tag-lamp");
  stage.fire("pointerdown", { target: lamp, button: 0, clientX: 300, clientY: 300, pointerId: 7, pointerType: "mouse" });
  assert.equal(stage.captures.size, 0, "a press alone captures nothing");
  stage.fire("pointermove", { target: lamp, clientX: 303, clientY: 304, pointerId: 7, pointerType: "mouse" });
  assert.equal(stage.captures.size, 0, "five pixels or fewer captures nothing");
  stage.fire("pointerup", { target: lamp, clientX: 303, clientY: 304, pointerId: 7, pointerType: "mouse" });
  lamp.fire("click", { clientX: 303, clientY: 304 });
  assert.equal(h.t.prefs.get().theme, "daylight", "the click was a click");
  stage.fire("pointerdown", { target: lamp, button: 0, clientX: 300, clientY: 300, pointerId: 7, pointerType: "mouse" });
  stage.fire("pointermove", { target: lamp, clientX: 310, clientY: 300, pointerId: 7, pointerType: "mouse" });
  assert.deepEqual([...stage.captures], [7], "past five pixels the press became a pan and holds the pointer");
  stage.fire("pointerup", { target: lamp, clientX: 310, clientY: 300, pointerId: 7, pointerType: "mouse" });
  lamp.fire("click", { clientX: 310, clientY: 300 });
  assert.equal(h.t.prefs.get().theme, "daylight", "a drag that began on the lamp does not switch it");
});

test("the owner's figure opens the You popup with a bust of the look the figure wears and a link to edit it, and the bust is made only when it shows", () => {
  const h = open();
  const you = popupOf(h.host, "you");
  assert.equal(you.hidden, true);
  assert.equal(you.find("img").length, 0, "no bust is made for a popup nobody opened");

  buttonOf(h.host, "tag-you").fire("click", { clientX: 0, clientY: 0 });

  assert.equal(you.hidden, false);
  assert.equal(you.getAttribute("role"), "dialog");
  assert.equal(you.getAttribute("aria-label"), "You");
  assert.equal(fake.activeElement, you.find("h2")[0]);
  assert.equal(you.find("img").length, 1);
  assert.equal(you.find("a").find((link) => link.textContent === "Edit your look")!.getAttribute("href"), "#/figure");
  assert.equal(you.find("a").find((link) => link.textContent === "Edit your look")!.className, "link-button");
  const plain = you.find("img")[0];

  h.store.ingest({ seq: 9, type: "owner.look_set", at: "2026-12-08T21:00:00Z", data: { look: { ...showPack.youLook, style: "spiky", hair: "#2a1f1a" } } } as never);
  h.t.flush();
  assert.notEqual(you.find("img")[0], plain, "a saved look redraws the open popup");
  assert.equal(you.find("img").length, 1);
});

test("a right click on a person opens a bar of icon shortcuts beside them, and a right click on empty floor opens nothing", () => {
  const h = open();
  const stage = stageOf(h.host);
  const canvas = canvasOf(h.host);
  const click = (x: number, y: number) => {
    stage.fire("pointerdown", { target: canvas, button: 2, clientX: x, clientY: y, pointerId: 1, pointerType: "mouse" });
    stage.fire("pointerup", { target: canvas, button: 2, clientX: x, clientY: y, pointerId: 1, pointerType: "mouse" });
  };
  click(1, 1);
  assert.equal(popupOf(h.host, "quick").hidden, true);
  for (let y = 100; y < 700 && popupOf(h.host, "quick").hidden; y += 10) for (let x = 100; x < 900 && popupOf(h.host, "quick").hidden; x += 10) click(x, y);
  const bar = popupOf(h.host, "quick");
  assert.equal(bar.hidden, false);
  assert.ok(bar.getAttribute("aria-label")!.startsWith("Shortcuts for "));
  assert.ok(bar.find("a").some((link) => link.textContent === "Open conversation"));
  assert.equal(press(h, "Escape").defaultPrevented, true);
  assert.equal(bar.hidden, true);
});

test("the right-click bar offers the full chat of a person, and no run link", () => {
  const h = open();
  const stage = stageOf(h.host);
  const canvas = canvasOf(h.host);
  const click = (x: number, y: number) => {
    stage.fire("pointerdown", { target: canvas, button: 2, clientX: x, clientY: y, pointerId: 1, pointerType: "mouse" });
    stage.fire("pointerup", { target: canvas, button: 2, clientX: x, clientY: y, pointerId: 1, pointerType: "mouse" });
  };
  for (let y = 100; y < 700 && popupOf(h.host, "quick").hidden; y += 10) for (let x = 100; x < 900 && popupOf(h.host, "quick").hidden; x += 10) click(x, y);
  const bar = popupOf(h.host, "quick");
  assert.equal(bar.hidden, false);
  const links = bar.find("a");
  assert.equal(links.filter((link) => /'s full chat$/.test(link.getAttribute("data-label") ?? "")).length, 1, bar.textContent);
  assert.equal(links.some((link) => /latest run|Watch .*run/.test(link.getAttribute("data-label") ?? "")), false);
  h.stop();
});

test("holding Alt over a person shows a peek card, and moving without Alt hides it", () => {
  const h = open();
  const stage = stageOf(h.host);
  const canvas = canvasOf(h.host);
  const peek = h.host.find("div").find((node) => node.className.includes("floor-peek"))!;
  const move = (x: number, y: number, altKey: boolean) => stage.fire("pointermove", { target: canvas, clientX: x, clientY: y, pointerId: 1, pointerType: "mouse", altKey });
  assert.equal(peek.hidden, true);
  for (let y = 100; y < 700 && peek.hidden; y += 10) for (let x = 100; x < 900 && peek.hidden; x += 10) move(x, y, false);
  assert.equal(peek.hidden, true, "no Alt, no peek");
  for (let y = 100; y < 700 && peek.hidden; y += 10) for (let x = 100; x < 900 && peek.hidden; x += 10) move(x, y, true);
  assert.equal(peek.hidden, false);
  assert.equal(peek.getAttribute("aria-hidden"), "true");
  assert.ok(peek.find("strong").length === 1);
  move(1, 1, false);
  assert.equal(peek.hidden, true);
});

test("pressing Alt while the pointer already rests on a person shows the peek with no mouse move, and releasing hides it", () => {
  const h = open();
  const stage = stageOf(h.host);
  const canvas = canvasOf(h.host);
  const peek = h.host.find("div").find((node) => node.className.includes("floor-peek"))!;
  const move = (x: number, y: number) => stage.fire("pointermove", { target: canvas, clientX: x, clientY: y, pointerId: 1, pointerType: "mouse", altKey: false });
  for (let y = 100; y < 700; y += 10) {
    for (let x = 100; x < 900; x += 10) {
      move(x, y);
      h.t.alt(true);
      if (!peek.hidden) {
        h.t.alt(false);
        assert.equal(peek.hidden, true);
        return;
      }
      h.t.alt(false);
    }
  }
  assert.fail("no person was found under the pointer");
});

test("a popup's close button comes first, so it can stay at the top while the popup scrolls", () => {
  const h = open();
  for (const kind of ["menu", "details", "help", "hire"]) {
    const popup = popupOf(h.host, kind);
    assert.equal(popup.children[0], byClass(popup, "button", "floor-popup-close")[0], kind);
  }
});

test("a popup says which bottom corners of the toasts it takes, when it takes the right one", () => {
  const h = open();
  const layer = byClass(h.host, "div", "floor-popups")[0];
  buttonOf(h.host, "tag-erlich").fire("click");
  const popup = popupOf(h.host, "details");
  let asked = 0;
  const placeIn = (x: number, width: number) => {
    layer.box = { x, y: 0, width, height: 760 };
    h.store.load(deskOf([run(`r${(asked += 1)}`, "dinesh", { approvals: [approval(`a${asked}`)] })]), null, { board: boardOf([]), usage: {} as never, goals: [] });
    h.t.flush();
    return popup.getAttribute("data-over-toasts");
  };

  assert.equal(placeIn(0, 5000), null);
  assert.equal(placeIn(1000, 400), "end");
  assert.equal(placeIn(0, 400), "both");
  assert.equal(placeIn(0, 5000), null);
  h.stop();
});
