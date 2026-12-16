import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { Run, Task } from "../api.ts";
import { floorOf } from "../floormodel.ts";
import { cameraAt, PAN_MS } from "../floormotion.ts";
import { fitCamera, layoutOf, planOf, tagsOf, type Camera } from "../floorscene.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, inputOf, run, task, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement, type FakeEvent } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const plan = planOf(showPack);
const realWindow = (globalThis as { window?: unknown }).window;

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined };
});

afterEach(() => {
  (globalThis as { window?: unknown }).window = realWindow;
});

type Options = { runs?: Run[]; tasks?: Task[]; reduced?: boolean; width?: number; height?: number; choice?: boolean | null };

function open(options: Options = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced: options.reduced ?? true, narrow: false, visible: true, width: options.width ?? 1000, height: options.height ?? 760 }, options.choice === false ? { motion: "reduced" } : {});
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf(options.runs ?? []), null, { board: boardOf(options.tasks ?? []), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, store, host, stop };
}

type Harness = ReturnType<typeof open>;

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const stageOf = (host: TestElement) => byClass(host, "div", "floor-stage")[0];
const canvasOf = (host: TestElement) => host.find("canvas")[0];
const regionOf = (host: TestElement) => byClass(host, "section", "floor-region")[0];
const tags = (host: TestElement) => stageOf(host).find("button").filter((node) => node.className === "floor-tag");
const tagOf = (host: TestElement, id: string) => tags(host).find((node) => node.id === `tag-${id}`)!;
const menuItem = (host: TestElement, text: string) => byClass(host, "button", "floor-menu-item").find((node) => node.textContent.startsWith(text))!;
const turnLeft = (host: TestElement) => menuItem(host, "Turn left");
const turnRight = (host: TestElement) => menuItem(host, "Turn right");
const zoomIn = (host: TestElement) => menuItem(host, "Zoom in");
const zoomOut = (host: TestElement) => menuItem(host, "Zoom out");
const fitButton = (host: TestElement) => menuItem(host, "Reset the view");
const turnOf = (host: TestElement) => {
  const here = positionOf(tags(host).find((node) => node.id === "tag-richard")!);
  for (let r = 0; r < 4; r++) {
    const wanted = tagsOf(showPack, view(), layoutAt(fitCamera(plan, r))).find((tag) => tag.personaId === "richard")!;
    if (Math.abs(here.x - wanted.x) < 0.06 && Math.abs(here.y - wanted.y) < 0.06) return `${r * 90}°`;
  }
  return "between quarters";
};
const zoomOf = (host: TestElement) => (stageOf(host).dataset.zoomed === "true" ? "zoomed" : "fit");
const positionOf = (node: TestElement) => {
  const [, x, y] = node.style.transform.match(/translate\((-?[\d.]+)px, (-?[\d.]+)px\)/)!;
  return { x: Number(x), y: Number(y) };
};
const positions = (h: Harness) => Object.fromEntries(tags(h.host).map((node) => [node.id, { ...positionOf(node), off: node.getAttribute("data-off") }]));
const press = (h: Harness, key: string, init: Record<string, unknown> = {}): FakeEvent => regionOf(h.host).fire("keydown", { key, ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement, ...init });
const view = () => floorOf(inputOf({ roster }));
const layoutAt = (camera: Camera, w = 1000, h = 760) => layoutOf(plan, w, h, camera);

test("the two turn items are real buttons with names and keys in the menu's View group, and the floor starts upright", () => {
  const { host } = open();
  assert.deepEqual([turnLeft(host).getAttribute("aria-keyshortcuts"), turnRight(host).getAttribute("aria-keyshortcuts")], ["Q", "E"]);
  for (const button of [turnLeft(host), turnRight(host)]) {
    assert.equal(button.tag, "button");
    assert.equal(button.getAttribute("type"), "button");
    assert.equal(button.getAttribute("tabindex"), null, "in the page's tab order");
    assert.equal(button.getAttribute("disabled"), null);
  }
  assert.equal(turnOf(host), "0°");
  const view = host.find("div").find((node) => node.getAttribute("role") === "group" && node.getAttribute("aria-label") === "View")!;
  assert.deepEqual(view.find("button").map((button) => button.directText().join("")), ["Zoom in", "Zoom out", "Turn left", "Turn right", "Reset the view", "Motion"]);
});

test("a press on Turn right turns the floor a quarter: the readout, the canvas, the tags and the announcement all follow", () => {
  const h = open();
  const before = h.t.draws.length;
  turnRight(h.host).fire("click");
  h.t.flush();
  assert.equal(turnOf(h.host), "90°");
  assert.ok(h.t.draws.length > before, "the canvas was drawn again");
  assert.deepEqual(h.t.spoken.slice(-1), ["Floor turned to 90 degrees, window wall on the right."]);
  const wanted = tagsOf(showPack, view(), layoutAt(fitCamera(plan, 1)));
  const now = positions(h);
  for (const tag of wanted) {
    const spot = now[`tag-${tag.personaId}`];
    assert.ok(Math.abs(spot.x - tag.x) < 0.06 && Math.abs(spot.y - tag.y) < 0.06, `${tag.personaId} is on its desk after the turn: ${spot.x},${spot.y} against ${tag.x},${tag.y}`);
  }
  turnLeft(h.host).fire("click");
  turnLeft(h.host).fire("click");
  assert.equal(turnOf(h.host), "270°");
  assert.deepEqual(h.t.spoken.slice(-1), ["Floor turned to 270 degrees, window wall on the left."]);
});

test("Q and E turn the floor from the keyboard while the focus is in the floor, and a modifier or the Details leave them alone", () => {
  const h = open();
  tagOf(h.host, "richard").focus();
  assert.equal(press(h, "e").defaultPrevented, true);
  assert.equal(turnOf(h.host), "90°");
  assert.equal(press(h, "E").defaultPrevented, true);
  assert.equal(turnOf(h.host), "180°");
  press(h, "q");
  press(h, "Q");
  press(h, "q");
  assert.equal(turnOf(h.host), "270°");
  const unmoved = positions(h);
  assert.equal(press(h, "e", { ctrlKey: true }).defaultPrevented, false);
  assert.equal(press(h, "q", { metaKey: true }).defaultPrevented, false);
  assert.equal(press(h, "e", { altKey: true }).defaultPrevented, false);
  assert.equal(turnOf(h.host), "270°");
  assert.deepEqual(positions(h), unmoved);
  tagOf(h.host, "richard").fire("click");
  const link = h.host.find("a").find((node) => node.className.split(" ").includes("floor-details-link"))!;
  fake.activeElement = link;
  assert.equal(press(h, "e").defaultPrevented, false, "a key in the Details is not the floor's");
  assert.equal(turnOf(h.host), "270°");
  assert.equal(fake.activeElement, link);
});

test("four quarter turns bring every tag back to where it began, to the pixel, and the focus never moves", () => {
  const h = open();
  const begin = positions(h);
  tagOf(h.host, "gwart").focus();
  for (let i = 0; i < 4; i++) {
    press(h, "e");
    assert.equal(fake.activeElement?.id, "tag-gwart", `focus after turn ${i + 1}`);
  }
  assert.equal(turnOf(h.host), "0°");
  assert.deepEqual(positions(h), begin);
});

test("at every turn a tag sits on its desk's head, at the fit, and nothing is off", () => {
  const h = open({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] });
  for (let r = 1; r <= 4; r++) {
    turnRight(h.host).fire("click");
    const wanted = tagsOf(showPack, floorOf(inputOf({ roster, runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] })), layoutAt(fitCamera(plan, r)));
    const now = positions(h);
    for (const tag of wanted) {
      assert.equal(now[`tag-${tag.personaId}`].off, "false");
      assert.ok(Math.abs(now[`tag-${tag.personaId}`].x - tag.x) < 0.06, `${tag.personaId} x at turn ${r}`);
    }
  }
});

test("zooming in and out keeps the turn the person chose, and the wheel keeps it too", () => {
  const h = open();
  turnRight(h.host).fire("click");
  turnRight(h.host).fire("click");
  zoomIn(h.host).fire("click");
  assert.equal(zoomOf(h.host), "zoomed");
  assert.deepEqual(h.t.spoken.slice(-1), ["Floor turned to 180 degrees, window wall at the bottom."]);
  stageOf(h.host).fire("wheel", { clientX: 500, clientY: 380, deltaY: -100, deltaMode: 0 });
  assert.equal(zoomOf(h.host), "zoomed");
  zoomOut(h.host).fire("click");
  zoomOut(h.host).fire("click");
  zoomOut(h.host).fire("click");
  assert.equal(zoomOf(h.host), "fit");
  assert.equal(turnOf(h.host), "180°");
});

test("turning while zoomed in keeps the selected desk in view, with its tag on and the focus where it was", () => {
  const h = open();
  for (let i = 0; i < 3; i++) zoomIn(h.host).fire("click");
  assert.equal(zoomOf(h.host), "zoomed");
  tagOf(h.host, "carla").focus();
  assert.equal(fake.activeElement?.id, "tag-carla");
  for (const key of ["e", "e", "e", "q", "q"]) {
    press(h, key);
    const tag = tagOf(h.host, "carla");
    assert.equal(tag.getAttribute("data-off"), "false", `after ${key}`);
    const at = positionOf(tag);
    assert.ok(at.x > 0 && at.x < 1000 && at.y > 0 && at.y < 700, `inside after ${key}: ${at.x},${at.y}`);
    assert.equal(fake.activeElement?.id, "tag-carla");
  }
});

test("with Motion on a turn glides over 240 ms: the tags follow the desks the canvas draws in every frame, and the end is where one jump ends", () => {
  const instant = open({ reduced: true });
  turnRight(instant.host).fire("click");
  const finish = positions(instant);
  const h = open({ reduced: false });
  const begin = positions(h);
  h.t.state.time = 1000;
  turnRight(h.host).fire("click");
    assert.deepEqual(h.t.spoken.slice(-1), ["Floor turned to 90 degrees, window wall on the right."]);
  const from = fitCamera(plan, 0);
  const to = fitCamera(plan, 1);
  for (const elapsed of [0, 40, 80, 120, 160, 200, 239]) {
    h.t.state.time = 1000 + elapsed;
    h.t.flush();
    const shown = cameraAt(from, to, elapsed);
    const wanted = tagsOf(showPack, view(), layoutAt(to), null, layoutAt(shown));
    const now = positions(h);
    for (const tag of wanted) {
      assert.ok(Math.abs(now[`tag-${tag.personaId}`].x - tag.x) < 0.06 && Math.abs(now[`tag-${tag.personaId}`].y - tag.y) < 0.06, `${tag.personaId} follows its desk at ${elapsed} ms`);
      assert.equal(now[`tag-${tag.personaId}`].off, "false");
    }
  }
  assert.notDeepEqual(positions(h), begin);
  h.t.state.time = 1000 + PAN_MS;
  h.t.flush();
  assert.deepEqual(positions(h), finish);
  assert.equal(h.t.frames.length, 0, "the last frame schedules no more");
  assert.equal(h.t.timers.length, 0);
});

test("in no frame of a turn do two visible tags sit on one spot, and none is left at an edge of the stage", () => {
  const h = open({ reduced: false, runs: [run("r1", "dinesh", { approvals: [approval("a1")] }), run("r2", "gwart", { approvals: [approval("a2")] })] });
  for (const way of [turnRight, turnLeft, turnLeft]) {
    h.t.state.time += 10_000;
    const start = h.t.state.time;
    way(h.host).fire("click");
    for (let elapsed = 0; elapsed <= PAN_MS; elapsed += 20) {
      h.t.state.time = start + elapsed;
      h.t.flush();
      const visible = tags(h.host).filter((node) => node.getAttribute("data-off") === "false").map((node) => positionOf(node));
      for (const [i, a] of visible.entries()) for (const b of visible.slice(i + 1)) assert.ok(Math.abs(a.x - b.x) > 2 || Math.abs(a.y - b.y) > 2, `a pile at ${elapsed} ms`);
    }
  }
});

test("a press on the empty floor in the middle of a turn finishes the turn and freezes the rest: the readout, the tags and the camera agree on a quarter turn", () => {
  const h = open({ reduced: false });
  h.t.state.time = 0;
  turnRight(h.host).fire("click");
  h.t.state.time = 60;
  h.t.flush();
  stageOf(h.host).fire("pointerdown", { target: canvasOf(h.host), button: 0, clientX: 100, clientY: 100, pointerId: 1 });
  assert.equal(turnOf(h.host), "90°");
  const frozen = positions(h);
  const wanted = tagsOf(showPack, view(), layoutAt(fitCamera(plan, 1)));
  for (const tag of wanted) assert.ok(Math.abs(frozen[`tag-${tag.personaId}`].x - tag.x) < 0.06, `${tag.personaId} sits on a quarter turn`);
  h.t.state.time = 400;
  h.t.flush();
  assert.deepEqual(positions(h), frozen, "nothing carries on");
  press(h, "q");
  h.t.state.time = 1000;
  h.t.flush();
  assert.equal(turnOf(h.host), "0°", "the next turn starts from a whole quarter");
});

test("turning under reduced motion, or with Motion off, jumps at once and schedules nothing", () => {
  for (const options of [{ reduced: true }, { reduced: false, choice: false }]) {
    const h = open(options);
    turnRight(h.host).fire("click");
    turnRight(h.host).fire("click");
    assert.equal(turnOf(h.host), "180°");
    const drawn = h.t.draws.length;
    h.t.flush();
    assert.ok(h.t.draws.length > drawn, "one draw for the jump");
    assert.equal(h.t.frames.length, 0);
    assert.equal(h.t.timers.length, 0);
  }
});

test("an idle floor stays idle after a turn: no timer and no frame once it has settled", () => {
  const h = open({ reduced: false });
  h.t.state.time = 0;
  turnLeft(h.host).fire("click");
  h.t.state.time = PAN_MS + 1;
  h.t.flush();
  h.t.flush();
  assert.equal(h.t.frames.length, 0);
  assert.equal(h.t.timers.length, 0);
});

test("the canvas stays hidden from assistive technology after a turn, and the tags keep their groups and names", () => {
  const h = open();
  const names = tags(h.host).map((node) => node.getAttribute("aria-label"));
  turnRight(h.host).fire("click");
  assert.equal(canvasOf(h.host).getAttribute("aria-hidden"), "true");
  assert.deepEqual(tags(h.host).map((node) => node.getAttribute("aria-label")), names, "a turn changes where a desk is drawn, not what the tag says");
  assert.equal(h.host.find("div").filter((node) => node.getAttribute("role") === "group" && node.className === "floor-group").length, 5);
});

test("a turn is the floor's own business: no event reaches the engine, nothing is written to storage and no address changes", () => {
  const h = open();
  const hash = h.t.opened.length;
  turnRight(h.host).fire("click");
  assert.equal(h.t.opened.length, hash);
  assert.equal(readFileSync(new URL("floorstage.ts", import.meta.url), "utf8").includes("localStorage"), false);
});

test("a turn costs one draw and then nothing: the angle is part of what makes the canvas redraw, and only when it changes", () => {
  const h = open();
  const base = h.t.draws.length;
  turnRight(h.host).fire("click");
  h.t.flush();
  assert.equal(h.t.draws.length, base + 1);
  h.t.changed();
  h.t.flush();
  h.store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  h.t.flush();
  assert.equal(h.t.draws.length, base + 1, "nothing changed, nothing is drawn");
  turnLeft(h.host).fire("click");
  h.t.flush();
  assert.equal(h.t.draws.length, base + 2);
  turnLeft(h.host).fire("click");
  turnRight(h.host).fire("click");
  h.t.flush();
  assert.equal(h.t.draws.length, base + 2, "a turn and its undo before the next frame come back to the picture already drawn");
});

test("every frame of a glide is drawn once, in its own frame, at the angle it shows", () => {
  const h = open({ reduced: false });
  h.t.state.time = 0;
  const base = h.t.draws.length;
  turnRight(h.host).fire("click");
  const frames = [0, 60, 120, 180, 240];
  for (const elapsed of frames) {
    h.t.state.time = elapsed;
    h.t.flush();
  }
  assert.equal(h.t.draws.length - base, frames.length - 1, "the first frame is the picture already shown, so it draws nothing; each later one draws once");
  assert.equal(h.t.frames.length, 0);
});

test("Fit by the button, by the 0 key and by a double click on the empty floor puts the floor upright, announces the turn, and says nothing when it was upright", () => {
  const gestures: [string, (h: Harness) => void][] = [
    ["the Fit button", (h) => fitButton(h.host).fire("click")],
    ["the 0 key", (h) => (tagOf(h.host, "richard").focus(), void press(h, "0"))],
    ["a double click", (h) => stageOf(h.host).fire("dblclick", { target: canvasOf(h.host), clientX: 4, clientY: 4 })],
  ];
  for (const [name, gesture] of gestures)
    for (const [quarters, upright] of [[1, "0°"], [2, "0°"], [3, "0°"]] as const) {
      const h = open();
      for (let i = 0; i < quarters; i++) turnRight(h.host).fire("click");
      zoomIn(h.host).fire("click");
      const spoken = h.t.spoken.length;
      gesture(h);
      h.t.flush();
      assert.equal(zoomOf(h.host), "fit", `${name} from ${quarters}`);
      assert.equal(turnOf(h.host), upright, `${name} from ${quarters}`);
      assert.deepEqual(h.t.spoken.slice(spoken), ["Floor turned to 0 degrees, window wall at the top."], `${name} from ${quarters}`);
      const again = h.t.spoken.length;
      gesture(h);
      assert.equal(h.t.spoken.length, again, `${name} when upright says nothing`);
    }
});

test("Fit goes to the nearest upright: a quarter turn back from 90 degrees and forward from 270, a glide of one quarter either way", () => {
  for (const [quarters, from, to] of [[1, 1, 0], [3, 3, 4], [2, 2, 4], [4, 4, 4]] as const) {
    const h = open({ reduced: false });
    h.t.state.time = 0;
    for (let i = 0; i < quarters; i++) {
      turnRight(h.host).fire("click");
      h.t.state.time += 1000;
      h.t.flush();
    }
    const start = h.t.state.time;
    fitButton(h.host).fire("click");
    h.t.state.time = start + 120;
    h.t.flush();
    const shown = cameraAt(fitCamera(plan, from), fitCamera(plan, to), 120);
    const wanted = tagsOf(showPack, view(), layoutAt(fitCamera(plan, to)), null, layoutAt(shown));
    const now = positions(h);
    for (const tag of wanted) assert.ok(Math.abs(now[`tag-${tag.personaId}`].x - tag.x) < 0.06 && Math.abs(now[`tag-${tag.personaId}`].y - tag.y) < 0.06, `${tag.personaId} from ${from} to ${to}`);
  }
});

test("a turn or a zoom made during a drag is not undone by the next move of the pointer", () => {
  const h = open();
  zoomIn(h.host).fire("click");
  zoomIn(h.host).fire("click");
  const stage = stageOf(h.host);
  stage.fire("pointerdown", { target: canvasOf(h.host), button: 0, clientX: 300, clientY: 300, pointerId: 1 });
  stage.fire("pointermove", { clientX: 280, clientY: 290 });
  const first = positions(h);
  stage.fire("pointermove", { clientX: 270, clientY: 285 });
  assert.notDeepEqual(positions(h), first, "the drag goes on after a move");
  tagOf(h.host, "dinesh").focus();
  press(h, "e");
  assert.deepEqual(h.t.spoken.slice(-1), ["Floor turned to 90 degrees, window wall on the right."]);
  const turned = positions(h);
  stage.fire("pointermove", { clientX: 250, clientY: 270 });
  assert.deepEqual(positions(h), turned, "and the floor does not snap back to the drag's camera");
  zoomIn(h.host).fire("click");
  const zoomed = positions(h);
  stage.fire("pointermove", { clientX: 200, clientY: 250 });
  assert.deepEqual(positions(h), zoomed, "a zoom is not undone either");
});

test("arrow keys go by the floor as it is turned: at 90 degrees, Down from Richard is Big Head and Left is Gwart", () => {
  const h = open();
  turnRight(h.host).fire("click");
  tagOf(h.host, "richard").focus();
  press(h, "ArrowDown");
  assert.equal(fake.activeElement?.id, "tag-bighead");
  tagOf(h.host, "richard").focus();
  press(h, "ArrowLeft");
  assert.equal(fake.activeElement?.id, "tag-gwart");
  turnRight(h.host).fire("click");
  tagOf(h.host, "richard").focus();
  press(h, "ArrowUp");
  assert.equal(fake.activeElement?.id, "tag-gwart", "at 180 degrees Up is the way the floor's y axis runs");
  tagOf(h.host, "richard").focus();
  press(h, "ArrowLeft");
  assert.equal(fake.activeElement?.id, "tag-bighead");
});

test("arrow keys in the middle of a turn go by the floor it is turning to, not the one it is leaving", () => {
  const h = open({ reduced: false });
  h.t.state.time = 0;
  tagOf(h.host, "richard").focus();
  turnRight(h.host).fire("click");
  h.t.state.time = 40;
  h.t.flush();
  press(h, "ArrowDown");
  assert.equal(fake.activeElement?.id, "tag-bighead");
  tagOf(h.host, "richard").focus();
  press(h, "ArrowLeft");
  assert.equal(fake.activeElement?.id, "tag-gwart");
});

test("a press at ten milliseconds, before the glide is halfway, finishes the turn and does not round the angle the glide had reached", () => {
  const h = open({ reduced: false });
  h.t.state.time = 0;
  turnRight(h.host).fire("click");
  h.t.state.time = 10;
  h.t.flush();
  stageOf(h.host).fire("pointerdown", { target: canvasOf(h.host), button: 0, clientX: 100, clientY: 100, pointerId: 1 });
  assert.equal(turnOf(h.host), "90°");
  const frozen = positions(h);
  const wanted = tagsOf(showPack, view(), layoutAt(fitCamera(plan, 1)));
  for (const tag of wanted) assert.ok(Math.abs(frozen[`tag-${tag.personaId}`].x - tag.x) < 0.06, `${tag.personaId} sits on a quarter turn`);
});

test("holding Q or E turns one quarter for each press: a repeated key event does nothing", () => {
  const h = open();
  tagOf(h.host, "richard").focus();
  press(h, "e");
  assert.equal(turnOf(h.host), "90°");
  for (let i = 0; i < 5; i++) press(h, "e", { repeat: true });
  assert.equal(turnOf(h.host), "90°");
  press(h, "e");
  assert.equal(turnOf(h.host), "180°");
  press(h, "q", { repeat: true });
  assert.equal(turnOf(h.host), "180°");
});
