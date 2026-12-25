import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import { QUEUE_GOING, QUEUE_TEXT } from "../floorqueue.ts";
import { FIGURE_HEIGHT, fitCamera, layoutOf, planOf, project } from "../floorscene.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, goal, run, task, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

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

type Asking = [personaId: string, age: number];
type Options = { reduced?: boolean; motion?: "system" | "reduced"; visible?: boolean };

const runsOf = (asking: Asking[]) => [
  run("r9", "gwart", { state: "ended" }),
  ...asking.map(([personaId, age]) => run(`r-${personaId}`, personaId, { waiting: true, approvals: [approval(`a-${personaId}`, { opened_at: new Date(WALL - age).toISOString() })] })),
];

function open(asking: Asking[], options: Options = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: options.reduced ?? false, narrow: false, visible: options.visible ?? true, width: 1000, height: 760, time: 1000, wall: WALL }, { floorView: "map", motion: options.motion ?? "system" });
  const store = new Store();
  store.now = () => t.state.wall;
  store.effectEnv = { wall: () => t.state.wall };
  store.setPersonas(roster);
  store.setCapabilities(["persona.set_desk", "persona.swap_desks"]);
  const answer = (now: Asking[]) => {
    store.load({ ...deskOf(runsOf(now)), as_of_seq: 1 }, null, { board: boardOf([task("t1", { persona_id: "gwart", goal_id: "g1" })]), usage: {} as never, goals: [goal("g1", {})] });
    t.flush();
  };
  answer(asking);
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
  const tag = (id: string) => host.find("button").find((node) => node.id === `tag-${id}`)!;
  const at = (id: string): string => tag(id).style.transform;
  const label = (id: string): string => tag(id).getAttribute("aria-label")!;
  const says = (id: string, words: string) => label(id).includes(words);
  return { t, store, host, elapse, tag, at, label, says, answer };
}

const WALKED = 15_000;
const MINUTE = 60_000;

const desk = (): Map<string, string> => {
  const h = open([["dinesh", 1000], ["carla", 1000]]);
  return new Map(["dinesh", "carla"].map((id) => [id, h.at(id)]));
};

test("after a minute a person walks to the door and waits there, the second stands behind, and moves up when the first is answered", () => {
  const home = desk();
  const rested = open([]).at("dinesh");
  const h = open([["dinesh", 30_000], ["carla", 20_000]]);
  assert.equal(h.at("dinesh"), home.get("dinesh"));
  h.elapse(31_000, 1000);
  assert.equal(h.says("dinesh", `${QUEUE_GOING}: Permission`), true, h.label("dinesh"));
  h.elapse(WALKED);
  assert.equal(h.says("dinesh", `${QUEUE_TEXT}: Permission`), true, h.label("dinesh"));
  const first = h.at("dinesh");
  assert.notEqual(first, home.get("dinesh"));
  assert.equal(h.tag("dinesh").find("span").find((node) => node.className === "tag-state")!.textContent, "Permission");
  assert.equal(h.tag("dinesh").getAttribute("data-level"), "pill");
  h.elapse(WALKED);
  assert.equal(h.says("carla", QUEUE_TEXT), true, h.label("carla"));
  const second = h.at("carla");
  assert.notEqual(second, first);

  h.answer([["carla", 20_000]]);
  h.elapse(WALKED);
  assert.equal(h.at("dinesh"), rested, "the answered one is back at the desk");
  assert.equal(h.says("dinesh", QUEUE_TEXT), false);
  assert.notEqual(h.at("carla"), second, "the second moved up");
  assert.equal(h.says("carla", QUEUE_TEXT), true);
});

test("the popup says walking and then waiting, and a click on the figure in line opens it", () => {
  const h = open([["dinesh", MINUTE - 1000]]);
  h.elapse(1200);
  const popup = () => h.host.find("p").map((node) => node.textContent);
  h.elapse(WALKED);
  const plan = planOf(showPack);
  const [x, y] = project(layoutOf(plan, 1000, 760, fitCamera(plan)), ...showPack.queue[0].place, FIGURE_HEIGHT / 2);
  const stage = h.host.find("div").find((node) => node.className.split(" ").includes("floor-stage"))!;
  const press = { target: stage.find("canvas")[0], clientX: x, clientY: y, pointerId: 1, pointerType: "mouse", button: 0 };
  assert.equal(popup().includes(QUEUE_TEXT), false, popup().join("|"));
  stage.fire("pointerdown", press);
  stage.fire("pointerup", press);
  h.t.flush();
  assert.ok(popup().includes(QUEUE_TEXT), popup().join("|"));
});

test("a floor that opens on an old need has the person in place on the first frame, without walking", () => {
  const home = desk();
  const h = open([["dinesh", 120_000]]);
  assert.equal(h.says("dinesh", QUEUE_TEXT), true, h.label("dinesh"));
  assert.notEqual(h.at("dinesh"), home.get("dinesh"));
  const first = h.at("dinesh");
  h.elapse(2000);
  assert.equal(h.at("dinesh"), first);
});

test("with Motion off or reduced motion everyone stays at their desk and no queue timer is left", () => {
  const home = desk();
  for (const options of [{ motion: "reduced" as const }, { reduced: true }]) {
    const h = open([["dinesh", 120_000], ["carla", 1000]], options);
    assert.equal(h.at("dinesh"), home.get("dinesh"), JSON.stringify(options));
    assert.equal(h.says("dinesh", "door"), false);
    assert.equal(h.t.timers.length, 0);
  }
});

test("a hidden page sends everyone to their desk and leaves no queue timer, and coming back puts them in line", () => {
  const home = desk();
  const h = open([["dinesh", 120_000], ["carla", 1000]]);
  const inLine = h.at("dinesh");
  h.t.state.visible = false;
  h.t.changed();
  h.t.flush();
  assert.equal(h.at("dinesh"), home.get("dinesh"));
  assert.equal(h.t.timers.length, 0);
  h.t.state.time = (h.t.state.time ?? 0) + 5000;
  h.t.state.visible = true;
  h.t.changed();
  h.t.flush();
  assert.equal(h.at("dinesh"), inLine);
});

test("turning Motion on sends the people who have waited to the line", () => {
  const home = desk();
  const h = open([["dinesh", 120_000]], { motion: "reduced" });
  h.host.find("button").find((node) => node.className.split(" ").includes("floor-motion"))!.fire("click");
  h.t.flush();
  assert.equal(h.says("dinesh", QUEUE_GOING), true, h.label("dinesh"));
  h.elapse(WALKED);
  assert.equal(h.says("dinesh", QUEUE_TEXT), true);
  assert.notEqual(h.at("dinesh"), home.get("dinesh"));
});

test("a person lifted with the hand leaves the line and returns to it after being put down", () => {
  const h = open([["dinesh", 120_000]]);
  const where = h.at("dinesh").match(/translate\(([\d.]+)px, ([\d.]+)px\)/)!;
  const [x, y] = [Number(where[1]), Number(where[2])];
  const stage = h.host.find("div").find((node) => node.className === "floor-stage")!;
  const event = (clientX: number, clientY: number) => ({ clientX, clientY, pointerId: 1, pointerType: "mouse", button: 0 });
  h.tag("dinesh").fire("pointerdown", event(x, y));
  stage.fire("pointermove", event(x + 40, y + 40));
  h.t.flush();
  assert.equal(h.says("dinesh", "door"), false, h.label("dinesh"));
  stage.fire("pointerup", event(x + 40, y + 40));
  h.elapse(WALKED);
  assert.equal(h.says("dinesh", QUEUE_TEXT), true, h.label("dinesh"));
});

test("a line where nobody moves asks for no frames and no timer, and someone still due adds only their wave and one wake", () => {
  const h = open([["dinesh", 120_000]]);
  h.elapse(2000);
  assert.equal(h.t.frames.length, 0);
  assert.equal(h.t.timers.length, 0, "no 12 per second tick for a person standing in line");
  h.answer([["dinesh", 120_000], ["carla", 1000]]);
  h.elapse(1000);
  assert.equal(h.t.timers.length, 2);
  h.elapse(MINUTE + WALKED, 250);
  assert.equal(h.says("carla", QUEUE_TEXT), true, h.label("carla"));
  h.elapse(2000);
  assert.equal(h.t.frames.length, 0);
  assert.equal(h.t.timers.length, 0);
});
