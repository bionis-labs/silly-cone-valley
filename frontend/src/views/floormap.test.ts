import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { Persona, Run, Task } from "../api.ts";
import { presets } from "../colour.ts";
import { floorOf } from "../floormodel.ts";
import { fitCamera, planOf } from "../floorscene.ts";
import { showPack } from "../pack.ts";
import type { Prefs } from "../prefs.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, goal, inputOf, run, task, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";
import { keysOn } from "./floorkeys.ts";
import { browserEnv, clientSize } from "./floorstage.ts";

const fake = installDocument();
const press = keysOn(fake);
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const empty = { usage: {} as never, goals: [] };

type Harness = ReturnType<typeof open>;

function open(options: { personas?: Persona[]; runs?: Run[]; tasks?: Task[]; narrow?: boolean; width?: number; height?: number; goals?: ReturnType<typeof goal>[]; stored?: Partial<Prefs> } = {}) {
  const t = testStage(fake, { narrow: options.narrow ?? false, width: options.width ?? 1000, height: options.height ?? 700 }, options.stored);
  const store = new Store();
  store.setPersonas(options.personas ?? roster);
  store.load(deskOf(options.runs ?? []), null, { board: boardOf(options.tasks ?? []), usage: {} as never, goals: options.goals ?? [] });
  const host = new TestElement("section", fake);
  const stop = mountFloor(host as unknown as HTMLElement, store, t.env);
  return { t, store, host, stop };
}

function reload(h: Harness, runs: Run[], tasks: Task[], goals: ReturnType<typeof goal>[] = []) {
  h.store.load(deskOf(runs), null, { board: boardOf(tasks), usage: {} as never, goals });
}

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const stageOf = (host: TestElement) => byClass(host, "div", "floor-stage")[0];
const tags = (host: TestElement) => stageOf(host).find("button").filter((node) => node.className === "floor-tag");
const thingOf = (host: TestElement, id: string) => stageOf(host).find("button").find((node) => node.id === `tag-${id}`)!;
const menuItem = (host: TestElement, text: string) => byClass(host, "button", "floor-menu-item").find((node) => node.textContent.startsWith(text))!;
const showMap = (host: TestElement) => byClass(host, "button", "floor-show-map")[0];
const canvasOf = (host: TestElement) => host.find("canvas")[0] as TestElement & { calls: unknown[] };
const mapBox = (host: TestElement) => byClass(host, "div", "floor-map")[0];
const listBox = (host: TestElement) => byClass(host, "div", "floor-list")[0];
const click = (button: TestElement) => button.fire("click");
const chipsOf = (host: TestElement) => byClass(host, "button", "floor-menu-chip");
const drawn = (h: Harness) => h.t.draws.length;

test("on a wide window the floor opens on the Map, on a narrow one on the List, and the other view is hidden", () => {
  const wide = open({ narrow: false });
  assert.equal(mapBox(wide.host).hidden, false);
  assert.equal(listBox(wide.host).hidden, true);
  const narrow = open({ narrow: true });
  assert.equal(mapBox(narrow.host).hidden, true);
  assert.equal(listBox(narrow.host).hidden, false);
});

test("the map has no page header and no Map or List switch, and the list says how to come back", () => {
  const { host } = open();
  assert.equal(host.getAttribute("data-floor"), "map");
  assert.equal(host.find("h1")[0].className, "visually-hidden");
  assert.equal(byClass(host, "div", "floor-switch").length, 0);
  click(menuItem(host, "Show the list"));
  assert.equal(host.getAttribute("data-floor"), null);
  assert.equal(host.find("h1")[0].className, "");
  assert.equal(mapBox(host).hidden, true);
  assert.equal(listBox(host).hidden, false);
  assert.equal(showMap(host).textContent, "Show the map");
  click(showMap(host));
  assert.equal(mapBox(host).hidden, false);
  assert.equal(listBox(host).hidden, true);
  assert.equal(host.getAttribute("data-floor"), "map");
});

test("the office menu holds Show the list, Keys and gestures, Motion, Theme and a chip for each colour pair, and a chip stores its pair", () => {
  const { host, t } = open({ stored: { primary: presets[2].primary, accent: presets[2].accent } });
  const menu = host.find("nav").find((node) => node.getAttribute("aria-label") === "Office menu")!;
  assert.deepEqual(menu.find("button").filter((node) => node.className !== "floor-popup-close").map((node) => node.directText().join("")), ["Show the list", "Keys and gestures", "Motion", "Theme", ...presets.map((preset) => preset.name)]);
  const chips = chipsOf(host);
  assert.deepEqual(chips.map((node) => node.textContent), presets.map((preset) => preset.name));
  assert.deepEqual(chips.map((node) => node.getAttribute("aria-pressed")), presets.map((_, index) => String(index === 2)));
  click(chips[4]);
  assert.equal(t.prefs.get().primary, presets[4].primary);
  assert.equal(t.prefs.get().accent, presets[4].accent);
  assert.deepEqual(chipsOf(host).map((node) => node.getAttribute("aria-pressed")), presets.map((_, index) => String(index === 4)));
});

test("the Theme button in the office menu shows the office's mode and a press stores the other one", () => {
  const { host, t } = open();
  const theme = () => byClass(host, "button", "floor-menu-item floor-theme")[0];
  assert.equal(theme().getAttribute("aria-pressed"), "true");
  assert.equal(theme().textContent, "ThemeNight");
  click(theme());
  assert.equal(t.prefs.get().theme, "daylight");
  click(theme());
  assert.equal(t.prefs.get().theme, "night");
});

test("Show the map is a native button in the tab order, with no tabindex, no disabled and no key handler of its own", () => {
  const { host } = open();
  const button = showMap(host);
  assert.equal(button.tag, "button");
  assert.equal(button.getAttribute("type"), "button");
  assert.equal(button.getAttribute("tabindex"), null);
  assert.equal(button.getAttribute("disabled"), null);
  assert.deepEqual([...button.listeners.keys()], ["click"], "a native button turns Enter and Space into a click, so click is the one handler");
  assert.ok(host.querySelectorAll().includes(button));
  const source = readFileSync(new URL("./floor.ts", import.meta.url), "utf8");
  assert.doesNotMatch(source, /keydown|keyup|keypress/);
});

test("the choice is kept in the stored preferences, whatever the width of the next visit", () => {
  const first = open({ narrow: false });
  click(menuItem(first.host, "Show the list"));
  assert.equal(first.t.prefs.get().floorView, "list");
  first.stop();
  const wideAgain = new TestElement("section", fake);
  const t = testStage(fake, { narrow: false });
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([]), ...empty });
  mountFloor(wideAgain as unknown as HTMLElement, store, { ...t.env, prefs: first.t.prefs });
  assert.equal(mapBox(wideAgain).hidden, true);
  assert.equal(listBox(wideAgain).hidden, false);
  click(showMap(wideAgain));
  assert.equal(first.t.prefs.get().floorView, "map");
  const narrowAgain = new TestElement("section", fake);
  mountFloor(narrowAgain as unknown as HTMLElement, store, { ...testStage(fake, { narrow: true }).env, prefs: first.t.prefs });
  assert.equal(mapBox(narrowAgain).hidden, false);
  assert.equal(listBox(narrowAgain).hidden, true);
});

test("the Floor reads the default view from the preferences: Automatic follows the width, Map and List do not", () => {
  const seen = (view: "automatic" | "map" | "list", narrow: boolean) => {
    const t = testStage(fake, { narrow }, { floorView: view });
    const store = new Store();
    store.setPersonas(roster);
    store.load(deskOf([]), null, { board: boardOf([]), ...empty });
    const host = new TestElement("section", fake);
    mountFloor(host as unknown as HTMLElement, store, t.env);
    return mapBox(host).hidden ? "list" : "map";
  };
  assert.deepEqual([seen("automatic", false), seen("automatic", true), seen("map", true), seen("list", false)], ["map", "list", "map", "list"]);
});

test("only the preferences module touches storage", () => {
  for (const file of ["floor.ts", "floormap.ts", "floorstage.ts"]) assert.doesNotMatch(readFileSync(new URL(`./${file}`, import.meta.url), "utf8"), /localStorage|sessionStorage|indexedDB|document\.cookie/, file);
});

test("the canvas is hidden from assistive technology, the tags are buttons in labelled room groups, and there are no room labels", () => {
  const { host } = open();
  assert.equal(canvasOf(host).getAttribute("aria-hidden"), "true");
  assert.equal(byClass(host, "div", "floor-rooms").length, 0);
  assert.equal(byClass(host, "button", "floor-room").length, 0);
  const list = byClass(host, "div", "floor-tags")[0];
  assert.equal(list.getAttribute("role"), null);
  assert.equal(list.find("button").length, 15);
  assert.equal(list.find("a").length, 0);
  const groups = list.find("div").filter((node) => node.className === "floor-group");
  assert.deepEqual(groups.map((group) => group.getAttribute("role")), Array(5).fill("group"));
  assert.deepEqual(groups.map((group) => group.getAttribute("aria-label")), ["Pitch deck, 1 persona", "Stealth garage, 11 personas", "Goethe, 1 persona", "Bansuri, 1 persona", "Fife, 1 persona"]);
});

test("the things of the office are buttons in one labelled group, named by what they open, and the empty desks are hire chips in another", () => {
  const { host } = open();
  const things = byClass(host, "div", "floor-instruments")[0];
  assert.deepEqual([things.getAttribute("role"), things.getAttribute("aria-label")], ["group", "Things in the office"]);
  const nodes = things.find("button");
  assert.deepEqual(nodes.map((node) => node.getAttribute("data-thing")).sort(), ["circle", "cone", "console", "lamp", "pet", "stack", "wall", "you"]);
  for (const node of nodes) {
    assert.equal(node.getAttribute("type"), "button");
    assert.equal(node.className, "floor-thing");
    assert.equal(node.id, `tag-${node.getAttribute("data-thing")}`);
    assert.equal(node.getAttribute("aria-haspopup"), node.getAttribute("data-thing") === "lamp" ? null : "dialog");
  }
  const named = Object.fromEntries(nodes.map((node) => [node.getAttribute("data-thing")!, node.getAttribute("aria-label")]));
  assert.equal(named.cone, "Needs you: nothing waiting");
  assert.equal(named.console, "Office menu");
  assert.equal(named.lamp, "Lamp: switch the office to day");
  assert.equal(named.circle, "Always Blue board");
  assert.equal(named.you, "You");
  assert.match(named.wall!, /^Task wall: /);
  const hires = byClass(host, "div", "floor-hires")[0];
  assert.equal(hires.getAttribute("role"), "group");
  assert.match(hires.getAttribute("aria-label")!, /^Empty desks/);
});

test("each tag is a button named with the persona first and the state next, the model's words isolated", () => {
  const { host } = open();
  const links = tags(host);
  assert.equal(links.length, 15);
  for (const link of links) {
    const id = link.id.slice("tag-".length);
    assert.equal(link.tag, "button");
    assert.equal(link.getAttribute("type"), "button");
    assert.equal(link.getAttribute("href"), null);
    assert.match(link.getAttribute("aria-label") ?? "", new RegExp(`^\\u2068${roster.find((p) => p.id === id)!.name}\\u2069, idle\\. `));
    assert.equal(link.find("bdi").length, 1);
    assert.deepEqual(link.find("bdi")[0].textNodes(), [roster.find((p) => p.id === id)!.name]);
    assert.equal(link.getAttribute("data-state"), "idle");
  }
  assert.deepEqual(links.slice(0, 2).map((link) => link.id), ["tag-erlich", "tag-richard"]);
});

test("a hostile name and a model-written title stay text in the tags: one text node each, inside a bdi, and no element appears", () => {
  const title = "<b>bold</b> & <script>alert(2)</script>";
  const personas = roster.map((persona) => (persona.id === "dinesh" ? { ...persona, name: "<img src=x onerror=alert(1)>" } : persona));
  const { host } = open({ personas, runs: [run("r1", "dinesh")], tasks: [task("t1", { title, persona_id: "dinesh", run_id: "r1", state: "active" })], narrow: false });
  const link = tags(host).find((candidate) => candidate.id === "tag-dinesh")!;
  assert.deepEqual(link.find("bdi")[0].textNodes(), ["<img src=x onerror=alert(1)>"]);
  assert.equal(link.find("bdi")[0].children.length, 1);
  const line = link.find("span").find((node) => node.className === "tag-line")!;
  assert.deepEqual(line.find("bdi").map((node) => node.textNodes()), [[title]]);
  assert.equal(stageOf(host).find("img").length, 0);
  assert.equal(stageOf(host).find("b").length, 0);
  assert.equal(host.find("script").length, 0);
  assert.equal(link.getAttribute("aria-label")?.includes(title), true);
});

test("positions are set through the CSSOM and no element anywhere in the stage carries a style attribute", () => {
  const { host } = open();
  const all = (node: TestElement): TestElement[] => [node, ...node.children.flatMap((child) => (child instanceof TestElement ? all(child) : []))];
  for (const node of all(stageOf(host))) assert.equal(node.attributes.has("style"), false, node.tag);
  for (const link of tags(host)) assert.match(link.style.transform, /^translate\(-?[\d.]+px, -?[\d.]+px\) translate\(-50%, -100%\)$/);
  for (const thing of byClass(host, "div", "floor-instruments")[0].find("button").filter((node) => !node.hidden)) {
    assert.match(thing.style.transform, /translate/);
    assert.match(thing.style.width, /^[\d.]+px$/);
  }
  for (const file of ["floor.ts", "floorstage.ts", "floormap.ts", "floorpopup.ts", "floordetails.ts", "floorchip.ts", "../floordraw.ts", "../floorscene.ts", "../floornav.ts", "../floorcamera.ts"]) {
    const source = readFileSync(new URL(file, import.meta.url), "utf8");
    assert.doesNotMatch(source, /innerHTML|outerHTML|insertAdjacentHTML|document\.write|setAttribute\("style"|cssText|\.style\.(?!transform|maxWidth|width|height)/, file);
  }
});

test("the cone carries the whole Inbox count as its name and a badge, and says nothing waits when nothing does", () => {
  const h = open({ runs: [run("r1", "dinesh", { approvals: [approval("a1")] }), run("r2", "ghost", { approvals: [approval("a2")] })], tasks: [task("t1", { state: "verified" })], goals: [goal("g1", { state: "proposed" })] });
  const cone = thingOf(h.host, "cone");
  const badge = cone.find("span").find((node) => node.className === "thing-badge")!;
  assert.equal(cone.getAttribute("aria-label"), "Needs you: 4 waiting");
  assert.equal(cone.getAttribute("data-waiting"), "true");
  assert.equal(badge.hidden, false);
  assert.equal(badge.getAttribute("data-count"), "4");
  assert.equal(h.store.waitingCount, 4);
  reload(h, [], []);
  assert.equal(cone.getAttribute("aria-label"), "Needs you: nothing waiting");
  assert.equal(cone.getAttribute("data-waiting"), "false");
  assert.equal(badge.hidden, true);
});

test("the stage draws once for the first view and then only when something it draws changes", () => {
  const h = open({ runs: [run("r1", "carla")], tasks: [task("t1", { title: "Page it", persona_id: "carla", run_id: "r1", state: "active" })] });
  assert.equal(h.t.frames.length, 1, "one frame is asked for");
  assert.equal(drawn(h), 0);
  h.t.flush();
  assert.equal(drawn(h), 1);
  assert.equal(h.t.frames.length, 0);

  h.store.appendLive("r1", "another");
  h.store.appendLive("r1", " word");
  assert.equal(h.t.frames.length, 0, "a streamed delta that changes no state asks for nothing");
  reload(h, [run("r1", "carla")], [task("t1", { title: "Page it better", persona_id: "carla", run_id: "r1", state: "active" })]);
  assert.equal(h.t.frames.length, 0, "a new title changes the tag's words, and the canvas draws no words");
  h.t.flush();
  assert.equal(drawn(h), 1);

  reload(h, [run("r1", "carla"), run("r2", "dinesh")], [task("t1", { title: "Page it", persona_id: "carla", run_id: "r1", state: "active" })]);
  assert.equal(h.t.frames.length, 1, "a desk's state changed");
  h.t.flush();
  assert.equal(drawn(h), 2);
});

test("the stage redraws when the theme changes, when the window is resized and when the pixel ratio changes, and not for a change that did not happen", () => {
  const h = open();
  h.t.flush();
  assert.equal(drawn(h), 1);
  h.t.changed();
  assert.equal(h.t.frames.length, 0, "nothing changed, nothing is drawn");

  h.t.state.dark = false;
  h.t.changed();
  assert.equal(h.t.frames.length, 1);
  h.t.flush();
  assert.equal(drawn(h), 2);

  h.t.state.width = 640;
  h.t.changed();
  h.t.flush();
  assert.equal(drawn(h), 3);
  assert.equal(canvasOf(h.host).width, 640);

  h.t.state.dpr = 2;
  h.t.changed();
  h.t.flush();
  assert.equal(drawn(h), 4);
  assert.equal(canvasOf(h.host).width, 1280);
  assert.equal(canvasOf(h.host).height, 1400);
});

test("several changes before the next frame make one frame and one draw", () => {
  const h = open();
  h.t.flush();
  h.t.state.dark = false;
  h.t.changed();
  h.t.state.width = 700;
  h.t.changed();
  reload(h, [run("r1", "carla")], [task("t1", { persona_id: "carla", run_id: "r1", state: "active" })]);
  assert.equal(h.t.frames.length, 1);
  h.t.flush();
  assert.equal(drawn(h), 2);
});

test("the camera is part of what makes the stage redraw: a new camera draws, the same camera does not", () => {
  const h = open();
  h.t.flush();
  assert.equal(drawn(h), 1);
  press(h.host, "0");
  assert.equal(h.t.frames.length, 0);
  press(h.host, "+");
  assert.equal(h.t.frames.length, 1);
  h.t.flush();
  assert.equal(drawn(h), 2);
  press(h.host, "0");
  assert.equal(h.t.frames.length, 1);
  h.t.flush();
  assert.equal(drawn(h), 3);
  press(h.host, "0");
  assert.equal(h.t.frames.length, 0);
});

test("nothing is drawn or laid out while the List is showing, and the Map draws when it is chosen", () => {
  const h = open({ narrow: true });
  assert.equal(h.t.frames.length, 0);
  assert.equal(tags(h.host).length, 0);
  click(showMap(h.host));
  assert.equal(h.t.frames.length, 1);
  assert.equal(tags(h.host).length, 15);
  h.t.flush();
  assert.equal(drawn(h), 1);
  click(menuItem(h.host, "Show the list"));
  h.t.state.dark = false;
  h.t.changed();
  assert.equal(h.t.frames.length, 0, "a hidden stage is not redrawn");
});

test("the level of detail follows the stage: dots at 375 pixels, pills in a window, and a needs-you desk keeps its name", () => {
  const narrow = open({ width: 375, height: 337, runs: [run("r1", "dinesh", { approvals: [approval("a1")] })] });
  assert.equal(stageOf(narrow.host).dataset.lod, "dot");
  const levels = new Map(tags(narrow.host).map((link) => [link.id, link.getAttribute("data-level")]));
  assert.equal(levels.get("tag-dinesh"), "pill");
  assert.equal(levels.get("tag-carla"), "dot");
  const wide = open({ width: 1440, height: 900 });
  assert.equal(stageOf(wide.host).dataset.lod, "pill");
  wide.t.state.width = 375;
  wide.t.state.height = 337;
  wide.t.changed();
  assert.equal(stageOf(wide.host).dataset.lod, "dot");
});

test("a tag is positioned inside the stage, and the same links are reused when only the layout changes", () => {
  const h = open();
  const before = tags(h.host);
  const x = (link: TestElement) => Number(link.style.transform.match(/translate\((-?[\d.]+)px/)![1]);
  h.t.state.width = 500;
  h.t.changed();
  const after = tags(h.host);
  assert.deepEqual(after.map((link) => link.id), before.map((link) => link.id));
  assert.ok(after.every((link, i) => link === before[i]), "the elements are the same");
  for (const link of after) assert.ok(x(link) >= 28 && x(link) <= 500 - 28);
});

test("a tag keeps the keyboard focus when its words change", () => {
  const h = open({ runs: [run("r1", "carla")], tasks: [task("t1", { title: "Build the beta module", persona_id: "carla", run_id: "r1", state: "active" })] });
  const link = tags(h.host).find((candidate) => candidate.id === "tag-carla")!;
  link.focus();
  assert.equal(fake.activeElement, link);
  reload(h, [run("r1", "carla")], [task("t1", { title: "Build the beta module", persona_id: "carla", run_id: "r1", state: "verifying" })]);
  assert.equal(fake.activeElement?.id, "tag-carla");
  assert.ok(stageOf(h.host).contains(fake.activeElement));
});

test("the Map and the List agree: the same people, states, words and links, and a persona with no desk is in the List only", () => {
  const extra = [1, 2, 3].map((n) => ({ id: `new-${n}`, name: `New ${n}`, role: "builder" }));
  const h = open({
    personas: [...roster, ...extra],
    runs: [run("r1", "carla"), run("r2", "dinesh", { approvals: [approval("a1")] })],
    tasks: [task("t1", { title: "Page it", persona_id: "carla", run_id: "r1", state: "active" }), task("t2", { title: "Check it", persona_id: "gwart", state: "verifying" })],
  });
  const rows = h.host.find("tr").filter((row) => row.getAttribute("data-state") !== null);
  assert.equal(rows.length, 18);
  const rowOf = (id: string) => rows.find((row) => row.find("a")[0].getAttribute("href") === `#/team/${id}`)!;
  const mapped = tags(h.host);
  assert.equal(mapped.length, 16, "the second and the third stranger have no desk to sit at");
  assert.equal(mapped.some((link) => link.id === "tag-new-3"), false);
  for (const link of mapped) {
    const id = link.id.slice("tag-".length);
    const row = rowOf(id);
    assert.equal(link.getAttribute("data-state"), row.getAttribute("data-state"), id);
    assert.deepEqual(link.find("bdi")[0].textNodes(), row.find("a")[0].find("bdi")[0].textNodes(), id);
    const line = link.find("span").find((node) => node.className === "tag-line")!.textContent;
    const listed = row.find("td").find((cell) => cell.className === "line")!.textContent;
    assert.equal(line, listed, id);
    assert.equal(link.find("span").find((node) => node.className === "tag-state")!.textContent, row.find("span").find((chip) => chip.className === "chip")!.textContent.trim(), id);
  }
  assert.deepEqual([rowOf("new-3").find("td")[0].textContent, rowOf("new-3").find("td")[1].textContent], ["builder", "No desk"]);
  assert.equal(thingOf(h.host, "cone").getAttribute("aria-label"), `Needs you: ${h.store.waitingCount} waiting`);
});

test("a hidden List is still complete: every persona is in it while the Map is showing", () => {
  const { host } = open();
  assert.equal(listBox(host).hidden, true);
  assert.equal(host.find("tr").filter((row) => row.getAttribute("data-state") !== null).length, 15);
});

test("leaving the page stops watching the stage, the close-up and the store, so nothing is drawn after it", () => {
  const h = open();
  h.t.flush();
  assert.equal(h.t.watchers.size, 2);
  h.stop();
  assert.equal(h.t.watchers.size, 0);
  reload(h, [run("r1", "dinesh")], [task("t1", { persona_id: "dinesh", run_id: "r1", state: "active" })]);
  assert.equal(h.t.frames.length, 0);
});

test("a canvas with no 2D context is tolerated: nothing throws, the Map gives way to the List and the Map button says it cannot be used", () => {
  const t = testStage(fake);
  const env = { ...t.env, canvas: () => new TestElement("canvas", fake) as unknown as HTMLCanvasElement };
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([]), ...empty });
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, env);
  assert.equal(mapBox(host).hidden, false);
  assert.doesNotThrow(() => t.flush());
  assert.equal(mapBox(host).hidden, true);
  assert.equal(listBox(host).hidden, false);
  assert.equal(showMap(host).getAttribute("disabled"), "");
  assert.equal(t.prefs.get().floorView, "automatic", "the owner's choice is not overwritten");
  reload({ t, store, host, stop: () => {} }, [run("r1", "carla")], []);
  assert.equal(t.frames.length, 0, "a stage that cannot draw asks for nothing more");
});

test("a drawer that cannot make an offscreen 2D canvas is caught the same way: the Map gives way to the List and nothing is thrown", () => {
  const t = testStage(fake);
  let made = 0;
  const env = { ...t.env, canvas: (width: number, height: number) => (made++ === 0 ? t.env.canvas(width, height) : (Object.assign(new TestElement("canvas", fake), { getContext: () => null }) as unknown as HTMLCanvasElement)) };
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([]), ...empty });
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, env);
  assert.doesNotThrow(() => t.flush());
  assert.equal(t.draws.length, 0);
  assert.equal(mapBox(host).hidden, true);
  assert.equal(listBox(host).hidden, false);
  assert.equal(showMap(host).getAttribute("disabled"), "");
});

test("the loading and failed states show no map, and the first view after them draws", () => {
  const t = testStage(fake);
  const store = new Store();
  store.setPersonas(roster);
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, t.env);
  assert.equal(mapBox(host).hidden, true);
  assert.equal(t.frames.length, 0);
  store.load(deskOf([]), null, { board: boardOf([]), ...empty });
  assert.equal(mapBox(host).hidden, false);
  assert.equal(t.frames.length, 1);
});

test("an empty roster shows no map either", () => {
  const { host, t } = open({ personas: [] });
  assert.equal(mapBox(host).hidden, true);
  assert.equal(t.frames.length, 0);
});

type Box = { l: number; r: number; t: number; b: number };

function boxOf(link: TestElement): Box {
  const at = link.style.transform.match(/translate\((-?[\d.]+)px, (-?[\d.]+)px\)/)!;
  const width = link.offsetWidth;
  const height = link.offsetHeight;
  const x = Number(at[1]);
  const y = Number(at[2]);
  return { l: x - width / 2, r: x + width / 2, t: y - height, b: y };
}

test("every tag lies wholly inside the stage at 1440, 800, 375 and 320 by 480, however near the edge its desk is", () => {
  for (const [width, height] of [[1086, 682], [782, 600], [341, 336], [288, 288]]) {
    const h = open({
      width,
      height,
      runs: [run("r1", "erlich", { approvals: [approval("a1")] }), run("r2", "gilfoyle", { approvals: [approval("a2")] }), run("r3", "laflamme", { approvals: [approval("a3")] }), run("r4", "dinesh", { approvals: [approval("a4")] })],
      tasks: [task("t1", { persona_id: "gwart", state: "frozen", attention: "frozen", frozen: "safety stop" }), task("t2", { persona_id: "monica", state: "frozen", attention: "frozen", frozen: "safety stop" })],
    });
    const links = tags(h.host);
    assert.equal(links.length, 15);
    for (const link of links) {
      const box = boxOf(link);
      assert.ok(box.l >= 0 && box.r <= width && box.t >= 0 && box.b <= height, `${link.id} at ${width}x${height}: ${JSON.stringify(box)}`);
    }
    assert.ok(tags(h.host).some((link) => link.getAttribute("data-level") === "pill"));
  }
});

test("the stage is measured by its client box, so the canvas backing store is exactly the client size times the pixel ratio", () => {
  assert.deepEqual(clientSize({ clientWidth: 1086, clientHeight: 682 }), { width: 1086, height: 682 });
  for (const [dpr, width, height] of [[1, 1086, 682], [1.5, 1629, 1023], [2, 2172, 1364]]) {
    const h = open({ width: 1086, height: 682 });
    h.t.state.dpr = dpr;
    h.t.changed();
    h.t.flush();
    assert.equal(canvasOf(h.host).width, width, `width at ${dpr}`);
    assert.equal(canvasOf(h.host).height, height, `height at ${dpr}`);
  }
  const source = readFileSync(new URL("./floorstage.ts", import.meta.url), "utf8");
  assert.match(source, /measure: clientSize/);
  assert.doesNotMatch(source, /getBoundingClientRect/);
});

type Listener = () => void;

function stubWindow() {
  const lists: { media: string; listeners: Set<Listener> }[] = [];
  const stub = {
    devicePixelRatio: 2,
    matchMedia: (media: string) => {
      const list = { media, listeners: new Set<Listener>() };
      lists.push(list);
      return { get matches() { return media.includes("prefers-reduced-motion") ? stub.reducedMotion : false; }, media, addEventListener: (_type: string, listener: Listener) => void list.listeners.add(listener), removeEventListener: (_type: string, listener: Listener) => void list.listeners.delete(listener) };
    },
    requestAnimationFrame: () => 0,
    reducedMotion: false,
    timeouts: [] as { ms: number; run: () => void; cleared: boolean }[],
    setTimeout: (run: () => void, ms: number) => {
      stub.timeouts.push({ ms, run, cleared: false });
      return stub.timeouts.length - 1;
    },
    clearTimeout: (id: number) => void (stub.timeouts[id].cleared = true),
  };
  const globals = globalThis as unknown as { window?: unknown; ResizeObserver?: unknown };
  const before = { window: globals.window, observer: globals.ResizeObserver };
  const observed = { disconnected: 0 };
  const documentListeners = new Set<Listener>();
  const page = document as unknown as Record<string, unknown>;
  page.visibilityState = "visible";
  page.addEventListener = (type: string, listener: Listener) => void (type === "visibilitychange" && documentListeners.add(listener));
  page.removeEventListener = (type: string, listener: Listener) => void (type === "visibilitychange" && documentListeners.delete(listener));
  globals.window = stub;
  globals.ResizeObserver = class {
    observe() {}
    disconnect() {
      observed.disconnected++;
    }
  };
  return {
    stub,
    lists,
    observed,
    documentListeners,
    restore: () => {
      delete page.visibilityState;
      delete page.addEventListener;
      delete page.removeEventListener;
      globals.window = before.window;
      globals.ResizeObserver = before.observer;
    },
  };
}

test("the browser's environment measures the client box, not the border box, and redraws when the pixel ratio changes", () => {
  const win = stubWindow();
  try {
    const env = browserEnv();
    assert.deepEqual(env.measure({ clientWidth: 1086, clientHeight: 682, getBoundingClientRect: () => ({ width: 1088, height: 684 }) } as unknown as HTMLElement), { width: 1086, height: 682 });
    assert.equal(env.ratio(), 2);
    win.stub.devicePixelRatio = 3;
    assert.equal(env.ratio(), 2, "the ratio is capped at 2");
    win.stub.devicePixelRatio = 2;
    let changes = 0;
    const stop = env.watch({} as HTMLElement, () => void changes++);
    const resolution = () => win.lists.filter((list) => list.media.startsWith("(resolution"));
    assert.deepEqual(resolution().map((list) => list.media), ["(resolution: 2dppx)"]);
    win.stub.devicePixelRatio = 1.5;
    [...resolution()[0].listeners].forEach((listener) => listener());
    assert.equal(changes, 1);
    assert.deepEqual(resolution().map((list) => list.media), ["(resolution: 2dppx)", "(resolution: 1.5dppx)"]);
    assert.equal(resolution()[0].listeners.size, 0, "the old query is let go");
    assert.equal(resolution()[1].listeners.size, 1, "the new one is armed");
    win.stub.devicePixelRatio = 1;
    [...resolution()[1].listeners].forEach((listener) => listener());
    assert.equal(changes, 2);
    assert.deepEqual(win.lists.filter((list) => list.media === "(prefers-reduced-motion: reduce)").map((list) => list.listeners.size), [1], "a change of the reduced motion setting is watched");
    assert.equal(win.documentListeners.size, 1, "a change of visibility is watched");
    [...win.documentListeners].forEach((listener) => listener());
    assert.equal(changes, 3);
    stop();
    assert.equal(win.lists.reduce((sum, list) => sum + list.listeners.size, 0), 0);
    assert.equal(win.documentListeners.size, 0);
    assert.equal(win.observed.disconnected, 1);
  } finally {
    win.restore();
  }
});

test("the browser's environment reads reduced motion and visibility as they are now, and waits and cancels through the window's timers", () => {
  const win = stubWindow();
  try {
    const env = browserEnv();
    assert.equal(env.reduced(), false);
    win.stub.reducedMotion = true;
    assert.equal(env.reduced(), true, "read when asked, not once at creation");
    win.stub.reducedMotion = false;
    assert.equal(env.reduced(), false);
    const page = document as unknown as { visibilityState: string };
    assert.equal(env.visible(), true);
    page.visibilityState = "hidden";
    assert.equal(env.visible(), false);
    page.visibilityState = "visible";
    assert.equal(env.visible(), true);
    let ran = 0;
    const cancel = env.later(83, () => void ran++);
    assert.deepEqual(win.stub.timeouts.map((timeout) => timeout.ms), [83]);
    win.stub.timeouts[0].run();
    assert.equal(ran, 1);
    cancel();
    assert.equal(win.stub.timeouts[0].cleared, true);
  } finally {
    win.restore();
  }
});

test("a lost canvas context is kept restorable, and a restored one is drawn again with a fresh drawer", () => {
  const h = open();
  h.t.flush();
  assert.equal(drawn(h), 1);
  const made = h.t.made.length;
  const canvas = host_canvas(h);
  assert.equal(canvas.fire("contextlost").defaultPrevented, true);
  assert.equal(h.t.frames.length, 0, "nothing is drawn while it is lost");
  canvas.fire("contextrestored");
  assert.equal(h.t.frames.length, 1);
  h.t.flush();
  assert.equal(drawn(h), 2);
  assert.ok(h.t.made.length > made, "the floor, the band and the atlases are made again");
});

function host_canvas(h: Harness): TestElement {
  return canvasOf(h.host);
}

test("the stage reports each draw's time to the environment, and keeps no counters or attributes of its own", () => {
  const h = open();
  h.t.flush();
  assert.deepEqual(h.t.draws, [1]);
  const source = readFileSync(new URL("./floorstage.ts", import.meta.url), "utf8");
  assert.doesNotMatch(source, /stats|dataset\.draw|data-draw/);
  assert.equal(stageOf(h.host).dataset.draws, undefined);
});

test("a tag follows its desk when the desk's state and line change: the same persona's state, name, word and line are rebuilt", () => {
  const h = open({ runs: [run("r1", "carla")], tasks: [task("t1", { title: "Build the beta module", persona_id: "carla", run_id: "r1", state: "active" })] });
  const link = (id: string) => tags(h.host).find((candidate) => candidate.id === `tag-${id}`)!;
  const line = (id: string) => link(id).find("span").find((node) => node.className === "tag-line")!.textContent;
  const word = (id: string) => link(id).find("span").find((node) => node.className === "tag-state")!.textContent;
  assert.deepEqual([link("carla").getAttribute("data-state"), word("carla"), line("carla")], ["working", "Working", "Build the beta module"]);
  assert.equal(link("gwart").getAttribute("data-state"), "idle");

  reload(h, [run("r1", "carla"), run("r2", "gwart", { approvals: [approval("a1")] })], [task("t1", { title: "Build the beta module", persona_id: "carla", run_id: "r1", state: "active" })]);
  assert.equal(link("gwart").getAttribute("data-state"), "needs_you");
  assert.match(link("gwart").getAttribute("aria-label") ?? "", /^\u2068Gwart\u2069, needs you, \u2068Bash: echo a1\u2069\. /);
  assert.equal(word("gwart"), "Needs you");
  assert.equal(line("gwart"), "Bash: echo a1");
  assert.equal(link("carla").getAttribute("data-state"), "working", "the others are untouched");

  reload(h, [run("r1", "carla"), run("r2", "gwart", { approvals: [approval("a1")] })], [task("t1", { title: "Page it", persona_id: "carla", run_id: "r1", state: "active" })]);
  assert.equal(line("carla"), "Page it");
  assert.match(link("carla").getAttribute("aria-label") ?? "", /, working, \u2068Page it\u2069\./);
  assert.equal(link("gwart").getAttribute("data-state"), "needs_you");

  reload(h, [], []);
  assert.deepEqual([link("gwart").getAttribute("data-state"), word("gwart"), line("gwart")], ["idle", "Idle", ""]);
});

test("the stage keeps its scene only while the view is the same: a desk that turns coned off, needs you or calm again is drawn as it is now", () => {
  const h = open();
  h.t.flush();
  const main = canvasOf(h.host) as TestElement & { calls: { name: string; stroke?: unknown; fill?: unknown }[] };
  const tape = () => main.calls.filter((call) => call.name === "stroke" && call.stroke === "#ffc857").length;
  const bubble = () => main.calls.filter((call) => call.name === "fillRect" && call.fill === "#FF52D9").length;
  const drawsBefore = h.t.draws.length;
  assert.deepEqual([tape(), bubble()], [0, 0]);
  reload(h, [], [task("t1", { persona_id: "gwart", state: "frozen", frozen: "safety stop", attention: "frozen" })]);
  h.t.flush();
  assert.ok(h.t.draws.length > drawsBefore, "the new state was drawn");
  const taped = tape();
  assert.ok(taped > 0, "the cone's tape is drawn once the desk is coned off");
  reload(h, [run("r1", "dinesh", { approvals: [approval("a1")] })], []);
  h.t.flush();
  assert.equal(tape(), taped, "the tape is gone with the state");
  assert.ok(bubble() > 0, "and the new desk's bubble is drawn");
  const bubbled = bubble();
  const draws = h.t.draws.length;
  reload(h, [], []);
  h.t.flush();
  assert.ok(h.t.draws.length > draws);
  assert.equal(bubble(), bubbled, "calm again draws no bubble");
});
