import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, test } from "node:test";

import { deskAt, deskCentre, figureAt, pointerAbove } from "../floorgrab.ts";
import { FALL_MS, gripOf, hangOf, RISE_MS } from "../floorhand.ts";
import { circleOf, fitCamera, FIGURE_HEIGHT, inCircle, layoutOf, planOf, project } from "../floorscene.ts";
import { assignDesks, showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { boardOf as boardSnapshot, deskOf, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import type { Recorded } from "../testing/recording.ts";
import { testStage } from "../testing/stageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const page = installPage();
const { fake } = page;
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const plan = planOf(showPack);
const layout = layoutOf(plan, 1000, 760, fitCamera(plan));
let releaseGate: () => void = () => {};

afterEach(() => {
  releaseGate();
  page.gate = null;
});

type Options = { reduced?: boolean; art?: boolean; hands?: boolean; dpr?: number };

function open(options: Options = {}) {
  fake.activeElement = null;
  const store = new Store();
  const personOf = (id: string, desk: string | null) => ({ ...store.personaOf(id)!, desk });
  page.reset({
    "/api/v1/commands": () => {
      const { payload } = JSON.parse(page.commands().at(-1)!.body);
      return { status: 200, body: { result: personOf(payload.persona_id, payload.desk) } };
    },
  });
  const t = testStage(fake, { reduced: options.reduced ?? false, narrow: false, visible: true, width: 1000, height: 760, time: 1000, art: options.art ?? true, dpr: options.dpr ?? 1 }, { floorView: "automatic", motion: "system", hands: options.hands ?? true });
  store.setPersonas(roster);
  store.setCapabilities(["persona.set_desk", "persona.swap_desks", "persona.hire"]);
  store.load({ ...deskOf([]), as_of_seq: 1 }, null, { board: boardSnapshot([]), usage: {} as never, goals: [], rooms: { as_of_seq: 1, rooms: [] } });
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, host, store };
}

type Harness = ReturnType<typeof open>;
type Sprite = { sprite: string };

const stageOf = (host: TestElement) => host.find("div").find((node) => node.className.split(" ").includes("floor-stage"))!;
const canvasOf = (host: TestElement) => stageOf(host).find("canvas")[0];
const overlayOf = (host: TestElement) => stageOf(host).find("canvas").find((node) => node.className === "floor-hand") as unknown as Recorded;
const mainOf = (host: TestElement) => canvasOf(host) as unknown as Recorded;
const lastPaint = (canvas: Recorded) => canvas.calls.slice(canvas.calls.map((call) => call.name).lastIndexOf("clearRect"));
const isSprite = (image: unknown): image is Sprite => typeof image === "object" && image !== null && "sprite" in image;
const handAttr = (h: Harness) => stageOf(h.host).getAttribute("data-hand");
const tagOf = (host: TestElement, id: string) => stageOf(host).find("button").find((node) => node.id === `tag-${id}`)!;

function handOf(h: Harness) {
  h.t.flush();
  const call = lastPaint(overlayOf(h.host)).find((candidate) => candidate.name === "drawImage" && isSprite(candidate.args[0]));
  if (call === undefined) {
    const published = stageOf(h.host).getAttribute("data-hand-state");
    return published === null ? null : { state: published, at: null, size: null, transform: null, smooth: null };
  }
  return { state: (call.args[0] as Sprite).sprite, at: [call.args[1], call.args[2]], size: [call.args[3], call.args[4]], transform: call.transform, smooth: call.smooth };
}

const hungLayers = (h: Harness) => {
  h.t.flush();
  return lastPaint(overlayOf(h.host)).filter((call) => call.name === "drawImage" && !isSprite(call.args[0]));
};

const figureLayers = (h: Harness) => {
  h.t.flush();
  return lastPaint(mainOf(h.host)).filter((call) => call.name === "drawImage" && [684, 608].includes((call.args[0] as { width: number }).width)).length;
};

const pointer = { pointerId: 1, pointerType: "mouse" };
const hover = (h: Harness, [x, y]: [number, number], extra: Record<string, unknown> = {}) => stageOf(h.host).fire("pointermove", { target: canvasOf(h.host), clientX: x, clientY: y, buttons: 0, ...pointer, ...extra });
const down = (h: Harness, [x, y]: [number, number]) => stageOf(h.host).fire("pointerdown", { target: canvasOf(h.host), button: 0, buttons: 1, clientX: x, clientY: y, ...pointer });
const drag = (h: Harness, [x, y]: [number, number]) => stageOf(h.host).fire("pointermove", { target: canvasOf(h.host), clientX: x, clientY: y, buttons: 1, ...pointer });
const up = (h: Harness, [x, y]: [number, number]) => stageOf(h.host).fire("pointerup", { target: canvasOf(h.host), clientX: x, clientY: y, buttons: 0, ...pointer });

const seat = (id: string) => assignDesks(showPack, roster).seats.get(id)!.at;
const bodyOf = (id: string): [number, number] => project(layout, seat(id)[0] + 1, seat(id)[1] - 0.5, FIGURE_HEIGHT / 2);
const deskPoint = (deskId: string): [number, number] => {
  const [x, y] = deskCentre(showPack.desks.find((desk) => desk.id === deskId)!);
  const [gx, gy] = project(layout, x, y);
  const above = pointerAbove(layout, { x: gx, y: gy });
  return [above.x, above.y];
};
const empty: [number, number] = project(layout, 20, 10);
const near = (a: readonly number[], b: readonly number[], within: number) => Math.hypot(a[0] - b[0], a[1] - b[1]) <= within;

const lift = (h: Harness, id: string) => {
  const [x, y] = bodyOf(id);
  down(h, [x, y]);
  drag(h, [x + 12, y + 6]);
  return [x + 12, y + 6] as [number, number];
};

test("the empty floor point used below is not a desk, a person or the Always Blue circle", () => {
  const [x, y] = empty;
  assert.equal(deskAt(showPack, 20, 10), null);
  assert.equal(figureAt(layout, roster.map((person) => ({ id: person.id, x: seat(person.id)[0] + 1, y: seat(person.id)[1] - 0.5 })), x, y), null);
  assert.equal(inCircle(showPack, 20, 10), false);
});

test("over the Map a mouse gets the pointing hand, drawn by the page so it is never cut at the Map's edge, and the system cursor is hidden", () => {
  const h = open();
  assert.equal(handAttr(h), "off");
  assert.equal(handOf(h), null, "nothing is drawn before a pointer comes");
  hover(h, empty);
  assert.equal(handAttr(h), "on");
  assert.equal(handOf(h)!.state, "point-auto");
  assert.equal(stageOf(h.host).getAttribute("data-hand-state"), "point-auto");
  assert.equal(lastPaint(overlayOf(h.host)).some((call) => call.name === "drawImage"), false, "the Map's own canvas draws no hand while nothing is carried");
  assert.equal(overlayOf(h.host).getAttribute("aria-hidden"), "true");
});

test("over a person, their tag, a desk, the Always Blue circle or a thing of the office the hand points to say it can be clicked", () => {
  const h = open();
  hover(h, bodyOf("dinesh"));
  assert.equal(handOf(h)!.state, "hover-pointer", "a person");
  hover(h, deskPoint("stealth-garage-3-4"));
  assert.equal(handOf(h)!.state, "hover-pointer", "a free desk");
  const [cx, cy] = circleOf(showPack)!;
  hover(h, project(layout, cx, cy));
  assert.equal(handOf(h)!.state, "hover-pointer", "the Always Blue circle");
  hover(h, [400, 300], { target: stageOf(h.host).find("button").find((node) => node.id === "tag-wall")! });
  assert.equal(handOf(h)!.state, "hover-pointer", "the task wall button");
  hover(h, [400, 300], { target: tagOf(h.host, "jared") });
  assert.equal(handOf(h)!.state, "hover-pointer", "a tag");
  hover(h, empty);
  assert.equal(handOf(h)!.state, "point-auto");
});

test("a press shows the clicking hand until it is let go, and Shift shows the inspecting hand", () => {
  const h = open();
  hover(h, empty);
  down(h, empty);
  assert.equal(handOf(h)!.state, "click");
  up(h, empty);
  assert.equal(handOf(h)!.state, "point-auto");
  stageOf(h.host).fire("keydown", { key: "Shift" });
  assert.equal(handOf(h)!.state, "zoom-inspect", "Shift pressed on the Map");
  stageOf(h.host).fire("keyup", { key: "Shift" });
  assert.equal(handOf(h)!.state, "point-auto");
  hover(h, empty, { shiftKey: true });
  assert.equal(handOf(h)!.state, "zoom-inspect", "the pointer says Shift is held when the Map does not have the keys");
  hover(h, empty);
  assert.equal(handOf(h)!.state, "point-auto");
});

test("leaving the Map, a touch, a pen, the setting off or art that never loaded all leave the normal cursor and draw no hand", () => {
  const h = open();
  hover(h, empty);
  stageOf(h.host).fire("pointerleave", pointer);
  assert.equal(handAttr(h), "off");
  assert.equal(handOf(h), null);
  hover(h, empty, { pointerType: "touch" });
  assert.equal(handAttr(h), "off");
  assert.equal(handOf(h), null);
  hover(h, empty, { pointerType: "pen" });
  assert.equal(handOf(h), null);
  hover(h, empty);
  assert.equal(handAttr(h), "on");
  h.t.prefs.set({ hands: false });
  h.t.changed();
  assert.equal(handAttr(h), "off");
  assert.equal(handOf(h), null);
  h.t.prefs.set({ hands: true });
  h.t.changed();
  assert.equal(handAttr(h), "on");

  const off = open({ hands: false });
  hover(off, empty);
  assert.equal(handOf(off), null);
  const unloaded = open({ art: false });
  hover(unloaded, empty);
  assert.equal(handAttr(unloaded), "off");
  assert.equal(handOf(unloaded), null);
});

test("the hand's overlay is hidden while it draws nothing, so an empty overlay never sits over the Map", () => {
  const h = open();
  const overlay = () => overlayOf(h.host) as unknown as TestElement;
  h.t.flush();
  assert.equal(overlay().hidden, true, "before a pointer comes");
  hover(h, empty);
  h.t.flush();
  assert.equal(overlay().hidden, true, "the page draws a hand that is only pointing, so the overlay stays empty and hidden");
  stageOf(h.host).fire("pointerleave", pointer);
  h.t.flush();
  assert.equal(overlay().hidden, true, "after the pointer leaves");
  const at = lift(h, "dinesh");
  h.t.flush();
  assert.equal(overlay().hidden, false, "while a person is carried");
  up(h, at);
});

test("a lift grabs: the hand stays at the pointer, the person rises from their desk to hang under it in 160 ms, and their desk is drawn empty", () => {
  const h = open();
  hover(h, empty);
  const before = figureLayers(h);
  const at = lift(h, "dinesh");
  const hand = handOf(h)!;
  assert.equal(hand.state, "grab");
  assert.deepEqual(hand.at, [Math.round(at[0]) - 4, Math.round(at[1])], "the hand does not jump to the head");
  const layers = hungLayers(h);
  assert.ok(layers.length >= 16, `the person is drawn in the hand, layer by layer (${layers.length})`);
  const home = project(layout, seat("dinesh")[0] + 1, seat("dinesh")[1] - 0.5);
  assert.ok(near([layers[0].transform[4], layers[0].transform[5]], home, 0.5), "at the lift their feet are still at their desk");
  assert.ok(figureLayers(h) < before, "the scene no longer draws them at their desk");
  h.t.state.time! += RISE_MS;
  const hung = hungLayers(h);
  const feet = hangOf(layout, { x: at[0], y: at[1] });
  const bottom = [hung[0].transform[4], hung[0].transform[5]];
  assert.ok(near(bottom, [feet.x, feet.y], 2), `after 160 ms they hang under the grip, give or take the wiggle (${bottom} against ${feet.x},${feet.y})`);
  assert.ok(gripOf({ x: at[0], y: at[1] }).y < feet.y);
  up(h, [5, 5]);
});

test("moving the hand to the right swings the hand and the person the other way about the head", () => {
  const h = open();
  const at = lift(h, "dinesh");
  h.t.state.time! += RISE_MS;
  for (let k = 1; k <= 6; k++) {
    drag(h, [at[0] + 30 * k, at[1]]);
    h.t.flush();
  }
  const hand = handOf(h)!;
  assert.ok(hand.transform[1] < 0, `the hand turns anticlockwise (${hand.transform[1]})`);
  up(h, [5, 5]);
});

test("a drop on a free desk: the hand opens for exactly the fall, the person falls into the chair, and nobody walks", async () => {
  const h = open();
  const before = figureLayers(h);
  lift(h, "dinesh");
  h.t.state.time! += RISE_MS;
  const to = deskPoint("stealth-garage-3-4");
  drag(h, to);
  up(h, to);
  assert.equal(handOf(h)!.state, "hand-open");
  assert.ok(hungLayers(h).length >= 16, "they are drawn falling");
  await page.settle();
  assert.equal(h.store.personaOf("dinesh")?.desk, "stealth-garage-3-4", "the move is saved at once, not after the fall");
  h.t.state.time! += FALL_MS - 1;
  assert.equal(handOf(h)!.state, "hand-open");
  h.t.state.time! += 1;
  h.t.advance(FALL_MS);
  assert.notEqual(handOf(h)!.state, "hand-open");
  assert.equal(hungLayers(h).length, 0, "landed: nothing in the hand");
  assert.equal(figureLayers(h), before, "and the scene draws them again");
  h.t.flush();
  h.t.flush();
  assert.equal(h.t.frames.length, 0, "no walk follows the fall");
});

test("Escape opens the hand and drops the person back on their own desk", () => {
  const h = open();
  lift(h, "dinesh");
  stageOf(h.host).fire("keydown", { key: "Escape" });
  assert.equal(handOf(h)!.state, "hand-open");
  assert.equal(page.commands().length, 0);
  h.t.state.time! += FALL_MS;
  h.t.advance(FALL_MS);
  assert.equal(hungLayers(h).length, 0);
});

test("reduced motion: the person hangs at once with no swing or wiggle, lands at once, the hand does not open and nothing is scheduled but the room name hint", async () => {
  const h = open({ reduced: true });
  const at = lift(h, "dinesh");
  const layers = hungLayers(h);
  const feet = hangOf(layout, { x: at[0], y: at[1] });
  assert.ok(near([layers[0].transform[4], layers[0].transform[5]], [feet.x, feet.y], 1e-9), "no rise");
  drag(h, [at[0] + 200, at[1]]);
  assert.equal(handOf(h)!.transform[1], 0, "no swing");
  assert.ok(hungLayers(h).every((call) => call.transform[1] === 0), "no wiggle");
  const to = deskPoint("stealth-garage-3-4");
  drag(h, to);
  up(h, to);
  assert.notEqual(handOf(h)!.state, "hand-open");
  assert.equal(hungLayers(h).length, 0, "landed at once");
  await page.settle();
  h.t.flush();
  assert.equal(h.t.frames.length, 0);
  h.t.advance(2000);
  assert.equal(h.t.timers.length, 0, "only the room name's hint was waiting, and it is gone");
});

test("turning the office grabs: the hand follows the pointer through the whole right drag or Control drag, and lets go where the pointer is", () => {
  for (const press of [{ button: 2, buttons: 2 }, { button: 0, buttons: 1, ctrlKey: true }]) {
    const h = open();
    const stage = stageOf(h.host);
    const [x, y] = empty;
    hover(h, [x, y]);
    stage.fire("pointerdown", { target: canvasOf(h.host), clientX: x, clientY: y, ...pointer, ...press });
    assert.equal(handOf(h)!.state, "grab", "the press of a turn already grabs");
    for (const step of [40, 90, 160]) {
      stage.fire("pointermove", { target: stage, clientX: x + step, clientY: y + step / 4, ...pointer, buttons: press.buttons });
      const hand = handOf(h)!;
      assert.equal(hand.state, "grab", `the hand grabs ${step} px into the turn`);
    }
    stage.fire("pointerup", { target: stage, clientX: x + 200, clientY: y + 50, ...pointer, button: press.button, buttons: 0 });
    const hand = handOf(h)!;
    assert.equal(hand.state, "point-auto", "released, the hand points again");
  }
});

test("panning a zoomed office grabs once the drag starts, and the hand follows the pointer", () => {
  const h = open();
  const stage = stageOf(h.host);
  const [x, y] = empty;
  stage.fire("wheel", { target: canvasOf(h.host), clientX: x, clientY: y, deltaY: -600, deltaMode: 0 });
  h.t.flush();
  assert.equal(stage.dataset.zoomed, "true");
  down(h, [x, y]);
  assert.equal(handOf(h)!.state, "click");
  drag(h, [x + 60, y + 20]);
  assert.equal(handOf(h)!.state, "grab");
  up(h, [x + 60, y + 20]);
  assert.equal(handOf(h)!.state, "point-auto");
});
