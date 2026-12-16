import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, test } from "node:test";

import type { Hirable, Persona } from "../api.ts";
import { deskCentre, HOLD_MS as HOLD } from "../floorgrab.ts";
import { FALL_MS } from "../floorhand.ts";
import { clampCamera, panCamera } from "../floorcamera.ts";
import { fitCamera, FIGURE_HEIGHT, layoutOf, planOf, project, type Camera } from "../floorscene.ts";
import { assignDesks, showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { testStage } from "../testing/stageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const page = installPage();
const { fake, region } = page;
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const everything = ["persona.set_desk", "persona.swap_desks", "persona.hire"];
const plan = planOf(showPack);
let layout = layoutOf(plan, 1000, 760, fitCamera(plan));
const useCamera = (camera: Camera) => void (layout = layoutOf(plan, 1000, 760, camera));
let releaseGate: () => void = () => {};

afterEach(() => {
  releaseGate();
  page.gate = null;
});

const focused = (): string => {
  const node = fake.activeElement;
  return node === null ? "(nothing)" : node.id !== "" ? node.id : node.className !== "" ? node.className : `${node.tag}:${node.textContent}`;
};

const gate = () => {
  page.gate = new Promise((resolve) => void (releaseGate = resolve));
  return () => releaseGate();
};

type Sent = { type: string; payload: Record<string, string | null> };
type Answer = { status: number; body: unknown };
type Options = { shortcuts?: boolean; origin?: { x: number; y: number }; reduced?: boolean; people?: Persona[]; hirable?: Hirable[]; can?: string[]; refuse?: string; roster?: Persona[] };

const refusal = (message: string): Answer => ({ status: 409, body: { error: { code: "conflict", message } } });

function open(options: Options = {}) {
  fake.activeElement = null;
  layout = layoutOf(plan, 1000, 760, fitCamera(plan));
  const people = options.people ?? roster;
  const store = new Store();
  const seatOf = (id: string) => assignDesks(showPack, store.roster).seats.get(id)?.id ?? null;
  const personOf = (id: string, desk: string | null): Persona => ({ ...store.personaOf(id)!, desk });
  const last = (): Sent => JSON.parse(page.commands().at(-1)!.body);
  page.reset({
    "/api/v1/commands": () => {
      if (options.refuse !== undefined) return refusal(options.refuse);
      const { type, payload } = last();
      if (type === "persona.set_desk") return { status: 200, body: { result: personOf(payload.persona_id!, payload.desk) } };
      if (type === "persona.swap_desks") return { status: 200, body: { result: { personas: [personOf(payload.a!, seatOf(payload.b!)), personOf(payload.b!, seatOf(payload.a!))] } } };
      const hired = options.hirable?.find((person) => person.id === payload.persona_id);
      return { status: 200, body: { result: { id: payload.persona_id, name: hired?.name, role: hired?.role, desk: payload.desk } } };
    },
  });
  const t = testStage(fake, { origin: options.origin ?? { x: 0, y: 0 }, reduced: options.reduced ?? false, narrow: false, visible: true, width: 1000, height: 760, time: 1000 }, { floorView: "automatic", motion: "system", shortcuts: options.shortcuts ?? true });
  store.setPersonas(people);
  store.setHirable(options.hirable ?? []);
  store.setCapabilities(options.can ?? everything);
  store.load({ ...deskOf([]), as_of_seq: 1 }, null, { board: boardOf([]), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms: [] } });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return {
    t,
    host,
    store,
    stop,
    origin: options.origin ?? { x: 0, y: 0 },
    step(ms: number) {
      t.state.time = (t.state.time ?? 0) + ms;
      t.flush();
    },
  };
}

type Harness = ReturnType<typeof open>;

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className.split(" ").includes(className));
const stageOf = (host: TestElement) => byClass(host, "div", "floor-stage")[0];
const canvasOf = (host: TestElement) => stageOf(host).find("canvas")[0];
const tagOf = (host: TestElement, id: string) => stageOf(host).find("button").find((node) => node.id === `tag-${id}`)!;
const details = (host: TestElement) => host.find("section").find((node) => node.className.split(" ").includes("floor-details"))!;
const walkLine = (host: TestElement) => {
  const node = details(host).find("p").find((candidate) => candidate.className.includes("floor-details-walk"));
  return node === undefined || node.hidden ? null : node.textContent;
};
const positionOf = (node: TestElement) => {
  const [, x, y] = node.style.transform.match(/translate\((-?[\d.]+)px, (-?[\d.]+)px\)/)!;
  return { x: Number(x), y: Number(y) };
};
const notes = (host: TestElement) => byClass(host, "div", "desk-note");
const hint = (host: TestElement) => byClass(host, "div", "floor-drop-hint")[0];
const marks = (host: TestElement) => stageOf(host).find("g").filter((node) => node.getAttribute("class") === "floor-mark");
const markOf = (host: TestElement, desk: string) => marks(host).find((node) => node.getAttribute("data-desk") === desk)!;
const lifting = (host: TestElement) => stageOf(host).getAttribute("data-carrying") === "true";
const sent = (): Sent[] => page.commands().map((call) => JSON.parse(call.body));
const walkingNow = (h: Harness): boolean => h.t.frames.length > 0;
const finish = (h: Harness, seconds = 12) => {
  for (let k = 0; k < seconds * 10; k++) h.step(100);
};
const land = (h: Harness) => {
  h.t.state.time = (h.t.state.time ?? 0) + FALL_MS;
  h.t.advance(FALL_MS);
  h.t.flush();
};

const seat = (id: string) => assignDesks(showPack, roster).seats.get(id)!;
const bodyOf = (id: string, deskId?: string): [number, number] => {
  const at = deskId === undefined ? seat(id).at : showPack.desks.find((desk) => desk.id === deskId)!.at;
  const [x, y] = project(layout, at[0] + 1, at[1] - 0.5, FIGURE_HEIGHT / 2);
  return [x, y];
};
const deskPoint = (deskId: string): [number, number] => {
  const [x, y] = deskCentre(showPack.desks.find((desk) => desk.id === deskId)!);
  return project(layout, x, y);
};
const pointer = { pointerId: 1, pointerType: "mouse" };
const down = (h: Harness, [x, y]: [number, number], extra: Record<string, unknown> = {}) => stageOf(h.host).fire("pointerdown", { target: canvasOf(h.host), button: 0, clientX: x + h.origin.x, clientY: y + h.origin.y, ...pointer, ...extra });
const move = (h: Harness, [x, y]: [number, number], extra: Record<string, unknown> = {}) => stageOf(h.host).fire("pointermove", { clientX: x + h.origin.x, clientY: y + h.origin.y, ...pointer, ...extra });
const up = (h: Harness, [x, y]: [number, number], extra: Record<string, unknown> = {}) => stageOf(h.host).fire("pointerup", { clientX: x + h.origin.x, clientY: y + h.origin.y, ...pointer, ...extra });
const lift = (h: Harness, id: string, deskId?: string) => {
  const [x, y] = bodyOf(id, deskId);
  down(h, [x, y]);
  move(h, [x + 12, y + 6]);
};
const dragTo = (h: Harness, id: string, deskId: string) => {
  lift(h, id);
  const to = deskPoint(deskId);
  move(h, to);
  up(h, to);
};

test("picking up a figure lifts it: every desk is marked by what a drop would do, and a hint says it for the desk under the pointer", () => {
  const h = open();
  assert.equal(lifting(h.host), false);
  lift(h, "dinesh");

  assert.equal(lifting(h.host), true);
  assert.equal(marks(h.host).length, 16);
  const verdicts = Object.fromEntries(marks(h.host).map((node) => [node.getAttribute("data-desk")!, node.getAttribute("data-verdict")!]));
  assert.equal(verdicts["stealth-garage-3-4"], "free");
  assert.equal(verdicts["stealth-garage-1-2"], "swap");
  assert.equal(verdicts["stealth-garage-1-1"], "here");
  assert.equal(verdicts["pitch-deck"], "blocked");
  assert.deepEqual([...new Set(Object.values(verdicts))].sort(), ["blocked", "free", "here", "swap"]);
  assert.equal(stageOf(h.host).find("svg")[0].getAttribute("data-active"), "true");
  assert.equal(stageOf(h.host).find("svg")[0].getAttribute("aria-hidden"), "true");
  assert.equal(hint(h.host).hidden, true, "no banner until the pointer is over a desk");
  assert.equal(details(h.host).hidden, true, "a lift is not a click, so Details stays shut");
  assert.deepEqual(details(h.host).scrolled, [], "the page does not scroll away from the Map while a figure is carried");
  assert.equal(page.commands().length, 0, "lifting sends nothing");
});

test("each desk under the pointer glows and says in words what the drop does, the swap and the blocked desks included", () => {
  const h = open();
  lift(h, "dinesh");
  const says = (deskId: string) => {
    move(h, deskPoint(deskId));
    return [hint(h.host).textContent, markOf(h.host, deskId).getAttribute("data-over"), marks(h.host).filter((node) => node.getAttribute("data-over") === "true").length];
  };
  assert.deepEqual(says("stealth-garage-3-4"), ["Move Dinesh to Stealth garage, desk 3-4.", "true", 1]);
  assert.deepEqual(says("stealth-garage-1-2"), ["Swap Dinesh with Jared at Stealth garage, desk 1-2.", "true", 1]);
  assert.deepEqual(says("pitch-deck"), ["That is the host's desk.", "true", 1]);
  assert.deepEqual(says("stealth-garage-1-1"), ["Dinesh sits here.", "true", 1]);
  move(h, [5, 5]);
  assert.equal(marks(h.host).filter((node) => node.getAttribute("data-over") === "true").length, 0);
  assert.equal(hint(h.host).hidden, true);
});

test("the lifted figure's tag follows the pointer, and the figure's own desk is drawn empty while it is carried", () => {
  const h = open();
  const home = positionOf(tagOf(h.host, "dinesh"));
  lift(h, "dinesh");
  const to = deskPoint("goethe");
  move(h, to);
  const at = positionOf(tagOf(h.host, "dinesh"));
  assert.ok(Math.abs(at.x - to[0]) < 1, `tag x ${at.x} follows the pointer ${to[0]}`);
  assert.notDeepEqual(at, home);
  up(h, [5, 5]);
});

test("dropping on an empty desk sends persona.set_desk, says so politely, and the person falls into that desk's chair with no walk", async () => {
  const h = open();
  const old = positionOf(tagOf(h.host, "dinesh"));
  dragTo(h, "dinesh", "stealth-garage-3-4");
  assert.equal(lifting(h.host), false);
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_desk", payload: { persona_id: "dinesh", desk: "stealth-garage-3-4" } }]);
  assert.equal(region.textContent, "Dinesh moved to Stealth garage, desk 3-4.");
  assert.equal(h.store.personaOf("dinesh")?.desk, "stealth-garage-3-4");
  assert.equal(notes(h.host).length, 0);
  h.t.flush();
  assert.equal(walkLine(h.host), null, "they fall into the chair, so nobody walks");
  land(h);
  assert.equal(walkLine(h.host), null);
  assert.equal(walkingNow(h), false);

  const fresh = open({ people: roster.map((person) => (person.id === "dinesh" ? { ...person, desk: "stealth-garage-3-4" } : person)) });
  const there = positionOf(tagOf(fresh.host, "dinesh"));
  assert.deepEqual(positionOf(tagOf(h.host, "dinesh")), there, "it ends where a figure that never moved would sit");
  assert.ok(Math.hypot(old.x - there.x, old.y - there.y) > 100);
});

test("with Motion off or reduced motion the figure is at its new desk at once and nothing is scheduled", async () => {
  const h = open({ reduced: true });
  dragTo(h, "dinesh", "stealth-garage-3-4");
  await page.settle();
  h.t.flush();

  assert.equal(walkLine(h.host), null);
  assert.equal(walkingNow(h), false);
  h.t.advance(1);
  assert.equal(h.t.timers.length, 0);
  assert.equal(sent().length, 1);
  const fresh = open({ reduced: true, people: roster.map((person) => (person.id === "dinesh" ? { ...person, desk: "stealth-garage-3-4" } : person)) });
  assert.deepEqual(positionOf(tagOf(h.host, "dinesh")), positionOf(tagOf(fresh.host, "dinesh")));
});

test("dropping on an occupied desk swaps at once, with no question, and says who swapped with whom once", async () => {
  const h = open();
  dragTo(h, "dinesh", "stealth-garage-1-2");
  assert.equal(lifting(h.host), false);
  assert.equal(notes(h.host).length, 0);
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.swap_desks", payload: { a: "dinesh", b: "jared" } }]);
  assert.equal(region.textContent, "Dinesh and Jared swapped desks.");
  assert.equal(h.store.personaOf("dinesh")?.desk, "stealth-garage-1-2");
  assert.equal(h.store.personaOf("jared")?.desk, "stealth-garage-1-1");
  assert.equal(notes(h.host).length, 0);
  assert.equal(focused(), "tag-dinesh", "focus goes back to the person who was moved");
  h.t.flush();
  assert.equal(walkLine(h.host), null, "Dinesh falls into Jared's chair");
  h.t.advance(0);
  tagOf(h.host, "jared").focus();
  tagOf(h.host, "jared").fire("click");
  assert.equal(details(h.host).find("h2")[0].textContent, "Jared");
  assert.equal(walkLine(h.host), "Walking to their desk", "the person who was sitting there walks to the desk Dinesh left");
});

test("a swap the engine refuses shows its sentence at the desk and puts the figure back", async () => {
  const h = open({ refuse: "Jared has no desk to swap." });
  dragTo(h, "dinesh", "stealth-garage-1-2");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.swap_desks", payload: { a: "dinesh", b: "jared" } }]);
  assert.equal(notes(h.host).length, 1);
  assert.equal(notes(h.host)[0].find("p")[0].textContent, "Jared has no desk to swap.");
  assert.equal(region.textContent, "Dinesh and Jared were not swapped. Jared has no desk to swap.");
  assert.equal(h.store.personaOf("dinesh")?.desk ?? null, null);
  assert.equal(focused(), "button:Close");
  assert.equal(details(h.host).hidden, true, "a refused drop opens no Details");
  h.t.flush();
  h.t.advance(0);
  select(h, "dinesh");
  assert.equal(walkLine(h.host), "Walking to their desk");
});

test("dropping on the host desk sends the move anyway, shows the engine's own sentence beside the desk and puts the figure back", async () => {
  const h = open({ refuse: "That is the host's desk." });
  dragTo(h, "dinesh", "pitch-deck");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_desk", payload: { persona_id: "dinesh", desk: "pitch-deck" } }]);
  assert.equal(notes(h.host).length, 1);
  const note = notes(h.host)[0];
  assert.equal(note.getAttribute("data-refused"), "true");
  assert.equal(note.find("p")[0].textContent, "That is the host's desk.");
  assert.equal(region.textContent, "Dinesh was not moved. That is the host's desk.");
  assert.equal(h.store.personaOf("dinesh")?.desk ?? null, null, "nothing moved");
  assert.equal(focused(), "button:Close");
  h.t.flush();
  assert.equal(walkLine(h.host), null, "a drop on a desk they cannot take falls straight back into their own chair");

  note.find("button")[0].fire("click");
  assert.equal(notes(h.host).length, 0);
  assert.equal(focused(), "tag-dinesh", "focus returns to the person's tag");
});

test("a command that fails puts the figure back and shows the engine's sentence, and the figure can be picked up again", async () => {
  const h = open({ refuse: "Gwart sits there. Swap with them instead." });
  dragTo(h, "dinesh", "stealth-garage-3-4");
  await page.settle();

  assert.equal(notes(h.host)[0].find("p")[0].textContent, "Gwart sits there. Swap with them instead.");
  assert.equal(region.textContent, "Dinesh was not moved. Gwart sits there. Swap with them instead.");
  assert.equal(h.store.personaOf("dinesh")?.desk ?? null, null);
  notes(h.host)[0].fire("keydown", { key: "Escape" });
  assert.equal(notes(h.host).length, 0);
  land(h);
  finish(h);
  lift(h, "dinesh");
  assert.equal(lifting(h.host), true);
  assert.equal(h.store.personaOf("dinesh")?.desk ?? null, null);
});

test("dropping a person on their own desk sends nothing", async () => {
  const h = open();
  dragTo(h, "dinesh", "stealth-garage-1-1");
  await page.settle();

  assert.equal(page.commands().length, 0);
  assert.equal(notes(h.host).length, 0);
  assert.equal(h.t.spoken.at(-1), "Dinesh stays at Stealth garage, desk 1-1.");
  assert.equal(lifting(h.host), false);
});

test("dropping anywhere that is not a desk cancels: nothing is sent and the figure is back", async () => {
  const h = open();
  lift(h, "dinesh");
  const aisle = project(layout, 12.5, 6.1);
  move(h, aisle);
  up(h, aisle);
  await page.settle();

  assert.equal(page.commands().length, 0);
  assert.equal(lifting(h.host), false);
  assert.equal(stageOf(h.host).find("svg")[0].getAttribute("data-active"), "false");
  assert.equal(h.t.spoken.at(-1), "Dinesh stays at Stealth garage, desk 1-1.");
  h.t.flush();
  assert.equal(walkLine(h.host), null, "dropped in the aisle, they fall back into their own chair");
  land(h);
  assert.equal(walkingNow(h), false);
});

test("dropped off the floor altogether, the person is simply back at their desk with nothing walking", async () => {
  const h = open();
  lift(h, "dinesh");
  move(h, [5, 5]);
  up(h, [5, 5]);
  await page.settle();
  land(h);

  assert.equal(page.commands().length, 0);
  assert.equal(walkLine(h.host), null);
  assert.equal(walkingNow(h), false);
});

test("Escape during the lift puts the person back and sends nothing, and the selection is not cleared by it", async () => {
  const h = open();
  const at = bodyOf("dinesh");
  down(h, at);
  up(h, at);
  lift(h, "dinesh");
  move(h, deskPoint("stealth-garage-3-4"));
  const event = stageOf(h.host).fire("keydown", { key: "Escape" });
  await page.settle();

  assert.equal(event.defaultPrevented, true);
  assert.equal(lifting(h.host), false);
  assert.equal(page.commands().length, 0);
  assert.equal(h.t.spoken.at(-1), "Dinesh stays at Stealth garage, desk 1-1.");
  assert.equal(details(h.host).find("h2")[0].textContent, "Dinesh");
  assert.equal(focused(), "tag-dinesh");
  const second = stageOf(h.host).fire("keydown", { key: "Escape" });
  assert.equal(second.defaultPrevented, false, "with nothing lifted Escape is left to the floor");
});

test("a lift is announced politely in words, and a pointer-cancel puts the person back", async () => {
  const h = open();
  lift(h, "dinesh");
  assert.equal(h.t.spoken.at(-1), "Dragging Dinesh. Drop on a highlighted desk, or press Escape to put them back.");
  stageOf(h.host).fire("pointercancel", pointer);
  assert.equal(lifting(h.host), false);
  assert.equal(page.commands().length, 0);
});

test("a person whose command is still running cannot be picked up again", async () => {
  const h = open();
  let release: () => void = () => {};
  page.gate = new Promise((resolve) => void (release = resolve));
  dragTo(h, "dinesh", "stealth-garage-3-4");
  assert.equal(page.commands().length, 1);

  lift(h, "dinesh");
  assert.equal(lifting(h.host), false, "busy: nothing lifts");
  lift(h, "jared");
  assert.equal(lifting(h.host), true, "someone else can still be moved");
  stageOf(h.host).fire("keydown", { key: "Escape" });
  release();
  await page.settle();
  h.t.flush();
  assert.equal(h.store.personaOf("dinesh")?.desk, "stealth-garage-3-4");
  lift(h, "dinesh", "stealth-garage-3-4");
  assert.equal(lifting(h.host), false, "a falling figure cannot be picked up either");
  land(h);
  lift(h, "dinesh", "stealth-garage-3-4");
  assert.equal(lifting(h.host), true);
});

test("someone without the capability to move people cannot lift anyone and sees no menu", () => {
  const h = open({ can: [] });
  lift(h, "dinesh");
  assert.equal(lifting(h.host), false);
  tagOf(h.host, "dinesh").fire("click");
  assert.equal(byClass(h.host, "div", "floor-move")[0].hidden, true);
});

test("a press that does not move is a click: it selects the figure and lifts nothing", () => {
  const h = open();
  const at = bodyOf("jared");
  down(h, at);
  up(h, at);
  assert.equal(lifting(h.host), false);
  assert.equal(details(h.host).find("h2")[0].textContent, "Jared");
  const [x, y] = bodyOf("dinesh");
  down(h, [x, y]);
  move(h, [x + 2, y + 1]);
  up(h, [x + 2, y + 1]);
  assert.equal(lifting(h.host), false, "a slip of two pixels is not a lift");
});

test("a touch lifts after a half-second hold, and a swipe before that is left to the page", () => {
  const h = open();
  const [x, y] = bodyOf("dinesh");
  down(h, [x, y], { pointerType: "touch" });
  h.t.advance(499);
  assert.equal(lifting(h.host), false);
  h.t.advance(2);
  assert.equal(lifting(h.host), true);
  stageOf(h.host).fire("keydown", { key: "Escape" });

  down(h, [x, y], { pointerType: "touch" });
  move(h, [x + 30, y], { pointerType: "touch" });
  h.t.advance(600);
  assert.equal(lifting(h.host), false, "it moved, so it was a swipe");
});

test("a person can be lifted by their tag, and the click that ends the drag does not toggle the selection", async () => {
  const h = open();
  const tag = tagOf(h.host, "dinesh");
  tag.fire("pointerdown", { button: 0, clientX: 300, clientY: 300, ...pointer });
  move(h, [330, 320]);
  assert.equal(lifting(h.host), true);
  const to = deskPoint("stealth-garage-3-4");
  move(h, to);
  up(h, to);
  tag.fire("click", { detail: 1 });
  await page.settle();
  assert.equal(sent().length, 1);
  assert.equal(details(h.host).hidden, true, "the click that ends the drag opens nothing");
  tag.fire("click", { detail: 1 });
  assert.equal(details(h.host).find("h2")[0].textContent, "Dinesh", "the next click is a normal one");
  assert.equal(details(h.host).hidden, false);
});

test("a drop never opens Details, whatever the desk and whatever the pointer; only a click does", async () => {
  const drops: { name: string; to: () => [number, number]; options?: Options; extra?: Record<string, unknown> }[] = [
    { name: "a free desk", to: () => deskPoint("stealth-garage-3-4") },
    { name: "a swap", to: () => deskPoint("stealth-garage-1-2") },
    { name: "a refused desk", to: () => deskPoint("pitch-deck"), options: { refuse: "That is the host's desk." } },
    { name: "their own desk", to: () => deskPoint("stealth-garage-1-1") },
    { name: "off the desks", to: () => [5, 5] },
  ];
  for (const drop of drops) {
    const h = open(drop.options);
    lift(h, "dinesh");
    const to = drop.to();
    move(h, to);
    up(h, to);
    canvasOf(h.host).fire("click", { detail: 1 });
    await page.settle();
    land(h);
    assert.equal(details(h.host).hidden, true, `a drop on ${drop.name} opens no Details`);
  }
  const touch = open();
  const [x, y] = bodyOf("dinesh");
  down(touch, [x, y], { pointerType: "touch" });
  touch.t.advance(HOLD);
  assert.equal(lifting(touch.host), true);
  const to = deskPoint("stealth-garage-3-4");
  move(touch, to, { pointerType: "touch" });
  up(touch, to, { pointerType: "touch" });
  await page.settle();
  land(touch);
  assert.equal(details(touch.host).hidden, true, "a touch drop opens no Details either");
  const at = bodyOf("jared");
  down(touch, at);
  up(touch, at);
  assert.equal(details(touch.host).hidden, false, "a click still opens them");
  assert.equal(details(touch.host).find("h2")[0].textContent, "Jared");
});

test("a person who leaves the floor while they are lifted is put down and nothing is sent", async () => {
  const h = open();
  lift(h, "dinesh");
  h.store.dismissed("dinesh");
  assert.equal(lifting(h.host), false);
  up(h, deskPoint("stealth-garage-3-4"));
  assert.equal(page.commands().length, 0);
});

function select(h: Harness, id: string) {
  tagOf(h.host, id).focus();
  tagOf(h.host, id).fire("click");
}

const moveBox = (h: Harness) => byClass(h.host, "div", "floor-move")[0];
type Field = TestElement & { value: string; disabled: boolean };
const selectOf = (h: Harness) => moveBox(h).byId("move-select") as Field;
const goOf = (h: Harness) => moveBox(h).byId("move-go") as Field;
const choose = (h: Harness, deskId: string) => {
  const field = selectOf(h);
  field.value = deskId;
  field.fire("change");
};
const groupsOf = (h: Harness) => selectOf(h).find("optgroup").map((group) => [group.getAttribute("label"), group.find("option").map((option) => option.textContent)] as const);
const questionOf = (h: Harness) => byClass(moveBox(h), "div", "desk-note")[0];
const regionKey = (h: Harness, key: string) => byClass(h.host, "section", "floor-region")[0].fire("keydown", { key, ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement ?? undefined });

test("the Move to desk menu is one labelled select with two groups and a Move button: one Tab stop, free desks and swap partners by room", async () => {
  const h = open();
  select(h, "dinesh");
  const box = moveBox(h);
  assert.equal(box.hidden, false);
  assert.equal(box.find("label")[0].getAttribute("for"), "move-select");
  assert.equal(box.find("label")[0].textContent, "Move to desk");
  assert.equal(selectOf(h).tag, "select");
  assert.equal(box.find("select").length, 1);
  assert.deepEqual(groupsOf(h).map(([label]) => label), ["Free desks", "Swap with"]);
  const [free, swap] = groupsOf(h);
  assert.deepEqual(free[1], ["Stealth garage, desk 3-4"]);
  assert.ok(swap[1].includes("Goethe: swap with Gilfoyle"));
  assert.ok(swap[1].includes("Stealth garage, desk 1-2: swap with Jared"));
  assert.ok(![...free[1], ...swap[1]].some((label) => label.startsWith("Pitch deck")), "the host desk is not offered");
  assert.equal(selectOf(h).find("option")[0].textContent, "Choose a desk");
  assert.equal(goOf(h).disabled, true, "Move waits for a choice");
  assert.equal(box.find("button").length, 1, "one button, not one per desk");

  choose(h, "stealth-garage-3-4");
  assert.equal(goOf(h).disabled, false);
  goOf(h).fire("click");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.set_desk", payload: { persona_id: "dinesh", desk: "stealth-garage-3-4" } }]);
  assert.equal(region.textContent, "Dinesh moved to Stealth garage, desk 3-4.");
  assert.equal(selectOf(h).value, "", "the choice is cleared");
  assert.equal(focused(), "move-select", "focus stays on the control");
  h.t.flush();
  assert.equal(walkLine(h.host), "Walking to their desk", "the figure walks from its desk, as nobody dropped it");
});

test("a swap from the menu sends persona.swap_desks at once, says who swapped with whom, and keeps focus on the select", async () => {
  const h = open();
  select(h, "dinesh");
  choose(h, "goethe");
  goOf(h).fire("click");
  assert.equal(questionOf(h), undefined, "no question stands between the choice and the swap");
  await page.settle();

  assert.deepEqual(sent(), [{ type: "persona.swap_desks", payload: { a: "dinesh", b: "gilfoyle" } }]);
  assert.equal(region.textContent, "Dinesh and Gilfoyle swapped desks.");
  assert.equal(focused(), "move-select");
});

test("a swap from the menu that the engine refuses shows the sentence beside the control and keeps the choice", async () => {
  const h = open({ refuse: "Gilfoyle has no desk to swap." });
  select(h, "dinesh");
  choose(h, "goethe");
  goOf(h).fire("click");
  await page.settle();

  const failure = moveBox(h).find("p").find((node) => node.className.includes("field-error"))!;
  assert.equal(failure.textContent, "Gilfoyle has no desk to swap.");
  assert.equal(region.textContent, "Dinesh and Gilfoyle were not swapped. Gilfoyle has no desk to swap.");
  assert.equal(selectOf(h).value, "goethe");
  assert.equal(focused(), "move-select");
});

test("the engine's refusal shows beside the control, the choice stays for another try, and the control keeps its focus", async () => {
  const h = open({ refuse: "The office is moving." });
  select(h, "dinesh");
  choose(h, "stealth-garage-3-4");
  goOf(h).fire("click");
  await page.settle();

  const failure = moveBox(h).find("p").find((node) => node.className.includes("field-error"))!;
  assert.equal(failure.textContent, "The office is moving.");
  assert.equal(selectOf(h).getAttribute("aria-describedby"), failure.id);
  assert.equal(region.textContent, "Dinesh was not moved. The office is moving.");
  assert.equal(selectOf(h).value, "stealth-garage-3-4");
  assert.equal(focused(), "move-select");
  choose(h, "bansuri");
  assert.equal(moveBox(h).find("p").some((node) => node.className.includes("field-error")), false, "a new choice clears the sentence");
});

test("a refused move of one person never shows its sentence on the next person's menu", async () => {
  const h = open({ refuse: "The office is moving." });
  select(h, "dinesh");
  choose(h, "stealth-garage-3-4");
  const release = gate();
  goOf(h).fire("click");
  select(h, "jared");
  release();
  await page.settle();

  assert.equal(moveBox(h).find("p").some((node) => node.className.includes("field-error")), false);
  assert.equal(selectOf(h).value, "");
  assert.notEqual(focused(), "move-select", "and does not steal the focus either");
});

test("the host's select and Move are disabled with the reason beside them", () => {
  const h = open();
  select(h, "erlich");
  assert.equal(moveBox(h).hidden, false);
  assert.equal(selectOf(h).disabled, true);
  assert.equal(goOf(h).disabled, true);
  assert.match(moveBox(h).byId("move-note")!.textContent, /keeps the host desk/);
  assert.equal(selectOf(h).getAttribute("aria-describedby"), "move-note");
});

test("a person who is busy moving has the select and Move disabled until the engine answers", async () => {
  const h = open();
  select(h, "dinesh");
  choose(h, "stealth-garage-3-4");
  const release = gate();
  goOf(h).fire("click");

  assert.equal(selectOf(h).disabled, true);
  assert.equal(goOf(h).disabled, true);
  assert.equal(goOf(h).textContent, "Moving…");
  release();
  await page.settle();
  assert.equal(selectOf(h).disabled, false);
  assert.equal(goOf(h).textContent, "Move");
});

test("a person whose move from the menu is still running cannot be lifted by the pointer, and one who is walking cannot be lifted by their tag", async () => {
  const h = open();
  select(h, "dinesh");
  choose(h, "stealth-garage-3-4");
  const release = gate();
  goOf(h).fire("click");
  lift(h, "dinesh");
  assert.equal(lifting(h.host), false, "the engine has not answered yet");
  release();
  await page.settle();
  h.t.flush();

  const tag = tagOf(h.host, "dinesh");
  tag.fire("pointerdown", { button: 0, clientX: 300, clientY: 300, ...pointer });
  move(h, [340, 330]);
  assert.equal(lifting(h.host), false, "the figure is walking to its new desk");
  finish(h);
  tag.fire("pointerdown", { button: 0, clientX: 300, clientY: 300, ...pointer });
  move(h, [340, 330]);
  assert.equal(lifting(h.host), true, "once it has arrived it can be lifted again");
});

test("M on a focused tag selects the person and moves focus to the Move to desk select, and the tag says so with aria-keyshortcuts", () => {
  const h = open();
  const tag = tagOf(h.host, "jared");
  assert.equal(tag.getAttribute("aria-keyshortcuts"), "M");
  tag.focus();
  const event = regionKey(h, "m");

  assert.equal(event.defaultPrevented, true);
  assert.equal(details(h.host).find("h2")[0].textContent, "Jared");
  assert.equal(focused(), "move-select");
  assert.equal(details(h.host).hidden, false, "Details is open beside the person");
});

test("with single-key shortcuts off M does nothing and the tags advertise no key", () => {
  const h = open({ shortcuts: false });
  const tag = tagOf(h.host, "jared");
  assert.equal(tag.getAttribute("aria-keyshortcuts"), null);
  tag.focus();
  const event = regionKey(h, "m");
  assert.equal(event.defaultPrevented, false);
  assert.notEqual(focused(), "move-select");
});

test("M on the host does not move focus into a disabled select, and typing M inside Details is left to the control", () => {
  const h = open();
  tagOf(h.host, "erlich").focus();
  assert.equal(regionKey(h, "m").defaultPrevented, false);
  select(h, "dinesh");
  selectOf(h).focus();
  assert.equal(regionKey(h, "m").defaultPrevented, false, "type-ahead in the select is not stolen");
});

test("the floor's help text names Move to desk and the M key, and the version without letters names the office menu", async () => {
  const { floorHelp, floorHelpWithoutLetters } = await import("../floornav.ts");
  assert.match(floorHelp, /M opens Move to desk for the person you are on/);
  assert.match(floorHelpWithoutLetters, /office menu/);
});

test("a second finger or pointer does not steer, drop or cancel a lift it did not start", async () => {
  const h = open();
  lift(h, "dinesh");
  const first = positionOf(tagOf(h.host, "dinesh"));
  move(h, deskPoint("goethe"), { pointerId: 2 });
  assert.deepEqual(positionOf(tagOf(h.host, "dinesh")), first);
  up(h, deskPoint("stealth-garage-3-4"), { pointerId: 2 });
  assert.equal(lifting(h.host), true);
  assert.equal(page.commands().length, 0);
  up(h, deskPoint("stealth-garage-3-4"));
  await page.settle();
  assert.equal(page.commands().length, 1);
});

test("after a lift and its drop the very next keyboard activation of a tag is not swallowed, though the click that ends the drag is", async () => {
  const h = open();
  dragTo(h, "dinesh", "stealth-garage-3-4");
  await page.settle();
  h.t.flush();
  finish(h);
  h.t.advance(1);
  select(h, "jared");
  assert.equal(details(h.host).find("h2")[0].textContent, "Jared");
});

test("a press on the Map whose pointerup was lost is not armed either", () => {
  const h = open();
  const [x, y] = bodyOf("dinesh");
  down(h, [x, y], { buttons: 1 });
  move(h, [x + 20, y + 20], { buttons: 0 });
  assert.equal(lifting(h.host), false);
  move(h, [x + 40, y + 20], { buttons: 1 });
  assert.equal(lifting(h.host), false);
});

test("a lift keeps the page from scrolling under a finger for as long as it lasts, and not a moment longer", async () => {
  const h = open();
  assert.deepEqual(h.t.guards, []);
  lift(h, "dinesh");
  assert.deepEqual(h.t.guards, [true]);
  stageOf(h.host).fire("keydown", { key: "Escape" });
  assert.deepEqual(h.t.guards, [true, false]);

});

test("a person who is the host is not lifted: the page says so, and the drop on the host desk by someone else is still the engine's to refuse", () => {
  const h = open();
  const [x, y] = bodyOf("erlich");
  down(h, [x, y]);
  move(h, [x + 15, y + 8]);
  assert.equal(lifting(h.host), false);
  assert.equal(h.t.spoken.at(-1), "Erlich is the host and keeps the host desk. Make someone else host first.");
});

test("a refused swap leaves the refusal line below the desk, clear of both people's tags, and no desk stays marked", async () => {
  const h = open({ refuse: "Jared has no desk to swap." });
  dragTo(h, "dinesh", "stealth-garage-1-2");
  await page.settle();

  assert.equal(stageOf(h.host).find("svg")[0].getAttribute("data-active"), "false");
  const line = positionOf(notes(h.host)[0]);
  assert.ok(line.y > positionOf(tagOf(h.host, "dinesh")).y, "below the dropped person's tag");
  assert.ok(line.y > positionOf(tagOf(h.host, "jared")).y, "below the holder's tag");
});

test("a pointer-cancel that nobody lifted for leaves an open refusal line alone, and one from another pointer leaves a lift alone", async () => {
  const h = open({ refuse: "Jared has no desk to swap." });
  dragTo(h, "dinesh", "stealth-garage-1-2");
  await page.settle();
  stageOf(h.host).fire("pointercancel", pointer);
  assert.equal(notes(h.host).length, 1);
  notes(h.host)[0].find("button")[0].fire("click");

  lift(h, "jared");
  stageOf(h.host).fire("pointercancel", { pointerId: 9, pointerType: "touch" });
  assert.equal(lifting(h.host), true);
  stageOf(h.host).fire("pointercancel", pointer);
  assert.equal(lifting(h.host), false);
});

test("at a floor turned a quarter, a lift, the desks under the pointer and the drop all follow the turned view", async () => {
  const h = open({ reduced: true });
  regionKey(h, "e");
  useCamera(fitCamera(plan, 1));
  dragTo(h, "dinesh", "stealth-garage-3-4");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "persona.set_desk", payload: { persona_id: "dinesh", desk: "stealth-garage-3-4" } }]);
  lift(h, "jared");
  move(h, deskPoint("goethe"));
  assert.equal(hint(h.host).textContent, "Swap Jared with Gilfoyle at Goethe.");
});

test("zoomed in and then panned, a lift and a drop still land on the desks drawn under the pointer", async () => {
  const h = open({ reduced: true });
  const zoom = h.host.find("button").find((button) => button.textContent.startsWith("Zoom in"))!;
  zoom.fire("click");
  const zoomed = clampCamera(plan, { ...fitCamera(plan), k: 1.4 });
  useCamera(zoomed);
  const before = layout;
  const resting = positionOf(tagOf(h.host, "bighead"));
  down(h, [15, 25]);
  move(h, [55, 50]);
  up(h, [55, 50]);
  useCamera(panCamera(plan, before, 40, 25));
  assert.equal(lifting(h.host), false);
  assert.ok(Math.abs(positionOf(tagOf(h.host, "bighead")).x - resting.x - 40) < 1, "the floor really was panned by the drag on the empty stage");
  dragTo(h, "bighead", "stealth-garage-3-4");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "persona.set_desk", payload: { persona_id: "bighead", desk: "stealth-garage-3-4" } }]);
});

test("a stage that is not at the corner of the page: every pointer position is read relative to the stage", async () => {
  const h = open({ origin: { x: 120, y: 60 } });
  dragTo(h, "dinesh", "stealth-garage-3-4");
  await page.settle();
  assert.deepEqual(sent(), [{ type: "persona.set_desk", payload: { persona_id: "dinesh", desk: "stealth-garage-3-4" } }]);
  const wrong = open({ origin: { x: 120, y: 60 } });
  const [x, y] = bodyOf("jared");
  stageOf(wrong.host).fire("pointerdown", { target: canvasOf(wrong.host), button: 0, clientX: x, clientY: y, ...pointer });
  stageOf(wrong.host).fire("pointermove", { clientX: x + 20, clientY: y + 20, ...pointer });
  assert.equal(lifting(wrong.host), false, "a press at the stage's own coordinates misses when the stage is elsewhere");
});
