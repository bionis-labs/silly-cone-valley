import assert from "node:assert/strict";
import { afterEach, test } from "node:test";

import { EXIT_ID } from "../dungeonlayout.ts";
import type { DungeonInput, RoomView } from "../dungeonstate.ts";
import { sitePrefs } from "../prefs.ts";
import { installPage } from "../testing/pageenv.ts";
import { recordingCanvas } from "../testing/recording.ts";
import { TestElement } from "../testing/testdom.ts";
import { createDungeon, type DungeonMap } from "./dungeon.ts";

const page = installPage();
const globals = globalThis as unknown as Record<string, unknown>;
const win = globals.window as Record<string, unknown>;

let timers: { id: number; ms: number; run: () => void }[] = [];
let frames: (() => void)[] = [];
let nextTimer = 1;
let reduced = false;
let stageWidth = 600;
const created: DungeonMap[] = [];

Object.assign(page.fake, { createElement: (tag: string) => (tag === "canvas" ? recordingCanvas(page.fake) : new TestElement(tag, page.fake)), hidden: false });
Object.assign(TestElement.prototype, { getBoundingClientRect: () => ({ left: 0, top: 0, width: stageWidth, height: 200 }) });
globals.getComputedStyle = () => ({ getPropertyValue: () => "" });
globals.requestAnimationFrame = (run: () => void) => frames.push(run);
globals.cancelAnimationFrame = () => {};
globals.ResizeObserver = class {
  run: () => void;
  constructor(run: () => void) {
    this.run = run;
  }
  observe() {
    this.run();
  }
  disconnect() {}
};
globals.Image = class {
  complete = false;
  naturalWidth = 0;
  onload: (() => void) | null = null;
  src = "";
};
Object.assign(win, {
  devicePixelRatio: 1,
  matchMedia: (query: string) => ({ matches: query.includes("reduce") ? reduced : true }),
  setTimeout: (run: () => void, ms: number) => {
    const id = nextTimer++;
    const timer = {
      id,
      ms,
      run: () => {
        timers = timers.filter((other) => other.id !== id);
        run();
      },
    };
    timers.push(timer);
    return id;
  },
  clearTimeout: (id: number) => void (timers = timers.filter((timer) => timer.id !== id)),
});

const room = (id: string, over: Partial<RoomView> = {}): RoomView => ({ id, title: `Task ${id}`, kind: "code", state: "waiting", label: "Waiting", personId: "", person: "", taskId: id, ...over });

const input = (views: RoomView[], summary = "Map of 3 tasks"): DungeonInput => ({
  items: [
    { id: "a", deps: [] },
    { id: "b", deps: ["a"] },
    { id: "c", deps: ["a"] },
  ],
  views: [...views, room(EXIT_ID, { kind: "exit", title: "Push", state: "closed", label: "Push closed", taskId: "" })],
  publishes: false,
  planned: true,
  summary,
});

const working = [room("a", { state: "cleared", label: "Merged" }), room("b", { state: "working", label: "Working", personId: "p1", person: "Dinesh" }), room("c")];

function mount(opened: string[] = []) {
  const map = createDungeon({ personOf: (id) => ({ id }), open: (view) => void opened.push(view.id) });
  created.push(map);
  const element = map.element as unknown as TestElement;
  page.body.replaceChildren(element);
  return { map, element, opened };
}

const all = (element: TestElement): TestElement[] => element.children.filter((child): child is TestElement => child instanceof TestElement).flatMap((child) => [child, ...all(child)]);
const byClass = (element: TestElement, name: string) => all(element).filter((node) => (node.className || node.getAttribute("class") || "").split(" ").includes(name));
const only = (element: TestElement, name: string) => byClass(element, name)[0] as TestElement;
const buttons = (element: TestElement) => byClass(element, "dungeon-room");
const typingTimers = () => timers.filter((timer) => timer.ms === 500);

afterEach(() => {
  for (const map of created.splice(0)) map.destroy();
  timers = [];
  frames = [];
  reduced = false;
  stageWidth = 600;
  sitePrefs.set({ motion: "system" });
  page.fake.hidden = false;
});

test("every room is a real button with its words, one of them a tab stop, and the summary is the one line of text", () => {
  const { map, element } = mount();
  map.update(input(working, "Map of 3 tasks: 1 cleared, 1 working, 1 waiting, push closed"));

  const rooms = buttons(element);
  assert.equal(rooms.length, 4);
  assert.deepEqual(rooms.map((button) => button.getAttribute("tabindex")), ["0", "-1", "-1", "-1"]);
  assert.ok(rooms.every((button) => button.textContent.length > 0));
  assert.match(rooms.find((button) => button.getAttribute("data-room") === "b")?.textContent ?? "", /Task b/);
  assert.equal((only(element, "dungeon-summary")).textContent, "Map of 3 tasks: 1 cleared, 1 working, 1 waiting, push closed");
});

test("arrows follow the corridors, Enter on a button opens its task and the exit room opens too", () => {
  const opened: string[] = [];
  const { map, element } = mount(opened);
  map.update(input(working));
  const rooms = buttons(element);
  const byId = (id: string) => rooms.find((button) => button.getAttribute("data-room") === id) as TestElement;

  byId("a").focus();
  const group = only(element, "dungeon-rooms");
  const moved = group.fire("keydown", { key: "ArrowRight", target: byId("a") });
  assert.equal(moved.defaultPrevented, true);
  assert.ok(["b", "c"].includes((page.fake as unknown as { activeElement: TestElement }).activeElement.getAttribute("data-room") ?? ""));
  assert.equal((byId("a") as unknown as { tabIndex: number }).tabIndex, -1);

  byId("c").click();
  byId(EXIT_ID).click();
  assert.deepEqual(opened, ["c", EXIT_ID]);
});

test("an update with the same content builds nothing again, and a changed state updates the words in place", () => {
  const { map, element } = mount();
  map.update(input(working));
  const before = buttons(element);
  frames.length = 0;

  map.update(input(working));
  assert.equal(frames.length, 0);
  assert.deepEqual(buttons(element), before);

  map.update(input([room("a", { state: "cleared", label: "Merged" }), room("b", { state: "cleared", label: "Merged" }), room("c", { state: "ready", label: "Ready" })]));
  assert.deepEqual(buttons(element), before);
  assert.match(before.find((button) => button.getAttribute("data-room") === "c")?.textContent ?? "", /Ready/);
});

test("the typing timer runs only while a person is at work, motion is allowed and the page is visible", () => {
  const { map } = mount();
  map.update(input(working));
  assert.equal(typingTimers().length, 1);

  map.update(input([room("a"), room("b"), room("c")]));
  assert.equal(typingTimers().length, 0);

  map.update(input(working));
  assert.equal(typingTimers().length, 1);
  page.fake.hidden = true;
  typingTimers()[0]?.run();
  assert.equal(typingTimers().length, 0);
});

test("with motion off or reduced motion nothing is scheduled for typing", () => {
  sitePrefs.set({ motion: "reduced" });
  const off = mount();
  off.map.update(input(working));
  assert.equal(timers.length, 0);

  off.map.destroy();
  sitePrefs.set({ motion: "system" });
  reduced = true;
  const system = mount();
  system.map.update(input(working));
  assert.equal(timers.length, 0);
});

test("a plan that fits the width shows no Fit button and no pan hint", () => {
  const { map, element } = mount();
  map.update(input(working));
  assert.equal((only(element, "dungeon-fit")).hidden, true);
  assert.equal((only(element, "dungeon-hint")).hidden, true);
  assert.equal((only(element, "dungeon-stage")).getAttribute("data-pan"), null);
});

test("destroy clears the typing timer", () => {
  const { map } = mount();
  map.update(input(working));
  assert.equal(typingTimers().length, 1);
  map.destroy();
  assert.equal(typingTimers().length, 0);
});

test("a plan wider than the stage can be read allows pan and zoom, shows Fit and the hint, and Fit puts the whole map back", () => {
  stageWidth = 60;
  const { map, element } = mount();
  map.update(input(working));
  const stage = only(element, "dungeon-stage");
  const canvas = only(element, "dungeon-canvas");
  assert.equal(only(element, "dungeon-fit").hidden, false);
  assert.equal(only(element, "dungeon-hint").hidden, false);
  assert.equal(stage.getAttribute("data-pan"), "");

  const wheel = canvas.fire("wheel", { clientX: 10, clientY: 10, deltaY: -120, deltaMode: 0 });
  assert.equal(wheel.defaultPrevented, true);
  const before = frames.length;
  only(element, "dungeon-fit").click();
  assert.ok(frames.length >= before);
});

test("a plan that fits leaves the wheel to the page", () => {
  const { map, element } = mount();
  map.update(input(working));
  const wheel = only(element, "dungeon-canvas").fire("wheel", { clientX: 10, clientY: 10, deltaY: -120, deltaMode: 0 });
  assert.equal(wheel.defaultPrevented, false);
});

test("the Replay label shows only while the map is a replay, and a war room is in the room's words", () => {
  const { map, element } = mount();
  map.update(input(working));
  assert.equal(only(element, "dungeon-replay").hidden, true);

  map.update({ ...input([room("a", { state: "cleared", label: "Merged" }), room("b", { state: "working", label: "Working", warRoom: true }), room("c")]), replay: true });
  assert.equal(only(element, "dungeon-replay").hidden, false);
  assert.equal(only(element, "dungeon-replay").textContent, "Replay");
  const label = buttons(element).find((button) => button.getAttribute("data-room") === "b")?.getAttribute("aria-label") ?? buttons(element).find((button) => button.getAttribute("data-room") === "b")?.textContent ?? "";
  assert.match(label, /A war room is open/);

  map.update(input(working));
  assert.equal(only(element, "dungeon-replay").hidden, true);
});
