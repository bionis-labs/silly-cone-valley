import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import { floorOf } from "../floormodel.ts";
import { fitCamera, layoutOf, planOf, tagsOf } from "../floorscene.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, inputOf, team } from "../testing/floorkit.ts";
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

function open(width: number, height: number, reduced = true) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced, narrow: false, visible: true, width, height, time: 0 });
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, host };
}

type Harness = ReturnType<typeof open>;

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const stageOf = (h: Harness) => byClass(h.host, "div", "floor-stage")[0];
const canvasOf = (h: Harness) => h.host.find("canvas")[0];
const regionOf = (h: Harness) => byClass(h.host, "section", "floor-region")[0];
const tags = (h: Harness) => stageOf(h).find("button").filter((node) => node.className === "floor-tag");
const tagOf = (h: Harness, id: string) => tags(h).find((node) => node.id === `tag-${id}`)!;
const menuItem = (h: Harness, text: string) => byClass(h.host, "button", "floor-menu-item").find((node) => node.textContent.startsWith(text))!;
const positionOf = (node: TestElement) => {
  const [, x, y] = node.style.transform.match(/translate\((-?[\d.]+)px, (-?[\d.]+)px\)/)!;
  return { x: Number(x), y: Number(y) };
};
const view = () => floorOf(inputOf({ roster }));
const onQuarter = (h: Harness, r: number): boolean =>
  tagsOf(showPack, view(), layoutOf(plan, h.t.state.width, h.t.state.height, fitCamera(plan, r))).every((tag) => {
    const at = positionOf(tagOf(h, tag.personaId));
    return Math.abs(at.x - tag.x) < 0.06 && Math.abs(at.y - tag.y) < 0.06;
  });
const turnOf = (h: Harness): string => {
  for (let r = 0; r < 4; r++) if (onQuarter(h, r)) return `${r * 90}°`;
  return "not a fitted quarter";
};
const resize = (h: Harness, width: number, height: number) => {
  h.t.state.width = width;
  h.t.state.height = height;
  h.t.changed();
};
const press = (h: Harness, key: string): FakeEvent => regionOf(h).fire("keydown", { key, ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
const rightDrag = (h: Harness, dx: number) => {
  const stage = stageOf(h);
  const target = canvasOf(h);
  stage.fire("pointerdown", { target, button: 2, clientX: 300, clientY: 300, pointerId: 1, pointerType: "mouse" });
  stage.fire("pointermove", { target, clientX: 300 + dx, clientY: 300, pointerId: 1, pointerType: "mouse" });
  stage.fire("pointerup", { target, button: 2, clientX: 300 + dx, clientY: 300, pointerId: 1, pointerType: "mouse" });
};
const fitted = (h: Harness) => stageOf(h).dataset.zoomed === "false";

test("a portrait stage opens with the office on its side, fitted, every tag on its desk and nothing said; a landscape stage opens upright", () => {
  for (const [width, height] of [[648, 1024], [390, 784], [600, 900]]) {
    const h = open(width, height);
    assert.equal(turnOf(h), "270°", `${width}x${height}`);
    assert.equal(fitted(h), true);
    assert.ok(tags(h).every((node) => node.getAttribute("data-off") === "false"), `${width}x${height}: every tag is on the stage`);
    assert.deepEqual(h.t.spoken, []);
  }
  for (const [width, height] of [[1000, 760], [1800, 1080], [904, 768], [900, 900]]) assert.equal(turnOf(open(width, height)), "0°", `${width}x${height}`);
});

test("a resize across the threshold re-fits at the better quarter at once, with no glide and nothing said, even with Motion on", () => {
  const h = open(1000, 760, false);
  assert.equal(turnOf(h), "0°");
  resize(h, 600, 900);
  assert.equal(turnOf(h), "270°", "the tags are on the turned fit before any frame runs");
  h.t.flush();
  assert.equal(turnOf(h), "270°");
  resize(h, 1000, 760);
  assert.equal(turnOf(h), "0°");
  h.t.flush();
  assert.equal(h.t.frames.length, 0);
  assert.deepEqual(h.t.spoken, []);
});

test("a window dragged back and forth near the threshold turns once past 5% taller than wide and comes back once it is no longer taller than wide", () => {
  const h = open(1100, 1024);
  const seen = [1000, 980, 970, 1000, 1023, 1030, 1000].map((width) => {
    resize(h, width, 1024);
    return turnOf(h);
  });
  assert.deepEqual(seen, ["0°", "0°", "270°", "270°", "270°", "0°", "0°"]);
});

test("a turn by hand is kept across resizes until Reset or a double click on the empty floor fits again", () => {
  const h = open(1000, 760);
  menuItem(h, "Turn right").fire("click");
  assert.equal(turnOf(h), "90°");
  resize(h, 600, 900);
  assert.equal(turnOf(h), "90°", "the owner's turn wins over the portrait stage");
  resize(h, 1000, 760);
  assert.equal(turnOf(h), "90°");
  const said = h.t.spoken.length;
  menuItem(h, "Reset the view").fire("click");
  assert.equal(turnOf(h), "0°");
  assert.deepEqual(h.t.spoken.slice(said), ["Floor turned to 0 degrees, window wall at the top."]);
  resize(h, 600, 900);
  assert.equal(turnOf(h), "270°", "after a fit the stage's shape chooses again");
  assert.equal(h.t.spoken.length, said + 1, "and an automatic fit says nothing");
  menuItem(h, "Turn left").fire("click");
  assert.equal(turnOf(h), "180°");
  resize(h, 1000, 760);
  resize(h, 600, 900);
  assert.equal(turnOf(h), "180°");
  stageOf(h).fire("dblclick", { target: canvasOf(h), clientX: 4, clientY: 4 });
  assert.equal(turnOf(h), "270°");
  assert.deepEqual(h.t.spoken.slice(-1), ["Floor turned to 270 degrees, window wall on the left."]);
});

test("Reset, the 0 key and a double click fit a portrait stage on its side, announce the turn they make, and say nothing at rest", () => {
  const gestures: [string, (h: Harness) => void][] = [
    ["Reset the view", (h) => menuItem(h, "Reset the view").fire("click")],
    ["the 0 key", (h) => (tagOf(h, "richard").focus(), void press(h, "0"))],
    ["a double click", (h) => stageOf(h).fire("dblclick", { target: canvasOf(h), clientX: 4, clientY: 4 })],
  ];
  for (const [name, gesture] of gestures) {
    const h = open(600, 900);
    menuItem(h, "Turn right").fire("click");
    menuItem(h, "Zoom in").fire("click");
    assert.equal(fitted(h), false);
    const said = h.t.spoken.length;
    gesture(h);
    assert.equal(fitted(h), true, name);
    assert.equal(turnOf(h), "270°", name);
    assert.deepEqual(h.t.spoken.slice(said), ["Floor turned to 270 degrees, window wall on the left."], name);
    gesture(h);
    assert.equal(h.t.spoken.length, said + 1, `${name} at rest says nothing`);
  }
});

test("a right drag that settles on another quarter is a turn by hand, and one that comes back to the same quarter is not", () => {
  const h = open(600, 900);
  rightDrag(h, 40);
  assert.equal(turnOf(h), "270°");
  resize(h, 1000, 760);
  assert.equal(turnOf(h), "0°", "the small drag changed nothing, so the stage's shape still chooses");
  rightDrag(h, 220);
  assert.equal(turnOf(h), "90°");
  resize(h, 600, 900);
  assert.equal(turnOf(h), "90°");
});

test("zooming keeps the office on its side, and a resize across re-fits a zoom that was not a turn", () => {
  const h = open(600, 900);
  menuItem(h, "Zoom in").fire("click");
  menuItem(h, "Zoom out").fire("click");
  assert.equal(fitted(h), true);
  assert.equal(turnOf(h), "270°");
  menuItem(h, "Zoom in").fire("click");
  resize(h, 1000, 760);
  assert.equal(fitted(h), true);
  assert.equal(turnOf(h), "0°");
});

test("on its side the tags keep their names, and the arrow keys go by the floor as it is drawn", () => {
  const names = tags(open(1000, 760)).map((node) => node.getAttribute("aria-label"));
  const h = open(600, 900);
  assert.deepEqual(tags(h).map((node) => node.getAttribute("aria-label")), names);
  tagOf(h, "richard").focus();
  press(h, "ArrowUp");
  assert.equal(fake.activeElement?.id, "tag-bighead");
  tagOf(h, "richard").focus();
  press(h, "ArrowRight");
  assert.equal(fake.activeElement?.id, "tag-gwart");
});
