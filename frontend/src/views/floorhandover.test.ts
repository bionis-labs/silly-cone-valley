import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import { parseAskList } from "../askmodel.ts";
import { darken, lighten } from "../colour.ts";
import { parseConfirmationList } from "../confirmmodel.ts";
import type { Task } from "../api.ts";
import type { AnyEvent } from "../events.ts";
import { DRILL_TEXT } from "../floordrill.ts";
import { fitCamera, FIGURE_HEIGHT, layoutOf, planOf, project, sceneOf } from "../floorscene.ts";
import { lookOfPersona, showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, goal, room, run, task, team } from "../testing/floorkit.ts";
import type { Recorded } from "../testing/recording.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";
import { floorViewOf } from "./floorview.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const realWindow = (globalThis as { window?: unknown }).window;

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined, setInterval: () => 0, clearInterval: () => undefined };
});

afterEach(() => {
  (globalThis as { window?: unknown }).window = realWindow;
});

const WALL = Date.parse("2026-12-04T12:00:00Z");
const DELAY = 3000;
const WALKED = 15_000;
const TO_REVIEWER = "Taking a folder to Gilfoyle";
const TO_DINESH = "Taking a folder to Dinesh";

type Asking = [personaId: string, age: number];
type Options = { reduced?: boolean; motion?: "system" | "reduced"; asking?: Asking[]; tasks?: Task[]; before?: (store: Store, wall: number) => void };

const inReview = (id = "t1", personaId = "dinesh"): Task => task(id, { persona_id: personaId, state: "verifying", goal_id: "g1" });

let seq = 500;

function open(options: Options = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: options.reduced ?? false, narrow: false, visible: true, width: 1000, height: 760, time: 1000, wall: WALL }, { floorView: "map", motion: options.motion ?? "system" });
  const store = new Store();
  store.now = () => t.state.wall;
  store.effectEnv = { wall: () => t.state.wall };
  store.setPersonas(roster);
  store.setCapabilities(["persona.set_desk", "persona.swap_desks"]);
  store.asks = parseAskList({ as_of_seq: 1, open: [], past_deadline: [], recent: [] });
  store.confirmations = parseConfirmationList({ as_of_seq: 1, open: [], past_deadline: [], recent: [] });
  store.snoozesRead = true;
  const asking = options.asking ?? [];
  const load = (tasks: Task[]) => {
    const runs = [run("r9", "gwart", { state: "ended" }), ...asking.map(([personaId, age]) => run(`r-${personaId}`, personaId, { waiting: true, approvals: [approval(`a-${personaId}`, { opened_at: new Date(WALL - age).toISOString() })] }))];
    store.load({ ...deskOf(runs), as_of_seq: 1 }, null, { board: boardOf(tasks), usage: {} as never, goals: [goal("g1")] });
    t.flush();
  };
  load(options.tasks ?? [inReview()]);
  options.before?.(store, t.state.wall);
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  const elapse = (ms: number, slice = 50) => {
    for (let spent = 0; spent < ms - 1e-6; spent += slice) {
      t.state.time = (t.state.time ?? 0) + slice;
      t.advance(slice);
      t.flush();
    }
  };
  const emit = (type: string, data: Record<string, unknown>) => {
    store.ingest({ seq: (seq += 1), type, v: 1, at: new Date(t.state.wall).toISOString(), data } as AnyEvent);
    t.flush();
  };
  const submit = (taskId = "t1") => emit("task.submitted", { task_id: taskId, run_id: "r", commit: "c", tree: "t", checklist: [] });
  const changes = (gate: string, taskId = "t1") => emit("task.changes_requested", { task_id: taskId, gate, commit: "c" });
  const tag = (id: string) => host.find("button").find((node) => node.id === `tag-${id}`)!;
  const at = (id: string): string => tag(id).style.transform;
  const stage = () => host.find("div").find((node) => node.className.split(" ").includes("floor-stage"))!;
  const popupSays = (id: string): string[] => {
    tag(id).fire("click", { detail: 1 });
    t.flush();
    const words = host.find("p").map((node) => node.textContent);
    tag(id).fire("click", { detail: 1 });
    t.flush();
    return words;
  };
  const says = (id: string, words: string) => popupSays(id).includes(words);
  return { t, store, host, elapse, load, emit, submit, changes, tag, at, stage, says };
}

type Harness = ReturnType<typeof open>;

const shades = (colour: string) => [colour, darken(colour, 0.16), lighten(colour, 0.1)];
const personColours = (id: string) => {
  const look = lookOfPersona(showPack, roster.find((persona) => persona.id === id)!);
  return shades(look.pants ?? "#2d3552");
};
const bakedSince = (h: Harness, from: number) => h.t.made.slice(from).map((canvas: Recorded) => new Set(canvas.calls.map((call) => String(call.fill))));
const carriersBaked = (h: Harness, from: number, id: string) => bakedSince(h, from).filter((fills) => personColours(id).some((colour) => fills.has(colour)) && shades("#e3c48a").some((colour) => fills.has(colour))).length;
const plainBaked = (h: Harness, from: number, id: string) => bakedSince(h, from).filter((fills) => personColours(id).some((colour) => fills.has(colour)) && !shades("#e3c48a").some((colour) => fills.has(colour))).length;

const seatOf = (h: Harness, id: string) => floorViewOf(h.store, showPack, h.t.state.wall).desks.find((desk) => desk.personaId === id)!.seat!.at;

const clickAt = (h: Harness, place: readonly [number, number]) => {
  const plan = planOf(showPack);
  const [x, y] = project(layoutOf(plan, 1000, 760, fitCamera(plan)), place[0], place[1], FIGURE_HEIGHT / 2);
  const press = { target: h.stage().find("canvas")[0], clientX: x, clientY: y, pointerId: 1, pointerType: "mouse", button: 0 };
  h.stage().fire("pointerdown", press);
  h.stage().fire("pointerup", press);
  h.t.flush();
  return h.host.find("p").map((node) => node.textContent);
};

const arrive = (h: Harness, id: string) => {
  let last = h.at(id);
  for (let still = 0, spent = 0; spent < WALKED; spent += 100) {
    h.elapse(100);
    still = h.at(id) === last ? still + 100 : 0;
    last = h.at(id);
    if (still === 300) return last;
  }
  throw new Error(`${id} never stood still`);
};

test("three seconds after a submit the builder carries a folder to the reviewer's desk, stands a second and walks back without it", () => {
  const h = open();
  const home = h.at("dinesh");
  h.submit();
  h.elapse(DELAY - 100);
  assert.equal(h.at("dinesh"), home, "not before three seconds");
  const before = h.t.made.length;
  h.elapse(600);
  assert.notEqual(h.at("dinesh"), home);
  const there = arrive(h, "dinesh");
  assert.ok(carriersBaked(h, before, "dinesh") >= 2, "carry0 and carry1 are drawn");
  assert.equal(plainBaked(h, before, "dinesh"), 0, "no walk without the folder on the way there");
  assert.equal(h.says("dinesh", TO_REVIEWER), true);
  const seat = seatOf(h, "gilfoyle");
  assert.ok(clickAt(h, [seat[0] - 1.1, seat[1] + 0.35]).includes(TO_REVIEWER), "stands at the side of the booth desk");
  h.tag("dinesh").fire("click", { detail: 1 });
  h.t.flush();
  h.elapse(300);
  assert.equal(h.at("dinesh"), there, "stands for a second");
  const back = h.t.made.length;
  h.elapse(1000);
  assert.notEqual(h.at("dinesh"), there);
  assert.ok(plainBaked(h, back, "dinesh") >= 1, "walks back in walk0 and walk1");
  assert.equal(carriersBaked(h, back, "dinesh"), 0);
  assert.equal(h.says("dinesh", "Walking to their desk"), true);
  h.elapse(WALKED);
  assert.equal(h.at("dinesh"), home);
});

test("a request for changes has the reviewer walk the folder to the builder's desk and back", () => {
  const h = open({ tasks: [task("t1", { persona_id: "dinesh", state: "changes_requested", goal_id: "g1" })] });
  const home = h.at("gilfoyle");
  h.changes("review");
  h.elapse(DELAY + 500);
  assert.equal(h.says("gilfoyle", TO_DINESH), true);
  assert.notEqual(h.at("gilfoyle"), home);
  h.elapse(WALKED * 2);
  assert.equal(h.at("gilfoyle"), home);
});

test("a task the guard returns within the three seconds starts no walk", () => {
  const h = open();
  h.submit();
  h.elapse(1000);
  h.load([task("t1", { persona_id: "dinesh", state: "changes_requested", goal_id: "g1" })]);
  h.changes("guard");
  const rested = h.at("dinesh");
  h.elapse(5000);
  assert.equal(h.at("dinesh"), rested);
  assert.equal(h.says("dinesh", TO_REVIEWER), false);
});

test("a second submit by the same person during the trip starts none, a submit by another person does", () => {
  const h = open({ tasks: [inReview("t1"), inReview("t2"), inReview("t3", "carla")] });
  const homes = new Map(["dinesh", "carla"].map((id) => [id, h.at(id)]));
  const departures = new Map([["dinesh", 0], ["carla", 0]]);
  const away = new Set<string>();
  const watch = (ms: number) => {
    for (let spent = 0; spent < ms; spent += 250) {
      h.elapse(250);
      for (const [id, home] of homes) {
        const gone = h.at(id) !== home;
        if (gone && !away.has(id)) departures.set(id, departures.get(id)! + 1);
        if (gone) away.add(id);
        else away.delete(id);
      }
    }
  };
  h.submit("t1");
  watch(DELAY + 500);
  h.submit("t2");
  h.submit("t3");
  watch(WALKED * 3);
  assert.deepEqual([...departures], [["dinesh", 1], ["carla", 1]]);
  assert.deepEqual([...away], []);
});

test("two people do not stand on the same spot at the reviewer's desk", () => {
  const h = open({ tasks: [inReview("t1"), inReview("t3", "carla")] });
  const carla = h.at("carla");
  h.submit("t1");
  h.submit("t3");
  h.elapse(DELAY + 500);
  assert.equal(h.says("dinesh", TO_REVIEWER), true);
  assert.equal(h.at("carla"), carla, "carla waits for the spot");
  arrive(h, "dinesh");
  h.elapse(1500);
  assert.equal(h.says("carla", TO_REVIEWER), true, "and goes once it is free");
});

test("someone in a war room or in the hand neither carries nor receives", () => {
  for (const who of ["dinesh", "gilfoyle"]) {
    const meeting = open();
    meeting.store.rooms = [room("w", { parties: [{ id: who, name: who, role: "builder" }, { id: "carla", name: "Carla", role: "builder" }] })];
    meeting.store.setPersonas(roster);
    meeting.t.flush();
    meeting.elapse(WALKED);
    const seated = meeting.at("dinesh");
    meeting.submit();
    meeting.elapse(DELAY + 2000);
    assert.equal(meeting.at("dinesh"), seated, `${who} in a war room`);

    const held = open();
    const [x, y] = held.at(who).match(/translate\(([\d.]+)px, ([\d.]+)px\)/)!.slice(1).map(Number);
    const event = (clientX: number, clientY: number) => ({ clientX, clientY, pointerId: 1, pointerType: "mouse", button: 0 });
    held.tag(who).fire("pointerdown", event(x, y));
    held.stage().fire("pointermove", event(x + 40, y + 40));
    held.t.flush();
    held.submit();
    held.elapse(DELAY + 2000);
    assert.equal(held.says("dinesh", TO_REVIEWER), false, `${who} in the hand`);
  }
});

test("someone who waits for the owner still carries and receives a folder", () => {
  for (const who of ["dinesh", "gilfoyle"]) {
    const h = open({ asking: [[who, 120_000]] });
    const home = h.at("dinesh");
    h.submit();
    h.elapse(DELAY + 500);
    assert.equal(h.says("dinesh", TO_REVIEWER), true, `${who} waits`);
    assert.notEqual(h.at("dinesh"), home, `${who} waits`);
  }
});

test("a trip wins over the fire drill", () => {
  const h = open({ tasks: [task("t1", { persona_id: "dinesh", state: "changes_requested", goal_id: "g1" })] });
  h.changes("review");
  h.emit("run.breaker_tripped", { run_id: "r9", breaker: "forbidden", action: "freeze", tool: "Read", count: 3, detail: "d", enforced: true });
  h.elapse(1000);
  assert.equal(h.says("gilfoyle", DRILL_TEXT), true, "out for the drill first");
  h.elapse(DELAY);
  assert.equal(h.says("gilfoyle", TO_DINESH), true);
});

test("opening the floor, coming back to a hidden page and turning Motion on never replay a trip", () => {
  const stored = open({ before: (store, wall) => store.ingest({ seq: (seq += 1), type: "task.submitted", v: 1, at: new Date(wall).toISOString(), data: { task_id: "t1", run_id: "r", commit: "c", tree: "t", checklist: [] } } as AnyEvent) });
  const home = stored.at("dinesh");
  stored.elapse(DELAY + 2000);
  assert.equal(stored.at("dinesh"), home, "opened after the event");

  const hidden = open();
  hidden.t.state.visible = false;
  hidden.t.changed();
  hidden.submit();
  hidden.elapse(500);
  hidden.t.state.visible = true;
  hidden.t.changed();
  hidden.t.flush();
  hidden.elapse(DELAY + 2000);
  assert.equal(hidden.says("dinesh", TO_REVIEWER), false, "arrived while hidden");

  const pending = open();
  pending.submit();
  pending.t.state.visible = false;
  pending.t.changed();
  pending.t.flush();
  assert.equal(pending.t.timers.length, 0, "no wait is kept for a hidden page");
  pending.t.state.visible = true;
  pending.t.changed();
  pending.elapse(DELAY + 2000);
  assert.equal(pending.says("dinesh", TO_REVIEWER), false, "hidden while waiting");

  const still = open({ motion: "reduced" });
  still.submit();
  still.elapse(1000);
  still.host.find("button").find((node) => node.className.split(" ").includes("floor-motion"))!.fire("click");
  still.t.flush();
  still.elapse(DELAY + 2000);
  assert.equal(still.says("dinesh", TO_REVIEWER), false, "Motion turned on");
});

test("Motion turned off during a trip puts the person at their desk, and on again does not resume it", () => {
  const h = open();
  const home = h.at("dinesh");
  h.submit();
  h.elapse(DELAY + 1500);
  assert.notEqual(h.at("dinesh"), home);
  const motion = () => h.host.find("button").find((node) => node.className.split(" ").includes("floor-motion"))!;
  motion().fire("click");
  h.t.flush();
  assert.equal(h.at("dinesh"), home);
  motion().fire("click");
  h.elapse(WALKED);
  assert.equal(h.at("dinesh"), home);
});

test("the folder is on the reviewer's desk while something is in review, with Motion on and off, and is gone when nothing is", () => {
  for (const motion of ["system", "reduced"] as const) {
    const h = open({ motion });
    const folders = () => sceneOf(showPack, floorViewOf(h.store, showPack, h.t.state.wall)).objects.filter((object) => object.kind === "model" && object.model === "folder");
    assert.equal(folders().length, 1, motion);
    const [seatX, seatY] = seatOf(h, "gilfoyle");
    const folder = folders()[0];
    assert.ok(folder.kind === "model" && folder.x > seatX && folder.x < seatX + 2 && folder.y > seatY && folder.y < seatY + 1, "on the reviewer's desk");
    const drawn = () => h.t.made.some((canvas: Recorded) => shades("#e3c48a").some((colour) => canvas.calls.some((call) => call.fill === colour)));
    assert.equal(drawn(), true, motion);
    h.load([task("t1", { persona_id: "dinesh", state: "verified", goal_id: "g1" })]);
    assert.equal(folders().length, 0, motion);
  }
});

test("when the trip and the pauses are over no frame and no timer is left", () => {
  const h = open();
  h.submit();
  h.elapse(WALKED * 3);
  h.t.flush();
  assert.equal(h.t.frames.length, 0);
  assert.equal(h.t.timers.length, 0);
});

test("the monitor of someone on a trip zooms to where they are", () => {
  const h = open();
  h.submit();
  h.elapse(DELAY + 500);
  h.tag("dinesh").fire("click", { detail: 1 });
  h.t.flush();
  h.host.find("button").find((node) => node.getAttribute("data-label") === "Open Dinesh's monitor")!.fire("click");
  h.t.flush();
  assert.equal(h.tag("dinesh").getAttribute("data-off"), "false");
});
