import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Persona, Room, Run, Task } from "../api.ts";
import { stateWord, type StateKind } from "../floormodel.ts";
import { ringOf } from "../floorscene.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, room, run, task, team } from "../testing/floorkit.ts";
import { type Recorded } from "../testing/recording.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor, type FloorEnv } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

type Options = { personas?: Persona[]; runs?: Run[]; tasks?: Task[]; rooms?: Room[]; env?: (env: FloorEnv) => FloorEnv };

function open(options: Options = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { narrow: false, width: 600, height: 500 });
  const store = new Store();
  store.setPersonas(options.personas ?? roster);
  store.load(deskOf(options.runs ?? []), null, { board: boardOf(options.tasks ?? []), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms: options.rooms ?? [] } });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, options.env ? options.env(t.env) : t.env);
  t.flush();
  return { t, store, host, stop };
}

type Harness = ReturnType<typeof open>;

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const stageOf = (host: TestElement) => byClass(host, "div", "floor-stage")[0];
const tags = (host: TestElement) => stageOf(host).find("button").filter((node) => node.className === "floor-tag");
const tagOf = (host: TestElement, id: string) => tags(host).find((node) => node.id === `tag-${id}`)!;
const closeup = (host: TestElement) => host.find("canvas").find((node) => node.getAttribute("class") === "floor-closeup") as Recorded & TestElement;
const stateLine = (host: TestElement) => byClass(host, "p", "floor-details-state")[0]?.textContent ?? "";
const select = (h: Harness, id: string) => tagOf(h.host, id).fire("click");
const marks = (canvas: Recorded) => ({
  tape: canvas.calls.filter((call) => call.name === "stroke" && call.stroke === "#ffc857").length,
  bubble: canvas.calls.filter((call) => call.name === "fillRect" && call.fill === ringOf(showPack, "needs_you", "night")).length,
  zs: canvas.calls.filter((call) => call.name === "stroke" && call.stroke === "#aab6d8").length,
});

const asked = (id: string, persona: string) => run(id, persona, { approvals: [approval(`a-${id}`)] });
const frozenTask = (id: string, persona: string) => task(id, { persona_id: persona, state: "frozen", frozen: "safety stop", attention: "frozen" });

test("until a desk is selected the close-up is not shown, and then it is a picture the screen reader skips", () => {
  const h = open();
  assert.equal(closeup(h.host).hidden, true);
  assert.equal(closeup(h.host).calls.length, 0, "nothing is drawn for nobody");
  select(h, "dinesh");
  const canvas = closeup(h.host);
  assert.equal(canvas.hidden, false);
  assert.ok(canvas.calls.length > 10, "the station was drawn");
  assert.equal(canvas.getAttribute("aria-hidden"), "true");
  assert.equal(canvas.getAttribute("tabindex"), null);
  assert.deepEqual([canvas.children.length, canvas.getAttribute("role"), canvas.getAttribute("aria-label")], [0, null, null]);
  tagOf(h.host, "dinesh").fire("click");
  assert.equal(closeup(h.host).hidden, true, "clearing the selection hides it");
});

test("the close-up and the Details say the same thing: each state shows its word in the panel and its props in the picture", () => {
  const cases: [string, StateKind, Options, { tape: number; bubble: number; zs: number }][] = [
    ["gwart", "coned_off", { tasks: [frozenTask("t1", "gwart")] }, { tape: 2, bubble: 0, zs: 0 }],
    ["dinesh", "needs_you", { runs: [asked("r1", "dinesh")] }, { tape: 0, bubble: 2, zs: 0 }],
    ["jared", "idle", {}, { tape: 0, bubble: 0, zs: 3 }],
    ["carla", "working", { runs: [run("r2", "carla")], tasks: [task("t2", { persona_id: "carla", run_id: "r2", state: "active" })] }, { tape: 0, bubble: 0, zs: 0 }],
  ];
  for (const [id, kind, options, expected] of cases) {
    const h = open(options);
    select(h, id);
    assert.ok(stateLine(h.host).includes(stateWord({ kind })), `${id}: the panel says ${stateWord({ kind })}`);
    assert.equal(tagOf(h.host, id).getAttribute("data-state"), kind);
    assert.deepEqual(marks(closeup(h.host)), expected, `${id} is ${kind} in the picture`);
  }
});

test("the picture follows the desk: a new state redraws it, and what the desk's own facts do not change redraws nothing", () => {
  const h = open();
  select(h, "dinesh");
  const canvas = closeup(h.host);
  const first = canvas.calls.length;
  assert.deepEqual(marks(canvas).bubble, 0);
  h.store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  h.t.flush();
  assert.equal(closeup(h.host).calls.length, first, "the same facts again draw nothing");
  h.store.load(deskOf([asked("r1", "jared")]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  h.t.flush();
  assert.equal(closeup(h.host).calls.length, first, "another desk's request is not this desk's picture");
  h.store.load(deskOf([asked("r2", "dinesh")]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  h.t.flush();
  assert.ok(closeup(h.host).calls.length > first, "this desk's request redraws it");
  assert.equal(marks(closeup(h.host)).bubble, 2);
  assert.ok(stateLine(h.host).includes("Needs you"));
});

test("the picture is drawn again for another theme and for another size, and once for the same", () => {
  const h = open();
  select(h, "dinesh");
  const canvas = closeup(h.host);
  const first = canvas.calls.length;
  h.t.changed();
  assert.equal(closeup(h.host).calls.length, first, "a change that changes nothing draws nothing");
  h.t.state.dark = false;
  h.t.changed();
  const day = closeup(h.host).calls.length;
  assert.ok(day > first, "the day theme draws it again");
  h.t.state.width = 640;
  h.t.changed();
  assert.ok(closeup(h.host).calls.length > day, "a new size draws it again");
  h.t.state.dpr = 2;
  h.t.changed();
  assert.equal(closeup(h.host).width, Math.round(640 * 2));
});

test("the picture is sized to the box it has, at the device pixel ratio", () => {
  const h = open();
  h.t.state.dpr = 2;
  select(h, "dinesh");
  assert.deepEqual([closeup(h.host).width, closeup(h.host).height], [1200, 1000]);
});

test("a desk that is not seated, or whose persona leaves, shows no picture", () => {
  const h = open();
  select(h, "dinesh");
  assert.equal(closeup(h.host).hidden, false);
  h.store.setPersonas(roster.filter((persona) => persona.id !== "dinesh"));
  h.t.flush();
  assert.equal(closeup(h.host).hidden, true);
});

test("with no 2D canvas for the picture the Details still say everything, and nothing throws", () => {
  let first = true;
  const h = open({
    env: (env) => ({
      ...env,
      canvas: (width, height) => {
        const canvas = env.canvas(width, height);
        if (!first) return canvas;
        first = false;
        return Object.assign(canvas, { getContext: () => null });
      },
    }),
  });
  assert.doesNotThrow(() => select(h, "gwart"));
  assert.equal(closeup(h.host).hidden, true);
  assert.ok(stateLine(h.host).includes("Idle"));
  assert.doesNotThrow(() => h.t.changed());
  assert.equal(closeup(h.host).hidden, true);
  assert.equal(byClass(h.host, "section", "panel floor-details").length + h.host.find("section").filter((node) => node.className.split(" ").includes("floor-details")).length > 0, true);
});

test("a hostile persona name is text in the Details and reaches the picture only as an id that is never drawn", () => {
  const hostile: Persona[] = roster.map((persona) => (persona.id === "dinesh" ? { ...persona, name: "<img src=x onerror=alert(1)>" } : persona));
  const h = open({ personas: hostile });
  select(h, "dinesh");
  assert.equal(h.host.find("img").filter((node) => node.getAttribute("src") === "x").length, 0);
  const canvas = closeup(h.host);
  for (const forbidden of ["fillText", "strokeText"]) assert.equal(canvas.calls.some((call) => call.name === forbidden), false);
});

test("the close-up is redrawn by nothing but a change of desk, state, room, theme or size: not by the pose frames of the map, and it has no timer or frame of its own", () => {
  const h = open({ runs: [run("r1", "dinesh")], tasks: [task("t1", { persona_id: "dinesh", run_id: "r1", state: "active" })] });
  select(h, "dinesh");
  const canvas = closeup(h.host);
  const first = canvas.calls.length;
  assert.equal(h.t.timers.length, 0, "the close-up holds no timer");
  for (let i = 0; i < 5; i++) h.t.advance(100);
  h.t.flush();
  assert.equal(closeup(h.host).calls.length, first);
  const source = readFileSync(new URL("floordetails.ts", import.meta.url), "utf8");
  assert.doesNotMatch(source, /setTimeout|setInterval|requestAnimationFrame|env\.later|env\.frame/);
});

test("leaving the page stops the close-up's watch, so a resize after it draws nothing", () => {
  const h = open();
  select(h, "dinesh");
  const first = closeup(h.host).calls.length;
  h.stop();
  assert.equal(h.t.watchers.size, 0);
  h.t.state.width = 700;
  h.t.changed();
  assert.equal(closeup(h.host).calls.length, first);
});

test("the close-up is in the colours of the persona's own room: another room's desk has another floor", () => {
  const floorColour = (room: string) => showPack.art.floors.find((floor) => floor.room === room)!.night[0];
  const baked = (h: Harness, colour: string) => h.t.made.some((canvas) => canvas.calls.some((call) => call.name === "fill" && call.fill === colour));
  const front = open();
  select(front, "erlich");
  assert.equal(baked(front, floorColour("pitch-deck")), true);
  assert.equal(baked(front, floorColour("stealth-garage")), false);
  const garage = open();
  select(garage, "richard");
  assert.equal(baked(garage, floorColour("stealth-garage")), true);
  assert.equal(baked(garage, floorColour("pitch-deck")), false);
});

test("a lost canvas context is kept restorable, and a restored one gets a new shot, a clear key and one redraw", () => {
  const h = open();
  select(h, "dinesh");
  const canvas = closeup(h.host);
  const lost = canvas.fire("contextlost");
  assert.equal(lost.defaultPrevented, true);
  const calls = canvas.calls.length;
  const made = h.t.made.length;
  canvas.fire("contextrestored");
  assert.ok(canvas.calls.length > calls, "it is drawn again though nothing else changed");
  assert.ok(h.t.made.length > made, "with a new shot: its sprites are baked again");
  const once = canvas.calls.length;
  h.t.changed();
  assert.equal(canvas.calls.length, once, "and only once");
  assert.equal(canvas.hidden, false);
});

test("the Details of a persona in an open war room show it as a card with its topic, the role and the other party, linking the room page", () => {
  const h = open({ rooms: [room("r1", { topic: "Who owns the limiter" })] });
  select(h, "dinesh");

  const list = byClass(h.host, "ul", "floor-details-rooms")[0];
  assert.equal(list.getAttribute("aria-label"), "War rooms");
  assert.deepEqual(list.find("a").map((a) => [a.textContent, a.getAttribute("href")]), [["War room: Who owns the limiter", "#/rooms/r1"]]);
  assert.match(list.textContent, /Party, with Gilfoyle/);
  assert.match(stateLine(h.host), /In a war room/);
  assert.match(stateLine(h.host), /Bikeshed: Who owns the limiter, with Gilfoyle/);
  select(h, "gilfoyle");
  tagOf(h.host, "dinesh").fire("click");
  select(h, "erlich");
  assert.match(byClass(h.host, "ul", "floor-details-rooms")[0].textContent, /Moderator, with Dinesh and Gilfoyle/);
  h.stop();
});

test("a persona with no war room has no card list, and a room of markup is text", () => {
  const h = open({ rooms: [room("r1", { topic: "<img src=x onerror=alert(1)>" })] });
  select(h, "gwart");
  assert.equal(byClass(h.host, "ul", "floor-details-rooms").length, 0);
  select(h, "gwart");
  select(h, "dinesh");
  const list = byClass(h.host, "ul", "floor-details-rooms")[0];
  assert.ok(list.textContent.includes("<img src=x onerror=alert(1)>"));
  assert.equal(list.find("img").length, 0);
  h.stop();
});

