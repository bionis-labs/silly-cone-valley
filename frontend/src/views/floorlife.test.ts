import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { Persona, Room } from "../api.ts";
import { decodeEvent } from "../events.ts";
import { IDLE_MIN, spotTarget, STAY_MIN } from "../flooridle.ts";
import { entranceOf, exitTarget } from "../floorcast.ts";
import { officeOf } from "../flooroffice.ts";
import { pathFinder } from "../floorpath.ts";
import { advance, isWalking, seatTarget, settle, type Target } from "../floorwalker.ts";
import { floorOf } from "../floormodel.ts";
import { fitCamera, FIGURE_HEIGHT, layoutOf, planOf, project, tagsOf } from "../floorscene.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, inputOf, room, run, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";
import { keysOn } from "./floorkeys.ts";

const fake = installDocument();
const press = keysOn(fake);
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const realWindow = (globalThis as { window?: unknown }).window;

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined, setInterval: () => 0, clearInterval: () => undefined };
});

afterEach(() => {
  (globalThis as { window?: unknown }).window = realWindow;
});

const person = (id: string): Persona => roster.find((candidate) => candidate.id === id)!;
const pair = [person("erlich"), person("dinesh")];
const spotOf = (id: string) => showPack.leisure.find((spot) => spot.id === id)!;
const fixed = (value: number) => () => value;
const drawFor = (id: string, taken: string[] = []): number => {
  const free = showPack.leisure.filter((spot) => !taken.includes(spot.id));
  return (free.findIndex((spot) => spot.id === id) + 0.5) / free.length;
};

type Runs = ReturnType<typeof run>[];
type World = { people: Persona[]; rooms: Room[]; runs: Runs };
type Options = { people?: Persona[]; wander?: (() => number) | null; choice?: boolean; reduced?: boolean; rooms?: Room[]; runs?: Runs };

function open(options: Options = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: options.reduced ?? false, narrow: false, visible: true, width: 1000, height: 760, time: 1000, wander: options.wander === undefined ? fixed(0) : options.wander }, { floorView: "automatic", motion: options.choice === false ? "reduced" : "system" });
  const store = new Store();
  const world: World = { people: options.people ?? pair, rooms: options.rooms ?? [], runs: options.runs ?? [] };
  store.setCapabilities(["persona.set_desk", "persona.swap_desks", "persona.hire"]);
  const load = () => {
    store.setPersonas(world.people);
    store.load({ ...deskOf(world.runs), as_of_seq: 1 }, null, { board: boardOf([]), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms: world.rooms } });
  };
  load();
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return {
    t,
    host,
    people: () => world.people,
    store,
    set(next: Partial<World>) {
      Object.assign(world, next);
      load();
      t.flush();
    },
    elapse(seconds: number, slice = 100) {
      for (let spent = 0; spent < seconds * 1000 - 1e-6; spent += slice) {
        t.state.time = (t.state.time ?? 0) + slice;
        t.advance(slice);
        for (const canvas of t.made) canvas.calls.length = 0;
        t.flush();
      }
    },
  };
}

type Harness = ReturnType<typeof open>;

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className.split(" ").includes(className));
const stageOf = (host: TestElement) => byClass(host, "div", "floor-stage")[0];
const canvasOf = (host: TestElement) => stageOf(host).find("canvas")[0];
const tagOf = (host: TestElement, id: string) => stageOf(host).find("button").find((node) => node.id === `tag-${id}`);
const tagsIn = (host: TestElement) => stageOf(host).find("button").filter((node) => node.className === "floor-tag");
const details = (host: TestElement) => host.find("section").find((node) => node.className.split(" ").includes("floor-details"))!;
const line = (host: TestElement) => {
  const node = details(host).find("p").find((candidate) => candidate.className.includes("floor-details-walk"));
  return node === undefined || node.hidden ? null : node.textContent;
};
const positionOf = (node: TestElement) => {
  const [, x, y] = node.style.transform.match(/translate\((-?[\d.]+)px, (-?[\d.]+)px\)/)!;
  return { x: Number(x), y: Number(y) };
};
const at = (h: Harness, id: string) => positionOf(tagOf(h.host, id)!);
const select = (h: Harness, id: string) => {
  tagOf(h.host, id)!.focus();
  tagOf(h.host, id)!.fire("click");
};
const rowsOf = (host: TestElement, name: string) => host.find("tr").filter((row) => row.textContent.includes(name)).map((row) => row.textContent);
const groupLabels = (host: TestElement) => byClass(host, "div", "floor-group").map((group) => group.getAttribute("aria-label"));
const motionButton = (host: TestElement) => host.find("button").find((button) => button.className.split(" ").includes("floor-motion"))!;
const scheduled = (h: Harness): boolean => {
  h.t.flush();
  return h.t.frames.length > 0 || h.t.timers.length > 0;
};
const until = (h: Harness, done: () => boolean, limit: number): number => {
  let spent = 0;
  while (!done() && spent < limit) {
    h.elapse(0.1);
    spent += 0.1;
  }
  assert.ok(done(), `not within ${limit} seconds`);
  return spent;
};

const onBreak = (h: Harness, id = "dinesh") => {
  select(h, id);
  until(h, () => /^Taking a break/.test(line(h.host) ?? ""), 60);
};

const plan = planOf(showPack);
const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
const tagOffset = (h: Harness, id: string, place: readonly [number, number] | null) => {
  const view = floorOf(inputOf({ roster: h.people(), rooms: [], runs: [] }));
  const walking = place === null ? new Map() : new Map([[id, { pos: place, facing: 0 as const, pose: "still" as const, from: place, progress: 1 }]]);
  const tag = tagsOf(showPack, view, layout, null, layout, walking).find((candidate) => candidate.personaId === id)!;
  const dom = at(h, id);
  return { x: dom.x - tag.x, y: dom.y - tag.y };
};

test("an idle person waits their random wait, walks to the spot, stays 30, and walks back to the desk, and the line says each step", () => {
  const h = open();
  select(h, "dinesh");
  const home = at(h, "dinesh");
  assert.equal(line(h.host), null);
  h.elapse(IDLE_MIN - 0.5);
  assert.equal(line(h.host), null, "nobody leaves before their wait is over");
  assert.deepEqual(at(h, "dinesh"), home);
  h.elapse(1);
  assert.equal(line(h.host), "Walking to the Soft-serve machine");
  until(h, () => line(h.host) === "Taking a break at the Soft-serve machine", 10);
  assert.notDeepEqual(at(h, "dinesh"), home);
  const parked = at(h, "dinesh");
  h.elapse(STAY_MIN - 1);
  assert.deepEqual(at(h, "dinesh"), parked, "they stay put while they are on their break");
  assert.equal(line(h.host), "Taking a break at the Soft-serve machine");
  h.elapse(2);
  assert.equal(line(h.host), "Walking to their desk");
  until(h, () => line(h.host) === null, 10);
  assert.deepEqual(at(h, "dinesh"), home);
});

test("the tag, the List, the counts and the words never change while someone wanders, and nothing is announced", () => {
  const h = open();
  const label = tagOf(h.host, "dinesh")!.getAttribute("aria-label");
  const rows = rowsOf(h.host, "Dinesh");
  const groups = groupLabels(h.host);
  const order = tagsIn(h.host).map((tag) => tag.id);
  const node = tagOf(h.host, "dinesh");
  for (let second = 0; second < 90; second++) {
    h.elapse(1);
    assert.equal(tagOf(h.host, "dinesh"), node, "the same node");
    assert.equal(node!.getAttribute("aria-label"), label);
    assert.equal(node!.getAttribute("data-state"), "idle");
    assert.deepEqual(rowsOf(h.host, "Dinesh"), rows);
    assert.deepEqual(groupLabels(h.host), groups);
    assert.deepEqual(tagsIn(h.host).map((tag) => tag.id), order);
  }
  assert.equal(h.t.spoken.length, 0, "a walk and a break are not announced");
  assert.match(label ?? "", /idle/i);
});

test("the tag follows the wanderer to the spot, where a figure at that place would have its tag", () => {
  const h = open({ wander: fixed(0) });
  const homeOffset = tagOffset(h, "dinesh", null);
  onBreak(h);
  assert.equal(line(h.host), "Taking a break at the Soft-serve machine");
  const there = tagOffset(h, "dinesh", spotOf("soft-serve-machine").at);
  assert.ok(Math.abs(there.x - homeOffset.x) < 1 && Math.abs(there.y - homeOffset.y) < 1, `${JSON.stringify(there)} against ${JSON.stringify(homeOffset)}`);
});

test("two people at once go to two different spots, each with their own line", () => {
  const h = open();
  onBreak(h);
  assert.equal(line(h.host), "Taking a break at the Soft-serve machine");
  select(h, "erlich");
  until(h, () => /^Taking a break/.test(line(h.host) ?? ""), 60);
  assert.equal(line(h.host), "Taking a break at the fridge");
  assert.equal(h.t.spoken.length, 0);
});

test("the spot comes from the generator: another draw, another spot, and the stay follows its draw", () => {
  const draws = [0, drawFor("lounge-ottoman"), 0.75, 0.9];
  let next = 0;
  const h = open({ people: [person("dinesh")], wander: () => draws[Math.min(next++, draws.length - 1)] });
  select(h, "dinesh");
  const arrived = until(h, () => /^Taking a break/.test(line(h.host) ?? ""), 60);
  assert.equal(line(h.host), "Taking a break at the Conjoined triangles lounge", "the second draw is the ottoman");
  const stay = 30 + 0.75 * 90;
  h.elapse(stay - 1);
  assert.equal(line(h.host), "Taking a break at the Conjoined triangles lounge", "a 0.75 draw is a 97.5 second stay, not 30");
  h.elapse(2);
  assert.equal(line(h.host), "Walking to their desk");
  assert.ok(arrived > 0);
});

test("the moment their state is anything but idle they head back to the desk, and an asked-for card does the same", () => {
  const changes: ((wall: number) => Partial<World>)[] = [() => ({ runs: [run("r1", "dinesh", { turn_running: true })] }), (wall) => ({ runs: [run("r2", "dinesh", { approvals: [approval("a1", { opened_at: new Date(wall).toISOString() })] })] }), () => ({ rooms: [room("r1")] })];
  for (const changeAt of changes) {
    const h = open();
    onBreak(h);
    const change = changeAt(h.t.state.wall);
    h.set(change);
    assert.match(line(h.host) ?? "", change.rooms === undefined ? /^Walking to their desk$/ : /^Walking to the Fishbowl$/);
    h.elapse(12);
    const direct = open({ ...change });
    assert.deepEqual(at(h, "dinesh"), at(direct, "dinesh"), "they end where a person in that state sits");
    assert.equal(h.t.spoken.length, 0);
  }
});

test("a person who is working never wanders, however long they work", () => {
  const h = open({ people: [person("dinesh")], runs: [run("r1", "dinesh", { turn_running: true })] });
  const home = at(h, "dinesh");
  h.elapse(300);
  assert.deepEqual(at(h, "dinesh"), home);
  assert.equal(h.t.frames.length, 0, "no walk was ever planned");
});

test("with Motion off, or under reduced motion, nobody wanders and nothing is scheduled", () => {
  for (const options of [{ choice: false }, { reduced: true }]) {
    const h = open(options);
    const home = at(h, "dinesh");
    h.elapse(300);
    assert.deepEqual(at(h, "dinesh"), home);
    assert.equal(scheduled(h), false);
  }
});

test("turning Motion off during a break puts them at the desk at once, and on again starts a fresh wait", () => {
  const h = open();
  const home = at(h, "dinesh");
  onBreak(h);
  assert.equal(line(h.host), "Taking a break at the Soft-serve machine");
  motionButton(h.host).fire("click");
  assert.equal(line(h.host), null);
  assert.deepEqual(at(h, "dinesh"), home);
  assert.equal(scheduled(h), false);
  motionButton(h.host).fire("click");
  h.elapse(IDLE_MIN - 1);
  assert.equal(line(h.host), null, "the wait starts over");
  h.elapse(2);
  assert.equal(line(h.host), "Walking to the Soft-serve machine");
});

test("a hidden page schedules nothing, and one hidden for over a second comes back with everyone at their desk and a fresh wait", () => {
  const h = open();
  const home = at(h, "dinesh");
  onBreak(h);
  assert.equal(line(h.host), "Taking a break at the Soft-serve machine");
  h.t.state.visible = false;
  h.t.changed();
  assert.equal(scheduled(h), false, "nothing is scheduled while the page is hidden");
  h.t.state.time! += 10 * 60 * 1000;
  const drawn = h.t.draws.length;
  h.t.state.visible = true;
  h.t.changed();
  h.t.flush();
  assert.equal(line(h.host), null, "everyone is home, no parade");
  assert.ok(h.t.draws.length > drawn, "and the picture is redrawn without the figure at the spot");
  assert.deepEqual(at(h, "dinesh"), home);
  assert.equal(h.t.frames.length, 0);
  h.elapse(IDLE_MIN - 1);
  assert.equal(line(h.host), null);
  h.elapse(2);
  assert.equal(line(h.host), "Walking to the Soft-serve machine");
});

test("a page hidden in the middle of a trip, for over a second, comes back with the walker at the desk", () => {
  const h = open();
  select(h, "dinesh");
  const home = at(h, "dinesh");
  h.elapse(IDLE_MIN + 3);
  assert.equal(line(h.host), "Walking to the Soft-serve machine");
  h.t.state.visible = false;
  h.t.changed();
  h.t.state.time! += 5000;
  h.t.state.visible = true;
  h.t.changed();
  h.t.flush();
  assert.equal(line(h.host), null);
  assert.deepEqual(at(h, "dinesh"), home);
});

const lift = (h: Harness) => {
  const [x, y] = project(layout, ...spotOf("soft-serve-machine").at, FIGURE_HEIGHT / 2);
  const pointer = { pointerId: 1, pointerType: "mouse", button: 0, buttons: 1 };
  stageOf(h.host).fire("pointerdown", { target: canvasOf(h.host), clientX: x, clientY: y, ...pointer });
  return { pointer, x, y };
};

test("a click on a wanderer works as always: it selects them, and Details says where they are", () => {
  const h = open();
  onBreak(h);
  select(h, "erlich");
  assert.notEqual(details(h.host).find("h2")[0].textContent, "Dinesh");
  const { pointer, x, y } = lift(h);
  stageOf(h.host).fire("pointerup", { clientX: x, clientY: y, ...pointer });
  assert.equal(details(h.host).find("h2")[0].textContent, "Dinesh");
  assert.equal(line(h.host), "Taking a break at the Soft-serve machine");
  assert.equal(stageOf(h.host).getAttribute("data-carrying"), "false");
});

test("a lifted wanderer is not a wanderer: Escape puts them back to walk to their desk, and the next break waits a fresh wait", () => {
  const h = open();
  onBreak(h);
  const { pointer, x, y } = lift(h);
  stageOf(h.host).fire("pointermove", { clientX: x + 12, clientY: y + 6, ...pointer });
  assert.equal(stageOf(h.host).getAttribute("data-carrying"), "true");
  h.elapse(5);
  assert.equal(stageOf(h.host).getAttribute("data-carrying"), "true", "carried, not wandering off");
  stageOf(h.host).fire("keydown", { key: "Escape", stopPropagation: () => undefined, preventDefault: () => undefined });
  assert.equal(stageOf(h.host).getAttribute("data-carrying"), "false");
  assert.equal(line(h.host), "Walking to their desk");
  until(h, () => line(h.host) === null, 14);
  h.elapse(5);
  assert.equal(line(h.host), null, "less than the shortest wait since they were put down");
  until(h, () => line(h.host) === "Walking to the Soft-serve machine", IDLE_MIN + 5);
});

test("a war room opens: the parties and the host walk to the Fishbowl chairs, arrive where a figure that never walked would be, and walk back when it ends", () => {
  const people = ["erlich", "dinesh", "gilfoyle", "jared"].map(person);
  const walked = open({ people, wander: null });
  const homes = Object.fromEntries(people.map(({ id }) => [id, at(walked, id)]));
  walked.set({ rooms: [room("r1")] });
  select(walked, "dinesh");
  assert.equal(line(walked.host), "Walking to the Fishbowl");
  assert.equal(walked.t.frames.length > 0, true);
  walked.elapse(0.5);
  for (const id of ["erlich", "dinesh", "gilfoyle"]) assert.notDeepEqual(at(walked, id), homes[id], `${id} has left`);
  assert.deepEqual(at(walked, "jared"), homes.jared, "a bystander stays at the desk");
  walked.elapse(12);
  const direct = open({ people, wander: null, rooms: [room("r1")] });
  for (const id of ["erlich", "dinesh", "gilfoyle"]) assert.deepEqual(at(walked, id), at(direct, id), `${id} sits in the chair`);
  assert.equal(scheduled(walked), false);
  walked.set({ rooms: [room("r1", { state: "decided" })] });
  assert.equal(line(walked.host), "Walking to their desk");
  walked.elapse(12);
  for (const id of ["erlich", "dinesh", "gilfoyle"]) assert.deepEqual(at(walked, id), homes[id], `${id} is back at the desk`);
  assert.equal(scheduled(walked), false);
});

test("a hire walks in from the entrance to their desk, the first paint walks nobody, and nobody else moves", () => {
  const first = open({ people: pair, wander: null });
  assert.equal(scheduled(first), false, "the first paint walks nobody in");
  const h = open({ people: [person("erlich")], wander: null });
  const host = at(h, "erlich");
  h.set({ people: pair });
  assert.ok(tagOf(h.host, "dinesh"), "the tag and the List row are there at once");
  assert.equal(rowsOf(h.host, "Dinesh").length > 0, true);
  select(h, "dinesh");
  assert.equal(line(h.host), "Walking to their desk");
  assert.equal(h.t.frames.length > 0, true, "he is on his way");
  const door = at(h, "dinesh");
  h.elapse(0.3);
  assert.notDeepEqual(at(h, "dinesh"), door);
  assert.deepEqual(at(h, "erlich"), host);
  h.elapse(12);
  assert.equal(line(h.host), null);
  assert.deepEqual(at(h, "dinesh"), at(first, "dinesh"), "he sits where he would have at first paint");
  assert.equal(scheduled(h), false);
});

test("the first walk of a hire starts at the doorway, not at the desk", () => {
  const h = open({ people: [person("erlich")], wander: null });
  h.set({ people: pair });
  const start = at(h, "dinesh");
  const desk = open({ people: pair, wander: null });
  const seat = at(desk, "dinesh");
  const entrance = tagOffset(h, "dinesh", [0, 18.3]);
  const doorway = { x: start.x - entrance.x, y: start.y - entrance.y };
  assert.ok(Math.hypot(doorway.x - seat.x, doorway.y - seat.y) > 100, "far from the desk");
});

test("a person sent home disappears from the tags and the List at once and walks out through the doorway, then the loop stops", () => {
  const h = open({ wander: null });
  select(h, "dinesh");
  assert.equal(line(h.host), null);
  h.set({ people: [person("erlich")] });
  assert.equal(tagOf(h.host, "dinesh"), undefined, "no tag for a person who is not on the floor");
  assert.deepEqual(rowsOf(h.host, "Dinesh"), []);
  assert.equal(h.t.frames.length > 0, true, "the figure is still on its way out");
  h.elapse(0.5);
  assert.equal(h.t.frames.length > 0, true);
  h.elapse(12);
  assert.equal(scheduled(h), false, "arrived and gone");
  assert.equal(details(h.host).find("h2")[0].textContent, "Details", "nothing selected any more");
});

test("a person sent home on a break walks out from the spot, in the time that walk takes, and with Motion off they are gone at once", () => {
  const calm = open({ choice: false, wander: null });
  calm.set({ people: [person("erlich")] });
  assert.equal(scheduled(calm), false);
  const people = ["jared", "dinesh"].map(person);
  const runs = [run("r1", "jared", { turn_running: true })];
  const quiet = (h: Harness) => {
    let spent = 0;
    h.t.flush();
    while (h.t.frames.length > 0 && spent < 30) {
      h.elapse(0.1);
      spent += 0.1;
    }
    return spent;
  };
  const walkTime = (from: Target) => {
    const finder = pathFinder(officeOf(showPack));
    const exit = new Map([["dinesh", exitTarget(entranceOf(showPack))]]);
    let state = advance(settle(new Map([["dinesh", from]])), 0, exit, finder);
    let spent = 0;
    while (isWalking(state) && spent < 30) {
      state = advance(state, 0.1, exit, finder);
      spent += 0.1;
    }
    return spent;
  };
  const onBreak = open({ people, runs, wander: script([0, 0.45, 0]) });
  select(onBreak, "dinesh");
  until(onBreak, () => /^Taking a break/.test(line(onBreak.host) ?? ""), 60);
  onBreak.set({ people: [person("jared")] });
  const fromSpot = quiet(onBreak);
  const atDesk = open({ people, runs, wander: null });
  atDesk.set({ people: [person("jared")] });
  const fromDesk = quiet(atDesk);
  const deskAt = showPack.desks.find((desk) => desk.own === "dinesh")!.at;
  assert.ok(Math.abs(fromSpot - walkTime(spotTarget(spotOf("lounge-womb")))) < 0.4, `${fromSpot} s from the spot`);
  assert.ok(Math.abs(fromDesk - walkTime(seatTarget(deskAt))) < 0.4, `${fromDesk} s from the desk`);
  assert.ok(Math.abs(fromSpot - fromDesk) > 0.5, "and the two walks are not the same walk");
  assert.equal(tagOf(onBreak.host, "dinesh"), undefined);
});
test("a person rehired while still walking out turns round and walks to the desk, not through the door again", () => {
  const h = open({ wander: null });
  h.set({ people: [person("erlich")] });
  h.elapse(0.5);
  const far = (x: { x: number; y: number }, to: { x: number; y: number }) => Math.hypot(x.x - to.x, x.y - to.y);
  const desk = at(open({ wander: null }), "dinesh");
  h.set({ people: pair });
  const leaving = at(h, "dinesh");
  assert.ok(tagOf(h.host, "dinesh"));
  h.elapse(1.5);
  assert.ok(far(at(h, "dinesh"), desk) < far(leaving, desk), "heading back to the desk, not on towards the door");
  h.elapse(15);
  assert.equal(scheduled(h), false);
  const direct = open({ wander: null });
  assert.deepEqual(at(h, "dinesh"), at(direct, "dinesh"));
});

test("no wander generator means a calm office: nobody leaves their desk and nothing is ever scheduled", () => {
  const h = open({ wander: null });
  h.elapse(600);
  assert.equal(scheduled(h), false);
});

test("a hire or a send-home while the page is hidden is simply there when it returns: nobody walks in or out", () => {
  const h = open({ people: [person("erlich")], wander: null });
  h.t.state.visible = false;
  h.t.changed();
  h.set({ people: pair });
  h.t.state.time! += 300;
  h.t.state.visible = true;
  h.t.changed();
  h.t.flush();
  assert.equal(scheduled(h), false, "no walk-in");
  assert.deepEqual(at(h, "dinesh"), at(open({ people: pair, wander: null }), "dinesh"));
  h.t.state.visible = false;
  h.t.changed();
  h.set({ people: [person("erlich")] });
  h.t.state.visible = true;
  h.t.changed();
  assert.equal(scheduled(h), false, "no walk-out");
});


const script = (values: number[]) => {
  let next = 0;
  return () => values[Math.min(next++, values.length - 1)];
};

const ingest = (h: Harness, type: string, data: object) => {
  const event = decodeEvent({ seq: 1, type, v: 1, at: "2026-12-03T12:00:00Z", data });
  assert.ok(event);
  h.store.ingest(event);
  h.t.flush();
};

const tableFor = (...people: string[]) => open({ people: people.map(person), wander: script([0, 0, drawFor("ping-pong-north"), 0, drawFor("ping-pong-south", ["ping-pong-north"]), 0]) });

test("two ping-pong players wave on the tick, a repaint for every wave, and the tick is scheduled only while both play", () => {
  const h = tableFor("dinesh", "erlich");
  select(h, "dinesh");
  const wakeOnly = h.t.timers.length;
  until(h, () => line(h.host) === "Walking to the ping-pong table", 60);
  until(h, () => line(h.host) === "Taking a break at the ping-pong table", 15);
  select(h, "erlich");
  until(h, () => line(h.host) === "Taking a break at the ping-pong table", 15);
  h.elapse(0.5);
  h.t.flush();
  assert.equal(h.t.timers.length, wakeOnly + 1, "the tick timer runs while both play");
  const before = h.t.draws.length;
  h.elapse(2);
  assert.ok(h.t.draws.length - before >= 5, `${h.t.draws.length - before} paints in two seconds of play`);
  until(h, () => line(h.host) === "Walking to their desk", 130);
  until(h, () => line(h.host) === null, 14);
  select(h, "dinesh");
  h.t.flush();
  assert.ok(h.t.timers.length <= wakeOnly, "no tick once they are back");
});

test("a lone ping-pong player stands still: no tick, no repaint while they stand there", () => {
  const h = open({ people: [person("dinesh")], wander: script([0, drawFor("ping-pong-north"), 0]) });
  select(h, "dinesh");
  const wakeOnly = h.t.timers.length;
  until(h, () => line(h.host) === "Taking a break at the ping-pong table", 60);
  h.elapse(0.5);
  h.t.flush();
  assert.equal(h.t.timers.length, wakeOnly, "only the wake timer for the end of the stay");
  const still = h.t.draws.length;
  h.elapse(5);
  assert.equal(h.t.draws.length, still);
});

test("a sleeper needs no repaint", () => {
  const nap = open({ people: [person("dinesh")], wander: () => drawFor("nap-pod-2") });
  select(nap, "dinesh");
  until(nap, () => /^Taking a break/.test(line(nap.host) ?? ""), 200);
  nap.elapse(0.5);
  const still = nap.t.draws.length;
  nap.elapse(5);
  assert.equal(nap.t.draws.length, still);
});

test("a person sent home, gone through the door, and hired again walks in from the door once more", () => {
  const h = open({ wander: null });
  h.set({ people: [person("erlich")] });
  h.elapse(15);
  assert.equal(scheduled(h), false, "gone");
  h.set({ people: pair });
  select(h, "dinesh");
  assert.equal(line(h.host), "Walking to their desk");
  assert.equal(h.t.frames.length > 0, true, "and the walk is real");
  const doorway = at(h, "dinesh");
  const seat = at(open({ wander: null }), "dinesh");
  assert.ok(Math.hypot(doorway.x - seat.x, doorway.y - seat.y) > 100, "from the door, not from the desk");
});

test("wander-only walking is capped at 30 frames a second, while a war room walk keeps the full rate", () => {
  const frames = (h: Harness, seconds: number) => {
    const before = h.t.draws.length;
    h.elapse(seconds, 10);
    return h.t.draws.length - before;
  };
  const wander = open({ people: [person("dinesh")] });
  select(wander, "dinesh");
  until(wander, () => line(wander.host) === "Walking to the Soft-serve machine", 60);
  const slow = frames(wander, 1);
  assert.ok(slow >= 20 && slow <= 31, `${slow} paints in a second of wandering`);
  until(wander, () => /^Taking a break/.test(line(wander.host) ?? ""), 15);
  until(wander, () => line(wander.host) === "Walking to their desk", 130);
  const back = frames(wander, 1);
  assert.ok(back <= 31, `${back} paints in a second of walking back`);

  const room1 = open({ people: ["erlich", "dinesh", "gilfoyle"].map(person), wander: null });
  room1.set({ rooms: [room("r1")] });
  const fast = frames(room1, 1);
  assert.ok(fast >= 90, `${fast} paints in a second of walking to a war room`);

  const hire = open({ people: [person("erlich")], wander: null });
  hire.set({ people: pair });
  assert.ok(frames(hire, 1) >= 90, "a hire walks at the full rate too");
});

test("a wanderer's pace does not depend on the frame cap: the break is reached in the same time at 10 ms and 100 ms steps", () => {
  const reach = (slice: number) => {
    const h = open({ people: [person("dinesh")] });
    select(h, "dinesh");
    h.elapse(IDLE_MIN);
    let spent = 0;
    while (!/^Taking a break/.test(line(h.host) ?? "") && spent < 15) {
      h.elapse(slice / 1000, slice);
      spent += slice / 1000;
    }
    return spent;
  };
  assert.ok(Math.abs(reach(10) - reach(100)) < 0.5);
});

test("moving a person who is on a break to another desk walks them there, and the line stops saying they are on a break", () => {
  const h = open({ people: ["erlich", "dinesh", "jared"].map(person), runs: [run("r1", "jared", { turn_running: true })] });
  const fresh = open({ people: ["erlich", "dinesh", "jared"].map(person), runs: [run("r1", "jared", { turn_running: true })], wander: null });
  select(h, "dinesh");
  select(fresh, "dinesh");
  until(h, () => /^Taking a break/.test(line(h.host) ?? ""), 60);
  const move = (host: Harness) => ingest(host, "persona.desk_set", { persona_id: "dinesh", from: null, to: "stealth-garage-3-4" });
  move(h);
  move(fresh);
  assert.equal(line(h.host), "Walking to their desk");
  until(h, () => line(h.host) === null, 14);
  fresh.elapse(14);
  assert.deepEqual(at(h, "dinesh"), at(fresh, "dinesh"), "at the new desk");
});

test("being the other half of a swap walks a person on a break to the desk they get", () => {
  const people = ["erlich", "dinesh", "jared"].map(person);
  const runs = [run("r1", "jared", { turn_running: true })];
  const h = open({ people, runs });
  const fresh = open({ people, runs, wander: null });
  select(h, "dinesh");
  select(fresh, "dinesh");
  until(h, () => /^Taking a break/.test(line(h.host) ?? ""), 60);
  for (const host of [h, fresh]) {
    ingest(host, "persona.desk_set", { persona_id: "jared", from: null, to: "stealth-garage-1-1" });
    ingest(host, "persona.desk_set", { persona_id: "dinesh", from: null, to: "stealth-garage-1-2" });
  }
  assert.equal(line(h.host), "Walking to their desk");
  until(h, () => line(h.host) === null, 14);
  fresh.elapse(14);
  assert.deepEqual(at(h, "dinesh"), at(fresh, "dinesh"));
});

test("a person on a break who is made host walks to the host's desk", () => {
  const people = ["erlich", "dinesh"].map(person);
  const h = open({ people });
  const fresh = open({ people, wander: null });
  select(h, "dinesh");
  select(fresh, "dinesh");
  until(h, () => /^Taking a break/.test(line(h.host) ?? ""), 60);
  for (const host of [h, fresh]) {
    ingest(host, "persona.role_changed", { persona_id: "erlich", from: "host", to: "builder" });
    ingest(host, "persona.role_changed", { persona_id: "dinesh", from: "builder", to: "host" });
  }
  assert.equal(line(h.host), "Walking to their desk");
  until(h, () => line(h.host) === null, 14);
  fresh.elapse(14);
  assert.deepEqual(at(h, "dinesh"), at(fresh, "dinesh"));
});

test("Details draws the desk empty while the person is away, and puts them back when they sit down", () => {
  const h = open();
  select(h, "dinesh");
  const closeup = h.host.find("canvas").find((node) => node.getAttribute("class") === "floor-closeup") as unknown as { calls: { name: string }[] };
  const pictures = () => closeup.calls.filter((call) => call.name === "drawImage").length;
  const seated = pictures();
  assert.ok(seated > 0);
  closeup.calls.length = 0;
  until(h, () => line(h.host) === "Walking to the Soft-serve machine", 60);
  assert.equal(pictures(), seated - 1, "the figure is gone from the desk as soon as they set off");
  until(h, () => /^Taking a break/.test(line(h.host) ?? ""), 15);
  closeup.calls.length = 0;
  h.elapse(1);
  assert.equal(pictures(), 0, "nothing is redrawn while they are on their break");
  until(h, () => line(h.host) === "Walking to their desk", 130);
  until(h, () => line(h.host) === null, 14);
  assert.equal(pictures(), seated, "and back at the desk they are drawn again");
});

test("a wanderer walking beside a war room walker does not slow the walk: the full rate holds while anyone who is not a wanderer moves", () => {
  const people = ["erlich", "gilfoyle", "jared", "dinesh"].map(person);
  const runs = ["erlich", "gilfoyle", "jared"].map((id) => run(`r-${id}`, id, { turn_running: true }));
  const h = open({ people, runs });
  select(h, "dinesh");
  until(h, () => line(h.host) === "Walking to the Soft-serve machine", 60);
  h.set({ rooms: [room("r1", { parties: [{ id: "gilfoyle", name: "Gilfoyle", role: "reviewer" }, { id: "jared", name: "Jared", role: "pm" }] })], runs });
  const before = h.t.draws.length;
  h.elapse(1, 10);
  assert.ok(h.t.draws.length - before >= 90, `${h.t.draws.length - before} paints in a second with a war room walk and a wanderer`);
});

test("focus on the tag of a wanderer who is off stage when zoomed centres the camera on the figure, not on the empty desk", () => {
  const h = open({ people: [person("dinesh")] });
  for (let zoom = 0; zoom < 6; zoom++) press(h.host, "+");
  h.elapse(1);
  h.elapse(IDLE_MIN + 25);
  assert.equal(tagOf(h.host, "dinesh")!.getAttribute("data-off"), "true", "the wanderer is off stage");
  tagOf(h.host, "dinesh")!.focus();
  h.elapse(1);
  const centre = at(h, "dinesh");
  assert.ok(Math.abs(centre.x - 500) < 5 && centre.y > 100 && centre.y < 380, `the tag is at ${JSON.stringify(centre)}, above the middle of the stage at 500`);
});
