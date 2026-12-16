import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { Persona, Run, Task } from "../api.ts";
import type { AnyEvent } from "../events.ts";
import { DONE_MS, floorOf } from "../floormodel.ts";
import { ZOOM_STEP, zoomCamera } from "../floorcamera.ts";
import { cameraAt, glowAt, MAX_GLOWS, PAN_MS } from "../floormotion.ts";
import { TICK_MS } from "../floorpose.ts";
import { createDrawer } from "../floordraw.ts";
import { fitCamera, layoutOf, planOf, sceneOf, tagsOf } from "../floorscene.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, goal, inputOf, run, task, team, everySeat } from "../testing/floorkit.ts";
import { asContext, recordingCanvas, recordingFactory, type Recorded } from "../testing/recording.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const realWindow = (globalThis as { window?: unknown }).window;

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined };
});

afterEach(() => {
  (globalThis as { window?: unknown }).window = realWindow;
});

type Options = { personas?: Persona[]; runs?: Run[]; tasks?: Task[]; reduced?: boolean; narrow?: boolean; visible?: boolean; width?: number; height?: number; goals?: ReturnType<typeof goal>[]; choice?: boolean | null; mode?: "map" | "list" | null; seq?: number };

function open(options: Options = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: options.reduced ?? false, narrow: options.narrow ?? false, visible: options.visible ?? true, width: options.width ?? 1000, height: options.height ?? 760 }, { floorView: options.mode ?? "automatic", motion: options.choice === false ? "reduced" : "system" });
  const store = new Store();
  store.setPersonas(options.personas ?? roster);
  store.load({ ...deskOf(options.runs ?? []), as_of_seq: options.seq ?? 1 }, null, { board: boardOf(options.tasks ?? []), usage: {} as never, goals: options.goals ?? [] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, store, host, stop };
}

type Harness = ReturnType<typeof open>;

function reload(h: Harness, runs: Run[], tasks: Task[] = [], seq = 1) {
  h.store.load({ ...deskOf(runs), as_of_seq: seq }, null, { board: boardOf(tasks), usage: {} as never, goals: [] });
  h.t.flush();
}

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const stageOf = (host: TestElement) => byClass(host, "div", "floor-stage")[0];
const canvasOf = (host: TestElement) => host.find("canvas")[0];
const tags = (host: TestElement) => stageOf(host).find("button").filter((node) => node.className === "floor-tag");
const tagOf = (host: TestElement, id: string) => tags(host).find((node) => node.id === `tag-${id}`)!;
const menuItem = (host: TestElement, name: string) => host.find("button").find((button) => button.textContent.startsWith(name))!;
const motionButton = (host: TestElement) => host.find("button").find((button) => button.className.split(" ").includes("floor-motion"))!;
const zoomIn = (host: TestElement) => menuItem(host, "Zoom in");
const showList = (host: TestElement) => menuItem(host, "Show the list");
const detailsHeading = (host: TestElement) => host.find("*").find((node) => node.getAttribute("data-popup") === "details")!.find("h2")[0];
const zoomInto = (h: Harness, times = 3, at = { clientX: 40, clientY: 40 }) => {
  for (let step = 0; step < times; step += 1) stageOf(h.host).fire("wheel", { deltaY: -500, deltaMode: 0, ...at });
};
const showMap = (host: TestElement) => host.find("button").find((button) => button.className === "floor-show-map")!;
const glowsOf = (host: TestElement) => stageOf(host).find("span").filter((node) => node.className === "floor-glow");
const positionOf = (node: TestElement) => {
  const [, x, y] = node.style.transform.match(/translate\((-?[\d.]+)px, (-?[\d.]+)px\)/)!;
  return { x: Number(x), y: Number(y) };
};
const rowsOf = (host: TestElement) => host.find("tr").filter((row) => row.getAttribute("data-state") !== null);
const stateOfRow = (host: TestElement, name: string) => rowsOf(host).find((row) => row.textContent.includes(name))?.getAttribute("data-state");
const stateOfTag = (host: TestElement, id: string) => tagOf(host, id).getAttribute("data-state");
const groupsOf = (host: TestElement) => host.find("tbody").map((body) => body.getAttribute("data-state"));

const working = (id: string, persona: string) => run(id, persona, { turn_running: true });
const asked = (id: string, persona: string) => run(id, persona, { approvals: [approval(`a-${id}`)] });
const frozenTask = (id: string, persona: string) => task(id, { persona_id: persona, state: "frozen", frozen: "safety stop", attention: "frozen" });

const iso = (ms: number) => new Date(ms).toISOString();
const receipt = (taskId: string, verdict: string, ms: number, seq: number): AnyEvent => ({ seq, type: "receipt.recorded", v: 1, at: iso(ms), data: { task_id: taskId, receipt_id: "r", gate: "checks", commit: "c", verdict } });
const verified = (taskId: string, ms: number, seq: number): AnyEvent => ({ seq, type: "task.verified", v: 1, at: iso(ms), data: { task_id: taskId, commit: "c" } });
const merged = (taskId: string, ms: number, seq: number): AnyEvent => ({ seq, type: "task.merged", v: 1, at: iso(ms), data: { task_id: taskId, goal_id: "g", commit: "c" } });
const landed = (taskId: string, ms: number, seq: number): AnyEvent => ({ seq, type: "task.landed", v: 1, at: iso(ms), data: { task_id: taskId, landings: [{ root: "r", branch: "b", pull_request: "", compare: "" }] } });

test("the Motion button is a real toggle named Motion, on to begin with, and turns the loop on and off", () => {
  const h = open({ runs: [working("r1", "dinesh")] });
  const button = motionButton(h.host);
  assert.equal(button.tag, "button");
  assert.equal(button.getAttribute("type"), "button");
  const state = button.find("span").find((node) => node.className === "floor-motion-state")!;
  assert.deepEqual(button.directText(), ["Motion"]);
  assert.equal(button.getAttribute("aria-label"), null, "its name is its visible text");
  assert.equal(state.getAttribute("aria-hidden"), "true", "the state word is for the eye, aria-pressed says it to a screen reader");
  assert.equal(button.getAttribute("aria-pressed"), "true");
  assert.equal(state.textContent, "On");
  assert.equal(button.getAttribute("disabled"), null);
  assert.equal(h.t.timers.length, 1, "the loop is scheduled");
  button.fire("click");
  assert.equal(button.getAttribute("aria-pressed"), "false");
  assert.equal(state.textContent, "Off");
  assert.equal(h.t.timers.length, 0, "turning Motion off cancels the loop");
  button.fire("click");
  assert.equal(button.getAttribute("aria-pressed"), "true");
  assert.equal(state.textContent, "On");
  assert.equal(h.t.timers.length, 1);
});

test("the Motion button writes the motion preference, and a later visit starts from it", () => {
  const first = open({ runs: [working("r1", "dinesh")] });
  motionButton(first.host).fire("click");
  assert.equal(first.t.prefs.get().motion, "reduced");
  first.stop();
  const again = open({ runs: [working("r1", "dinesh")], choice: false });
  assert.equal(motionButton(again.host).getAttribute("aria-pressed"), "false");
  assert.equal(again.t.timers.length, 0);
  motionButton(again.host).fire("click");
  assert.equal(again.t.prefs.get().motion, "full");
  assert.equal(motionButton(again.host).getAttribute("aria-pressed"), "true");
  assert.equal(again.t.timers.length, 1);
});

test("under reduced motion the floor is still: Motion reads off and cannot be turned on, nothing is scheduled and the camera jumps", () => {
  const h = open({ reduced: true, runs: [working("r1", "dinesh"), asked("r2", "gwart")] });
  const button = motionButton(h.host);
  assert.equal(button.getAttribute("aria-pressed"), "false");
  assert.notEqual(button.getAttribute("disabled"), null);
  assert.equal(h.t.timers.length, 0);
  assert.equal(h.t.frames.length, 0);
  assert.equal(glowsOf(h.host).length, 0);
  h.t.state.time = 1000;
  zoomIn(h.host).fire("click");
  const jumped = positionOf(tagOf(h.host, "carla"));
  h.t.flush();
  assert.deepEqual(positionOf(tagOf(h.host, "carla")), jumped, "the camera moved at once and has nothing left to do");
  assert.equal(h.t.frames.length, 0);
});

test("a change of the reduced motion setting while the floor is open stops the loop and the glows, and disables the button", () => {
  const h = open({ runs: [working("r1", "dinesh")] });
  assert.equal(h.t.timers.length, 1);
  reload(h, [working("r1", "dinesh"), asked("r2", "gwart")]);
  assert.equal(glowsOf(h.host).length, 1);
  h.t.state.reduced = true;
  h.t.changed();
  assert.equal(h.t.timers.length, 0);
  assert.equal(glowsOf(h.host).length, 0);
  assert.equal(motionButton(h.host).getAttribute("aria-pressed"), "false");
  assert.notEqual(motionButton(h.host).getAttribute("disabled"), null);
  h.t.state.reduced = false;
  h.t.changed();
  assert.equal(motionButton(h.host).getAttribute("disabled"), null);
  assert.equal(motionButton(h.host).getAttribute("aria-pressed"), "true");
  assert.equal(h.t.timers.length, 1, "and it starts again when the person is no longer asking for stillness");
});

test("an idle floor schedules nothing: no timer, no animation frame, however long it sits", () => {
  const h = open({ runs: [], tasks: [task("t1", { persona_id: "jared", state: "verifying" })] });
  assert.equal(h.t.timers.length, 0);
  assert.equal(h.t.frames.length, 0);
  h.t.advance(60_000);
  assert.equal(h.t.timers.length, 0);
  assert.equal(h.t.frames.length, 0);
  assert.equal(h.t.draws.length, 1, "it drew once and has not drawn since");
});

test("while a desk animates the timer ticks twelve times a second, and it stops when the desks stop", () => {
  const h = open({ runs: [working("r1", "dinesh")] });
  assert.equal(h.t.timers.length, 1);
  const first = h.t.timers[0].id;
  h.t.advance(1001);
  h.t.flush();
  assert.equal(h.t.timers.length, 1, "a next tick is always waiting");
  assert.equal(h.t.timers[0].id - first, 12, "twelve ticks in a second");
  reload(h, []);
  assert.equal(h.t.timers.length, 0, "no desk is animating, so nothing is scheduled");
  const idle = h.t.draws.length;
  h.t.advance(5000);
  h.t.flush();
  assert.equal(h.t.draws.length, idle);
});

function redrawsInASecond(h: Harness): number {
  const before = h.t.draws.length;
  for (let i = 0; i < 12; i++) {
    h.t.advance(TICK_MS);
    h.t.flush();
  }
  return h.t.draws.length - before;
}

test("a redraw happens only when a frame changes: a typing desk redraws six times a second, a waving desk three, and a done desk twelve for its sparkles", () => {
  const typing = open({ runs: [working("r1", "dinesh")] });
  assert.equal(redrawsInASecond(typing), 6);
  const waving = open({ runs: [asked("r1", "dinesh")] });
  assert.equal(redrawsInASecond(waving), 3);
  const t0 = typing.t.state.wall;
  const sparkling = open({ tasks: [task("t1", { persona_id: "dinesh" })] });
  sparkling.t.state.wall = t0;
  sparkling.store.ingest(verified("t1", t0, 5));
  sparkling.t.flush();
  assert.equal(redrawsInASecond(sparkling), 12);
  const both = open({ runs: [working("r1", "dinesh"), asked("r2", "gwart")] });
  assert.equal(redrawsInASecond(both), 6, "the union of two cadences, never more than the faster one asks for");
});

test("a tick that changes only a pose writes no attribute anywhere and rebuilds no tag: a screen reader has nothing to react to", () => {
  const h = open({ runs: [working("r1", "dinesh"), asked("r2", "gwart")] });
  tagOf(h.host, "dinesh").focus();
  tagOf(h.host, "dinesh").fire("click");
  const heading = detailsHeading(h.host);
  const proto = TestElement.prototype as unknown as { setAttribute: (name: string, value: string) => void; removeAttribute: (name: string) => void };
  const set = proto.setAttribute;
  const remove = proto.removeAttribute;
  const writes: string[] = [];
  proto.setAttribute = function (this: TestElement, name: string, value: string) {
    writes.push(`${this.tag}#${this.id}.${name}`);
    set.call(this, name, value);
  };
  proto.removeAttribute = function (this: TestElement, name: string) {
    writes.push(`${this.tag}#${this.id}.-${name}`);
    remove.call(this, name);
  };
  const nodes = tags(h.host);
  const children = nodes.map((node) => node.children.length);
  try {
    for (let i = 0; i < 24; i++) {
      h.t.advance(TICK_MS);
      h.t.flush();
    }
  } finally {
    proto.setAttribute = set;
    proto.removeAttribute = remove;
  }
  assert.deepEqual(writes, []);
  assert.deepEqual(tags(h.host), nodes);
  assert.deepEqual(nodes.map((node) => node.children.length), children);
  assert.equal(fake.activeElement, heading);
});

test("turning Motion off draws the resting frame once and then nothing, and turning it on starts the ticks again", () => {
  const h = open({ runs: [working("r1", "dinesh")] });
  h.t.advance(TICK_MS * 3);
  h.t.flush();
  const before = h.t.draws.length;
  motionButton(h.host).fire("click");
  h.t.flush();
  assert.equal(h.t.draws.length, before + 1, "one redraw at the resting frame");
  h.t.advance(2000);
  h.t.flush();
  assert.equal(h.t.draws.length, before + 1);
  motionButton(h.host).fire("click");
  h.t.advance(TICK_MS);
  h.t.flush();
  assert.ok(h.t.draws.length > before + 1);
});

test("the loop does not run while the page is hidden or the List is showing, and it picks up again when they are back", () => {
  const h = open({ runs: [working("r1", "dinesh")] });
  assert.equal(h.t.timers.length, 1);
  h.t.state.visible = false;
  h.t.changed();
  assert.equal(h.t.timers.length, 0, "hidden: nothing scheduled");
  h.t.advance(10_000);
  h.t.flush();
  h.t.state.visible = true;
  h.t.changed();
  assert.equal(h.t.timers.length, 1, "visible again");
  showList(h.host).fire("click");
  assert.equal(h.t.timers.length, 0, "the List is showing");
  showMap(h.host).fire("click");
  assert.equal(h.t.timers.length, 1, "the Map is back");
});

test("leaving the floor leaves no timer, no glow and no frame that draws", () => {
  const h = open({ runs: [working("r1", "dinesh")] });
  reload(h, [working("r1", "dinesh"), asked("r2", "gwart")]);
  zoomIn(h.host).fire("click");
  assert.equal(glowsOf(h.host).length, 1);
  h.stop();
  assert.equal(h.t.timers.length, 0);
  assert.equal(glowsOf(h.host).length, 0);
  const drawn = h.t.draws.length;
  h.t.state.time = 10_000;
  h.t.flush();
  h.t.advance(10_000);
  assert.equal(h.t.draws.length, drawn);
  assert.equal(h.t.timers.length, 0);
});

function drawnWith(view: ReturnType<typeof floorOf>, input: { tick: number; motion: boolean; theme?: "night" | "day" }) {
  const { make, made } = recordingFactory(fake);
  const drawer = createDrawer(make);
  const main = recordingCanvas(fake);
  const plan = planOf(showPack);
  drawer.draw(asContext(main), { pack: showPack, scene: sceneOf(showPack, view), layout: layoutOf(plan, 1000, 760, fitCamera(plan)), theme: input.theme ?? "night", dpr: 1, tick: input.tick, motion: input.motion });
  const poseDrawn = (id: string, pose: "work0" | "work1" | "wave0" | "wave1" | "done0" | "done1") => {
    const canvas = drawer.atlasOf(drawer.figure(id, showPack.looks[id], pose)).canvas as unknown as Recorded;
    return main.calls.filter((call) => call.name === "drawImage" && call.args[0] === canvas).length;
  };
  return { main, made, poseDrawn };
}

test("a working desk is drawn typing, a needs-you desk waving and a done desk celebrating, between their two frames as the ticks go", () => {
  const view = floorOf(
    inputOf({
      roster,
      runs: [working("r1", "dinesh"), asked("r2", "gwart")],
      tasks: [task("t1", { persona_id: "jared" })],
      done: [{ taskId: "t1", at: Date.parse("2026-11-28T12:00:00Z"), cause: "pushed" }],
      now: Date.parse("2026-11-28T12:00:01Z"),
    }),
  );
  const frames = (id: string, a: "work0" | "wave0" | "done0", b: "work1" | "wave1" | "done1") => {
    const seen = new Set<string>();
    for (let tick = 0; tick < 30; tick++) {
      const drawn = drawnWith(view, { tick, motion: true });
      const first = drawn.poseDrawn(id, a as never);
      const second = drawn.poseDrawn(id, b as never);
      assert.equal(first + second > 0, true, `${id} is drawn at tick ${tick}`);
      assert.equal(first > 0 && second > 0, false, `${id} is never drawn in both frames at tick ${tick}`);
      seen.add(first > 0 ? a : b);
    }
    return seen.size;
  };
  assert.equal(frames("dinesh", "work0", "work1"), 2);
  assert.equal(frames("gwart", "wave0", "wave1"), 2);
  assert.equal(frames("jared", "done0", "done1"), 2);
});

test("with Motion off every desk is drawn in its resting pose whatever the tick, and no sparkle is drawn", () => {
  const view = floorOf(inputOf({ roster, runs: [working("r1", "dinesh")], tasks: [task("t1", { persona_id: "jared" })], done: [{ taskId: "t1", at: 1, cause: "pushed" }], now: 2 }));
  for (const tick of [0, 2, 5, 17]) {
    const drawn = drawnWith(view, { tick, motion: false });
    assert.equal(drawn.poseDrawn("dinesh", "work0") > 0, true);
    assert.equal(drawn.poseDrawn("dinesh", "work1"), 0);
    assert.equal(drawn.poseDrawn("jared", "done0") > 0, true);
    assert.equal(drawn.main.calls.filter((call) => call.name === "fill" && call.fill === "#7ff0c3").length, 0, "no sparkles at rest");
  }
  const moving = drawnWith(view, { tick: 3, motion: true });
  assert.equal(moving.main.calls.filter((call) => call.name === "fill" && call.fill === "#7ff0c3").length, 4, "four sparkles over a done desk in motion");
  const day = drawnWith(view, { tick: 3, motion: true, theme: "day" });
  assert.equal(day.main.calls.filter((call) => call.name === "fill" && call.fill === "#359b75").length, 4, "in Daylight they take the Daylight colour");
});

test("a desk that turns Needs you glows: one pre-drawn element on that desk, which goes when its animation ends", () => {
  const h = open({ runs: [] });
  assert.equal(glowsOf(h.host).length, 0, "nothing glows on the first view");
  reload(h, [asked("r1", "dinesh")]);
  const glows = glowsOf(h.host);
  assert.equal(glows.length, 1);
  assert.equal(glows[0].getAttribute("data-state"), "needs_you");
  assert.match(glows[0].style.transform, /translate\(-?[\d.]+px, -?[\d.]+px\) scale\([\d.]+, [\d.]+\)/);
  assert.equal(glows[0].parent, byClass(h.host, "div", "floor-glows")[0]);
  assert.equal(byClass(h.host, "div", "floor-glows")[0].getAttribute("aria-hidden"), "true");
  assert.deepEqual(h.t.spoken, [], "the floor says nothing aloud for an arrival");
  glows[0].fire("animationend");
  assert.equal(glowsOf(h.host).length, 0);
});

test("a desk that stays flagged does not glow again, and one that leaves and returns does", () => {
  const h = open({ runs: [] });
  reload(h, [asked("r1", "dinesh")]);
  glowsOf(h.host)[0].fire("animationend");
  reload(h, [asked("r1", "dinesh"), working("r2", "carla")]);
  assert.equal(glowsOf(h.host).length, 0, "dinesh is still waiting");
  reload(h, []);
  reload(h, [asked("r1", "dinesh")]);
  assert.equal(glowsOf(h.host).length, 1);
});

test("a desk that is coned off glows too, in its own colour, and an arrival is drawn for each new desk", () => {
  const h = open({ runs: [] });
  reload(h, [asked("r1", "dinesh")], [frozenTask("t1", "gwart")]);
  assert.deepEqual(
    glowsOf(h.host).map((glow) => glow.getAttribute("data-state")).sort(),
    ["coned_off", "needs_you"],
  );
});

test("no desk glows without Motion: not under reduced motion, not with Motion off, not while the page is hidden, not on the List", () => {
  const reduced = open({ reduced: true });
  reload(reduced, [asked("r1", "dinesh")]);
  assert.equal(glowsOf(reduced.host).length, 0);
  const off = open({ choice: false });
  reload(off, [asked("r1", "dinesh")]);
  assert.equal(glowsOf(off.host).length, 0);
  const hidden = open({ visible: false });
  reload(hidden, [asked("r1", "dinesh")]);
  assert.equal(glowsOf(hidden.host).length, 0);
  const list = open({ mode: "list" });
  reload(list, [asked("r1", "dinesh")]);
  assert.equal(glowsOf(list.host).length, 0);
  showMap(list.host).fire("click");
  assert.equal(glowsOf(list.host).length, 0, "and none was kept to play when the Map comes back");
});

test("no more than eight desks glow at once", () => {
  const h = open({ runs: [] });
  const ids = roster.slice(0, 11).map((persona) => persona.id);
  reload(h, ids.map((id, i) => asked(`r${i}`, id)));
  assert.equal(MAX_GLOWS, 8);
  assert.equal(glowsOf(h.host).length, 8);
});

test("switching to the List clears the glows, so none is left to play when the Map comes back", () => {
  const h = open({ runs: [] });
  reload(h, [asked("r1", "dinesh")]);
  assert.equal(glowsOf(h.host).length, 1);
  showList(h.host).fire("click");
  assert.equal(glowsOf(h.host).length, 0);
  showMap(h.host).fire("click");
  assert.equal(glowsOf(h.host).length, 0);
});

test("a glow goes at once when its desk stops needing the person, and turning Motion off clears the glows", () => {
  const h = open({ runs: [] });
  reload(h, [asked("r1", "dinesh"), asked("r2", "carla")]);
  assert.equal(glowsOf(h.host).length, 2);
  reload(h, [asked("r2", "carla")]);
  assert.equal(glowsOf(h.host).length, 1);
  motionButton(h.host).fire("click");
  assert.equal(glowsOf(h.host).length, 0);
});

test("a glow follows its desk when the camera moves, through the CSSOM and with no style attribute", () => {
  const h = open({ runs: [] });
  reload(h, [asked("r1", "dinesh")]);
  const before = glowsOf(h.host)[0].style.transform;
  h.t.state.time = 0;
  zoomIn(h.host).fire("click");
  h.t.state.time = PAN_MS;
  h.t.flush();
  assert.notEqual(glowsOf(h.host)[0].style.transform, before);
  assert.equal(glowsOf(h.host)[0].getAttribute("style"), null);
});

function positions(h: Harness) {
  return Object.fromEntries(tags(h.host).map((node) => [node.id, { ...positionOf(node), off: node.getAttribute("data-off") }]));
}

test("zooming moves the camera over 240 ms and ends exactly where an instant jump ends, tags and all", () => {
  const instant = open({ reduced: true });
  zoomIn(instant.host).fire("click");
  const target = positions(instant);
  const h = open({ runs: [] });
  const start = positions(h);
  h.t.state.time = 1000;
  zoomIn(h.host).fire("click");
  h.t.flush();
  const first = positions(h);
  h.t.state.time = 1000 + PAN_MS / 2;
  h.t.flush();
  const middle = positions(h);
  const moved = Object.keys(target).filter((id) => target[id].off === "false" && start[id].off === "false" && Math.abs(target[id].x - start[id].x) > 20);
  assert.ok(moved.length >= 3, "several desks move across the stage");
  for (const id of moved) {
    const [a, b, c] = [first[id].x, middle[id].x, target[id].x];
    assert.ok(Math.abs(a - start[id].x) < 1, `${id} starts where it was`);
    assert.ok((b - a) * (c - b) > 0 && Math.abs(b - a) > 1 && Math.abs(c - b) > 1, `${id} is part of the way at 120 ms`);
  }
  h.t.state.time = 1000 + PAN_MS;
  h.t.flush();
  assert.deepEqual(positions(h), target);
  assert.equal(h.t.frames.length, 0, "the last frame schedules no more");
  assert.equal(h.t.timers.length, 0);
});

test("a tag that is on at the end of a move is on from its first frame, and one that is off at the end is off from it", () => {
  const instant = open({ reduced: true });
  zoomIn(instant.host).fire("click");
  zoomIn(instant.host).fire("click");
  const finish = positions(instant);
  const h = open({ runs: [] });
  h.t.state.time = 0;
  zoomIn(h.host).fire("click");
  zoomIn(h.host).fire("click");
  for (const time of [0, 60, 120, 180, 239]) {
    h.t.state.time = time;
    h.t.flush();
    for (const [id, now] of Object.entries(positions(h))) assert.equal(now.off, finish[id].off, `${id} at ${time} ms`);
  }
  assert.ok(Object.values(finish).some((tag) => tag.off === "true") && Object.values(finish).some((tag) => tag.off === "false"));
});

test("a second move in mid-flight sets off from where the camera is and lands where one jump of both would", () => {
  const instant = open({ reduced: true, height: 700 });
  zoomIn(instant.host).fire("click");
  zoomIn(instant.host).fire("click");
  const target = positions(instant);
  const h = open({ runs: [], height: 700 });
  h.t.state.time = 0;
  zoomIn(h.host).fire("click");
  h.t.flush();
  h.t.state.time = 100;
  h.t.flush();
  const mid = positions(h);
  zoomIn(h.host).fire("click");
  h.t.flush();
  const spot = (all: ReturnType<typeof positions>) => Object.fromEntries(Object.entries(all).map(([id, tag]) => [id, [tag.x, tag.y]]));
  assert.deepEqual(spot(positions(h)), spot(mid), "the second move begins from the camera as it is, with no jump");
  h.t.state.time = 100 + PAN_MS;
  h.t.flush();
  assert.deepEqual(positions(h), target);
});

test("the selected tag stays in the stage in every frame of a move, and the focus is never lost", () => {
  const h = open({ runs: [] });
  tagOf(h.host, "bighead").focus();
  tagOf(h.host, "bighead").fire("click");
  const heading = detailsHeading(h.host);
  assert.equal(fake.activeElement, heading);
  h.t.state.time = 0;
  zoomIn(h.host).fire("click");
  zoomIn(h.host).fire("click");
  for (let time = 0; time <= PAN_MS; time += 20) {
    h.t.state.time = time;
    h.t.flush();
    const at = positionOf(tagOf(h.host, "bighead"));
    assert.ok(at.x > 0 && at.x < h.t.state.width && at.y > 0 && at.y < h.t.state.height, `inside at ${time} ms: ${at.x},${at.y}`);
    assert.equal(tagOf(h.host, "bighead").getAttribute("data-off"), "false");
    assert.equal(fake.activeElement, heading, `focus at ${time} ms`);
  }
});

test("focusing a tag that is off centres the camera over 240 ms, with that tag on and holding the focus from the first frame", () => {
  const h = open({ runs: [] });
  h.t.state.time = 0;
  zoomInto(h);
  for (let time = 0; time <= PAN_MS; time += 40) {
    h.t.state.time = time;
    h.t.flush();
  }
  const far = Object.entries(positions(h)).find(([, tag]) => tag.off === "true")![0].replace("tag-", "");
  h.t.state.time = 1000;
  tagOf(h.host, far).focus();
  assert.equal(tagOf(h.host, far).getAttribute("data-off"), "false", "on from the first frame, though the camera has not moved yet");
  for (let time = 1000; time <= 1000 + PAN_MS; time += 40) {
    h.t.state.time = time;
    h.t.flush();
    assert.equal(fake.activeElement, tagOf(h.host, far), `focus at ${time - 1000} ms`);
  }
  const final = positionOf(tagOf(h.host, far));
  assert.ok(final.x > 0 && final.x < h.t.state.width && final.y > 0 && final.y < h.t.state.height);
});

test("no two visible tags sit on one spot in any frame of a move, so the pile of the first review cannot come back", () => {
  const h = open({ runs: [] });
  h.t.state.time = 0;
  zoomInto(h);
  for (let time = 0; time <= PAN_MS; time += 20) {
    h.t.state.time = time;
    h.t.flush();
    const visible = tags(h.host).filter((node) => node.getAttribute("data-off") === "false").map((node) => positionOf(node));
    for (const [i, a] of visible.entries()) for (const b of visible.slice(i + 1)) assert.ok(Math.abs(a.x - b.x) > 2 || Math.abs(a.y - b.y) > 2, `a pile at ${time} ms`);
  }
  h.t.state.time = 10_000;
  h.t.flush();
  h.t.state.time = 10_000;
  menuItem(h.host, "Reset the view").fire("click");
  for (let time = 10_000; time <= 10_000 + PAN_MS; time += 20) {
    h.t.state.time = time;
    h.t.flush();
    const visible = tags(h.host).filter((node) => node.getAttribute("data-off") === "false").map((node) => positionOf(node));
    for (const [i, a] of visible.entries()) for (const b of visible.slice(i + 1)) assert.ok(Math.abs(a.x - b.x) > 2 || Math.abs(a.y - b.y) > 2, `a pile at ${time - 10_000} ms while fitting`);
  }
});

test("a drag pans at once, with no easing, even with Motion on", () => {
  const h = open({ runs: [] });
  h.t.state.time = 0;
  zoomIn(h.host).fire("click");
  h.t.state.time = PAN_MS;
  h.t.flush();
  const before = positionOf(tagOf(h.host, "carla"));
  const stage = stageOf(h.host);
  stage.fire("pointerdown", { target: canvasOf(h.host), button: 0, clientX: 100, clientY: 100, pointerId: 1 });
  stage.fire("pointermove", { clientX: 60, clientY: 80 });
  const moved = positionOf(tagOf(h.host, "carla"));
  assert.notDeepEqual(moved, before, "it moved on the event, without waiting for a frame");
  h.t.flush();
  assert.deepEqual(positionOf(tagOf(h.host, "carla")), moved);
});

test("Reset the view and the zoom move over 240 ms too, and with Motion off they jump", () => {
  const h = open({ runs: [] });
  h.t.state.time = 0;
  const rest = positions(h);
  zoomIn(h.host).fire("click");
  h.t.flush();
  const first = positions(h);
  for (const [id, tag] of Object.entries(first)) {
    assert.equal(tag.x, rest[id].x, `${id} has not moved sideways at the first frame`);
    assert.ok(Math.abs(tag.y - rest[id].y) <= 12, `${id} moves only by its new size, not by the camera`);
  }
  h.t.state.time = PAN_MS;
  h.t.flush();
  const zoomed = positions(h);
  assert.notDeepEqual(zoomed, rest);
  h.t.state.time = 1000;
  menuItem(h.host, "Reset the view").fire("click");
  h.t.flush();
  const spot = (all: ReturnType<typeof positions>) => Object.fromEntries(Object.entries(all).map(([id, tag]) => [id, [tag.x, tag.y]]));
  assert.deepEqual(spot(positions(h)), spot(zoomed), "the first frame of the glide back has not moved");
  h.t.state.time = 1000 + PAN_MS;
  h.t.flush();
  assert.deepEqual(positions(h), rest);
  const off = open({ runs: [], choice: false });
  const offRest = positions(off);
  zoomIn(off.host).fire("click");
  assert.notDeepEqual(positions(off), offRest, "it jumped on the click");
  assert.equal(off.t.frames.length <= 1, true, "only the redraw is waiting, no steps");
});

test("a drag begun in the middle of a move pans from where the camera is, and ends the move", () => {
  const h = open({ runs: [] });
  h.t.state.time = 0;
  zoomIn(h.host).fire("click");
  h.t.state.time = PAN_MS;
  h.t.flush();
  zoomIn(h.host).fire("click");
  h.t.state.time = PAN_MS + 100;
  h.t.flush();
  const mid = positionOf(tagOf(h.host, "carla"));
  const stage = stageOf(h.host);
  stage.fire("pointerdown", { target: canvasOf(h.host), button: 0, clientX: 100, clientY: 100, pointerId: 1 });
  stage.fire("pointermove", { clientX: 60, clientY: 100 });
  assert.ok(Math.abs(positionOf(tagOf(h.host, "carla")).x - (mid.x - 40)) < 0.2, "the floor follows the pointer from where it was");
  const dragged = positionOf(tagOf(h.host, "carla"));
  h.t.state.time = PAN_MS + 400;
  h.t.flush();
  assert.deepEqual(positionOf(tagOf(h.host, "carla")), dragged, "the move that was running does not carry on");
});

test("turning Motion off in the middle of a move finishes it at once and nothing carries on", () => {
  const instant = open({ reduced: true });
  zoomIn(instant.host).fire("click");
  const target = positions(instant);
  const h = open({ runs: [] });
  h.t.state.time = 0;
  zoomIn(h.host).fire("click");
  h.t.state.time = 100;
  h.t.flush();
  motionButton(h.host).fire("click");
  assert.deepEqual(positions(h), target);
  h.t.state.time = 150;
  h.t.flush();
  assert.deepEqual(positions(h), target, "a step that was already waiting does not pull the camera back");
  h.t.state.time = 400;
  h.t.flush();
  assert.deepEqual(positions(h), target);
  assert.equal(h.t.frames.length, 0);
});

test("each step of a move is drawn in its own frame, not the next", () => {
  const h = open({ runs: [] });
  h.t.state.time = 0;
  zoomIn(h.host).fire("click");
  h.t.flush();
  for (const time of [40, 80, 120]) {
    const before = h.t.draws.length;
    h.t.state.time = time;
    h.t.flush();
    assert.equal(h.t.draws.length - before, 1, `a draw at ${time} ms`);
  }
});

test("while the camera glides back to Fit no tag is off", () => {
  const h = open({ runs: [] });
  h.t.state.time = 0;
  zoomInto(h);
  h.t.state.time = PAN_MS;
  h.t.flush();
  h.t.state.time = 1000;
  menuItem(h.host, "Reset the view").fire("click");
  h.t.flush();
  for (let time = 1000; time <= 1000 + PAN_MS; time += 20) {
    h.t.state.time = time;
    h.t.flush();
    assert.deepEqual(Object.values(positions(h)).map((tag) => tag.off), Array(15).fill("false"), `no tag is off at ${time - 1000} ms`);
  }
});

test("on a narrow stage the pill of a desk that needs the person is never off while the camera glides back to Fit, where it is clamped into view", () => {
  const h = open({ width: 375, height: 337, runs: [asked("r1", "erlich")] });
  h.t.state.time = 0;
  zoomInto(h);
  h.t.state.time = PAN_MS;
  h.t.flush();
  h.t.state.time = 1000;
  menuItem(h.host, "Reset the view").fire("click");
  for (let time = 1000; time <= 1000 + PAN_MS; time += 20) {
    h.t.state.time = time;
    h.t.flush();
    assert.equal(tagOf(h.host, "erlich").getAttribute("data-off"), "false", `at ${time - 1000} ms`);
  }
  const at = positionOf(tagOf(h.host, "erlich"));
  assert.ok(at.x - 143 / 2 >= 3 && at.x + 143 / 2 <= 375 - 3, "and it ends clamped inside the stage");
});

test("a press on the empty floor in the middle of a glide ends it where the camera is: the off flags and the camera agree, and nothing carries on", () => {
  const plan = planOf(showPack);
  const to = zoomCamera(plan, zoomCamera(plan, fitCamera(plan), ZOOM_STEP), ZOOM_STEP);
  const h = open({ runs: [] });
  h.t.state.time = 0;
  zoomIn(h.host).fire("click");
  zoomIn(h.host).fire("click");
  h.t.state.time = 15;
  h.t.flush();
  const stage = stageOf(h.host);
  stage.fire("pointerdown", { target: canvasOf(h.host), button: 0, clientX: 500, clientY: 350, pointerId: 1 });
  const camera = cameraAt(fitCamera(plan), to, 15);
  const layout = layoutOf(plan, 1000, 760, camera);
  const expected = Object.fromEntries(tagsOf(showPack, floorOf(inputOf({ roster, now: 1 })), layout).map((tag) => [`tag-${tag.personaId}`, tag.off]));
  for (const [id, off] of Object.entries(expected)) assert.equal(tagOf(h.host, id.slice(4)).getAttribute("data-off"), String(off), `${id} off flag`);
  const frozen = positions(h);
  h.t.state.time = 400;
  h.t.flush();
  assert.deepEqual(positions(h), frozen, "the glide that was running does not carry on");
  stage.fire("pointermove", { clientX: 470, clientY: 350 });
  assert.notDeepEqual(positions(h), frozen, "the press began a drag, since the camera is zoomed in");
});

test("a press early in a zoom from Fit, while the camera is still at Fit, ends the glide and starts no drag", () => {
  const h = open({ runs: [] });
  h.t.state.time = 0;
  zoomIn(h.host).fire("click");
  h.t.state.time = 5;
  h.t.flush();
  const stage = stageOf(h.host);
  stage.fire("pointerdown", { target: canvasOf(h.host), button: 0, clientX: 100, clientY: 100, pointerId: 1 });
  const stopped = positions(h);
  assert.equal(stageOf(h.host).dataset.zoomed, "false");
  stage.fire("pointermove", { clientX: 40, clientY: 60 });
  assert.deepEqual(positions(h), stopped, "no drag began");
  assert.deepEqual(Object.values(stopped).map((tag) => tag.off), Array(15).fill("false"), "no tag is off and none is piled at an edge");
  const spots = Object.values(stopped).map(({ x, y }) => `${Math.round(x)},${Math.round(y)}`);
  assert.equal(new Set(spots).size, spots.length, "no two tags share a spot");
  h.t.state.time = 600;
  h.t.flush();
  assert.deepEqual(positions(h), stopped);
});

test("decisions made in the middle of a glide use the camera it is going to: arrow keys, a focus that reveals a desk and a keyboard zoom land as one jump would", () => {
  const sequence = (h: Harness, between: () => void) => {
    zoomIn(h.host).fire("click");
    between();
    const region = byClass(h.host, "section", "floor-region")[0];
    tagOf(h.host, "dinesh").focus();
    region.fire("keydown", { key: "ArrowRight", ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
    const afterArrow = fake.activeElement?.id;
    tagOf(h.host, "laflamme").focus();
    region.fire("keydown", { key: "+", ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
    return afterArrow;
  };
  const instant = open({ reduced: true });
  const wanted = sequence(instant, () => undefined);
  const glide = open({ runs: [] });
  glide.t.state.time = 0;
  const arrow = sequence(glide, () => {
    glide.t.state.time = 60;
    glide.t.flush();
  });
  assert.equal(arrow, wanted, "the arrow key chose the desk the final camera shows");
  glide.t.state.time = 60 + PAN_MS * 2;
  glide.t.flush();
  glide.t.state.time = 60 + PAN_MS * 4;
  glide.t.flush();
  assert.deepEqual(positions(glide), positions(instant));
  assert.equal(fake.activeElement?.id, "tag-laflamme");
});

test("sixty milliseconds into a glide the glow and the tags are all placed for the camera as it is then", () => {
  const plan = planOf(showPack);
  const to = zoomCamera(plan, fitCamera(plan), ZOOM_STEP);
  const h = open({ runs: [] });
  reload(h, [asked("r1", "erlich")]);
  h.t.state.time = 0;
  zoomIn(h.host).fire("click");
  h.t.state.time = 60;
  h.t.flush();
  const layout = layoutOf(plan, 1000, 760, cameraAt(fitCamera(plan), to, 60));
  const near = (a: number, b: number, what: string) => assert.ok(Math.abs(a - b) < 0.11, `${what}: ${a} vs ${b}`);
  const glow = glowsOf(h.host)[0];
  const [, gx, gy, sx, sy] = glow.style.transform.match(/translate\((-?[\d.]+)px, (-?[\d.]+)px\) scale\(([\d.]+), ([\d.]+)\)/)!.map(Number);
  const wantedGlow = glowAt(layout, everySeat.erlich.at);
  near(gx, wantedGlow.x, "glow x");
  near(gy, wantedGlow.y, "glow y");
  near(sx, wantedGlow.sx, "glow width");
  near(sy, wantedGlow.sy, "glow height");
  const view = floorOf(inputOf({ roster, runs: [asked("r1", "erlich")], now: 1 }));
  const wide = tagsOf(showPack, view, layoutOf(plan, 1000, 760, to), null, layout);
  assert.ok(wide.filter((tag) => !tag.off).length >= 5);
  for (const tag of wide.filter((candidate) => !candidate.off)) {
    const at = positionOf(tagOf(h.host, tag.personaId));
    near(at.x, tag.x, `${tag.personaId} tag x`);
    near(at.y, tag.y, `${tag.personaId} tag y`);
  }
});

test("reduced motion keeps its reason in the office menu, and a Motion button that has the focus when it is disabled hands the focus to the menu's heading", () => {
  const h = open({ runs: [working("r1", "dinesh")] });
  const region = byClass(h.host, "section", "floor-region")[0];
  const note = h.host.find("p").find((node) => node.id === "floor-motion-note")!;
  assert.equal(region.getAttribute("aria-describedby"), "floor-help");
  assert.equal(note.hidden, true);
  assert.equal(motionButton(h.host).getAttribute("aria-describedby"), null, "no description points at a hidden reason");
  motionButton(h.host).focus();
  assert.equal(fake.activeElement, motionButton(h.host));
  h.t.state.reduced = true;
  h.t.changed();
  assert.equal(region.getAttribute("aria-describedby"), "floor-help");
  assert.equal(note.hidden, false, "the reason is in the menu beside the button");
  assert.equal(motionButton(h.host).getAttribute("aria-describedby"), "floor-motion-note", "the disabled button is described by its reason");
  assert.equal(note.textContent, "Motion is off because your system asks for reduced motion. Change motion in Settings");
  assert.equal(note.find("a")[0].getAttribute("href"), "#/settings");
  assert.doesNotMatch(note.className, /visually-hidden/);
  const menu = h.host.find("nav").find((node) => node.getAttribute("aria-label") === "Office menu")!;
  assert.equal(fake.activeElement, menu.find("h2")[0], "the focus is on the menu's heading and not on the page");
  h.t.state.reduced = false;
  h.t.changed();
  assert.equal(region.getAttribute("aria-describedby"), "floor-help");
  assert.equal(note.hidden, true);
  assert.equal(motionButton(h.host).getAttribute("aria-describedby"), null);
  const born = open({ reduced: true });
  assert.equal(motionButton(born.host).getAttribute("aria-pressed"), "false");
  assert.equal(born.host.find("p").find((node) => node.id === "floor-motion-note")!.hidden, false);
});

test("the focus stays where it is when reduced motion turns on and the Motion button does not have it", () => {
  const h = open({ runs: [] });
  tagOf(h.host, "dinesh").focus();
  h.t.state.reduced = true;
  h.t.changed();
  assert.equal(fake.activeElement?.id, "tag-dinesh");
});

test("the keyboard path is the same with Motion on: arrows, Page keys, selection and Escape, with the focus on a tag throughout", () => {
  const h = open({ runs: [working("r1", "dinesh")] });
  const region = byClass(h.host, "section", "floor-region")[0];
  const press = (key: string) => region.fire("keydown", { key, ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
  tagOf(h.host, "dinesh").focus();
  press("ArrowRight");
  assert.equal(fake.activeElement?.id, "tag-jared");
  press("PageDown");
  assert.ok(fake.activeElement?.id.startsWith("tag-"));
  press("+");
  for (let time = 0; time <= PAN_MS; time += 40) {
    h.t.state.time = time;
    h.t.advance(40);
    h.t.flush();
    assert.ok(fake.activeElement?.id.startsWith("tag-"), `focus on a desk at ${time} ms`);
  }
  press("Home");
  assert.equal(fake.activeElement?.id, "tag-erlich");
  press(" ");
  tagOf(h.host, "erlich").fire("click");
  press("Escape");
  assert.ok(fake.activeElement?.id.startsWith("tag-"));
});

test("a verified task puts the desk of its owner at Done on both views, with the task as its line", () => {
  const t0 = Date.parse("2026-11-28T12:00:00Z");
  const h = open({ runs: [], tasks: [task("t1", { persona_id: "dinesh", title: "Alpha", state: "verifying" })], seq: 1 });
  h.t.state.wall = t0;
  h.store.ingest(verified("t1", t0, 5));
  h.t.flush();
  assert.equal(stateOfTag(h.host, "dinesh"), "in_review", "a task still being reviewed keeps its desk In review");
  reload(h, [], [task("t1", { persona_id: "dinesh", title: "Alpha", state: "verified", goal_id: "g1" })], 6);
  assert.equal(stateOfTag(h.host, "dinesh"), "done");
  assert.equal(stateOfRow(h.host, "Dinesh"), "done");
  assert.match(tagOf(h.host, "dinesh").getAttribute("aria-label")!, /^⁨Dinesh⁩, done, ⁨Alpha⁩, all checks passed\. /);
  assert.ok(groupsOf(h.host).includes("done"));
});

test("Done sits between Working and In review in the List, and the summary counts it", () => {
  const t0 = Date.parse("2026-11-28T12:00:00Z");
  const tasks = [task("t1", { persona_id: "dinesh", title: "Alpha" }), task("t2", { persona_id: "jared", state: "verifying", title: "Beta" }), task("t3", { persona_id: "carla", state: "active", run_id: "r1", title: "Gamma" })];
  const h = open({ runs: [working("r1", "carla")], tasks });
  h.t.state.wall = t0;
  h.store.ingest(landed("t1", t0, 7));
  h.t.flush();
  assert.deepEqual(groupsOf(h.host).filter((state) => ["working", "done", "in_review"].includes(state ?? "")), ["working", "done", "in_review"]);
  assert.match(h.host.find("p").find((node) => node.className === "floor-summary")!.textContent, /1 working, 1 done, 1 in review/);
});

test("a task landing marks the desk done, and the mark ends 60 seconds after the event's time, by a timer set for that moment", () => {
  const t0 = Date.parse("2026-11-28T12:00:00Z");
  const h = open({ runs: [], tasks: [task("t1", { persona_id: "dinesh", title: "Alpha" })] });
  h.t.state.wall = t0 + 10_000;
  h.store.ingest(landed("t1", t0, 5));
  h.t.flush();
  assert.equal(stateOfTag(h.host, "dinesh"), "done");
  assert.equal(h.t.timers.length > 0, true, "an expiry timer is waiting");
  h.t.advance(DONE_MS - 10_000 - 1);
  h.t.flush();
  assert.equal(stateOfTag(h.host, "dinesh"), "done", "still done at 59.999 seconds");
  h.t.advance(1);
  h.t.flush();
  assert.equal(stateOfTag(h.host, "dinesh"), "idle", "and idle at 60");
  assert.equal(stateOfRow(h.host, "Dinesh"), "idle");
  assert.equal(h.t.timers.length, 0, "with nothing left to wait for");
});

test("one timer waits for the soonest mark: a second mark adds none, and a mark that ends sooner moves it", () => {
  const t0 = Date.parse("2026-11-28T12:00:00Z");
  const h = open({ runs: [], choice: false, tasks: [task("t1", { persona_id: "dinesh" }), task("t2", { persona_id: "jared" })] });
  h.t.state.wall = t0 + 30_000;
  h.store.ingest(landed("t1", t0 + 30_000, 5));
  h.store.ingest(landed("t1", t0 + 30_000, 5));
  assert.deepEqual(h.t.timers.map((timer) => timer.at), [60_000], "one timer for the one mark, however many times the page looks");
  h.t.advance(1000);
  h.store.ingest(landed("t2", t0 + 31_000, 6));
  assert.deepEqual(h.t.timers.map((timer) => timer.at), [60_000], "a later mark ends later, so the timer stays");
  h.store.ingest(verified("t2", t0 + 10_000, 7));
  assert.deepEqual(h.t.timers.map((timer) => timer.at), [40_000], "a mark that ends sooner moves the one timer earlier");
  h.t.advance(39_000);
  h.t.flush();
  assert.equal(stateOfTag(h.host, "jared"), "idle");
  assert.equal(stateOfTag(h.host, "dinesh"), "done");
  assert.equal(h.t.timers.length, 1, "and it looks again for the next one");
  h.t.advance(60_000);
  h.t.flush();
  assert.equal(stateOfTag(h.host, "dinesh"), "idle");
  assert.equal(h.t.timers.length, 0);
});

test("leaving the floor cancels the expiry timer", () => {
  const t0 = Date.parse("2026-11-28T12:00:00Z");
  const h = open({ runs: [], tasks: [task("t1", { persona_id: "dinesh" })] });
  h.t.state.wall = t0;
  h.store.ingest(landed("t1", t0, 5));
  assert.equal(h.t.timers.length > 0, true);
  h.stop();
  assert.equal(h.t.timers.length, 0);
});

test("nothing is done after a reload: events at or before what the snapshots hold are not marks, and later ones are", () => {
  const t0 = Date.parse("2026-11-28T12:00:00Z");
  const h = open({ runs: [], tasks: [task("t1", { persona_id: "dinesh" })], seq: 50 });
  h.t.state.wall = t0;
  h.store.ingest(landed("t1", t0, 50));
  h.store.ingest(verified("t1", t0, 12));
  h.t.flush();
  assert.equal(stateOfTag(h.host, "dinesh"), "idle", "replayed events are history");
  assert.deepEqual(h.store.doneMarks, []);
  h.store.ingest(landed("t1", t0, 51));
  h.t.flush();
  assert.equal(stateOfTag(h.host, "dinesh"), "done", "the first live event is a mark");
});

test("a fresh store knows no done desks, even for a task that landed a second ago", () => {
  const t0 = Date.parse("2026-11-28T12:00:00Z");
  const first = open({ runs: [], tasks: [task("t1", { persona_id: "dinesh" })], seq: 1 });
  first.t.state.wall = t0;
  first.store.ingest(landed("t1", t0, 5));
  assert.equal(first.store.doneMarks.length, 1);
  first.stop();
  const reloaded = open({ runs: [], tasks: [task("t1", { persona_id: "dinesh", state: "merged" })], seq: 5 });
  reloaded.t.state.wall = t0 + 1000;
  assert.deepEqual(reloaded.store.doneMarks, []);
  assert.equal(stateOfTag(reloaded.host, "dinesh"), "idle");
});

test("marks survive a snapshot reload within one page, since they came live", () => {
  const t0 = Date.parse("2026-11-28T12:00:00Z");
  const h = open({ runs: [], tasks: [task("t1", { persona_id: "dinesh" })], seq: 1 });
  h.t.state.wall = t0;
  h.store.ingest(landed("t1", t0, 5));
  reload(h, [], [task("t1", { persona_id: "dinesh" })], 6);
  assert.equal(stateOfTag(h.host, "dinesh"), "done");
});

test("a passing receipt and a merge mark nothing, and Done never changes what waits for the person", () => {
  const t0 = Date.parse("2026-11-28T12:00:00Z");
  const h = open({ runs: [asked("r1", "carla")], tasks: [task("t1", { persona_id: "dinesh" })], seq: 1 });
  h.t.state.wall = t0;
  h.store.ingest(receipt("t1", "pass", t0, 5));
  h.store.ingest(merged("t1", t0, 6));
  assert.equal(stateOfTag(h.host, "dinesh"), "idle");
  const waitingBefore = h.store.waitingCount;
  h.store.ingest(landed("t1", t0, 7));
  assert.equal(stateOfTag(h.host, "dinesh"), "done");
  assert.equal(h.store.waitingCount, waitingBefore);
  assert.equal(stateOfTag(h.host, "carla"), "needs_you");
  const cone = h.host.find("button").find((node) => node.id === "tag-cone")!;
  assert.equal(cone.getAttribute("aria-label"), "Needs you: 1 waiting");
});

test("a mark needs a live event beyond every snapshot the store loaded, not only the desk's", () => {
  const store = new Store();
  store.setPersonas(roster);
  const t0 = Date.parse("2026-11-28T12:00:00Z");
  const load = (desk: number, board: number, goals: number) => {
    store.doneMarks = [];
    store.load({ ...deskOf([]), as_of_seq: desk }, null, { board: { ...boardOf([]), as_of_seq: board }, usage: {} as never, goals: [], goalsAsOf: goals });
  };
  load(10, 50, 20);
  store.ingest(landed("t1", t0, 50));
  assert.deepEqual(store.doneMarks, [], "the board holds it");
  store.ingest(landed("t1", t0, 51));
  assert.equal(store.doneMarks.length, 1);
  load(10, 20, 60);
  store.ingest(landed("t1", t0, 60));
  assert.deepEqual(store.doneMarks, [], "the goals hold it");
  store.ingest(landed("t1", t0, 61));
  assert.equal(store.doneMarks.length, 1);
  load(70, 20, 20);
  store.ingest(landed("t1", t0, 70));
  assert.deepEqual(store.doneMarks, [], "the desk holds it");
  store.ingest(landed("t1", t0, 71));
  assert.equal(store.doneMarks.length, 1);
});

test("the Done chip, the tag and the bust ring carry the success tone, and the glyph is the floor study's check", () => {
  const t0 = Date.parse("2026-11-28T12:00:00Z");
  const h = open({ runs: [], tasks: [task("t1", { persona_id: "dinesh" })] });
  h.t.state.wall = t0;
  h.store.ingest(landed("t1", t0, 5));
  const row = rowsOf(h.host).find((candidate) => candidate.getAttribute("data-state") === "done")!;
  const chip = row.find("span").find((node) => node.className === "chip")!;
  assert.equal(chip.getAttribute("data-tone"), "ok");
  assert.match(chip.textContent, /Done/);
  assert.equal(row.find("span").find((node) => node.className.startsWith("bust"))!.getAttribute("data-state"), "done");
  assert.equal(showPack.glyphs.done, "M3.4 8.6l3 3 6.2-6.6");
});
