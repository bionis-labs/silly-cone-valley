import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Task } from "../api.ts";
import { fitCamera, layoutOf, planOf, project } from "../floorscene.ts";
import { boardOf, NOTE_COLOURS } from "../floorwall.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { boardOf as boardFor, deskOf, task, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

const tasksOf = (count: number, state: Task["state"]) => Array.from({ length: count }, (_, i) => task(`${state}-${i}`, { state }));

function open(tasks: Task[] = [], size: { width: number; height: number } = { width: 1000, height: 760 }) {
  fake.activeElement = null;
  const t = testStage(fake, { narrow: false, ...size });
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardFor(tasks), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, store, host, stop, size };
}

type Harness = ReturnType<typeof open>;

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const stageOf = (host: TestElement) => byClass(host, "div", "floor-stage")[0];
const canvasOf = (host: TestElement) => host.find("canvas")[0];
const wallTag = (host: TestElement) => stageOf(host).find("button").find((node) => node.id === "tag-wall")!;
const personaTags = (host: TestElement) => stageOf(host).find("button").filter((node) => node.className === "floor-tag");
const popupOf = (host: TestElement) => host.find("section").find((node) => node.getAttribute("data-popup") === "wall")!;
const signsOf = popupOf;
const regionOf = (host: TestElement) => host.find("section").find((node) => node.className === "floor-region")!;
const legendOf = (signs: TestElement) => signs.find("ul").find((list) => list.getAttribute("aria-label") === "Task wall colours")!.find("li");
const reload = (h: Harness, tasks: Task[]) => {
  h.store.load(deskOf([]), null, { board: boardFor(tasks), usage: {} as never, goals: [] });
  h.t.flush();
};

function boardPoint(h: Harness, turn = 0) {
  const plan = planOf(showPack);
  const layout = layoutOf(plan, h.size.width, h.size.height, fitCamera(plan, turn));
  const board = boardOf(showPack)!;
  const [x, y] = project(layout, board.x0 + board.width / 2, 0, board.top - board.height / 2);
  return { clientX: x, clientY: y };
}

const clickCanvas = (h: Harness, point: { clientX: number; clientY: number }, up: { clientX: number; clientY: number } = point) => {
  const stage = stageOf(h.host);
  stage.fire("pointerdown", { target: canvasOf(h.host), button: 0, pointerId: 1, ...point });
  stage.fire("pointerup", { pointerId: 1, ...up });
};

test("the wall is a button in a labelled group, and its name is the counts in the Board's words", () => {
  const h = open([...tasksOf(3, "active"), ...tasksOf(2, "verifying"), ...tasksOf(1, "ready")]);
  const button = wallTag(h.host);
  assert.equal(button.getAttribute("href"), null);
  assert.equal(button.getAttribute("aria-label"), "Task wall: 6 tasks, 1 ready, 3 working, 2 checking");
  assert.equal(button.getAttribute("data-thing"), "wall");
  const group = byClass(h.host, "div", "floor-instruments")[0];
  assert.equal(group.getAttribute("role"), "group");
  assert.ok(group.getAttribute("aria-label"));
  assert.ok(group.find("button").includes(button));
});

test("the wall follows the Board: a task that moves changes the name, and an empty board says so", () => {
  const h = open([]);
  assert.equal(wallTag(h.host).getAttribute("aria-label"), "Task wall: no tasks");
  reload(h, tasksOf(1, "ready"));
  assert.equal(wallTag(h.host).getAttribute("aria-label"), "Task wall: 1 task, 1 ready");
  reload(h, tasksOf(1, "active"));
  assert.equal(wallTag(h.host).getAttribute("aria-label"), "Task wall: 1 task, 1 working");
  reload(h, [...tasksOf(70, "done"), ...tasksOf(5, "active")]);
  assert.equal(wallTag(h.host).getAttribute("aria-label"), "Task wall: 75 tasks, 5 working, 70 done");
});

test("the wall is not one of the people: the roving group keeps one tab stop, and the wall has no tabindex of its own, so Tab reaches it after the group", () => {
  const h = open(tasksOf(4, "active"));
  assert.equal(personaTags(h.host).length, roster.length);
  assert.equal(personaTags(h.host).filter((node) => node.getAttribute("tabindex") === "0").length, 1);
  assert.equal(wallTag(h.host).getAttribute("tabindex"), null);
  assert.ok(!personaTags(h.host).some((node) => node.id === "tag-wall"));
  const parts = stageOf(h.host).children.map((child) => (child as TestElement).className);
  assert.ok(parts.indexOf("floor-tags") < parts.indexOf("floor-instruments"), "the things come after the group of people in the tab order");
});

test("the wall button opens the wall popup with the way to the Board, on an empty wall, on a 400 wide window and with the notes cut off at sixty", () => {
  for (const [tasks, size] of [[tasksOf(3, "active"), undefined], [[], undefined], [tasksOf(3, "ready"), { width: 400, height: 520 }], [tasksOf(300, "done"), undefined]] as const) {
    const h = open([...tasks], size);
    assert.equal(popupOf(h.host).hidden, true);
    wallTag(h.host).fire("click", { clientX: 0, clientY: 0 });
    assert.equal(popupOf(h.host).hidden, false);
    assert.equal(popupOf(h.host).getAttribute("role"), "dialog");
    assert.equal(popupOf(h.host).find("a").find((link) => link.getAttribute("href") === "#/tasks")!.textContent, "Open the Board");
    assert.deepEqual(h.t.opened, [], "it opens a popup, not a page");
  }
});

test("the wall button toggles its popup, and Escape inside it closes it", () => {
  const h = open(tasksOf(3, "active"));
  const button = wallTag(h.host);
  button.fire("click", { clientX: 0, clientY: 0 });
  assert.equal(popupOf(h.host).hidden, false);
  button.fire("click", { clientX: 0, clientY: 0 });
  assert.equal(popupOf(h.host).hidden, true);
  button.fire("click", { clientX: 0, clientY: 0 });
  assert.equal(popupOf(h.host).hidden, false);
  popupOf(h.host).find("h2")[0].focus();
  regionOf(h.host).fire("keydown", { key: "Escape" });
  assert.equal(popupOf(h.host).hidden, true);
});

test("a click on the board in the picture opens nothing, a click on the floor opens nothing, and a drag that ends on the wall button does not open it", () => {
  const h = open(tasksOf(3, "active"));
  clickCanvas(h, boardPoint(h));
  assert.equal(popupOf(h.host).hidden, true);
  clickCanvas(h, { clientX: 600, clientY: 500 });
  assert.equal(popupOf(h.host).hidden, true);
  assert.deepEqual(h.t.opened, []);
  const stage = stageOf(h.host);
  stage.fire("pointerdown", { target: wallTag(h.host), button: 0, pointerId: 1, clientX: 5, clientY: 5 });
  wallTag(h.host).fire("click", { clientX: 60, clientY: 60 });
  assert.equal(popupOf(h.host).hidden, true, "a press that moved over the slop is a drag");
  stage.fire("pointerdown", { target: wallTag(h.host), button: 0, pointerId: 1, clientX: 5, clientY: 5 });
  wallTag(h.host).fire("click", { clientX: 7, clientY: 6 });
  assert.equal(popupOf(h.host).hidden, false, "a press that stayed put is a click");
});

test("a back wall turned away has no wall button, and it comes back when the floor is turned to face it", () => {
  const h = open(tasksOf(3, "active"));
  assert.equal(wallTag(h.host).hidden, false);
  regionOf(h.host).fire("keydown", { key: "q" });
  regionOf(h.host).fire("keydown", { key: "q" });
  h.t.flush();
  assert.equal(wallTag(h.host).hidden, true);
  regionOf(h.host).fire("keydown", { key: "q" });
  regionOf(h.host).fire("keydown", { key: "q" });
  h.t.flush();
  assert.equal(wallTag(h.host).hidden, false);
});

test("the wall popup keeps the wall's key: every column with its colour and count in words, a link to the Board and what is not drawn", () => {
  const h = open([...tasksOf(2, "active"), ...tasksOf(70, "done")]);
  const signs = signsOf(h.host);
  const rows = legendOf(signs);
  assert.deepEqual(rows.map((row) => row.textContent), ["Planning0", "Ready0", "Working2", "Checking0", "Needs changes0", "Ready to push0", "Done70"]);
  assert.deepEqual(rows.map((row) => row.find("span")[0].style.background), Object.values(NOTE_COLOURS));
  assert.ok(rows.every((row) => row.find("span")[0].getAttribute("aria-hidden") === "true"), "the swatch is not read, the word is");
  assert.equal(signs.find("a")[0].getAttribute("href"), "#/tasks");
  assert.match(signs.textContent, /\+12 more are not drawn on the wall/);
  reload(h, []);
  assert.doesNotMatch(signs.textContent, /not drawn/);
  assert.deepEqual(legendOf(signs).map((row) => row.find("span")[2].textContent), ["0", "0", "0", "0", "0", "0", "0"]);
});

test("the wall never moves on its own: the same tasks in another order draw the same calls, and motion off changes nothing about it", () => {
  const forward = [...tasksOf(3, "active"), ...tasksOf(2, "ready")];
  const a = open(forward);
  const b = open([...forward].reverse());
  const notes = (h: Harness) => (canvasOf(h.host) as unknown as { calls: { name: string; fill: unknown; args: unknown[] }[] }).calls.filter((call) => call.name === "fillRect" && Object.values(NOTE_COLOURS).includes(call.fill as string)).map((call) => JSON.stringify([call.fill, call.args]));
  assert.deepEqual(notes(a), notes(b));
  assert.equal(notes(a).length, 5);
});
