import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import { QUEUE_GOING, QUEUE_TEXT } from "../floorqueue.ts";
import { boxOf, FIGURE_HEIGHT, fitCamera, layoutOf, planOf, project, sceneOf, thingsOf, type ThingId } from "../floorscene.ts";
import { floorViewOf } from "./floorview.ts";
import { showPack } from "../pack.ts";
import { parseAskList } from "../askmodel.ts";
import { parseConfirmationList } from "../confirmmodel.ts";
import { crosses } from "../floorqueue.ts";
import { turnCamera } from "../floorcamera.ts";
import { markBox } from "../floorpaint.ts";
import { HIDDEN_SNAP } from "../floorwalker.ts";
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
type Options = { reduced?: boolean; motion?: "system" | "reduced"; visible?: boolean; unread?: boolean; hiring?: boolean; width?: number; height?: number; wander?: (() => number) | null };

const emptyList = { as_of_seq: 1, open: [], past_deadline: [], recent: [] };
const questionWire = (personaId: string, age: number) => ({ id: "q1", kind: "question", persona_id: personaId, run_id: "r9", asked_in: "task", asked_at: new Date(WALL - age).toISOString(), blocking: true, state: "open", body: { questions: [{ header: "H", question: "Which one?", multi_select: false, recommended: [], options: [{ label: "A", description: "", preview: "" }] }] } });

const runsOf = (asking: Asking[]) => [
  run("r9", "gwart", { state: "ended" }),
  ...asking.map(([personaId, age]) => run(`r-${personaId}`, personaId, { waiting: true, approvals: [approval(`a-${personaId}`, { opened_at: new Date(WALL - age).toISOString() })] })),
];

function open(asking: Asking[], options: Options = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: options.reduced ?? false, narrow: false, visible: options.visible ?? true, width: options.width ?? 1000, height: options.height ?? 760, time: 1000, wall: WALL, wander: options.wander ?? null }, { floorView: "map", motion: options.motion ?? "system" });
  const store = new Store();
  store.now = () => t.state.wall;
  store.effectEnv = { wall: () => t.state.wall };
  store.setPersonas(roster);
  store.setCapabilities(["persona.set_desk", "persona.swap_desks"]);
  const read = (asks: unknown[] = []) => {
    store.asks = parseAskList({ ...emptyList, open: asks });
    store.confirmations = parseConfirmationList(emptyList);
    store.snoozesRead = true;
  };
  if (!options.unread) read();
  const answer = (now: Asking[], more: ReturnType<typeof run>[] = []) => {
    store.load({ ...deskOf([...runsOf(now), ...more]), as_of_seq: 1 }, null, { board: boardOf([task("t1", { persona_id: "gwart", goal_id: "g1" })]), usage: {} as never, goals: [goal("g1", options.hiring === undefined ? {} : { state: "proposed", plan: { team_needs: options.hiring ? [{ role: "builder", count: 9, why: "" }] : [], items: [] } } as never)] });
    t.flush();
  };
  answer(asking);
  const host = new TestElement("section", fake);
  const leave = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  const elapse = (ms: number, slice = 50) => {
    for (let spent = 0; spent < ms - 1e-6; spent += slice) {
      t.state.time = (t.state.time ?? 0) + slice;
      t.advance(slice);
      t.flush();
    }
  };
  const tag = (id: string) => api.host.find("button").find((node) => node.id === `tag-${id}`)!;
  const at = (id: string): string => tag(id).style.transform;
  const label = (id: string): string => tag(id).getAttribute("aria-label")!;
  const says = (id: string, words: string) => label(id).includes(words);
  const api = { t, store, host, elapse, tag, at, label, says, answer, read, leave };
  return api;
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
  h.tag("dinesh").fire("click", { detail: 1 });
  h.t.flush();
  assert.ok(popup().includes(QUEUE_GOING), popup().join("|"));
  h.tag("dinesh").fire("click", { detail: 1 });
  h.t.flush();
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

const five: Asking[] = [["dinesh", 140_000], ["carla", 130_000], ["gabe", 120_000], ["monica", 110_000], ["jared", 100_000]];
const spot = (h: ReturnType<typeof open>, id: string) => h.at(id).match(/translate\(([-\d.]+)px, ([-\d.]+)px\)/)!.slice(1).map(Number);
const inDoor = (h: ReturnType<typeof open>, id: string) => h.label(id).includes("door");

test("an old question that is read after the desk is placed at the door without walking", () => {
  const h = open([], { unread: true });
  h.answer([]);
  assert.equal(inDoor(h, "dinesh"), false);
  h.read([questionWire("dinesh", 120_000)]);
  h.answer([]);
  assert.equal(h.says("dinesh", QUEUE_TEXT), true, h.label("dinesh"));
  const first = h.at("dinesh");
  h.elapse(2000);
  assert.equal(h.at("dinesh"), first);
});

test("a permission that a later read says is snoozed is never put in line", () => {
  const home = desk();
  const h = open([["dinesh", 120_000]], { unread: true });
  assert.equal(inDoor(h, "dinesh"), false);
  assert.equal(h.at("dinesh"), home.get("dinesh"));
  h.store.snoozes = new Map([["approval:a-dinesh", new Date(WALL + 3_600_000).toISOString()]]);
  h.read();
  h.answer([["dinesh", 120_000]]);
  h.elapse(WALKED);
  assert.equal(inDoor(h, "dinesh"), false, h.label("dinesh"));
});

test("the line still forms when the reads of asks, confirmations and snoozes fail", async (context) => {
  const real = globalThis.fetch;
  context.after(() => void (globalThis.fetch = real));
  globalThis.fetch = () => Promise.reject(new Error("offline"));
  const h = open([["dinesh", 120_000]], { unread: true });
  assert.equal(inDoor(h, "dinesh"), false);
  await h.store.refreshAsks();
  await h.store.refreshConfirmations();
  assert.equal(inDoor(h, "dinesh"), false);
  await h.store.refreshSnoozes();
  h.t.flush();
  assert.equal(h.says("dinesh", QUEUE_TEXT), true, h.label("dinesh"));
});

test("an answer the app cannot read also lets the line form", async (context) => {
  const real = globalThis.fetch;
  context.after(() => void (globalThis.fetch = real));
  globalThis.fetch = () => Promise.resolve(new Response("{}", { status: 200 }));
  const h = open([["dinesh", 120_000]], { unread: true });
  h.store.snoozesRead = true;
  await h.store.refreshAsks();
  await h.store.refreshConfirmations();
  h.t.flush();
  assert.equal(h.says("dinesh", QUEUE_TEXT), true, h.label("dinesh"));
});

test("Motion turned on after a long hidden page sends people walking", () => {
  const home = desk();
  const h = open([["dinesh", 120_000]], { motion: "reduced" });
  h.t.state.visible = false;
  h.t.changed();
  h.t.state.time = (h.t.state.time ?? 0) + HIDDEN_SNAP * 1000 + 4000;
  h.t.state.visible = true;
  h.t.changed();
  h.t.flush();
  assert.equal(h.at("dinesh"), home.get("dinesh"));
  h.host.find("button").find((node) => node.className.split(" ").includes("floor-motion"))!.fire("click");
  h.t.flush();
  assert.equal(h.says("dinesh", QUEUE_GOING), true, h.label("dinesh"));
});

test("a need answered while its person walks turns them round and sends them home", () => {
  const rested = open([]).at("dinesh");
  const h = open([["dinesh", MINUTE - 1000]]);
  h.elapse(4000);
  assert.equal(h.says("dinesh", QUEUE_GOING), true);
  h.answer([]);
  assert.equal(inDoor(h, "dinesh"), false);
  assert.notEqual(h.at("dinesh"), rested, "still on the way back, not teleported");
  h.elapse(WALKED);
  assert.equal(h.at("dinesh"), rested);
});

test("a person lifted while walking to the door leaves the line and walks there again once put down", () => {
  const h = open([["dinesh", MINUTE - 1000]]);
  h.elapse(4000);
  const [x, y] = spot(h, "dinesh");
  const stage = h.host.find("div").find((node) => node.className === "floor-stage")!;
  const event = (clientX: number, clientY: number) => ({ clientX, clientY, pointerId: 1, pointerType: "mouse", button: 0 });
  h.tag("dinesh").fire("pointerdown", event(x, y));
  stage.fire("pointermove", event(x + 40, y + 40));
  h.t.flush();
  assert.equal(inDoor(h, "dinesh"), false, h.label("dinesh"));
  stage.fire("pointerup", event(x + 40, y + 40));
  h.elapse(WALKED);
  assert.equal(h.says("dinesh", QUEUE_TEXT), true, h.label("dinesh"));
});

test("an older need takes the place of the newest of five", () => {
  const h = open(five);
  assert.equal(h.says("jared", QUEUE_TEXT), true);
  h.answer([...five, ["richard", 300_000]]);
  h.elapse(WALKED);
  assert.equal(h.says("richard", QUEUE_TEXT), true, h.label("richard"));
  assert.equal(inDoor(h, "jared"), false, h.label("jared"));
});

test("people already in line stay there while a fire drill runs", () => {
  const h = open([["dinesh", 120_000]]);
  const where = h.at("dinesh");
  h.store.ingest({ seq: 900, type: "run.breaker_tripped", v: 1, at: new Date(WALL).toISOString(), data: { run_id: "r9", breaker: "forbidden", action: "freeze", tool: "Read", count: 3, detail: "d", enforced: true } } as never);
  h.elapse(10_000);
  assert.ok(h.t.spoken.some((said) => said.includes("drill")), h.t.spoken.join("|"));
  assert.equal(h.at("dinesh"), where);
  assert.equal(h.says("dinesh", QUEUE_TEXT), true);
});

test("a floor that is left and opened again has the line already standing", () => {
  const h = open([["dinesh", 120_000]]);
  const where = h.at("dinesh");
  h.leave();
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, h.store, h.t.env);
  h.t.flush();
  const again = host.find("button").find((node) => node.id === "tag-dinesh")!;
  assert.equal(again.getAttribute("aria-label")!.includes(QUEUE_TEXT), true);
  assert.equal(again.style.transform, where);
});

test("the monitor of someone in line zooms to where they stand", () => {
  const h = open([["dinesh", 120_000]]);
  h.tag("dinesh").fire("click", { detail: 1 });
  h.t.flush();
  h.host.find("button").find((node) => node.getAttribute("data-label") === "Open Dinesh's monitor")!.fire("click");
  h.t.flush();
  assert.equal(h.tag("dinesh").getAttribute("data-off"), "false");
});

const tagBox = (h: ReturnType<typeof open>, node: TestElement) => {
  const [x, y] = node.style.transform.match(/translate\(([-\d.]+)px, ([-\d.]+)px\)/)!.slice(1).map(Number);
  const [width, height] = [node.offsetWidth, node.offsetHeight];
  return { x: x - width / 2, y: y - height, w: width, h: height };
};
const touch = (a: { x: number; y: number; w: number; h: number }, b: typeof a) => a.x < b.x + b.w - 0.5 && b.x < a.x + a.w - 0.5 && a.y < b.y + b.h - 0.5 && b.y < a.y + a.h - 0.5;

test("at every turn the tags in line cover nobody's tag or each other and no pointer line runs into one", () => {
  for (const [width, height] of [[1185, 720], [1826, 1080]]) {
    const h = open(five, { width, height });
    for (let turn = 0; turn < 4; turn++) {
      const shown = h.host.find("button").filter((node) => node.id.startsWith("tag-") && node.getAttribute("data-level") !== null && node.getAttribute("data-off") === "false");
      const queued = shown.filter((node) => node.getAttribute("data-door") !== null);
      assert.equal(queued.length, 5, `${width} turn ${turn}`);
      for (const node of queued) {
        const mine = tagBox(h, node);
        for (const other of shown) if (other !== node) assert.equal(touch(mine, tagBox(h, other)), false, `${width} turn ${turn}: ${node.id} on ${other.id}`);
        const cue = node.querySelector(".tag-lead")!;
        const length = Number.parseFloat(cue.style.width);
        if (length === 0) continue;
        const [dx, dy, turned] = cue.style.transform.match(/-?[\d.]+/g)!.map(Number);
        const from: [number, number] = [mine.x + mine.w / 2 + dx, mine.y + mine.h + dy];
        const to: [number, number] = [from[0] + length * Math.cos(turned), from[1] + length * Math.sin(turned)];
        for (const other of queued) if (other !== node) assert.equal(crosses({ from, to }, tagBox(h, other)), false, `${width} turn ${turn}: ${node.id} line into ${other.id}`);
      }
      const region = h.host.find("section").find((node) => node.className.split(" ").includes("floor-region"))!;
      region.fire("keydown", { key: "e", ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
      h.t.flush();
      h.elapse(1000, 100);
    }
    assert.equal(h.t.spoken.filter((said) => said.startsWith("Floor turned")).length, 4, h.t.spoken.join("|"));
  }
});

const SIZES = [[1188, 720], [1828, 1080]] as const;
const ids = five.map(([id]) => id);
const turnRight = (h: ReturnType<typeof open>) => {
  const region = h.host.find("section").find((node) => node.className.split(" ").includes("floor-region"))!;
  region.fire("keydown", { key: "e", ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
  h.t.flush();
};
const everySpot = (h: ReturnType<typeof open>, who: readonly string[]) => who.map((id) => `${id} ${h.at(id)}`);
const layouts = (h: ReturnType<typeof open>) => h.t.labels.length;
const geometry = (width: number, height: number, turn: number) => {
  const plan = planOf(showPack);
  let camera = fitCamera(plan);
  for (let i = 0; i < turn; i++) camera = turnCamera(camera, 1);
  const layout = layoutOf(plan, width, height, camera);
  const heads = showPack.queue.map(({ place: [x, y] }) => project(layout, x, y, FIGURE_HEIGHT));
  return { layout, heads, marks: heads.map(([x, y]) => markBox(x, y, layout.scale, true)) };
};
const forget = (h: ReturnType<typeof open>) => h.t.made.forEach((canvas) => (canvas.calls.length = 0));
const seeded = (seed: number) => () => (seed = (seed * 16807) % 2147483647) / 2147483647;

test("while a fifth person walks up, the four who stand keep their tags still", () => {
  const four = five.slice(0, 4);
  const who = four.map(([id]) => id);
  for (const [width, height] of SIZES)
    for (let turn = 0; turn < 4; turn++) {
      const h = open([...four, ["jared", MINUTE - 500]], { width, height });
      for (let i = 0; i < turn; i++) turnRight(h);
      h.elapse(400, 16);
      let last = everySpot(h, who);
      let changed = 0;
      let walked = false;
      for (let frame = 0; frame < 1500; frame++) {
        h.elapse(16, 16);
        forget(h);
        const now = everySpot(h, who);
        if (now.join() !== last.join()) changed++;
        last = now;
        const walking = h.says("jared", QUEUE_GOING);
        walked ||= walking;
        if (walked && !walking) break;
      }
      assert.ok(walked, `${width} turn ${turn}`);
      assert.ok(changed <= 1, `${width} turn ${turn}: the standing tags moved in ${changed} frames`);
    }
});

test("colleagues wandering for three minutes move no tag in line, and the layout is searched once", () => {
  for (const [width, height] of SIZES) {
    const h = open(five, { width, height, wander: seeded(7) });
    h.elapse(1000, 100);
    const before = everySpot(h, ids);
    const searched = layouts(h);
    for (let i = 0; i < 1800; i++) {
      h.elapse(100, 100);
      forget(h);
      assert.deepEqual(everySpot(h, ids), before, `${width} after ${i / 10} s`);
    }
    assert.equal(layouts(h), searched);
    turnRight(h);
    h.elapse(1000, 100);
    assert.equal(layouts(h), searched + 1);
  }
});

test("selecting a tag in line moves no tag, at two sizes and all four turns", () => {
  for (const [width, height] of SIZES) {
    const h = open(five, { width, height });
    const rest = fake.sizeOf!;
    fake.sizeOf = (node) => (node.getAttribute("aria-pressed") === "true" && node.getAttribute("data-measure") === null ? { width: 230, height: 70 } : rest(node));
    for (let turn = 0; turn < 4; turn++) {
      const before = everySpot(h, ids);
      const searched = layouts(h);
      for (const id of ids) {
        h.tag(id).fire("click", { detail: 1 });
        h.elapse(200);
        assert.equal(h.tag(id).getAttribute("aria-pressed"), "true");
        assert.deepEqual(everySpot(h, ids), before, `${width} turn ${turn}: ${id} selected`);
        h.tag(id).fire("click", { detail: 1 });
        h.elapse(200);
      }
      assert.equal(layouts(h), searched);
      turnRight(h);
      h.elapse(200);
    }
  }
});

test("a lone person's tag stands centred over their own head", () => {
  const h = open([["dinesh", 120_000]], { width: 1185, height: 720 });
  const { heads } = geometry(1185, 720, 0);
  assert.equal(spot(h, "dinesh")[0].toFixed(0), heads[0][0].toFixed(0));
});

test("with the widest tags, five in line cover no tag, dot, face, owner or cone count, at two sizes and all four turns", () => {
  for (const [width, height] of SIZES) {
    const h = open(five, { width, height });
    const rest = fake.sizeOf!;
    fake.sizeOf = (node) => (node.getAttribute("data-door") !== null ? { width: 160, height: 36 } : rest(node));
    h.leave();
    const host = new TestElement("section", fake);
    mountFloor(host as unknown as HTMLElement, h.store, h.t.env);
    h.t.flush();
    h.host = host;
    for (let turn = 0; turn < 4; turn++) {
      const { layout, heads } = geometry(width, height, turn);
      const view = floorViewOf(h.store, showPack, h.t.state.wall);
      const things = thingsOf(showPack, view, sceneOf(showPack, view));
      const thing = (id: ThingId) => {
        const { foot, low, high } = things.find((entry) => entry.id === id)!;
        return boxOf(layout, foot, low, high);
      };
      const face = ([x, y]: [number, number]) => ({ x: x - 0.4 * layout.scale, y, w: 0.8 * layout.scale, h: 1.3 * layout.scale });
      const seated = view.desks.flatMap((desk) => (desk.seat === null || ids.includes(desk.personaId) ? [] : [face(project(layout, desk.seat.at[0] + 1, desk.seat.at[1] - 0.5, FIGURE_HEIGHT))]));
      const cone = thing("cone");
      const kept = [...seated, ...heads.map(face), thing("you"), { x: cone.x + cone.w - 28, y: cone.y, w: 28, h: 22 }];
      const shown = h.host.find("button").filter((node) => node.id.startsWith("tag-") && node.getAttribute("data-level") !== null && node.getAttribute("data-off") === "false");
      const queued = shown.filter((node) => node.getAttribute("data-door") !== null);
      assert.equal(queued.length, 5);
      for (const node of queued) {
        const mine = tagBox(h, node);
        for (const other of shown) if (other !== node) assert.equal(touch(mine, tagBox(h, other)), false, `${width} turn ${turn}: ${node.id} on ${other.id}`);
        for (const area of kept) assert.equal(touch(mine, area), false, `${width} turn ${turn}: ${node.id} on ${JSON.stringify(area)}`);
      }
      turnRight(h);
      h.elapse(1000, 100);
    }
    fake.sizeOf = rest;
  }
});

test("when the first is answered the others move up along the route without passing each other", () => {
  const h = open(five, { width: 1826, height: 1080 });
  const left = ids.slice(1);
  h.answer(five.slice(1));
  let walked = 0;
  for (let frame = 0; frame < 600 && left.every((id) => h.says(id, QUEUE_GOING)); frame++) {
    h.elapse(16, 16);
    forget(h);
    const along = left.map((id) => spot(h, id)).map(([x, y]) => x + y);
    for (let i = 1; i < along.length; i++) assert.ok(along[i] > along[i - 1], `frame ${frame}: ${left[i]} passed ${left[i - 1]}`);
    walked++;
  }
  assert.ok(walked > 30, `${walked} frames`);
});

const shownTags = (h: ReturnType<typeof open>) => h.host.find("button").filter((node) => node.id.startsWith("tag-") && node.getAttribute("data-level") !== null && node.getAttribute("data-off") === "false");
const clearOfTags = (h: ReturnType<typeof open>, message: string) => {
  const shown = shownTags(h);
  for (const node of shown.filter((entry) => entry.getAttribute("data-door") !== null))
    for (const other of shown) if (other !== node) assert.equal(touch(tagBox(h, node), tagBox(h, other)), false, `${message}: ${node.id} on ${other.id}`);
};
const remount = (h: ReturnType<typeof open>) => {
  h.leave();
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, h.store, h.t.env);
  h.t.flush();
  h.host = host;
};
const zoomToCards = (h: ReturnType<typeof open>) => {
  const region = h.host.find("section").find((node) => node.className.split(" ").includes("floor-region"))!;
  for (let i = 0; i < 6 && !shownTags(h).every((node) => node.getAttribute("data-level") === "card"); i++) {
    region.fire("keydown", { key: "+", ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
    h.t.flush();
    h.elapse(1000, 100);
  }
};

test("in the default view every tag in line stands above its own head, with one to five in line", () => {
  for (const [width, height] of SIZES)
    for (const wide of [false, true])
      for (let count = 1; count <= 5; count++) {
        const h = open(five.slice(0, count), { width, height });
        if (wide) {
          const rest = fake.sizeOf!;
          fake.sizeOf = (node) => (node.getAttribute("data-door") !== null ? { width: 160, height: 30 } : rest(node));
          remount(h);
        }
        const { heads, marks } = geometry(width, height, 0);
        for (const [i, id] of ids.slice(0, count).entries()) {
          const box = tagBox(h, h.tag(id));
          assert.ok(box.y + box.h <= marks[i].y + 0.5 && box.x < heads[i][0] && heads[i][0] < box.x + box.w, `${width} ${count} in line, wide ${wide}: ${id} at ${JSON.stringify(box)}, head ${heads[i]}`);
        }
      }
});

const cast: Asking[] = [["dinesh", 140_000], ["carla", 130_000], ["gilfoyle", 120_000], ["richard", 110_000], ["jared", 100_000]];
const drawnWidth: Record<string, number> = { "tag-dinesh": 149, "tag-carla": 139, "tag-gilfoyle": 153, "tag-richard": 154, "tag-jared": 142 };

type Box = ReturnType<typeof tagBox>;
const between = (a: Box, b: Box) => Math.hypot(Math.max(b.x - a.x - a.w, a.x - b.x - b.w, 0), Math.max(b.y - a.y - a.h, a.y - b.y - b.h, 0));

test("no tag in line stands right above another person or nearer to them than to its own, with one to five in line, at two sizes and all four turns", () => {
  for (const [width, height] of SIZES)
    for (let count = 1; count <= 5; count++) {
      const h = open(cast.slice(0, count), { width, height });
      const rest = fake.sizeOf!;
      fake.sizeOf = (node) => (node.getAttribute("data-door") !== null ? { width: drawnWidth[node.id], height: 30 } : rest(node));
      remount(h);
      for (let turn = 0; turn < 4; turn++) {
        const { marks } = geometry(width, height, turn);
        for (const [i, [id]] of cast.slice(0, count).entries()) {
          const box = tagBox(h, h.tag(id));
          for (const [j, mark] of marks.slice(0, count).entries()) {
            if (j === i) continue;
            const where = `${width} turn ${turn}, ${count} in line: ${id} and ${cast[j][0]}`;
            const drop = mark.y - box.y - box.h;
            assert.equal(drop > -0.5 && drop < 2 * mark.w && box.x < mark.x + mark.w && box.x + box.w > mark.x, false, `${where}, ${drop.toFixed(0)} px above`);
            assert.ok(between(box, marks[i]) < between(box, mark), `${where}, nearer`);
          }
        }
        turnRight(h);
        h.elapse(1000, 100);
      }
    }
});

const crowd: Asking[] = [...five, ["russ", 90_000], ["gilfoyle", 1000]];

test("a pointer line crosses nobody's face, mark or tag, and one under the line points at the feet, at four turns", () => {
  let lines = 0;
  for (const [width, height] of SIZES)
    for (let turn = 0; turn < 4; turn++) {
      const h = open(crowd, { width, height });
      for (let i = 0; i < turn; i++) turnRight(h);
      h.elapse(1000, 100);
      const { layout, heads, marks } = geometry(width, height, turn);
      const view = floorViewOf(h.store, showPack, h.t.state.wall);
      const face = ([x, y]: [number, number]) => ({ x: x - 0.4 * layout.scale + 1, y: y + 1, w: 0.8 * layout.scale - 2, h: 1.3 * layout.scale - 2 });
      const seated = view.desks.flatMap((desk) => (desk.seat === null || ids.includes(desk.personaId) ? [] : [face(project(layout, desk.seat.at[0] + 1, desk.seat.at[1] - 0.5, FIGURE_HEIGHT))]));
      for (const [i, id] of ids.entries()) {
        const node = h.tag(id);
        const cue = node.querySelector(".tag-lead")!;
        const length = Number.parseFloat(cue.style.width);
        if (!(length > 0)) continue;
        lines++;
        const mine = tagBox(h, node);
        const [dx, dy, turned] = cue.style.transform.match(/-?[\d.]+/g)!.map(Number);
        const from: [number, number] = [mine.x + mine.w / 2 + dx, mine.y + mine.h + dy];
        const to: [number, number] = [from[0] + length * Math.cos(turned), from[1] + length * Math.sin(turned)];
        const others = [...shownTags(h).filter((other) => other !== node && other.getAttribute("data-level") !== "dot").map((other) => tagBox(h, other)), ...seated, ...heads.map(face).filter((_, j) => j !== i), ...marks.filter((_, j) => j !== i)];
        for (const other of others) assert.equal(crosses({ from, to }, other), false, `${width} turn ${turn}: ${id} line over ${JSON.stringify(other)}`);
        if (mine.y >= marks[i].y + marks[i].h) assert.ok(to[1] >= heads[i][1] + 2 * layout.scale - 0.5, `${width} turn ${turn}: ${id} is below the line and points up into it`);
      }
    }
  assert.ok(lines > 0);
});

test("no tag in line covers the tag of a colleague who also needs the owner, at four turns", () => {
  for (const [width, height] of SIZES) {
    const h = open(crowd, { width, height });
    assert.equal(h.tag("russ").getAttribute("data-level"), "pill");
    for (let turn = 0; turn < 4; turn++) {
      clearOfTags(h, `${width} turn ${turn}`);
      turnRight(h);
      h.elapse(1000, 100);
    }
  }
});

test("at card zoom no tag in line covers another card", () => {
  for (const [width, height] of SIZES) {
    const h = open(crowd, { width, height });
    zoomToCards(h);
    assert.equal(h.tag("dinesh").getAttribute("data-level"), "card", `${width}`);
    clearOfTags(h, `${width} cards`);
  }
});

test("the line is laid out again when a colleague starts to need the owner, not when their work changes", () => {
  const h = open(five);
  h.elapse(1000, 100);
  const searched = layouts(h);
  h.answer(five, [run("r-russ", "russ", {})]);
  h.elapse(1000, 100);
  assert.equal(layouts(h), searched);
  h.answer([...five, ["russ", 1000]]);
  h.elapse(1000, 100);
  assert.equal(layouts(h), searched + 1);
});

test("a tag in line whose word changes is measured again", () => {
  const h = open(five, { width: 1188, height: 720 });
  const rest = fake.sizeOf!;
  fake.sizeOf = (node) => (node.getAttribute("data-door") !== null && node.find("span").some((part) => part.textContent === "Question") ? { width: 330, height: 36 } : rest(node));
  h.store.asks = parseAskList({ ...emptyList, open: [{ ...questionWire("carla", 500_000), persona_id: "carla" }] });
  h.answer(five.filter(([id]) => id !== "carla"));
  h.elapse(WALKED);
  assert.equal(h.says("carla", `${QUEUE_TEXT}: Question`), true, h.label("carla"));
  clearOfTags(h, "question");
  fake.sizeOf = rest;
});

test("a person selected before they join the line is given the same place as one who is not", () => {
  const spots = [false, true].map((selected) => {
    const h = open([["dinesh", MINUTE - 500], ["carla", 120_000]], { width: 1188, height: 720 });
    const rest = fake.sizeOf!;
    fake.sizeOf = (node) => (node.getAttribute("aria-pressed") === "true" && node.getAttribute("data-measure") === null ? { width: 900, height: 500 } : rest(node));
    if (selected) h.tag("dinesh").fire("click", { detail: 1 });
    h.t.flush();
    h.elapse(WALKED);
    assert.equal(h.says("dinesh", QUEUE_TEXT), true, h.label("dinesh"));
    fake.sizeOf = rest;
    return everySpot(h, ["carla", "dinesh"]);
  });
  assert.deepEqual(spots[1], spots[0]);
});

test("no tag in line covers the Hire button of an empty desk, at four turns", () => {
  for (const [width, height] of SIZES) {
    const h = open(five, { width, height, hiring: true });
    let buttons = 0;
    for (let turn = 0; turn < 4; turn++) {
      const hires = h.host.find("button").filter((node) => node.className === "floor-hire" && node.getAttribute("data-needed") === "true");
      buttons += hires.length;
      for (const hire of hires) {
        const [x, y] = hire.style.transform.match(/translate\(([-\d.]+)px, ([-\d.]+)px\)/)!.slice(1).map(Number);
        for (const node of shownTags(h).filter((entry) => entry.getAttribute("data-door") !== null)) assert.equal(touch(tagBox(h, node), { x: x - 13, y: y - 13, w: 26, h: 26 }), false, `${width} turn ${turn}: ${node.id} on ${hire.id}`);
      }
      turnRight(h);
      h.elapse(1000, 100);
    }
    assert.ok(buttons > 0);
  }
});

test("the tags in line make room as soon as a changed plan shows the Hire buttons", () => {
  const changed = SIZES.flatMap(([width, height]) =>
    [0, 1, 2, 3].filter((turn) => {
      const options: Options = { width, height, hiring: false };
      const h = open(five, options);
      for (let i = 0; i < turn; i++) turnRight(h);
      h.elapse(1000, 100);
      const before = everySpot(h, ids);
      options.hiring = true;
      h.answer(five);
      const after = everySpot(h, ids);
      for (let i = 0; i < 4; i++) turnRight(h);
      h.elapse(1000, 100);
      assert.deepEqual(after, everySpot(h, ids), `${width} turn ${turn}`);
      return after.join() !== before.join();
    }),
  );
  assert.ok(changed.length > 0);
});

test("a tag in line whose person is renamed is measured again", () => {
  const h = open(five, { width: 1188, height: 720 });
  const rest = fake.sizeOf!;
  fake.sizeOf = (node) => (node.getAttribute("data-door") !== null && node.find("span").some((part) => part.textContent === "Dinesh the Third") ? { width: 230, height: 34 } : rest(node));
  const before = everySpot(h, ids);
  h.store.setPersonas(h.store.roster.map((persona) => (persona.id === "dinesh" ? { ...persona, name: "Dinesh the Third" } : persona)));
  h.answer(five);
  h.elapse(1000, 100);
  const renamed = everySpot(h, ids);
  assert.notDeepEqual(renamed, before);
  remount(h);
  assert.deepEqual(renamed, everySpot(h, ids));
  fake.sizeOf = rest;
});
