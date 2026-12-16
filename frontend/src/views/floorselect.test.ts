import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Persona, Run, Task } from "../api.ts";
import { describeFloor, floorOf } from "../floormodel.ts";
import { chatHelp } from "../dockmodel.ts";
import { floorHelp } from "../floornav.ts";
import { ZOOM_STEP } from "../floorcamera.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, goal, inputOf, run, task, team, everySeat } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement, type FakeEvent } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));

type Options = { personas?: Persona[]; runs?: Run[]; tasks?: Task[]; width?: number; height?: number; goals?: ReturnType<typeof goal>[] };

function open(options: Options = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { narrow: false, width: options.width ?? 1000, height: options.height ?? 760 });
  const store = new Store();
  store.setPersonas(options.personas ?? roster);
  store.load(deskOf(options.runs ?? []), null, { board: boardOf(options.tasks ?? []), usage: {} as never, goals: options.goals ?? [] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  baseline.set(host, new Map(SPAN.map((id) => [`tag-${id}`, positionOf(tagOf(host, id))])));
  return { t, store, host, stop };
}

const baseline = new WeakMap<TestElement, Map<string, { x: number; y: number }>>();
type Harness = ReturnType<typeof open>;

function reload(h: Harness, runs: Run[], tasks: Task[], goals: ReturnType<typeof goal>[] = [], personas: Persona[] = roster) {
  h.store.setPersonas(personas);
  h.store.load(deskOf(runs), null, { board: boardOf(tasks), usage: {} as never, goals });
  h.t.flush();
}

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const regionOf = (host: TestElement) => byClass(host, "section", "floor-region")[0];
const stageOf = (host: TestElement) => byClass(host, "div", "floor-stage")[0];
const detailsOf = (host: TestElement) => host.find("section").find((node) => node.getAttribute("data-popup") === "details")!;
const popupOf = (host: TestElement, kind: string) => host.find("*").find((node) => node.getAttribute("data-popup") === kind)!;
const canvasOf = (host: TestElement) => host.find("canvas")[0];
const tags = (host: TestElement) => stageOf(host).find("button").filter((node) => node.className === "floor-tag");
const tagOf = (host: TestElement, id: string) => tags(host).find((node) => node.id === `tag-${id}`)!;
const stops = (host: TestElement) => tags(host).filter((node) => node.getAttribute("tabindex") === "0").map((node) => node.id);
const pressed = (host: TestElement) => tags(host).filter((node) => node.getAttribute("aria-pressed") === "true").map((node) => node.id);
const menuItem = (host: TestElement, text: string) => byClass(host, "button", "floor-menu-item").find((node) => node.textContent.startsWith(text))!;
const zoomIn = (host: TestElement) => menuItem(host, "Zoom in");
const zoomOut = (host: TestElement) => menuItem(host, "Zoom out");
const fitItem = (host: TestElement) => menuItem(host, "Reset the view");
const SPAN = ["dinesh", "laflamme", "jared", "erlich", "bighead"];
const zoomOf = (host: TestElement) => {
  const [a, b] = tags(host).filter((node) => SPAN.includes(node.id.slice("tag-".length)) && node !== fake.activeElement && node.getAttribute("aria-pressed") !== "true");
  const [c, d] = [positionOf(a), positionOf(b)];
  const base = baseline.get(host)!;
  const [e, f] = [base.get(a.id)!, base.get(b.id)!];
  return Math.hypot(c.x - d.x, c.y - d.y) / Math.hypot(e.x - f.x, e.y - f.y);
};
const wheel = (host: TestElement, deltaY: number, x = 500, y = 380) => stageOf(host).fire("wheel", { ctrlKey: false, metaKey: false, deltaY, deltaMode: 0, clientX: x, clientY: y });
const near = (value: number, wanted: number, within = 0.04) => assert.ok(Math.abs(value - wanted) <= within, `${value} against ${wanted}`);
const listBox = (host: TestElement) => byClass(host, "div", "table-box")[0];
const mapBox = (host: TestElement) => byClass(host, "div", "floor-map")[0];
const positionOf = (node: TestElement) => {
  const [, x, y] = node.style.transform.match(/translate\((-?[\d.]+)px, (-?[\d.]+)px\)/)!;
  return { x: Number(x), y: Number(y) };
};

function press(h: Harness, key: string, init: Record<string, unknown> = {}, target: TestElement | null = fake.activeElement): FakeEvent {
  return regionOf(h.host).fire("keydown", { key, ctrlKey: false, metaKey: false, altKey: false, target, ...init });
}

const focus = (h: Harness, id: string) => tagOf(h.host, id).focus();

test("the floor is a region named with the number of personas, described by the keys, and has no camera bar, no side column and no room labels", () => {
  const { host } = open();
  const region = regionOf(host);
  assert.equal(region.tag, "section");
  assert.equal(region.getAttribute("aria-label"), "Floor, 15 personas");
  assert.equal(region.getAttribute("aria-describedby"), "floor-help");
  const help = region.find("p").find((node) => node.id === "floor-help")!;
  assert.equal(help.textContent, `${floorHelp} ${chatHelp}`);
  assert.equal(help.className, "visually-hidden");
  for (const gone of ["floor-camera", "floor-switch", "floor-side", "floor-rooms", "floor-callouts"]) assert.equal(byClass(host, "div", gone).length, 0, gone);
  assert.equal(byClass(host, "button", "floor-room").length, 0);
  const things = byClass(host, "div", "floor-instruments")[0];
  assert.deepEqual([things.getAttribute("role"), things.getAttribute("aria-label")], ["group", "Things in the office"]);
  assert.equal(host.find("h1")[0].className, "visually-hidden");
  assert.equal(host.getAttribute("data-floor"), "map");
});
test("the tags are one tab stop: the first desk to begin with, then the last one focused, then the selected one", () => {
  const h = open();
  assert.deepEqual(stops(h.host), ["tag-erlich"]);
  assert.equal(tags(h.host).filter((node) => node.getAttribute("tabindex") === "-1").length, 14);
  focus(h, "gwart");
  assert.deepEqual(stops(h.host), ["tag-gwart"]);
  tagOf(h.host, "carla").fire("click");
  assert.deepEqual(stops(h.host), ["tag-carla"]);
  assert.equal(fake.activeElement?.tag, "h2", "the click moved the focus into Details");
  focus(h, "gwart");
  assert.deepEqual(stops(h.host), ["tag-carla"], "a selected desk stays the tab stop while focus roams");
  press(h, "Escape");
  assert.deepEqual(stops(h.host), ["tag-gwart"], "once the selection is cleared the last desk focused is the stop");
});

test("the tab stop survives a rebuild of the tags", () => {
  const h = open();
  focus(h, "bighead");
  reload(h, [run("r1", "carla")], [task("t1", { title: "Build it", persona_id: "carla", run_id: "r1", state: "active" })]);
  assert.deepEqual(stops(h.host), ["tag-bighead"]);
  assert.equal(fake.activeElement?.id, "tag-bighead");
});

test("the arrow keys move the focus to the nearest desk that way, and the page does not scroll", () => {
  const h = open();
  focus(h, "dinesh");
  const right = press(h, "ArrowRight");
  assert.equal(fake.activeElement?.id, "tag-jared");
  assert.equal(right.defaultPrevented, true);
  press(h, "ArrowDown");
  assert.equal(fake.activeElement?.id.startsWith("tag-"), true);
  focus(h, "dinesh");
  const up = press(h, "ArrowUp");
  assert.equal(fake.activeElement?.id, "tag-dinesh", "nothing above Dinesh: the focus stays");
  assert.equal(up.defaultPrevented, true);
  press(h, "ArrowDown");
  assert.equal(fake.activeElement?.id, "tag-richard");
});

test("Page Down and Page Up move between rooms, Home and End to the ends", () => {
  const h = open();
  focus(h, "erlich");
  press(h, "PageDown");
  const garageFirst = tags(h.host).find((node) => node.getAttribute("aria-label")?.endsWith("Stealth garage."))!;
  assert.equal(fake.activeElement, garageFirst);
  press(h, "PageUp");
  assert.equal(fake.activeElement?.id, "tag-erlich");
  press(h, "End");
  assert.equal(fake.activeElement?.id, "tag-laflamme");
  press(h, "PageDown");
  assert.equal(fake.activeElement?.id, "tag-laflamme");
  press(h, "Home");
  assert.equal(fake.activeElement?.id, "tag-erlich");
});

test("a key that is not the floor's, or one with Ctrl, Meta or Alt, is left alone", () => {
  const h = open();
  focus(h, "dinesh");
  for (const key of ["a", "Tab", "Enter", " ", "x"]) assert.equal(press(h, key).defaultPrevented, false, key);
  for (const mods of [{ ctrlKey: true }, { metaKey: true }, { altKey: true }]) {
    for (const key of ["ArrowRight", "l", "d", "+", "0", "Home"]) assert.equal(press(h, key, mods).defaultPrevented, false, `${Object.keys(mods)[0]} ${key}`);
  }
  assert.equal(fake.activeElement?.id, "tag-dinesh");
  assert.equal(mapBox(h.host).hidden, false);
});

test("keys inside an open popup are left alone, and Escape closes it and gives the focus back to the console", () => {
  const h = open();
  const console = h.host.find("button").find((node) => node.id === "tag-console")!;
  console.fire("click");
  const item = menuItem(h.host, "Zoom out");
  item.focus();
  assert.equal(popupOf(h.host, "menu").hidden, false);
  for (const key of ["ArrowRight", "Home", "+", "q", "l"]) assert.equal(press(h, key).defaultPrevented, false, key);
  near(zoomOf(h.host), 1);
  assert.equal(h.t.prefs.get().floorView, "automatic");
  assert.equal(press(h, "Escape").defaultPrevented, true);
  assert.equal(popupOf(h.host, "menu").hidden, true);
  assert.equal(fake.activeElement, console);
});
test("the floor's keys are listened for on the floor's own region and nowhere else", () => {
  for (const file of ["floormap.ts", "floorstage.ts", "floor.ts", "floordetails.ts", "floorpopup.ts"]) {
    const source = readFileSync(new URL(file, import.meta.url), "utf8");
    assert.doesNotMatch(source, /(document|window|body)\.addEventListener\(["']key/, file);
  }
  const source = readFileSync(new URL("floormap.ts", import.meta.url), "utf8");
  assert.equal([...source.matchAll(/addEventListener\("keydown"/g)].length, 1);
});

test("a click selects a desk and opens Details beside it; Enter opens its page; a double click opens it too", () => {
  const h = open();
  assert.equal(detailsOf(h.host).hidden, true);
  focus(h, "gwart");
  tagOf(h.host, "gwart").fire("click");
  assert.deepEqual(pressed(h.host), ["tag-gwart"]);
  const details = detailsOf(h.host);
  assert.equal(details.hidden, false);
  assert.equal(fake.activeElement, details.find("h2")[0], "the focus is in the Details heading");
  assert.equal(details.find("h2")[0].textContent, "Gwart");
  assert.match(details.textContent, /builder, Stealth garage/);
  assert.match(details.textContent, /Idle/);
  assert.deepEqual(details.find("a").map((link) => [link.textContent, link.getAttribute("href")]), [["Open profile", "#/team/gwart/profile"], ["Open conversation", "#/team/gwart"], ["Open a war room", "#/rooms/new/gwart"], ["Open Gwart's notes", "#/team/gwart/profile/memory"]]);
  assert.deepEqual(h.t.spoken, [], "a selection says nothing aloud: the focus stays on the desk and the pressed state is its own announcement");
  assert.deepEqual(h.t.opened, []);
  const enter = tagOf(h.host, "gwart").fire("keydown", { key: "Enter" });
  assert.equal(enter.defaultPrevented, true);
  assert.deepEqual(h.t.opened, ["#/team/gwart"]);
  tagOf(h.host, "carla").fire("dblclick");
  assert.deepEqual(h.t.opened, ["#/team/gwart", "#/team/carla"]);
  const other = tagOf(h.host, "gwart").fire("keydown", { key: "ArrowRight" });
  assert.equal(other.defaultPrevented, false);
});

test("selecting another desk moves the selection and the Details, one desk is pressed at a time, and the pressed desk is a toggle", () => {
  const h = open();
  tagOf(h.host, "gwart").fire("click");
  tagOf(h.host, "carla").fire("click");
  assert.deepEqual(pressed(h.host), ["tag-carla"]);
  assert.equal(detailsOf(h.host).find("h2")[0].textContent, "Carla");
  tagOf(h.host, "carla").fire("click");
  assert.deepEqual(pressed(h.host), [], "a click on the pressed desk clears it, as the pressed state says");
  assert.equal(detailsOf(h.host).hidden, true);
  tagOf(h.host, "carla").fire("click");
  assert.deepEqual(pressed(h.host), ["tag-carla"]);
  assert.deepEqual(h.t.spoken, []);
});

test("Escape clears the selection, and does nothing when nothing is selected", () => {
  const h = open();
  focus(h, "gwart");
  assert.equal(press(h, "Escape").defaultPrevented, false);
  tagOf(h.host, "gwart").fire("click");
  fake.activeElement = tagOf(h.host, "gwart");
  assert.equal(press(h, "Escape").defaultPrevented, true);
  assert.deepEqual(pressed(h.host), []);
  assert.equal(detailsOf(h.host).hidden, true);
  assert.equal(fake.activeElement?.id, "tag-gwart", "the focus stays on the desk");
});

test("Escape inside Details puts the focus back on the desk, clears the selection and hides Details; other keys there are left alone", () => {
  const h = open();
  tagOf(h.host, "gwart").fire("click");
  const link = detailsOf(h.host).find("a")[0];
  link.focus();
  for (const key of ["l", "d", "+", "0", "ArrowLeft", "Home", "PageDown"]) assert.equal(press(h, key, {}, link).defaultPrevented, false, key);
  assert.equal(mapBox(h.host).hidden, false);
  near(zoomOf(h.host), 1);
  const escape = press(h, "Escape", {}, link);
  assert.equal(escape.defaultPrevented, true);
  assert.equal(fake.activeElement?.id, "tag-gwart");
  assert.deepEqual(pressed(h.host), []);
  assert.equal(detailsOf(h.host).hidden, true);
});

test("Escape in Details with nothing selected is not taken", () => {
  const h = open();
  detailsOf(h.host).find("h2")[0].focus();
  assert.equal(press(h, "Escape").defaultPrevented, false);
});

test("a selected persona who leaves the roster is dropped from the selection and the Details say nothing about them", () => {
  const h = open();
  tagOf(h.host, "gwart").fire("click");
  reload(h, [], [], [], roster.filter((persona) => persona.id !== "gwart"));
  assert.deepEqual(pressed(h.host), []);
  assert.equal(detailsOf(h.host).hidden, true);
  assert.equal(detailsOf(h.host).textContent.includes("Gwart"), false);
});

test("the Details follow the desk while it is selected, and a focused link in them keeps the focus", () => {
  const h = open({ runs: [run("r1", "carla")], tasks: [task("t1", { title: "Build it", persona_id: "carla", run_id: "r1", state: "active" })] });
  tagOf(h.host, "carla").fire("click");
  const links = () => detailsOf(h.host).find("a");
  assert.deepEqual(links().map((link) => link.textContent), ["Open profile", "Open conversation", "Open the task", "Open a war room", "Watch Carla's run", "Open Carla's notes"]);
  links()[1].focus();
  reload(h, [run("r1", "carla")], [task("t1", { title: "Build it better", persona_id: "carla", run_id: "r1", state: "active" })]);
  assert.match(detailsOf(h.host).textContent, /Build it better/);
  assert.equal(fake.activeElement?.getAttribute("href"), "#/team/carla");
  assert.ok(detailsOf(h.host).contains(fake.activeElement));
  reload(h, [run("r1", "carla", { approvals: [approval("a1")] })], [task("t1", { title: "Build it better", persona_id: "carla", run_id: "r1", state: "active" })]);
  assert.deepEqual(links().map((link) => link.textContent), ["Open profile", "Open conversation", "Open a war room", "Watch Carla's run", "Open Carla's notes", "Open the request"]);
  assert.deepEqual(links().map((link) => link.getAttribute("href")), ["#/team/carla/profile", "#/team/carla", "#/rooms/new/carla", "#/runs/r1", "#/team/carla/profile/memory", "#/inbox"]);
});

test("the shortcuts that do not apply are disabled and say nothing more, so their labels stay short", () => {
  const h = open();
  tagOf(h.host, "gwart").fire("click");
  const disabled = detailsOf(h.host).find("button").filter((button) => button.getAttribute("disabled") !== null);
  assert.ok(disabled.length > 0);
  for (const button of disabled) assert.doesNotMatch(button.getAttribute("data-label") ?? "", /\(/);
});

test("a person with no live run gets a link to their latest run once the history answers, in Details and in the right-click bar", async () => {
  const realFetch = globalThis.fetch;
  globalThis.fetch = (async () => new Response(JSON.stringify({ runs: [run("r0", "gwart", { state: "ended" })], next: 0 }), { status: 200, headers: { "Content-Type": "application/json" } })) as typeof fetch;
  try {
    const h = open();
    tagOf(h.host, "gwart").fire("click");
    for (let i = 0; i < 8; i++) await new Promise((resolve) => setImmediate(resolve));
    h.t.flush();
    const link = detailsOf(h.host).find("a").find((candidate) => candidate.textContent === "Open Gwart's latest run")!;
    assert.ok(link, detailsOf(h.host).textContent);
    assert.equal(link.getAttribute("href"), "#/runs/r0");
    h.stop();
  } finally {
    globalThis.fetch = realFetch;
  }
});

test("every need of a selected desk is a link of its own, to the request, the task or the goal", () => {
  const h = open({
    runs: [run("r1", "erlich", { approvals: [approval("a1")] })],
    tasks: [task("t1", { title: "Ship it", persona_id: "erlich", state: "verified" })],
    goals: [goal("g1", { state: "proposed" })],
  });
  tagOf(h.host, "erlich").fire("click");
  const needs = detailsOf(h.host).find("ul")[0];
  assert.equal(needs.getAttribute("aria-label"), "Waiting for you");
  assert.deepEqual(needs.find("a").map((link) => [link.textContent, link.getAttribute("href")]), [["Open the request", "#/inbox"], ["Open the task", "#/tasks/t1"], ["Open the goal", "#/goals/g1"]]);
  assert.equal(needs.find("li").length, 3);
  assert.equal(detailsOf(h.host).find("h2").length, 1);
});

test("a hostile name and a model-written title stay text in the Details, each inside a bdi, and no element appears", () => {
  const title = "<b>bold</b> & <script>alert(2)</script>";
  const name = "<img src=x onerror=alert(1)>";
  const personas = roster.map((persona) => (persona.id === "dinesh" ? { ...persona, name } : persona));
  const h = open({ personas, runs: [run("r1", "dinesh", { approvals: [approval("a1", { input: JSON.stringify({ command: title }) })] })], tasks: [task("t1", { title, persona_id: "dinesh", run_id: "r1", state: "active" })] });
  tagOf(h.host, "dinesh").fire("click");
  const details = detailsOf(h.host);
  assert.deepEqual(details.find("h2")[0].find("bdi")[0].textNodes(), [name]);
  assert.ok(details.find("bdi").some((node) => node.textNodes().some((text) => text.includes(title))));
  for (const tag of ["b", "script"]) assert.equal(details.find(tag).length, 0, tag);
  for (const image of details.find("img")) for (const key of image.attributes.keys()) assert.ok(["alt", "src"].includes(key), key);
  assert.equal(details.find("img").length <= 1, true, "only the bust is an image");
});

test("the busts in Details are the only images and carry no name of their own", () => {
  const h = open();
  tagOf(h.host, "gwart").fire("click");
  const plates = detailsOf(h.host).find("span").filter((node) => node.className.startsWith("bust"));
  assert.equal(plates.length, 1);
  assert.equal(plates[0].getAttribute("aria-hidden"), "true");
  assert.equal(plates[0].find("img")[0].getAttribute("alt"), "");
});

test("L shows the List and puts the focus on its heading, so it is not lost with the hidden map, and Show the map comes back", () => {
  const h = open();
  focus(h, "gwart");
  const taken = press(h, "L");
  assert.equal(taken.defaultPrevented, true);
  assert.equal(mapBox(h.host).hidden, true);
  assert.equal(listBox(h.host).hidden, false);
  assert.equal(fake.activeElement, h.host.find("h1")[0]);
  assert.equal(h.host.find("h1")[0].className, "");
  assert.equal(h.host.getAttribute("data-floor"), null);
  byClass(h.host, "button", "floor-show-map")[0].fire("click");
  assert.equal(mapBox(h.host).hidden, false);
  assert.equal(fake.activeElement?.id, "tag-console", "the focus lands on the console, the first thing of the map");
});
test("D reads the summary of the floor aloud, again each time", () => {
  const h = open({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] });
  focus(h, "gwart");
  press(h, "d");
  press(h, "D");
  const summary = describeFloor(floorOf(inputOf({ roster, runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] })));
  assert.deepEqual(h.t.spoken, [summary, summary]);
  assert.match(summary, /^15 personas: 1 needs you/);
});

test("plus, minus, zero and the menu items zoom by the same step and fit", () => {
  const h = open();
  near(zoomOf(h.host), 1);
  focus(h, "gwart");
  press(h, "+");
  near(zoomOf(h.host), 1.4);
  press(h, "=");
  near(zoomOf(h.host), 1.96, 0.06);
  press(h, "-");
  near(zoomOf(h.host), 1.4);
  press(h, "0");
  near(zoomOf(h.host), 1);
  for (let i = 0; i < 5; i++) zoomIn(h.host).fire("click");
  near(zoomOf(h.host), 3.6, 0.1);
  zoomOut(h.host).fire("click");
  near(zoomOf(h.host), 3.6 / ZOOM_STEP, 0.1);
  fitItem(h.host).fire("click");
  near(zoomOf(h.host), 1);
  zoomOut(h.host).fire("click");
  near(zoomOf(h.host), 1, 0.02);
});
test("the wheel always zooms around the pointer, by at most one step an event, and holds the page still", () => {
  const h = open();
  assert.equal(wheel(h.host, -100).defaultPrevented, true);
  near(zoomOf(h.host), Math.exp(0.15));
  wheel(h.host, -5000);
  near(zoomOf(h.host), Math.exp(0.15) * ZOOM_STEP, 0.06);
  wheel(h.host, 5000);
  near(zoomOf(h.host), Math.exp(0.15), 0.06);
  wheel(h.host, -10);
  near(zoomOf(h.host), Math.exp(0.165), 0.06);
  wheel(h.host, 5000);
  wheel(h.host, 5000);
  near(zoomOf(h.host), 1, 0.02);
  assert.equal(wheel(h.host, 5000).defaultPrevented, true, "at the fit a wheel is still the floor's");
  near(zoomOf(h.host), 1, 0.02);
});
test("a drag pans the floor only while it is zoomed in, only from the empty floor, and a double click on the empty floor fits", () => {
  const h = open();
  const stage = stageOf(h.host);
  const canvas = canvasOf(h.host);
  const before = positionOf(tagOf(h.host, "carla"));
  stage.fire("pointerdown", { target: canvas, button: 0, clientX: 100, clientY: 100, pointerId: 1 });
  stage.fire("pointermove", { clientX: 60, clientY: 80 });
  h.t.flush();
  assert.deepEqual(positionOf(tagOf(h.host, "carla")), before, "at the fit nothing pans");
  zoomIn(h.host).fire("click");
  const zoomed = positionOf(tagOf(h.host, "carla"));
  stage.fire("pointerdown", { target: tagOf(h.host, "carla"), button: 0, clientX: 100, clientY: 100, pointerId: 1 });
  stage.fire("pointermove", { clientX: 60, clientY: 80 });
  assert.deepEqual(positionOf(tagOf(h.host, "carla")), zoomed, "a drag that starts on a tag does not pan");
  stage.fire("pointerdown", { target: canvas, button: 0, clientX: 100, clientY: 100, pointerId: 1 });
  stage.fire("pointermove", { clientX: 60, clientY: 80 });
  const moved = positionOf(tagOf(h.host, "carla"));
  assert.ok(moved.x < zoomed.x && moved.y < zoomed.y, `${JSON.stringify(zoomed)} then ${JSON.stringify(moved)}`);
  stage.fire("pointerup", {});
  stage.fire("pointermove", { clientX: 0, clientY: 0 });
  assert.deepEqual(positionOf(tagOf(h.host, "carla")), moved, "after the pointer is released nothing follows it");
  assert.equal(stage.dataset.zoomed, "true");
  stage.fire("dblclick", { target: tagOf(h.host, "carla") });
  near(zoomOf(h.host), 1.4);
  stage.fire("dblclick", { target: canvas, clientX: 4, clientY: 4 });
  near(zoomOf(h.host), 1, 0.02);
  h.t.flush();
  assert.equal(stage.dataset.zoomed, "false");
});
test("a pointer that is cancelled stops the drag", () => {
  const h = open();
  const stage = stageOf(h.host);
  zoomIn(h.host).fire("click");
  stage.fire("pointerdown", { target: canvasOf(h.host), button: 0, clientX: 100, clientY: 100, pointerId: 1 });
  stage.fire("pointercancel", {});
  const still = positionOf(tagOf(h.host, "carla"));
  stage.fire("pointermove", { clientX: 0, clientY: 0 });
  assert.deepEqual(positionOf(tagOf(h.host, "carla")), still);
});

test("zooming in keeps a selected desk on the screen, however far it is from the middle", () => {
  const h = open();
  tagOf(h.host, "gilfoyle").fire("click");
  for (let i = 0; i < 4; i++) zoomIn(h.host).fire("click");
  const spot = positionOf(tagOf(h.host, "gilfoyle"));
  assert.equal(tagOf(h.host, "gilfoyle").getAttribute("data-off"), "false");
  assert.ok(spot.x < 1000 - 108 && spot.x > 108, `x ${spot.x}`);
  const unselected = open();
  for (let i = 0; i < 4; i++) zoomIn(unselected.host).fire("click");
  assert.equal(tagOf(unselected.host, "gilfoyle").getAttribute("data-off"), "true", "without a selection the camera stays on the middle and the far desk's tag is off the stage");
});

test("moving the focus to a desk that is out of view brings it into view", () => {
  const h = open();
  zoomIn(h.host).fire("click");
  zoomIn(h.host).fire("click");
  zoomIn(h.host).fire("click");
  focus(h, "richard");
  press(h, "End");
  assert.equal(fake.activeElement?.id, "tag-laflamme");
  const spot = positionOf(tagOf(h.host, "laflamme"));
  assert.ok(spot.x >= 100 && spot.x <= 900, `x ${spot.x}`);
});
function crowded(width: number) {
  const names = ["dinesh", "jared", "jianyang", "monica", "bighead", "carla"];
  return open({ width, height: width === 1000 ? 760 : 337, runs: names.map((id, i) => run(`r${i}`, id, { approvals: [approval(`a${i}`)] })) });
}
test("no level of the floor has a room callout, and a calm floor has none either", () => {
  for (const host of [crowded(1000).host, crowded(375).host, open({ width: 375, height: 337 }).host]) {
    assert.equal(byClass(host, "div", "floor-callouts").length, 0);
    assert.equal(byClass(host, "div", "floor-callout").length, 0);
  }
});
test("a selected calm desk is a name pill at dot level, and the others stay dots", () => {
  const h = open({ width: 375, height: 337 });
  assert.equal(new Set(tags(h.host).map((node) => node.getAttribute("data-level"))).size, 1);
  tagOf(h.host, "gwart").fire("click");
  assert.deepEqual(tags(h.host).filter((node) => node.getAttribute("data-level") === "pill").map((node) => node.id), ["tag-gwart"]);
  press(h, "Escape");
  assert.equal(new Set(tags(h.host).map((node) => node.getAttribute("data-level"))).size, 1);
});

test("the floor styles no transition; it animates only the arrival glow, a popup opening and the toast, each where reduced motion is not asked for or the owner chose Full", () => {
  const css = readFileSync(new URL("../../public/style.css", import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
  const floorRules = [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].filter((match) => /\.floor-|\.tag-/.test(match[1]));
  assert.ok(floorRules.length > 20);
  const allowed = new Map([
    [".floor-glow", /animation: floor-arrive var\(--t-glow\) ease-in-out 2;/],
    [".floor-popup", /animation: pop-in var\(--t-quick\) var\(--ease-out\);/],
    [".floor-toast", /animation: floor-toast-in var\(--t-base\) var\(--ease-out\);/],
  ]);
  for (const [, selector, body] of floorRules) {
    assert.doesNotMatch(body, /transition|scroll-behavior/, selector.trim());
    if (!/animation/.test(body)) continue;
    const plain = selector.trim().replace(':root[data-motion="full"] ', "");
    assert.ok(allowed.has(plain), selector.trim());
    assert.match(body, allowed.get(plain)!, selector.trim());
  }
  assert.equal(floorRules.filter(([, , body]) => /animation/.test(body)).length, 6);
  assert.match(css, /--t-glow: 600ms;/, "the glow still pulses 600 ms, twice");
  const guard = css.match(/@media \(prefers-reduced-motion: no-preference\) \{[^@]*?animation: floor-arrive[^@]*?\n\}/);
  assert.ok(guard !== null, "the animation sits inside the no-preference block");
  assert.match(css, /:root\[data-motion="reduced"\] \*[^{]*\{ animation: none !important; transition: none !important; \}/, "an owner's Reduced stops it whatever the system says");
  const keyframes = css.match(/@keyframes floor-arrive \{([^@]*?)\n?\}/);
  assert.ok(keyframes !== null);
  assert.deepEqual([...keyframes[1].matchAll(/([\w-]+):/g)].map((match) => match[1]), ["opacity"], "the glow changes opacity and nothing else");
  for (const name of ["pop-in", "floor-toast-in"]) {
    const frames = css.match(new RegExp(`@keyframes ${name} \\{([^@]*?)\\n?\\}\\n`));
    assert.ok(frames !== null, name);
    for (const [, property] of frames[1].matchAll(/([\w-]+):/g)) assert.ok(["opacity", "scale", "translate"].includes(property), `${name} moves no layout: ${property}`);
  }
  assert.match(css, /\.floor-glow \{[^}]*display: none;[^}]*opacity: 0;/, "off by default, and off under forced colours");
  assert.match(css, /@media \(forced-colors: active\) \{[^@]*\.floor-glow[^{]*\{ display: none; \}/);
});

test("selecting never changes the pack's seats: the Details come from the same desk the tag does", () => {
  const h = open({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] });
  for (const id of Object.keys(everySeat)) {
    tagOf(h.host, id).fire("click");
    assert.equal(detailsOf(h.host).find("h2")[0].textContent, roster.find((persona) => persona.id === id)!.name);
    const state = tagOf(h.host, id).getAttribute("data-state");
    assert.equal(detailsOf(h.host).textContent.includes(state === "needs_you" ? "Needs you" : "Idle"), true, id);
  }
});

test("choosing a desk opens Details as a popup, and moving the focus or clearing does not scroll the page", () => {
  const h = open();
  const details = detailsOf(h.host);
  focus(h, "gwart");
  press(h, "ArrowRight");
  assert.equal(details.hidden, true);
  tagOf(h.host, "gwart").fire("click");
  assert.equal(details.hidden, false);
  assert.deepEqual(details.scrolled, []);
  press(h, "Escape");
  assert.equal(details.hidden, true);
  assert.deepEqual(details.scrolled, []);
});
test("choosing a desk with the pointer puts the focus in Details, and Escape puts it back on the desk so the arrow keys work afterwards", () => {
  const h = open();
  assert.equal(fake.activeElement, null);
  tagOf(h.host, "gwart").fire("click");
  assert.equal(fake.activeElement, detailsOf(h.host).find("h2")[0]);
  press(h, "Escape");
  assert.equal(fake.activeElement?.id, "tag-gwart");
  press(h, "ArrowRight");
  assert.notEqual(fake.activeElement?.id, "tag-gwart");
});
const zoomed = (h: Harness, steps: number) => {
  for (let i = 0; i < steps; i++) zoomIn(h.host).fire("click");
};
const visibleTags = (host: TestElement) => tags(host).filter((node) => node.getAttribute("data-off") !== "true");
test("zooming in leaves no two visible tags on the same spot, and clicking one selects that desk and keeps it on the stage", () => {
  for (const [width, height] of [[768, 684], [1000, 760], [375, 337]]) {
    for (const steps of [1, 2, 3, 4]) {
      const h = open({ width, height });
      zoomed(h, steps);
      const visible = visibleTags(h.host);
      const where = `${steps} steps at ${width}`;
      assert.ok(visible.length >= 1, where);
      assert.equal(tags(h.host).length, 15, `${where}: the tags that are off are still there`);
      const spots = visible.map((node) => positionOf(node));
      spots.forEach((a, i) => spots.slice(i + 1).forEach((b) => assert.ok(Math.abs(a.x - b.x) > 1 || Math.abs(a.y - b.y) > 1, `${where}: two tags on one spot ${JSON.stringify(a)}`)));
      let previous = "";
      for (const node of visible) {
        const others = visible.filter((other) => other !== node && other.id !== previous);
        const before = others.map((other) => positionOf(other));
        node.fire("click");
        assert.deepEqual(pressed(h.host), [node.id], `${where}: a click on ${node.id} selects that desk`);
        assert.equal(node.getAttribute("data-off"), "false", `${where}: ${node.id} is still on the stage after the click`);
        assert.equal(detailsOf(h.host).find("h2")[0].textContent, roster.find((persona) => `tag-${persona.id}` === node.id)!.name);
        assert.deepEqual(others.map((other) => positionOf(other)), before, `${where}: clicking ${node.id} does not move the others under the pointer`);
        previous = node.id;
      }
    }
  }
});
test("a tag that is off the stage stays a focusable button in its group, and focusing it brings it into view", () => {
  const h = open({ width: 768, height: 684 });
  zoomed(h, 3);
  const far = tags(h.host).find((node) => node.getAttribute("data-off") === "true")!;
  assert.ok(far !== undefined, "at this zoom some desk is off the stage");
  assert.equal(far.tag, "button");
  assert.ok(far.getAttribute("aria-label")?.startsWith("\u2068"));
  assert.ok(["0", "-1"].includes(far.getAttribute("tabindex") ?? ""));
  const near = tags(h.host).find((node) => node.getAttribute("data-off") === "false")!;
  const nearBefore = positionOf(near);
  far.focus();
  assert.equal(far.getAttribute("data-off"), "false");
  assert.equal(fake.activeElement, far);
  assert.notDeepEqual(positionOf(near), nearBefore, "the floor panned to the desk");
  const spot = positionOf(far);
  assert.ok(spot.x > 100 && spot.x < 768 - 100, `x ${spot.x}`);
});
test("moving to a far desk with the arrows or a Page key pans to it", () => {
  const h = open({ width: 768, height: 684 });
  zoomed(h, 3);
  focus(h, "erlich");
  press(h, "End");
  assert.equal(fake.activeElement?.id, "tag-laflamme");
  assert.equal(tagOf(h.host, "laflamme").getAttribute("data-off"), "false");
  press(h, "Home");
  assert.equal(fake.activeElement?.id, "tag-erlich");
  assert.equal(tagOf(h.host, "erlich").getAttribute("data-off"), "false");
  press(h, "PageDown");
  assert.equal(tagOf(h.host, fake.activeElement!.id.slice("tag-".length)).getAttribute("data-off"), "false");
});
test("a change to one desk updates that desk's tag in place: no other tag or group is replaced, and the focused one is not touched", () => {
  const h = open();
  focus(h, "dinesh");
  const before = tags(h.host);
  const groupsBefore = byClass(h.host, "div", "floor-group");
  const focused = tagOf(h.host, "dinesh");
  let renamed = 0;
  const original = focused.setAttribute.bind(focused);
  focused.setAttribute = (name: string, value: string) => {
    if (name === "aria-label" || name === "data-state") renamed++;
    original(name, value);
  };
  const childrenBefore = focused.children;
  let groupLabelWrites = 0;
  const quiet = groupsBefore[0];
  const writeGroup = quiet.setAttribute.bind(quiet);
  quiet.setAttribute = (name: string, value: string) => {
    if (name === "aria-label") groupLabelWrites++;
    writeGroup(name, value);
  };
  reload(h, [run("r1", "carla", { approvals: [approval("a1")] })], []);
  const after = tags(h.host);
  assert.deepEqual(after.map((node) => node.id), before.map((node) => node.id));
  after.forEach((node, i) => assert.equal(node, before[i], node.id));
  byClass(h.host, "div", "floor-group").forEach((node, i) => assert.equal(node, groupsBefore[i]));
  assert.equal(renamed, 0, "the focused desk's name was not set again");
  assert.equal(groupLabelWrites, 0, "a group whose counts did not change is not written to");
  assert.equal(focused.children, childrenBefore, "nor its content");
  assert.equal(fake.activeElement, focused);
  assert.equal(tagOf(h.host, "carla").getAttribute("data-state"), "needs_you");
  assert.match(tagOf(h.host, "carla").getAttribute("aria-label") ?? "", /needs you/);
  assert.equal(groupsBefore[1].getAttribute("aria-label"), "Stealth garage, 11 personas, 1 needs you", "the group's label follows its counts on the same element");
});

test("the Details region has one fixed name, and the persona's name is the heading inside it", () => {
  const h = open();
  assert.equal(detailsOf(h.host).getAttribute("aria-label"), "Details");
  assert.equal(detailsOf(h.host).getAttribute("aria-labelledby"), null);
  tagOf(h.host, "gwart").fire("click");
  assert.equal(detailsOf(h.host).getAttribute("aria-label"), "Details");
  assert.equal(detailsOf(h.host).getAttribute("role"), "dialog");
  assert.equal(detailsOf(h.host).find("h2")[0].textContent, "Gwart");
  assert.equal(detailsOf(h.host).find("h2")[0].getAttribute("tabindex"), "-1");
});

test("when a focused link in Details goes away the focus falls to the Details heading, never to the page", () => {
  const h = open({ runs: [run("r1", "carla")], tasks: [task("t1", { title: "Build it", persona_id: "carla", run_id: "r1", state: "active" })] });
  tagOf(h.host, "carla").fire("click");
  const taskLink = detailsOf(h.host).find("a").find((link) => link.textContent === "Open the task")!;
  taskLink.focus();
  reload(h, [run("r1", "carla", { approvals: [approval("a1")] })], [task("t1", { title: "Build it", persona_id: "carla", run_id: "r1", state: "active" })]);
  assert.deepEqual(detailsOf(h.host).find("a").map((link) => link.textContent), ["Open profile", "Open conversation", "Open a war room", "Watch Carla's run", "Open Carla's notes", "Open the request"]);
  assert.notEqual(fake.activeElement, null);
  assert.equal(fake.activeElement, detailsOf(h.host).find("h2")[0]);
});

test("when the focused desk's persona leaves the roster the focus goes to a tab stop, never to the page", () => {
  const h = open();
  focus(h, "gwart");
  assert.equal(fake.activeElement?.id, "tag-gwart");
  reload(h, [], [], [], roster.filter((persona) => persona.id !== "gwart"));
  assert.ok(fake.activeElement !== null, "the focus is somewhere");
  assert.ok(tags(h.host).includes(fake.activeElement as TestElement));
  assert.equal(fake.activeElement?.getAttribute("tabindex"), "0");
});

test("when the selected persona leaves the roster Details close, and the focus is not left on the removed tag", () => {
  const h = open();
  tagOf(h.host, "gwart").fire("click");
  reload(h, [], [], [], roster.filter((persona) => persona.id !== "gwart"));
  assert.equal(detailsOf(h.host).hidden, true);
  assert.equal(h.host.find("button").some((node) => node.id === "tag-gwart"), false);
  assert.ok(fake.activeElement === null || fake.activeElement.isConnected, "the focus is not on a node that left the page");
});
test("the focus is not moved when it was not on a tag", () => {
  const h = open();
  const item = zoomOut(h.host);
  item.focus();
  reload(h, [run("r1", "carla", { approvals: [approval("a1")] })], []);
  assert.equal(fake.activeElement, item);
});
test("a drag is measured from where it began, so two moves in a row do not add up", () => {
  const one = open();
  zoomIn(one.host).fire("click");
  zoomIn(one.host).fire("click");
  const start = positionOf(tagOf(one.host, "carla"));
  stageOf(one.host).fire("pointerdown", { target: canvasOf(one.host), button: 0, clientX: 500, clientY: 300, pointerId: 1 });
  stageOf(one.host).fire("pointermove", { clientX: 460, clientY: 280 });
  stageOf(one.host).fire("pointermove", { clientX: 420, clientY: 260 });
  const twice = positionOf(tagOf(one.host, "carla"));
  const two = open();
  zoomIn(two.host).fire("click");
  zoomIn(two.host).fire("click");
  stageOf(two.host).fire("pointerdown", { target: canvasOf(two.host), button: 0, clientX: 500, clientY: 300, pointerId: 1 });
  stageOf(two.host).fire("pointermove", { clientX: 420, clientY: 260 });
  assert.deepEqual(twice, positionOf(tagOf(two.host, "carla")), "the position depends on where the pointer is now, not on how many moves it took");
  assert.ok(Math.abs(twice.x - start.x + 80) < 0.2 && Math.abs(twice.y - start.y + 40) < 0.2, `${JSON.stringify(start)} to ${JSON.stringify(twice)}`);
});

test("clicking any visible tag, at any zoom and on any stage, never makes it vanish or leaves it off", () => {
  for (const [width, height] of [[768, 684], [1000, 760], [375, 337], [1440, 900]]) {
    for (const steps of [1, 2, 3, 4]) {
      const probe = open({ width, height });
      zoomed(probe, steps);
      const ids = visibleTags(probe.host).map((node) => node.id);
      for (const id of ids) {
        const h = open({ width, height });
        zoomed(h, steps);
        const node = tags(h.host).find((candidate) => candidate.id === id)!;
        node.fire("click");
        assert.equal(node.getAttribute("data-off"), "false", `${id} at ${width}, ${steps} steps`);
        assert.deepEqual(pressed(h.host), [id]);
        assert.ok(tags(h.host).includes(node));
      }
    }
  }
});
test("the probe cases: Jared after one zoom at 768 by 684, and the far desks after three", () => {
  const plus = open({ width: 768, height: 684 });
  zoomed(plus, 1);
  tagOf(plus.host, "jared").fire("click");
  assert.equal(tagOf(plus.host, "jared").getAttribute("data-off"), "false");
  for (const id of ["laflamme", "gilfoyle", "laurie"]) {
    const h = open({ width: 768, height: 684 });
    zoomed(h, 3);
    const node = tagOf(h.host, id);
    if (node.getAttribute("data-off") === "true") continue;
    node.fire("click");
    assert.equal(node.getAttribute("data-off"), "false", id);
  }
});
test("zooming from the keyboard keeps the focused tag on the stage, and so does the wheel", () => {
  for (const id of ["gilfoyle", "laflamme", "richard", "jared"]) {
    const h = open({ width: 768, height: 684 });
    focus(h, id);
    for (let i = 0; i < 4; i++) {
      assert.equal(press(h, "+").defaultPrevented, true);
      assert.equal(tagOf(h.host, id).getAttribute("data-off"), "false", `${id} after ${i + 1} presses`);
    }
    const spun = open({ width: 768, height: 684 });
    focus(spun, id);
    for (let i = 0; i < 4; i++) {
      wheel(spun.host, -100, 384, 342);
      assert.equal(tagOf(spun.host, id).getAttribute("data-off"), "false", `${id} after ${i + 1} wheel turns`);
    }
  }
});
test("Tab to a thing of the office brings it into view when zooming had pushed it off the stage", () => {
  const h = open({ width: 768, height: 684 });
  zoomed(h, 4);
  const things = byClass(h.host, "button", "floor-thing");
  const away = things.find((node) => node.getAttribute("data-off") === "true")!;
  assert.ok(away !== undefined, "a thing is off the stage at this zoom");
  away.focus();
  assert.equal(away.getAttribute("data-off"), "false");
  assert.equal(fake.activeElement, away);
  const spot = positionOf(away);
  assert.ok(spot.x > 0 && spot.x < 768 && spot.y > 0 && spot.y < 684, JSON.stringify(spot));
  const near = open({ width: 768, height: 684 });
  const lamp = near.host.find("button").find((node) => node.id === "tag-lamp")!;
  const before = positionOf(lamp);
  lamp.focus();
  assert.deepEqual(positionOf(lamp), before, "at the fit nothing pans");
});
test("focusing any off tag brings it fully onto the stage, at every zoom on every stage", () => {
  for (const [width, height] of [[768, 684], [1000, 760], [375, 337]]) {
    for (const steps of [1, 2, 3, 4]) {
      const h = open({ width, height });
      zoomed(h, steps);
      for (const node of tags(h.host).filter((candidate) => candidate.getAttribute("data-off") === "true")) {
        node.focus();
        assert.equal(node.getAttribute("data-off"), "false", `${node.id} at ${steps} steps at ${width}`);
      }
    }
  }
});
test("a double click on an unselected tag selects it once and opens it, instead of selecting, clearing and opening", () => {
  const h = open();
  const node = tagOf(h.host, "gwart");
  node.fire("click", { detail: 1 });
  node.fire("click", { detail: 2 });
  node.fire("dblclick");
  assert.deepEqual(pressed(h.host), ["tag-gwart"]);
  assert.deepEqual(h.t.opened, ["#/team/gwart"]);
});

test("the Details heading is one element for good: a change below it does not replace it, and its name changes only with the persona", () => {
  const h = open({ runs: [run("r1", "carla")], tasks: [task("t1", { title: "Build it", persona_id: "carla", run_id: "r1", state: "active" })] });
  const heading = detailsOf(h.host).find("h2")[0];
  tagOf(h.host, "carla").fire("click");
  assert.equal(detailsOf(h.host).find("h2")[0], heading);
  assert.equal(heading.textContent, "Carla");
  const textBefore = heading.children;
  reload(h, [run("r1", "carla")], [task("t1", { title: "Build it better", persona_id: "carla", run_id: "r1", state: "active" })]);
  assert.equal(detailsOf(h.host).find("h2")[0], heading);
  assert.equal(heading.children, textBefore, "its text node was not rewritten");
  tagOf(h.host, "gwart").fire("click");
  assert.equal(detailsOf(h.host).find("h2")[0], heading);
  assert.equal(heading.textContent, "Gwart");
  press(h, "Escape");
  assert.equal(heading.textContent, "Details");
  assert.equal(detailsOf(h.host).find("h2").length, 1);
});

test("when the roster changes under a focused tag that is not the tab stop, the focus stays on that tag", () => {
  const h = open();
  tagOf(h.host, "carla").fire("click");
  focus(h, "dinesh");
  assert.equal(fake.activeElement?.id, "tag-dinesh");
  reload(h, [], [], [], roster.filter((persona) => persona.id !== "gwart"));
  assert.equal(fake.activeElement?.id, "tag-dinesh");
});

test("a selected tag stays on the stage while zoomed, clamped to its edge, and goes back over its desk when it is cleared", () => {
  const h = open({ width: 768, height: 684 });
  tagOf(h.host, "gilfoyle").fire("click");
  for (let i = 0; i < 3; i++) wheel(h.host, -2000, 10, 10);
  const node = tagOf(h.host, "gilfoyle");
  assert.equal(node.getAttribute("data-off"), "false");
  const spot = positionOf(node);
  assert.ok(spot.x >= 0 && spot.x <= 768 && spot.y >= 0 && spot.y <= 684, JSON.stringify(spot));
  press(h, "Escape");
  assert.equal(fake.activeElement, node);
  assert.equal(node.getAttribute("data-off"), "false", "the tag still has the focus, so it stays on the stage");
  zoomOut(h.host).focus();
  h.t.changed();
  assert.equal(node.getAttribute("data-off"), "true");
});
test("zooming from the menu keeps the selected desk on the stage when the focus is not on a tag", () => {
  const h = open({ width: 768, height: 684 });
  tagOf(h.host, "gilfoyle").fire("click");
  zoomIn(h.host).focus();
  for (let i = 0; i < 4; i++) {
    zoomIn(h.host).fire("click");
    assert.equal(tagOf(h.host, "gilfoyle").getAttribute("data-off"), "false");
  }
  const spot = positionOf(tagOf(h.host, "gilfoyle"));
  assert.ok(spot.x > 100 && spot.x <= 660.5, `the camera followed the desk instead of leaving its tag pushed to the edge: ${JSON.stringify(spot)}`);
});

test("the quick buttons sit directly under the close-up of the desk, before the progress and the rest of the Details", () => {
  const h = open({ runs: [run("r1", "carla")], tasks: [task("t1", { title: "Build it", persona_id: "carla", run_id: "r1", state: "active" })] });
  tagOf(h.host, "carla").fire("click");
  const panel = detailsOf(h.host);
  const order = panel.children.map((node) => node.getAttribute("class") ?? node.className);
  const closeup = order.findIndex((name) => name.includes("floor-closeup"));
  const links = order.findIndex((name) => name.includes("floor-details-links"));
  const body = order.findIndex((name) => name.includes("floor-details-body"));
  assert.ok(closeup >= 0 && links === closeup + 1 && body > links, order.join(" | "));
  assert.ok(panel.children[links].find("a").length > 0);
  assert.equal(h.host.find("div").some((node) => node.className === "floor-move"), false);
});
