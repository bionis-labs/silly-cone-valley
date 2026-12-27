import assert from "node:assert/strict";
import { test } from "node:test";

import { DUST_COLOURS, SPARK_COLOURS, TIMBER_COLOURS, VEILS } from "../cityfxdraw.ts";
import { SHIP_MS } from "../floorcelebrate.ts";
import { FADE_OVER_MS, MOVE_MS } from "../citymove.ts";
import { lighten } from "../colour.ts";
import { sitePrefs } from "../prefs.ts";
import { Store } from "../store.ts";
import { goal } from "../testing/floorkit.ts";
import { holdAnswer, installPage } from "../testing/pageenv.ts";
import { recordingCanvas, type Recorded } from "../testing/recording.ts";
import { TestElement } from "../testing/testdom.ts";

const page = installPage();
const made: Recorded[] = [];
let clock = 0;
let ids = 0;
const timers = new Map<number, { due: number; run: () => void }>();
let frames = new Map<number, (now: number) => void>();
let reduced = false;
let dark = false;
const schemeListeners = new Set<() => void>();
const motionListeners = new Set<() => void>();

const create = page.fake.createElement;
page.fake.createElement = (tag: string) => {
  if (tag !== "canvas") return create(tag);
  const canvas = recordingCanvas(page.fake);
  made.push(canvas);
  return canvas;
};
Object.assign(page.fake, { documentElement: new TestElement("html", page.fake), hidden: true });
Object.assign((globalThis as any).window, {
  devicePixelRatio: 1,
  matchMedia: (query: string) => {
    const [matches, listeners] = query.includes("reduced-motion") ? [reduced, motionListeners] : [dark, schemeListeners];
    return {
      matches,
      addEventListener: (_type: string, run: () => void) => listeners.add(run),
      removeEventListener: (_type: string, run: () => void) => listeners.delete(run),
    };
  },
  setTimeout: (run: () => void, delay: number) => (timers.set(++ids, { due: clock + delay, run }), ids),
  clearTimeout: (id: number) => void timers.delete(id),
});
Object.assign(globalThis, {
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  requestAnimationFrame: (run: (now: number) => void) => (frames.set(++ids, run), ids),
  cancelAnimationFrame: (id: number) => void frames.delete(id),
  Path2D: class {
    points: number[] = [];
    moveTo(x: number, y: number) {
      this.points.push(x, y);
    }
    lineTo() {}
    closePath() {}
  },
});
let slow = 0;
const SLOW = FADE_OVER_MS + 1;
performance.now = () => (clock += slow);
Date.now = () => new Date(2026, 0, 1, 12, 0, 1).getTime();
const SKY_WAIT = 599_000;
const soon = () => [...timers.values()].filter((timer) => timer.due - clock < 60_000).length;
const skyTimers = () => [...timers.values()].filter((timer) => timer.due - clock > SKY_WAIT - 60_000).length;
let resized = () => {};
(globalThis as any).ResizeObserver = class {
  constructor(run: () => void) {
    resized = run;
  }
  observe() {}
  disconnect() {}
};

function pass(ms: number) {
  for (const end = clock + ms; clock < end; ) {
    clock = Math.min(end, clock + 16);
    for (const [id, timer] of [...timers]) if (timer.due <= clock && timers.delete(id)) timer.run();
    const batch = frames;
    frames = new Map();
    for (const run of batch.values()) run(clock);
  }
}

const wire = {
  project: "p",
  name: "town",
  days: 90,
  scanned_at: "2026-01-01T00:00:00Z",
  roots: [{ id: "repo", kind: "folder", path: "repo", branch: "", truncated: false, files: Array.from({ length: 90 }, (_, i) => [`d${i % 3}/f${i}.go`, 900 + ((i * 977) % 30000), i % 40]) }],
};

const busier = { ...wire, roots: [{ ...wire.roots[0], files: wire.roots[0].files.map(([path, size]) => [path, size, 4000]) }] };

type Answer = { status: number; body: unknown };
let workAnswer: Answer = { status: 200, body: { project: "p", roots: [] } };

async function city(start = wire, store = new Store(), loaded = true) {
  let answer = start;
  let scanStatus = 200;
  page.reset({
    "/api/v1/snapshot/city-file": () => ({ status: 200, body: {} }),
    "/api/v1/snapshot/city-work": () => workAnswer,
    "/api/v1/snapshot/city": () => ({ status: scanStatus, body: answer }),
  });
  if (loaded && store.capabilities.length === 0) store.setCapabilities(["snapshot.city"]);
  made.length = 0;
  timers.clear();
  frames.clear();
  const { mountCity } = await import("./city.ts");
  const host = new TestElement("div", page.fake);
  page.body.append(host);
  const leave = mountCity(host as unknown as HTMLElement, store, "p");
  await page.settle();
  const shown = host.querySelector("canvas") as unknown as Recorded & { box: unknown };
  const still = made.find((canvas) => canvas !== (shown as unknown))!;
  const stage = host.find("section")[0];
  Object.assign(stage, { box: { x: 0, y: 0, left: 0, top: 0, width: 1100, height: 800 } });
  resized();
  pass(48);
  const paints = () => {
    const starts = still.calls.flatMap((call, i) => (call.name === "clearRect" ? [i] : []));
    return starts.map((from, i) => still.calls.slice(from, starts[i + 1]).length);
  };
  const lastPicture = () => shown.calls.slice(shown.calls.findLastIndex((call) => call.name === "clearRect"));
  const picture = () => JSON.stringify(still.calls.slice(still.calls.findLastIndex((call) => call.name === "clearRect")).map((call) => [call.name, call.args]));
  const rescan = async (next: typeof wire) => {
    answer = next;
    host.find("button").find((button) => button.textContent === "Scan again")!.click();
    await page.settle();
  };
  const opened = () => page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/city-file")).map((call) => new URLSearchParams(call.path.split("?")[1]).get("path"));
  const pick = async (at: [number, number]) => {
    const before = opened().length;
    click(shown, at);
    await page.settle();
    pass(48);
    return opened()[before] ?? null;
  };
  const disk = (next: typeof wire, status = 200) => {
    answer = next;
    scanStatus = status;
  };
  return { shown, host, leave, paints, lastPicture, picture, rescan, opened, pick, stage, disk };
}

const pointer = (x: number, button = 0) => ({ clientX: x, clientY: 400, button, pointerId: 1, ctrlKey: false });
const copy = (calls: Recorded["calls"]) => calls.find((call) => call.name === "drawImage")!.args.slice(1) as number[];
const words = (calls: Recorded["calls"]) => JSON.stringify(calls.filter((call) => call.name === "fillRect").map((call) => call.args));

for (const still of [false, true]) {
  test(`a pan of ten moves repaints the buildings once, 120 ms after the last move, motion ${still ? "off" : "on"}`, async () => {
    reduced = still;
    const { shown, leave, paints, lastPicture } = await city();
    shown.fire("wheel", { clientX: 550, clientY: 400, deltaY: -600, deltaMode: 0 });
    pass(400);
    const before = paints().length;
    const labels = words(lastPicture());
    shown.fire("pointerdown", pointer(500));
    for (let move = 1; move <= 10; move++) {
      shown.fire("pointermove", pointer(500 + move * 10));
      pass(64);
    }
    shown.fire("pointerup", pointer(600));
    assert.equal(paints().length, before);
    const [x, y, w, h] = copy(lastPicture());
    assert.ok(x > 50 && Math.abs(y) < 1, `${x},${y}`);
    assert.deepEqual([w, h], [1100, 800]);
    assert.notEqual(words(lastPicture()), labels);
    pass(40);
    assert.equal(paints().length, before);
    pass(48);
    assert.equal(paints().length, before + 1);
    assert.deepEqual(copy(lastPicture()), [0, 0]);
    pass(400);
    assert.equal(paints().length, before + 1);
    assert.equal(timers.size + frames.size, 0);
    leave();
  });
}

test("a zoom shows the cached picture scaled until it has been still", async () => {
  const { shown, leave, paints, lastPicture } = await city();
  const before = paints().length;
  shown.fire("keydown", { key: "+" });
  pass(32);
  assert.equal(paints().length, before);
  const [x, y, w, h] = copy(lastPicture());
  assert.ok(x < 0 && y < 0, `${x},${y}`);
  assert.ok(Math.abs(w - 1100 * 1.4) < 0.01 && Math.abs(h - 800 * 1.4) < 0.01, `${w},${h}`);
  pass(160);
  assert.equal(paints().length, before + 1);
  leave();
});

test("leaving the page cancels the repaint", async () => {
  const { shown, leave, paints } = await city();
  shown.fire("keydown", { key: "+" });
  pass(32);
  const before = paints().length;
  leave();
  pass(400);
  assert.equal(paints().length, before);
  assert.equal(timers.size + frames.size, 0);
});

test("an animated turn draws rough pictures and one full one when it settles", async () => {
  reduced = false;
  const { shown, leave, paints } = await city();
  const before = paints().length;
  const full = paints().at(-1)!;
  shown.fire("keydown", { key: "e" });
  pass(600);
  const turned = paints().slice(before);
  const rough = turned.slice(0, -1);
  assert.ok(rough.length >= 3 && turned.length <= 8, `${turned}`);
  assert.ok(rough.every((calls) => calls < full * 0.6), `${turned} of ${full}`);
  assert.ok(turned.at(-1)! > full * 0.8, `${turned} of ${full}`);
  assert.equal(timers.size + frames.size, 0);
  leave();
});

test("a dragged turn is rough until it settles", async () => {
  const { shown, leave, paints } = await city();
  const before = paints().length;
  const full = paints().at(-1)!;
  shown.fire("pointerdown", pointer(500, 2));
  for (let move = 1; move <= 5; move++) {
    shown.fire("pointermove", pointer(500 + move * 30, 2));
    pass(48);
  }
  pass(400);
  assert.ok(paints().slice(before).every((calls) => calls < full * 0.6), `${paints().slice(before)}`);
  shown.fire("pointerup", pointer(650, 2));
  pass(600);
  assert.ok(paints().at(-1)! > full * 0.8, `${paints().slice(before)}`);
  assert.equal(paints().slice(before).filter((calls) => calls >= full * 0.6).length, 1);
  leave();
});

test("with motion off a turn is one full paint", async () => {
  reduced = true;
  const { shown, leave, paints } = await city();
  const before = paints().length;
  const full = paints().at(-1)!;
  shown.fire("keydown", { key: "e" });
  pass(400);
  assert.equal(paints().length, before + 1);
  assert.ok(paints().at(-1)! > full * 0.8);
  leave();
});

function expire(ms: number) {
  clock += ms;
  for (const [id, timer] of [...timers]) if (timer.due <= clock && timers.delete(id)) timer.run();
}

test("a rescan with other churn at fit paints the new city once", async () => {
  dark = true;
  const { leave, paints, picture, rescan } = await city();
  const before = paints().length;
  const old = picture();
  await rescan(busier);
  pass(400);
  assert.equal(paints().length, before + 1);
  assert.notEqual(picture(), old);
  leave();
  dark = false;
});

test("a rescan 32 ms after a zoom paints the new city", async () => {
  dark = true;
  const first = await city(busier);
  first.shown.fire("keydown", { key: "+" });
  pass(400);
  const wanted = first.picture();
  first.leave();

  const { shown, leave, picture, rescan } = await city();
  shown.fire("keydown", { key: "+" });
  pass(32);
  await rescan(busier);
  pass(400);
  assert.equal(picture(), wanted);
  leave();
  dark = false;
});

function click(shown: Recorded, at: [number, number]) {
  const event = { clientX: at[0], clientY: at[1], button: 0, pointerId: 1, ctrlKey: false };
  shown.fire("pointerdown", event);
  shown.fire("pointerup", event);
}

const spots: [number, number][] = [];
for (let x = 200; x <= 900; x += 70) for (let y = 200; y <= 600; y += 50) spots.push([x, y]);

async function movedPoint() {
  const { shown, leave, pick } = await city();
  const was: (string | null)[] = [];
  for (const at of spots) was.push(await pick(at));
  shown.fire("keydown", { key: "+" });
  pass(400);
  for (const [i, at] of spots.entries()) {
    const now = await pick(at);
    if (now !== null && was[i] !== null && now !== was[i]) {
      leave();
      return { at, path: now };
    }
  }
  assert.fail("no spot changes building with the zoom");
}

for (const [when, delay] of [["while the picture is stale", 32], ["after the timer and before the repaint", 120]] as const) {
  test(`a click ${when} opens the building that is there now`, async () => {
    const { at, path } = await movedPoint();
    const { shown, leave, opened } = await city();
    shown.fire("keydown", { key: "+" });
    pass(32);
    expire(delay - 32);
    click(shown, at);
    await page.settle();
    assert.deepEqual(opened(), [path]);
    leave();
  });
}

test("a drag begun during an animated turn ends on the quarter turn", async () => {
  reduced = false;
  const run = async (wait: number) => {
    const { shown, leave, picture } = await city();
    shown.fire("keydown", { key: "+" });
    pass(400);
    shown.fire("keydown", { key: "e" });
    pass(wait);
    shown.fire("pointerdown", pointer(500));
    pass(400);
    shown.fire("pointermove", pointer(560));
    shown.fire("pointerup", pointer(560));
    pass(600);
    const result = picture();
    leave();
    return result;
  };
  assert.equal(await run(64), await run(600));
});

const grown = { ...wire, roots: [{ ...wire.roots[0], files: [...wire.roots[0].files, ...Array.from({ length: 30 }, (_, i) => [`d3/new${i}.go`, 40000, 0])] }] };

async function moving(motionOff = false) {
  reduced = motionOff;
  Object.assign(page.fake, { hidden: false });
  const town = await city();
  return { ...town, leave: () => (town.leave(), Object.assign(page.fake, { hidden: true }), (slow = 0), (reduced = false)) };
}

async function selectOne(town: Awaited<ReturnType<typeof city>>) {
  for (const at of spots) {
    const path = await town.pick(at);
    if (path !== null) return path;
  }
  assert.fail("no building to select");
}

async function selectedAfterEnter(town: Awaited<ReturnType<typeof city>>) {
  const before = town.opened().length;
  town.shown.fire("keydown", { key: "Enter" });
  await page.settle();
  return town.opened()[before] ?? null;
}

function assertStopped(town: Awaited<ReturnType<typeof city>>) {
  const before = town.paints().length;
  pass(200);
  assert.equal(town.paints().length, before);
  assert.equal(soon(), 0);
}

async function arrived() {
  const town = await moving(true);
  await town.rescan(grown);
  pass(400);
  const picture = town.picture();
  town.leave();
  return picture;
}

test("with motion off a rescan is there at once and keeps the selection on its path", async () => {
  const town = await moving(true);
  const path = await selectOne(town);
  const before = town.paints().length;
  await town.rescan(grown);
  pass(48);
  assert.equal(town.paints().length, before + 1);
  assert.equal(frames.size, 0);
  assert.equal(await selectedAfterEnter(town), path);
  town.leave();
});

test("a rescan slides the buildings and stops within the move time", async () => {
  const wanted = await arrived();
  const town = await moving();
  const before = town.paints().length;
  const full = town.paints().at(-1)!;
  await town.rescan(grown);
  pass(MOVE_MS + 48);
  const slid = town.paints().slice(before);
  assert.ok(slid.length >= 10 && slid.length <= 20, `${slid.length}`);
  assert.ok(slid.slice(0, -1).every((calls) => calls < full), `${slid} of ${full}`);
  assertStopped(town);
  assert.equal(town.picture(), wanted);
  town.leave();
});

test("a rescan of a slow city paints it once and fades the old picture over it", async () => {
  const town = await moving();
  slow = SLOW;
  town.shown.fire("wheel", { clientX: 550, clientY: 400, deltaY: -1, deltaMode: 0 });
  pass(400);
  slow = 0;
  const before = town.paints().length;
  await town.rescan(grown);
  pass(100);
  const faded = town.lastPicture().filter((call) => call.name === "drawImage");
  assert.equal(faded.length, 2);
  assert.ok(Number(faded[1].alpha) > 0 && Number(faded[1].alpha) < 1, `${faded[1].alpha}`);
  pass(MOVE_MS);
  assert.equal(town.paints().length, before + 1);
  assert.equal(town.lastPicture().filter((call) => call.name === "drawImage").length, 1);
  assertStopped(town);
  town.leave();
});

type Town = Awaited<ReturnType<typeof city>>;

const drawn = (town: Town) => town.lastPicture().filter((call) => call.name === "drawImage").length;
const button = (town: Town, label: string) => town.host.find("button").find((node) => node.textContent === label || node.getAttribute("aria-label") === label)!;

async function rescanned(fade: boolean) {
  const town = await moving();
  if (fade) {
    slow = SLOW;
    town.shown.fire("wheel", { clientX: 550, clientY: 400, deltaY: -1, deltaMode: 0 });
    pass(400);
    slow = 0;
  }
  await town.rescan(grown);
  return town;
}

function hide() {
  Object.assign(page.fake, { hidden: true });
  for (const listener of page.documentListeners.get("visibilitychange") ?? []) listener({});
}

const inputs: { name: string; atOnce?: boolean; act: (town: Town) => unknown }[] = [
  { name: "a zoom key", act: (town) => town.shown.fire("keydown", { key: "+" }) },
  { name: "a wheel", act: (town) => town.shown.fire("wheel", { clientX: 700, clientY: 300, deltaY: -600, deltaMode: 0 }) },
  { name: "a change to the night theme", act: () => sitePrefs.set({ theme: "night" }) },
  { name: "a resize", act: (town) => (Object.assign(town.stage, { box: { x: 0, y: 0, left: 0, top: 0, width: 1100, height: 801 } }), resized()) },
  { name: "hiding the page", atOnce: true, act: hide },
  { name: "switching to the list", atOnce: true, act: (town) => button(town, "Show the list").click() },
  { name: "a tool button", atOnce: true, act: (town) => button(town, "Turn right").click() },
];

for (const fade of [false, true]) {
  for (const { name, atOnce, act } of inputs) {
    test(`${name} during a ${fade ? "fade" : "slide"} ends it on the new city`, async () => {
      const seen = async (wait: number) => {
        const town = await rescanned(fade);
        pass(wait);
        act(town);
        if (!atOnce) pass(16);
        const result = { picture: town.picture(), layers: drawn(town) };
        pass(MOVE_MS + 400);
        assertStopped(town);
        town.leave();
        sitePrefs.set({ theme: "system" });
        return result;
      };
      const settled = await seen(MOVE_MS + 200);
      assert.equal(settled.layers, 1);
      assert.deepEqual(await seen(100), settled);
    });
  }
}

test("leaving the page stops listening for settings and the system theme", async () => {
  const town = await rescanned(false);
  pass(100);
  town.leave();
  const before = town.paints().length;
  sitePrefs.set({ theme: "night" });
  assert.equal(town.paints().length, before);
  assert.equal(schemeListeners.size, 0);
  sitePrefs.set({ theme: "system" });
});

test("a change of the system theme ends a fade", async () => {
  const town = await rescanned(true);
  pass(100);
  assert.equal(drawn(town), 2);
  dark = true;
  for (const run of schemeListeners) run();
  pass(16);
  assert.equal(drawn(town), 1);
  town.leave();
  dark = false;
});

for (const [name, change] of [
  ["the theme setting", () => sitePrefs.set({ theme: "night" })],
  ["the system theme", () => ((dark = true), schemeListeners.forEach((run) => run()))],
] as const) {
  test(`with motion off a change of ${name} repaints the map`, async () => {
    reduced = true;
    const town = await city();
    const before = town.picture();
    change();
    pass(48);
    assert.notEqual(town.picture(), before);
    town.leave();
    sitePrefs.set({ theme: "system" });
    reduced = false;
    dark = false;
  });
}

for (const [cost, layers] of [[66, 1], [67, 2]]) {
  test(`a city whose full paint took ${cost} ms ${layers === 1 ? "slides" : "fades"}`, async () => {
    const town = await moving();
    slow = cost;
    town.shown.fire("wheel", { clientX: 550, clientY: 400, deltaY: -1, deltaMode: 0 });
    pass(400);
    slow = 0;
    const before = town.paints().length;
    await town.rescan(grown);
    pass(100);
    assert.equal(drawn(town), layers);
    assert.equal(town.paints().length - before > 1, layers === 1);
    town.leave();
  });
}

test("a stage that changed size with the scan gets no fade", async () => {
  const town = await moving();
  slow = SLOW;
  town.shown.fire("wheel", { clientX: 550, clientY: 400, deltaY: -1, deltaMode: 0 });
  pass(400);
  slow = 0;
  Object.assign(town.stage, { box: { x: 0, y: 0, left: 0, top: 0, width: 1100, height: 801 } });
  await town.rescan(grown);
  pass(100);
  assert.equal(drawn(town), 1);
  town.leave();
});

test("a slow city scanned after an empty scan shows the map", async () => {
  const town = await moving();
  slow = SLOW;
  town.shown.fire("wheel", { clientX: 550, clientY: 400, deltaY: -1, deltaMode: 0 });
  pass(400);
  slow = 0;
  await town.rescan({ ...wire, roots: [{ ...wire.roots[0], files: [] }] });
  Object.assign(town.stage, { box: { x: 0, y: 0, left: 0, top: 0, width: 0, height: 0 } });
  resized();
  pass(48);
  Object.assign(town.stage, { box: { x: 0, y: 0, left: 0, top: 0, width: 1100, height: 800 } });
  await town.rescan(grown);
  pass(48);
  assert.doesNotMatch(town.host.textContent, /Could not scan/);
  assert.equal(town.stage.hidden, false);
  assert.equal(drawn(town), 1);
  town.leave();
});

test("the old picture is copied only for a fade", async () => {
  const copies = async (town: Town) => {
    const before = made.length;
    await town.rescan(grown);
    pass(MOVE_MS + 100);
    return made.length - before;
  };
  const slid = await moving();
  assert.equal(await copies(slid), 0);
  slid.leave();
  for (const [motionOff, list] of [[true, false], [false, true]]) {
    const town = await moving(motionOff);
    slow = SLOW;
    town.shown.fire("wheel", { clientX: 550, clientY: 400, deltaY: -1, deltaMode: 0 });
    pass(400);
    slow = 0;
    if (list) button(town, "Show the list").click();
    assert.equal(await copies(town), 0);
    town.leave();
  }
  const faded = await moving();
  slow = SLOW;
  faded.shown.fire("wheel", { clientX: 550, clientY: 400, deltaY: -1, deltaMode: 0 });
  pass(400);
  slow = 0;
  assert.equal(await copies(faded), 1);
  faded.leave();
});

test("a click during a slide opens what is at that spot in the new city", async () => {
  const still = await moving(true);
  await still.rescan(grown);
  pass(400);
  const [at, path] = await (async () => {
    for (const spot of spots) {
      const found = await still.pick(spot);
      if (found !== null) return [spot, found] as const;
    }
    assert.fail("no building to click");
  })();
  still.leave();

  const town = await moving();
  await town.rescan(grown);
  pass(100);
  assert.equal(await town.pick(at), path);
  town.leave();
});

test("another scan during a slide shows the new city", async () => {
  const wanted = await arrived();
  const town = await moving();
  await town.rescan(grown);
  pass(100);
  await town.rescan(grown);
  pass(48);
  assert.equal(town.picture(), wanted);
  assertStopped(town);
  town.leave();
});

test("switching motion off during a slide shows the new city", async () => {
  const wanted = await arrived();
  const town = await moving();
  await town.rescan(grown);
  pass(100);
  sitePrefs.set({ motion: "reduced" });
  pass(48);
  assert.equal(town.picture(), wanted);
  assertStopped(town);
  sitePrefs.set({ motion: "system" });
  town.leave();
});

for (const motionOff of [false, true]) {
  test(`a zoom at the last frame of a turn keeps the turn whole, motion ${motionOff ? "off" : "on"}`, async () => {
    reduced = motionOff;
    const want = await city();
    want.shown.fire("keydown", { key: "e" });
    pass(600);
    const wanted = want.picture();
    want.leave();

    for (let wait = motionOff ? 0 : 208; wait <= (motionOff ? 0 : 304); wait += 16) {
      const { shown, leave, picture } = await city();
      shown.fire("keydown", { key: "+" });
      pass(400);
      shown.fire("keydown", { key: "e" });
      pass(wait);
      shown.fire("keydown", { key: "-" });
      shown.fire("keydown", { key: "-" });
      pass(600);
      assert.equal(picture(), wanted, `after ${wait} ms`);
      leave();
    }
    reduced = false;
  });
}

const hamlet = { ...wire, roots: [{ ...wire.roots[0], files: [["a.go", 100, 0]] }] };
const nothing = { ...wire, roots: [{ ...wire.roots[0], files: [] as (string | number)[][] }] };

async function under(kind: string | null, motionOff = false, start: typeof wire = hamlet) {
  reduced = motionOff;
  Object.assign(page.fake, { hidden: false });
  const store = new Store();
  store.weather = { set: kind !== null, place: kind === null ? "" : "Testville", outside: kind === null ? null : { kind, temp_c: 8, place: "Testville" } };
  const town = await city(start, store);
  pass(200);
  return { ...town, store, leave: () => (town.leave(), Object.assign(page.fake, { hidden: true }), (reduced = false)) };
}

const frameCount = (town: Town) => {
  const before = town.shown.calls.filter((call) => call.name === "clearRect").length;
  pass(1000);
  return town.shown.calls.filter((call) => call.name === "clearRect").length - before;
};

test("with no weather place set only the sky's next step is waited for", async () => {
  const town = await under(null);
  assert.equal(frameCount(town), 0);
  assert.equal(frames.size, 0);
  assert.deepEqual([...timers.values()].map((timer) => Math.round((timer.due - clock) / 1000)), [598]);
  assert.equal((town.store as unknown as { weatherTimer?: number }).weatherTimer, undefined);
  town.leave();
  assert.equal(timers.size, 0);
});

test("rain, snow and cloud shadows keep the frames coming at no more than 30 a second", async () => {
  for (const kind of ["rain", "storm", "snow", "cloudy"]) {
    const town = await under(kind);
    const count = frameCount(town);
    assert.ok(count >= 15 && count <= 31, `${kind} ${count}`);
    hide();
    pass(48);
    assert.equal(skyTimers(), 0, kind);
    assert.equal(frameCount(town), 0, kind);
    town.leave();
  }
});

test("clear sky, fog, and any weather with motion off are drawn still", async () => {
  for (const [kind, motionOff] of [["clear", false], ["fog", false], ["rain", true], ["snow", true]] as const) {
    const town = await under(kind, motionOff);
    assert.equal(frameCount(town), 0, kind);
    assert.equal(frames.size, 0, kind);
    assert.equal(skyTimers(), 1, kind);
    town.leave();
  }
});

test("the sky's timer stops with the list and comes back with the map", async () => {
  const town = await under(null);
  button(town, "Show the list").click();
  assert.equal(skyTimers(), 0);
  button(town, "Show the map").click();
  assert.equal(skyTimers(), 1);
  town.leave();
});

test("the sky lies under the city's picture and takes its next colours when the step comes", async () => {
  const town = await under(null);
  const names = () => town.lastPicture().map((call) => call.name);
  assert.ok(names().indexOf("createLinearGradient") >= 0 && names().indexOf("createLinearGradient") < names().indexOf("drawImage"));
  const stops = () => town.lastPicture().filter((call) => call.name === "addColorStop").map((call) => call.args[1]);
  const noon = stops();
  const pinned = Date.now;
  Date.now = () => new Date(2026, 0, 1, 22, 0, 1).getTime();
  pass(SKY_WAIT + 100);
  Date.now = pinned;
  assert.ok(noon.length >= 2);
  assert.notDeepEqual(stops(), noon);
  assert.equal(skyTimers(), 1);
  town.leave();
});

test("new weather repaints the map, and snow repaints the roofs", async () => {
  const town = await under("clear");
  const before = town.paints().length;
  town.store.weather = { set: true, place: "Testville", outside: { kind: "snow", temp_c: -2, place: "Testville" } };
  (town.store as unknown as { changed: () => void }).changed();
  pass(200);
  assert.equal(town.paints().length, before + 1);
  town.leave();
});

test("weather is asked for once the engine says it has it, also on a page that opened first", async () => {
  Object.assign(page.fake, { hidden: false });
  const store = new Store();
  const town = await city(hamlet, store);
  const asked = () => page.calls.filter((call) => call.path.startsWith("/api/v1/snapshot/weather")).length;
  assert.equal(asked(), 0);
  store.setCapabilities(["snapshot.weather"]);
  await page.settle();
  assert.equal(asked(), 1);
  town.leave();
  store.setCapabilities(["snapshot.weather"]);
  await page.settle();
  assert.equal(asked(), 1);
  Object.assign(page.fake, { hidden: true });
});

test("an empty project in rain runs no frames and waits for nothing", async () => {
  const town = await under("rain", false, nothing);
  assert.equal(frameCount(town), 0);
  assert.equal(frames.size, 0);
  assert.equal(skyTimers(), 0);
  town.leave();
});

test("a rescan from one file to none stops the frames and the sky's timer", async () => {
  const town = await under("rain");
  assert.ok(frameCount(town) > 0);
  await town.rescan(nothing);
  pass(200);
  assert.equal(frameCount(town), 0);
  assert.equal(frames.size, 0);
  assert.equal(skyTimers(), 0);
  town.leave();
});

test("the system's reduced motion applies at once in both directions, and the page stops listening when it is left", async () => {
  const town = await under("rain", true);
  const change = (next: boolean) => {
    reduced = next;
    motionListeners.forEach((run) => run());
    pass(48);
  };
  assert.equal(frameCount(town), 0);
  change(false);
  assert.ok(frameCount(town) > 0);
  change(true);
  assert.equal(frameCount(town), 0);
  assert.equal(frames.size, 0);
  town.leave();
  assert.equal(motionListeners.size, 0);
});

test("a fade copies the city's cached picture where it was last drawn", async () => {
  const town = await moving();
  slow = SLOW;
  town.shown.fire("wheel", { clientX: 550, clientY: 400, deltaY: -600, deltaMode: 0 });
  pass(400);
  slow = 0;
  town.shown.fire("pointerdown", pointer(500));
  town.shown.fire("pointermove", pointer(460));
  pass(48);
  town.shown.fire("pointerup", pointer(460));
  const onScreen = town.lastPicture().find((call) => call.name === "drawImage")!.args;
  assert.ok(onScreen.length === 5 && onScreen[1] !== 0, JSON.stringify(onScreen.slice(1)));
  const before = made.length;
  await town.rescan(grown);
  const copied = made[before].calls.find((call) => call.name === "drawImage")!.args;
  assert.equal(copied[0], onScreen[0]);
  assert.deepEqual(copied.slice(1), onScreen.slice(1));
  town.leave();
});

const goalOf = (id: string, brief: string, state = "running") => ({ id, project_id: "p", brief, state });

function tell(store: Store, goals: unknown[], tasks: unknown[] = []) {
  Object.assign(store, { goals, board: { as_of_seq: 1, projects: [], tasks } });
  (store as unknown as { changed: () => void }).changed();
}

async function flying(motionOff = true, goals = [goalOf("g1", "Add exports")], tasks: unknown[] = []) {
  const town = await under(null, motionOff);
  tell(town.store, goals, tasks);
  pass(200);
  return town;
}

const nav = (town: Town) => town.host.find("nav")[0];
const links = (town: Town) => town.host.find("nav").flatMap((node) => node.find("a"));
const move = (town: Town, [x, y]: [number, number]) => town.shown.fire("pointermove", { clientX: x, clientY: y, button: 0, pointerId: 1 });

function blimpSpot(town: Town): [number, number] {
  for (let y = 40; y < 760; y += 10) {
    for (let x = 40; x < 1060; x += 20) {
      move(town, [x, y]);
      if (town.shown.style.cursor === "pointer") return [x, y];
    }
  }
  assert.fail("no blimp under the pointer anywhere");
}

test("the running goals are links that follow the store and are not rebuilt for nothing", async () => {
  const town = await flying(true, []);
  assert.equal(nav(town).hidden, true);
  assert.equal(links(town).length, 0);
  tell(town.store, [goalOf("g1", "Add exports\nas CSV"), goalOf("g2", "Not yet", "proposed")]);
  assert.equal(nav(town).hidden, false);
  assert.deepEqual(links(town).map((link) => [link.textContent, link.getAttribute("href")]), [["Add exports", "#/goals/g1"]]);
  const [first] = links(town);
  tell(town.store, [goalOf("g1", "Add exports\nas CSV"), goalOf("g2", "Not yet", "proposed")]);
  assert.equal(links(town)[0], first);
  tell(town.store, [goalOf("g1", "Add CSV exports")]);
  assert.deepEqual(links(town).map((link) => link.textContent), ["Add CSV exports"]);
  tell(town.store, [goalOf("g1", "Add CSV exports", "shipped")]);
  assert.equal(nav(town).hidden, true);
  assert.equal(links(town).length, 0);
  town.leave();
});

test("a new goal leaves the links that were there, and the keyboard focus, in place", async () => {
  const town = await flying(true, [goalOf("g1", "Add exports")]);
  const [first] = links(town);
  first.focus();
  tell(town.store, [goalOf("g0", "Fix the build"), goalOf("g1", "Add exports"), goalOf("g2", "Write the docs")]);
  assert.deepEqual(links(town).map((link) => link.textContent), ["Fix the build", "Add exports", "Write the docs"]);
  assert.equal(links(town)[1], first);
  assert.equal(document.activeElement, first);
  tell(town.store, [goalOf("g1", "Add exports")]);
  assert.equal(document.activeElement, first);
  town.leave();
});

test("after a drag the hand follows where the pointer ended, not where it started", async () => {
  const town = await flying();
  const [x, y] = blimpSpot(town);
  town.shown.fire("pointerdown", { ...pointer(x), clientY: y });
  town.shown.fire("pointermove", { ...pointer(5), clientY: 5 });
  town.shown.fire("pointerup", { ...pointer(5), clientY: 5 });
  tell(town.store, [goalOf("g1", "Add CSV exports")]);
  pass(200);
  assert.equal(town.shown.getAttribute("data-hand"), null);
  assert.notEqual(town.shown.style.cursor, "pointer");
  town.leave();
});

test("a click on the blimp opens its goal and selects no building", async () => {
  const town = await flying();
  (window.location as { hash: string }).hash = "";
  const at = blimpSpot(town);
  assert.equal(town.shown.getAttribute("data-hand-state"), "hover-pointer");
  click(town.shown, at);
  await page.settle();
  assert.equal(window.location.hash, "#/goals/g1");
  assert.deepEqual(town.opened(), []);
  assert.equal(await selectedAfterEnter(town), null);
  town.leave();
});

test("a drag that starts on the blimp does not open the goal", async () => {
  const town = await flying();
  (window.location as { hash: string }).hash = "";
  const [x, y] = blimpSpot(town);
  town.shown.fire("pointerdown", { ...pointer(x), clientY: y });
  town.shown.fire("pointermove", { ...pointer(x + 60), clientY: y });
  town.shown.fire("pointerup", { ...pointer(x + 60), clientY: y });
  assert.equal(window.location.hash, "");
  town.leave();
});

test("there is no building popup under the blimp, and no hand once it is gone", async () => {
  const town = await flying();
  const at = blimpSpot(town);
  pass(48);
  assert.equal(town.host.find("div").find((node) => node.className === "city-popup")!.hidden, true);
  tell(town.store, []);
  pass(48);
  move(town, at);
  assert.notEqual(town.shown.style.cursor, "pointer");
  assert.equal(town.shown.getAttribute("data-hand"), null);
  town.leave();
});

test("a running goal keeps the frames coming only with motion on and the map showing", async () => {
  const town = await flying(false, []);
  assert.equal(frameCount(town), 0);
  tell(town.store, [goalOf("g1", "Add exports")]);
  const count = frameCount(town);
  assert.ok(count >= 15 && count <= 31, `${count}`);
  button(town, "Show the list").click();
  pass(48);
  assert.equal(frameCount(town), 0);
  button(town, "Show the map").click();
  hide();
  pass(48);
  assert.equal(frameCount(town), 0);
  town.leave();

  const still = await flying(true);
  assert.equal(frameCount(still), 0);
  assert.equal(frames.size, 0);
  still.leave();
});

for (const zooms of [1, 4]) {
  test(`cars stay while the picture is stale after ${zooms} zoom steps`, async () => {
    dark = true;
    const { shown, leave, lastPicture } = await moving();
    for (let i = 1; i < zooms; i++) {
      shown.fire("keydown", { key: "+" });
      pass(400);
    }
    shown.fire("keydown", { key: "+" });
    pass(48);
    const calls = lastPicture();
    assert.ok(copy(calls)[2] !== 1100, "the picture is stale");
    assert.ok(calls.some((call) => call.name === "fill" && call.fill === "#fff3c4"));
    leave();
    dark = false;
  });
}

test("while a zoom out shows the old picture smaller, no car drives on the bare sky around it", async () => {
  dark = true;
  const { shown, leave, lastPicture } = await moving();
  for (let i = 0; i < 5; i++) {
    shown.fire("keydown", { key: "+" });
    pass(400);
  }
  let lamps = 0;
  for (let i = 0; i < 40; i++) {
    shown.fire("keydown", { key: i % 8 < 4 ? "-" : "+" });
    pass(48);
    const calls = lastPicture();
    const [x, y, w, h] = copy(calls);
    for (const call of calls.filter((call) => call.name === "fill" && call.fill === "#fff3c4")) {
      const arc = calls.slice(0, calls.indexOf(call)).findLast((other) => other.name === "arc")!;
      const [ax, ay] = arc.args as number[];
      lamps += 1;
      assert.ok(ax >= x - 12 && ax <= x + w + 12 && ay >= y - 12 && ay <= y + h + 12, `frame ${i}: a car at ${ax},${ay} outside ${[x, y, w, h]}`);
    }
    pass(400);
  }
  assert.ok(lamps > 0);
  leave();
  dark = false;
});

const sited = (path: string, over: Record<string, unknown> = {}) => ({ path, change: "changed", phase: "building", size: 5000, task: "t1", goal: "", persona: "d", ...over });
const workOn = (commit: string, ...sites: unknown[]): Answer => ({ status: 200, body: { project: "p", roots: [{ id: "repo", commit, truncated: false, sites }] } });

async function sites(first: Answer, capable = true) {
  Object.assign(page.fake, { hidden: false });
  reduced = true;
  workAnswer = first;
  const store = new Store();
  if (capable) store.setCapabilities(["snapshot.city_work"]);
  store.setPersonas([{ id: "d", name: "Dinesh" }, { id: "g", name: "Gilfoyle" }] as never);
  Object.assign(store, { board: { as_of_seq: 1, projects: [], tasks: [{ id: "t1", project_id: "p", state: "active", run_id: "r1" }, { id: "t9", project_id: "other", state: "active", run_id: "r9" }] } });
  const town = await city(wire, store);
  const count = (path: string) => page.calls.filter((call) => call.path.split("?")[0] === path).length;
  const tables = () => town.host.find("table");
  const now = () => tables().find((table) => table.find("caption")[0].textContent === "Now building");
  const rows = () => (now() === undefined || now()!.hidden ? [] : now()!.find("tbody")[0].find("tr").map((row) => [...row.find("th"), ...row.find("td")].map((cell) => cell.textContent)));
  const wait = async (ms = 3100) => {
    await page.settle();
    pass(ms);
    await page.settle();
    pass(48);
  };
  const poked = async (next: Answer) => {
    workAnswer = next;
    page.fireWindow("focus");
    await wait();
  };
  const popup = () => town.host.find("div").find((node) => node.className === "city-popup")!;
  const folder = (path: string) => town.host.find("button").find((button) => button.textContent === path)!;
  return {
    ...town,
    store,
    rows,
    now,
    wait,
    poked,
    popup,
    folder,
    asked: () => count("/api/v1/snapshot/city-work"),
    scanned: () => count("/api/v1/snapshot/city"),
    leave: () => {
      town.leave();
      Object.assign(page.fake, { hidden: true });
      reduced = false;
      workAnswer = { status: 200, body: { project: "p", roots: [] } };
    },
  };
}

test("an engine without the capability is never asked, and asked once it says it has it", async () => {
  const town = await sites(workOn("a", sited("d0/f39.go")), false);
  page.fireWindow("focus");
  await town.wait(120_000);
  assert.equal(town.asked(), 0);
  assert.deepEqual(town.rows(), []);
  town.store.setCapabilities(["snapshot.city_work"]);
  await town.wait();
  assert.equal(town.asked(), 1);
  assert.equal(town.rows().length, 1);
  town.leave();
});

test("the list has a Now building table and the popup the same line, with no click hint", async () => {
  const town = await sites(workOn("a", sited("d0/f39.go"), sited("d1/fresh.go", { change: "added", phase: "checking", persona: "g" }), sited("d2/gone.go", { change: "deleted" })));
  assert.deepEqual(town.rows(), [["repo/d0/f39.go", "Being changed", "Dinesh"], ["repo/d1/fresh.go", "Being checked", "Gilfoyle"]]);
  assert.deepEqual(town.now()!.find("thead")[0].find("th").map((cell) => cell.textContent), ["File", "State", "Who"]);
  assert.equal(town.now()!.find("a")[0].getAttribute("href"), "#/tasks/t1");
  town.folder("repo/d0").click();
  pass(48);
  assert.equal(town.popup().hidden, false);
  const said = town.popup().find("p").map((line) => line.textContent);
  assert.equal(said.at(-1), "Dinesh is changing this");
  assert.ok(!said.includes("Click to open it."));
  await town.poked(workOn("a", sited("d0/f39.go"), sited("d0/f39.go", { persona: "g", task: "t2" })));
  assert.equal(town.popup().find("p").at(-1)!.textContent, "Dinesh and Gilfoyle are changing this");
  assert.deepEqual(town.rows(), [["repo/d0/f39.go", "Being changed", "Dinesh and Gilfoyle"]]);
  town.leave();
});

test("Now building says which root has more changes than it lists, and stops saying it", async () => {
  const cut = (truncated: boolean): Answer => ({ status: 200, body: { project: "p", roots: [{ id: "repo", commit: "a", truncated, sites: [sited("d0/f39.go")] }] } });
  const town = await sites(cut(true));
  const notes = () => town.host.find("section")[1].find("p").map((note) => note.textContent).filter((text) => text.startsWith("Only the first part"));
  assert.deepEqual(notes(), ["Only the first part of the changes in repo is listed."]);
  await town.poked(cut(false));
  assert.deepEqual(notes(), []);
  town.leave();
});

test("a file outside the checkout is not counted and the site table goes away with the sites", async () => {
  const town = await sites(workOn("a", sited("d0/fresh.go", { change: "added" })));
  const numbers = () => town.host.find("table")[1].find("tbody")[0].find("td").map((cell) => cell.textContent);
  const before = numbers();
  await town.poked(workOn("a"));
  assert.deepEqual(town.rows(), []);
  assert.deepEqual(numbers(), before);
  assert.equal(town.scanned(), 1);
  town.leave();
});

test("it asks after an event of this project and on coming back, not for another project or while hidden", async () => {
  const town = await sites(workOn("a"));
  await town.wait();
  const after = async (run: () => void) => {
    const before = town.asked();
    run();
    await town.wait();
    return town.asked() - before;
  };
  const event = (type: string, data: object) => () => town.store.ingest({ seq: 1, type, data, at: "", stream: "" } as never);
  assert.equal(await after(event("task.ready", { task_id: "t1" })), 1);
  assert.equal(await after(event("goal.submitted", { goal_id: "g9", project_id: "p", brief: "b" })), 1);
  assert.equal(await after(event("task.ready", { task_id: "t9" })), 0);
  assert.equal(await after(event("tool.completed", { run_id: "r1", tool_use_id: "u", is_error: false, size: 0, preview: "" })), 1);
  assert.equal(await after(event("tool.completed", { run_id: "r9", tool_use_id: "u", is_error: false, size: 0, preview: "" })), 0);
  assert.equal(await after(() => page.fireWindow("focus")), 1);
  Object.assign(page.fake, { hidden: true });
  assert.equal(await after(() => (page.fireWindow("focus"), event("task.ready", { task_id: "t1" })())), 0);
  Object.assign(page.fake, { hidden: false });
  assert.equal(await after(() => page.documentListeners.get("visibilitychange")!.forEach((run) => run({}))), 1);
  town.leave();
  assert.equal(await after(() => page.fireWindow("focus")), 0);
});

const landed = { ...wire, roots: [{ ...wire.roots[0], files: [...wire.roots[0].files, ["d1/fresh.go", 5000, 0]] }] };

for (const status of [200, 500]) {
  test(`a moved commit scans again by itself and applies both together, scan ${status}`, async () => {
    const town = await sites(workOn("a", sited("d1/fresh.go", { change: "added", phase: "done" })));
    town.disk(landed, status);
    const release = holdAnswer("/api/v1/snapshot/city?");
    await town.poked(workOn("b"));
    assert.equal(town.rows().length, 1);
    assert.equal(town.host.find("div").filter((node) => node.className === "skeleton" && !node.hidden).length, 0);
    await release();
    pass(48);
    assert.equal(town.scanned(), 2);
    assert.deepEqual(town.rows(), []);
    assert.equal(town.host.find("div").filter((node) => node.className === "alert").length, 0);
    town.leave();
  });
}

test("a scan after a pull that fails is tried again on the next answer, and only then", async () => {
  const town = await sites(workOn("a", sited("d1/fresh.go", { change: "added", phase: "done" })));
  town.disk(landed, 500);
  await town.poked(workOn("b"));
  assert.equal(town.scanned(), 2);
  assert.deepEqual(town.rows(), []);
  await town.wait(180_000);
  assert.equal(town.scanned(), 2);
  town.disk(landed);
  await town.poked(workOn("b"));
  assert.equal(town.scanned(), 3);
  await town.poked(workOn("b"));
  assert.equal(town.scanned(), 3);
  town.leave();
});

test("a press of Scan again that fails too leaves the retry to the next answer", async () => {
  const town = await sites(workOn("a", sited("d1/fresh.go", { change: "added", phase: "done" })));
  town.disk(landed, 500);
  await town.poked(workOn("b"));
  button(town, "Scan again").click();
  await town.wait();
  assert.equal(town.scanned(), 3);
  town.disk(landed);
  await town.poked(workOn("b"));
  assert.equal(town.scanned(), 4);
  await town.poked(workOn("b"));
  assert.equal(town.scanned(), 4);
  town.leave();
});

test("an answer that comes during a drag waits until the drag ends", async () => {
  const town = await sites(workOn("a"));
  town.shown.fire("pointerdown", pointer(500));
  town.shown.fire("pointermove", pointer(560));
  await town.poked(workOn("a", sited("d0/f39.go")));
  assert.deepEqual(town.rows(), []);
  town.shown.fire("pointerup", pointer(560));
  await town.wait(48);
  assert.equal(town.rows().length, 1);
  town.leave();
});

test("a failed ask changes nothing and a selected file stays selected by path", async () => {
  const town = await sites(workOn("a", sited("d0/f39.go")));
  town.folder("repo/d0").click();
  pass(48);
  await town.poked({ status: 500, body: {} });
  assert.equal(town.rows().length, 1);
  await town.poked(workOn("a", sited("d0/f39.go"), sited("d0/aa.go", { change: "added", size: 90_000 })));
  assert.equal(town.rows().length, 2);
  town.shown.fire("keydown", { key: "Enter" });
  await page.settle();
  assert.deepEqual(town.opened(), ["d0/f39.go"]);
  town.leave();
});

test("the list is updated in place, so focus and the roving row survive an answer", async () => {
  const town = await sites(workOn("a", sited("d0/f39.go")));
  button(town, "Show the list").click();
  const held = town.folder("repo/d1");
  held.fire("keydown", { key: "ArrowDown" });
  town.host.find("table")[1].fire("keydown", { key: "End", target: held, preventDefault: () => {} });
  const roved = document.activeElement as unknown as TestElement;
  await town.poked(workOn("a", sited("d0/f39.go"), sited("d1/f1.go")));
  assert.equal(town.rows().length, 2);
  assert.equal(document.activeElement, roved);
  assert.equal((roved as unknown as { tabIndex: number }).tabIndex, 0);
  assert.equal(town.folder("repo/d1"), held);
  town.leave();
});

test("the minute ask runs only while something is being built, in the list too", async () => {
  const town = await sites(workOn("a", sited("d0/f39.go")));
  button(town, "Show the list").click();
  await town.wait(61_000);
  assert.equal(town.asked(), 2);
  workAnswer = workOn("a");
  await town.wait(61_000);
  const after = town.asked();
  await town.wait(180_000);
  assert.equal(town.asked(), after);
  town.leave();
});

test("a click on a file that is not in the checkout goes to its task and reads nothing", async () => {
  const town = await sites(workOn("a", sited("d0/fresh.go", { change: "added", size: 4_000_000 })));
  window.location.hash = "";
  for (let y = 100; y <= 700 && window.location.hash === ""; y += 20) for (let x = 100; x <= 1000 && window.location.hash === ""; x += 25) await town.pick([x, y]);
  assert.equal(window.location.hash, "#/tasks/t1");
  assert.ok(!town.opened().includes("d0/fresh.go"));
  town.leave();
});

const held = (match: string) => holdAnswer(match);
const still = (town: Awaited<ReturnType<typeof sites>>) => town.paints().length;
const folderNames = (town: Awaited<ReturnType<typeof sites>>) => town.host.find("table")[1].find("tbody")[0].find("tr").map((row) => row.find("th")[0].textContent);
const changedSite = workOn("a", sited("d0/f39.go"));
const scanAgain = (town: Awaited<ReturnType<typeof sites>>) => button(town, "Scan again").click();

async function pressed() {
  const town = await sites(workOn("a"));
  let spot = spots[0];
  let path: string | null = null;
  for (spot of spots) if ((path = await town.pick(spot)) !== null) break;
  assert.ok(path !== null);
  return { town, spot, path, event: { clientX: spot[0], clientY: spot[1], button: 0, pointerId: 1, ctrlKey: false } };
}

test("a click opens the building that was under the press, whatever arrives before the release", async () => {
  const { town, event, path } = await pressed();
  const before = town.opened().length;
  town.shown.fire("pointerdown", event);
  await town.poked(workOn("a", sited("d0/huge.go", { change: "added", size: 9_000_000 }), sited("d1/huge.go", { change: "added", size: 9_000_000 })));
  assert.deepEqual(town.rows(), []);
  town.shown.fire("pointerup", event);
  await page.settle();
  assert.equal(town.opened()[before], path);
  assert.equal(town.rows().length, 2);
  town.leave();
});

for (const end of ["pointercancel", "lostpointercapture", "the list"]) {
  test(`an answer held by a press is applied on ${end}`, async () => {
    const { town, event } = await pressed();
    town.shown.fire("pointerdown", event);
    assert.ok(town.shown.hasPointerCapture(1));
    await town.poked(changedSite);
    assert.deepEqual(town.rows(), []);
    if (end === "the list") button(town, "Show the list").click();
    else town.shown.fire(end, event);
    pass(48);
    assert.equal(town.rows().length, 1);
    town.leave();
  });
}

test("leaving the map in the middle of a drag clears the gesture", async () => {
  const town = await sites(workOn("a"));
  town.shown.fire("pointerdown", pointer(500));
  town.shown.fire("pointermove", pointer(560));
  button(town, "Show the list").click();
  assert.ok(!town.shown.hasPointerCapture(1));
  await town.poked(changedSite);
  assert.equal(town.rows().length, 1);
  town.leave();
});

async function during(start: (town: Awaited<ReturnType<typeof sites>>) => void) {
  const town = await sites(workOn("a"));
  reduced = false;
  await town.wait();
  workAnswer = changedSite;
  const release = held("/api/v1/snapshot/city-work");
  page.fireWindow("focus");
  await page.settle();
  start(town);
  pass(48);
  await release();
  return town;
}

test("an answer that lands during a turn is applied by the frame that ends it", async () => {
  const town = await during((town) => town.shown.fire("keydown", { key: "e" }));
  assert.deepEqual(town.rows(), []);
  pass(600);
  assert.equal(town.rows().length, 1);
  town.leave();
});

test("an answer that lands during a slide is applied by the frame that ends it", async () => {
  const town = await sites(workOn("a"));
  reduced = false;
  town.disk(grown);
  const scanned = held("/api/v1/snapshot/city?");
  scanAgain(town);
  await town.wait(3100);
  workAnswer = changedSite;
  const asked = held("/api/v1/snapshot/city-work");
  page.fireWindow("focus");
  await page.settle();
  await scanned();
  await asked();
  assert.deepEqual(town.rows(), []);
  pass(700);
  assert.equal(town.rows().length, 1);
  town.leave();
});

test("scan again during a scan of the page's own is one request", async () => {
  const town = await sites(workOn("a"));
  const release = held("/api/v1/snapshot/city?");
  await town.poked(workOn("b"));
  assert.equal(town.scanned(), 2);
  scanAgain(town);
  await page.settle();
  assert.equal(town.scanned(), 2);
  await release();
  assert.equal(town.scanned(), 2);
  town.leave();
});

test("scan again asks for the work first, so a commit that moved is scanned once", async () => {
  const town = await sites(workOn("a", sited("d1/fresh.go", { change: "added", phase: "done" })));
  await town.wait(100);
  const asked = town.asked();
  town.disk(landed);
  workAnswer = workOn("b");
  scanAgain(town);
  await town.wait();
  assert.equal(town.asked(), asked + 1);
  assert.equal(town.scanned(), 2);
  assert.deepEqual(town.rows(), []);
  town.leave();
});

test("a commit that moves while scan again is scanning scans once more and draws nothing away", async () => {
  const town = await sites(workOn("a", sited("d1/fresh.go", { change: "added", phase: "done" })));
  const release = held("/api/v1/snapshot/city?");
  scanAgain(town);
  await page.settle();
  const again = held("/api/v1/snapshot/city?");
  await town.poked(workOn("b"));
  town.disk(landed);
  await release();
  assert.equal(town.rows().length, 1);
  await again();
  assert.equal(town.scanned(), 3);
  assert.deepEqual(town.rows(), []);
  town.leave();
});

test("an answer that waits on a failed scan again is applied", async () => {
  const town = await sites(workOn("a"));
  town.disk(wire, 500);
  const release = held("/api/v1/snapshot/city?");
  scanAgain(town);
  await page.settle();
  await town.poked(changedSite);
  assert.deepEqual(town.rows(), []);
  await release();
  assert.equal(town.rows().length, 1);
  town.leave();
});

test("an equal answer lays nothing out, so the hover stays", async () => {
  const town = await sites(changedSite);
  town.shown.fire("pointermove", pointer(500));
  pass(48);
  const popup = town.popup();
  assert.equal(popup.hidden, false);
  const before = still(town);
  await town.poked(changedSite);
  assert.equal(popup.hidden, false);
  assert.equal(still(town), before);
  town.leave();
});

test("an answer does not move the view to the selected file", async () => {
  const town = await sites(changedSite);
  town.shown.fire("keydown", { key: "+" });
  town.shown.fire("keydown", { key: "+" });
  pass(400);
  const before = town.opened().length;
  for (const at of spots) if ((await town.pick(at)) !== null) break;
  assert.ok(town.opened().length > before);
  town.shown.fire("pointerleave", {});
  pass(400);
  const picture = town.picture();
  await town.poked(workOn("a", sited("d0/f39.go", { persona: "g" })));
  pass(400);
  assert.deepEqual(town.rows(), [["repo/d0/f39.go", "Being changed", "Gilfoyle"]]);
  assert.equal(town.picture(), picture);
  town.leave();
});

test("a name that changes is shown in the list and the popup", async () => {
  const town = await sites(changedSite);
  town.folder("repo/d0").click();
  pass(48);
  town.store.upsertPersona({ id: "d", name: "Jared" } as never);
  pass(48);
  assert.equal(town.rows()[0][2], "Jared");
  assert.equal(town.popup().find("p").at(-1)!.textContent, "Jared is changing this");
  town.leave();
});

const reordered = { ...wire, roots: [{ ...wire.roots[0], files: wire.roots[0].files.map(([path, size, churn]) => [path, size, String(path).startsWith("d0/") ? 5000 : churn]) }] };
const without = (folder: string) => ({ ...wire, roots: [{ ...wire.roots[0], files: wire.roots[0].files.filter(([path]) => !String(path).startsWith(`${folder}/`)) }] });

async function listed() {
  const town = await sites(workOn("a"));
  button(town, "Show the list").click();
  const rescanned = async (next: typeof wire) => {
    town.disk(next);
    await town.poked(workOn(String(Math.random())));
  };
  return { ...town, rescanned };
}

test("the focused folder keeps the focus when its row moves", async () => {
  const town = await listed();
  const order = folderNames(town);
  const last = town.folder(order.at(-1)!);
  const busiest = { ...wire, roots: [{ ...wire.roots[0], files: wire.roots[0].files.map(([path, size, churn]) => [path, size, `repo/${String(path).split("/")[0]}` === order.at(-1) ? 5000 : churn]) }] };
  last.focus();
  await town.rescanned(busiest);
  assert.equal(folderNames(town)[0], order.at(-1));
  assert.equal(document.activeElement, last);
  town.leave();
});

test("when the focused row goes the focus moves to the one in its place", async () => {
  const town = await listed();
  const order = folderNames(town);
  town.folder(order[0]).focus();
  await town.rescanned(without(order[0].split("/")[1]));
  const left = folderNames(town);
  assert.equal(left.length, order.length - 1);
  assert.equal(document.activeElement, town.folder(left[0]));
  town.leave();
});

test("opening with work under way draws the city once, and the skeleton stays until then", async () => {
  const release = held("/api/v1/snapshot/city-work");
  const town = await sites(changedSite);
  const skeletonShown = () => town.host.find("div").some((node) => node.className === "skeleton" && !node.hidden);
  assert.ok(skeletonShown());
  assert.equal(still(town), 0);
  await release();
  pass(48);
  assert.ok(!skeletonShown());
  assert.equal(still(town), 1);
  assert.equal(town.rows().length, 1);
  town.leave();
});

test("an answer later than a second is applied to the city already drawn", async () => {
  const release = held("/api/v1/snapshot/city-work");
  const town = await sites(changedSite);
  pass(900);
  assert.equal(still(town), 0);
  pass(200);
  await page.settle();
  pass(48);
  assert.equal(still(town), 1);
  assert.deepEqual(town.rows(), []);
  await release();
  pass(48);
  assert.equal(town.rows().length, 1);
  town.leave();
});

test("an engine without the capability draws as soon as the scan is in", async () => {
  const town = await sites(changedSite, false);
  assert.equal(still(town), 1);
  town.leave();
});

for (const [said, lots] of [[["snapshot.city"], 0], [["snapshot.city_work"], 1]] as const) {
  test(`before the engine has said what it can do the first drawing waits, then draws with ${lots} lots`, async () => {
    Object.assign(page.fake, { hidden: false });
    reduced = true;
    workAnswer = changedSite;
    const store = new Store();
    const town = await city(wire, store, false);
    assert.equal(town.paints().length, 0);
    store.setCapabilities([...said]);
    await page.settle();
    pass(48);
    assert.equal(town.paints().length, 1);
    assert.equal(town.host.find("table").find((table) => table.find("caption")[0].textContent === "Now building")!.find("tbody")[0].find("tr").length, lots);
    town.leave();
    Object.assign(page.fake, { hidden: true });
    reduced = false;
    workAnswer = { status: 200, body: { project: "p", roots: [] } };
  });
}

test("a page closed during its first scan starts no wait", async () => {
  const release = held("/api/v1/snapshot/city?");
  const hold = held("/api/v1/snapshot/city-work");
  const town = await sites(changedSite);
  town.leave();
  Object.assign(page.fake, { hidden: false });
  await release();
  await page.settle();
  assert.equal(timers.size, 0);
  Object.assign(page.fake, { hidden: true });
  await hold();
});

test("closing the page clears the opening wait's timer", async () => {
  const release = held("/api/v1/snapshot/city-work");
  const town = await sites(changedSite);
  assert.equal(timers.size, 1);
  town.leave();
  assert.equal(timers.size, 0);
  await release();
});

for (const late of [false, true]) {
  test(`a first ask that fails ${late ? "after" : "before"} the scan is in ends the opening wait`, async () => {
    const release = late ? held("/api/v1/snapshot/city-work") : null;
    const town = await sites({ status: 500, body: {} });
    if (release !== null) {
      assert.equal(still(town), 0);
      await release();
      pass(48);
    }
    assert.equal(still(town), 1);
    town.leave();
  });
}

test("a page closed while scan again is asking sends no scan", async () => {
  const town = await sites(workOn("a"));
  await town.wait(100);
  const release = held("/api/v1/snapshot/city-work");
  scanAgain(town);
  await page.settle();
  town.leave();
  await release();
  assert.equal(town.scanned(), 1);
});

test("hiding the page leaves no ask waiting", async () => {
  const town = await sites(changedSite);
  assert.ok([...timers.values()].some((timer) => timer.due - clock > 50_000));
  hide();
  assert.equal(timers.size, 0);
  town.leave();
});

test("scan again that finishes during a press leaves the city where it is under the pointer", async () => {
  const { town, event, path } = await pressed();
  const before = town.opened().length;
  const painted = still(town);
  town.disk(grown as typeof wire);
  town.shown.fire("pointerdown", event);
  scanAgain(town);
  await town.wait();
  assert.equal(still(town), painted);
  town.shown.fire("pointerup", event);
  await page.settle();
  assert.equal(town.opened()[before], path);
  pass(48);
  assert.ok(folderNames(town).includes("repo/d3"));
  town.leave();
});

async function onSite(over: Record<string, unknown> = {}, run: string | null = "live", motionOff = false) {
  const town = await sites(workOn("a"));
  town.leave();
  Object.assign(page.fake, { hidden: false });
  reduced = motionOff;
  workAnswer = workOn("a", sited("a.go", over));
  const store = new Store();
  store.setCapabilities(["snapshot.city_work"]);
  store.setPersonas([{ id: "d", name: "Dinesh", role: "builder" }, { id: "g", name: "Gilfoyle", role: "reviewer" }] as never);
  const ran = (state: string | null) => Object.assign(store, { desk: { runs: state === null ? [] : [{ id: "r1", persona_id: "d", state, workspace: "" }] } });
  ran(run);
  Object.assign(store, { board: { as_of_seq: 1, projects: [], tasks: [{ id: "t1", project_id: "p", state: "active", run_id: "r1" }] } });
  const built = await city(hamlet, store);
  pass(200);
  const faces = () => built.lastPicture().filter((call) => call.name === "roundRect" && call.args[4] === 4).map((call) => call.args as number[]);
  return {
    ...built,
    store,
    ran,
    faces,
    popup: () => built.host.find("div").find((node) => node.className === "city-popup")!,
    leave: () => {
      built.leave();
      Object.assign(page.fake, { hidden: true });
      reduced = false;
      workAnswer = { status: 200, body: { project: "p", roots: [] } };
    },
  };
}

test("a crane whose task has a run going keeps the frames coming at no more than 30 a second", async () => {
  const town = await onSite();
  const frames = frameCount(town);
  assert.ok(frames > 20 && frames <= 31, `${frames}`);
  town.leave();
});

for (const [what, over, run, motionOff] of [
  ["no run", {}, null, false],
  ["a stopped run", {}, "ended", false],
  ["work being checked", { phase: "checking" }, "live", false],
  ["motion off", {}, "live", true],
] as const) {
  test(`a site with ${what} asks for no frame`, async () => {
    const town = await onSite(over, run, motionOff);
    assert.equal(town.faces().length, 1);
    assert.equal(frameCount(town), 0);
    assert.equal(frames.size, 0);
    town.leave();
  });
}

test("a crane asks for no frame on the list or on a hidden page", async () => {
  const town = await onSite();
  button(town, "Show the list").click();
  pass(100);
  assert.equal(frameCount(town), 0);
  button(town, "Show the map").click();
  hide();
  pass(100);
  assert.equal(frameCount(town), 0);
  town.leave();
});

test("a run that starts sets the crane going and one that ends stops it", async () => {
  const town = await onSite({}, null);
  town.ran("live");
  town.store.setPersonas([...town.store.roster]);
  pass(100);
  assert.ok(frameCount(town) > 20);
  town.ran("ended");
  town.store.setPersonas([...town.store.roster]);
  pass(100);
  assert.equal(frameCount(town), 0);
  town.leave();
});

test("a face shows its building's popup over itself, takes the hand, and a click on it is a click on the building", async () => {
  const town = await onSite({}, "live", true);
  const [[left, top, size]] = town.faces();
  const at = { clientX: left + size / 2, clientY: top + size / 2, button: 0, pointerId: 1, ctrlKey: false };
  town.shown.fire("pointermove", at);
  pass(48);
  assert.equal(town.shown.getAttribute("data-hand"), "on");
  assert.equal(town.popup().hidden, false);
  assert.equal(town.popup().find("p").at(-1)!.textContent, "Dinesh is changing this");
  const box = Number.parseFloat(town.popup().style.top);
  assert.ok(top >= 0 && (box + 80 <= top || box >= top + size), `${box} ${top} ${size}`);
  town.shown.fire("pointerdown", at);
  town.shown.fire("pointerup", at);
  await page.settle();
  assert.deepEqual(town.opened(), ["a.go"]);
  town.shown.fire("pointermove", { ...at, clientX: 20, clientY: 20 });
  assert.equal(town.shown.getAttribute("data-hand"), null);
  town.leave();
});

test("the reviewer stands beside the builder only while the task is being verified", async () => {
  const town = await onSite({ phase: "checking" }, "live", true);
  assert.equal(town.faces().length, 1);
  Object.assign(town.store, { board: { as_of_seq: 2, projects: [], tasks: [{ id: "t1", project_id: "p", state: "verifying", run_id: "r1" }] } });
  town.store.setPersonas([...town.store.roster]);
  pass(100);
  assert.equal(town.faces().length, 2);
  town.leave();
});

test("work the reviewer is checking says by whom in the popup and in the list", async () => {
  const town = await onSite({ phase: "checking" }, "live", true);
  const cells = () => town.host.find("td").map((cell) => cell.textContent);
  assert.ok(cells().includes("Being checked"));
  Object.assign(town.store, { board: { as_of_seq: 2, projects: [], tasks: [{ id: "t1", project_id: "p", state: "verifying", run_id: "r1" }] } });
  town.store.setPersonas([...town.store.roster]);
  pass(100);
  assert.ok(cells().includes("Being checked by Gilfoyle"), cells().join("|"));
  const [left, top, size] = town.faces()[0];
  town.shown.fire("pointermove", { ...pointer(0), clientX: left + size / 2, clientY: top + size / 2 });
  pass(100);
  assert.ok(town.popup().textContent!.includes("Dinesh changed this, being checked by Gilfoyle"), town.popup().textContent!);
  town.leave();
});

test("no face is drawn over a reader's face", async () => {
  const kept = { image: (globalThis as { Image?: unknown }).Image, create: page.fake.createElement };
  Object.assign(globalThis, { Image: class { complete = true; naturalWidth = 24; width = 24; height = 24; onload = null; src = ""; } });
  page.fake.createElement = (tag: string) => Object.assign(kept.create(tag), tag === "canvas" ? { toDataURL: () => "data:image/png;base64,x" } : {});
  const names = Array.from({ length: 30 }, (_, i) => `r${i}.go`);
  const crowd = { ...wire, roots: [{ ...wire.roots[0], files: [["a.go", 100, 0], ...names.map((name) => [name, 100, 0])] }] };
  const store = new Store();
  store.setCapabilities(["snapshot.city_work"]);
  store.setPersonas([{ id: "d", name: "Dinesh", role: "builder" }] as never);
  Object.assign(store, {
    desk: { runs: [{ id: "r1", persona_id: "d", state: "live" }] },
    board: { as_of_seq: 1, projects: [], tasks: [{ id: "t1", project_id: "p", state: "active", run_id: "r1" }] },
    activityMarks: names.map((name) => ({ runId: "r1", at: Date.now(), parts: [{ kind: "app", text: "Reading " }, { kind: "model", text: name }] })),
  });
  Object.assign(page.fake, { hidden: false });
  reduced = true;
  workAnswer = workOn("a", sited("a.go", { change: "deleted" }));
  const town = await city(crowd, store);
  pass(200);
  const picture = town.lastPicture();
  const readers = picture.filter((call) => call.name === "drawImage" && call.args.length === 5).map((call) => call.args as [unknown, number, number, number, number]);
  const faces = picture.filter((call) => call.name === "roundRect" && call.args[4] === 4).map((call) => call.args as number[]);
  town.leave();
  Object.assign(globalThis, { Image: kept.image });
  page.fake.createElement = kept.create;
  Object.assign(page.fake, { hidden: true });
  reduced = false;
  workAnswer = { status: 200, body: { project: "p", roots: [] } };
  assert.equal(readers.length, names.length);
  for (const [left, top, size] of faces) for (const [, x, y, w, h] of readers) assert.ok(!(left < x + w && left + size > x && top < y + h && top + size > y), `face ${[left, top, size]} over a reader ${[x, y]}`);
});

test("with two reviewers and no review running, no one is named or drawn as the inspector", async () => {
  const town = await onSite({ phase: "checking" }, "live", true);
  Object.assign(town.store, { board: { as_of_seq: 2, projects: [], tasks: [{ id: "t1", project_id: "p", state: "verifying", run_id: "r1" }] } });
  town.store.setPersonas([...town.store.roster, { id: "j", name: "Jared", role: "reviewer" } as never]);
  pass(100);
  const cells = town.host.find("td").map((cell) => cell.textContent);
  assert.ok(cells.includes("Being checked"), cells.join("|"));
  assert.equal(town.faces().length, 1);
  assert.ok(!town.lastPicture().some((call) => call.fill === "#dfe6ff"), "no inspector's card");
  town.leave();
});

test("with two reviewers the one whose run reads the task is named and drawn", async () => {
  const town = await onSite({ phase: "checking" }, "live", true);
  Object.assign(town.store, {
    desk: { runs: [{ id: "r2", persona_id: "j", state: "live", workspace: "/r/.scv/worktrees/review-t1-abc" }] },
    board: { as_of_seq: 2, projects: [], tasks: [{ id: "t1", project_id: "p", state: "verifying", run_id: "r1" }] },
  });
  town.store.setPersonas([...town.store.roster, { id: "j", name: "Jared", role: "reviewer" } as never]);
  pass(100);
  const cells = town.host.find("td").map((cell) => cell.textContent);
  assert.ok(cells.includes("Being checked by Jared"), cells.join("|"));
  assert.equal(town.faces().length, 2);
  town.leave();
});

test("a face card's pointer passes behind a reader's face, never over it", async () => {
  const kept = { image: (globalThis as { Image?: unknown }).Image, create: page.fake.createElement };
  Object.assign(globalThis, { Image: class { complete = true; naturalWidth = 24; width = 24; height = 24; onload = null; src = ""; } });
  page.fake.createElement = (tag: string) => Object.assign(kept.create(tag), tag === "canvas" ? { toDataURL: () => "data:image/png;base64,x" } : {});
  const pair = { ...wire, roots: [{ ...wire.roots[0], files: [["a.go", 100, 0], ["r.go", 100, 0]] }] };
  const store = new Store();
  store.setCapabilities(["snapshot.city_work"]);
  store.setPersonas([{ id: "d", name: "Dinesh", role: "builder" }] as never);
  Object.assign(store, {
    desk: { runs: [{ id: "r1", persona_id: "d", state: "live" }] },
    board: { as_of_seq: 1, projects: [], tasks: [{ id: "t1", project_id: "p", state: "active", run_id: "r1" }] },
    activityMarks: [{ runId: "r1", at: Date.now(), parts: [{ kind: "app", text: "Reading " }, { kind: "model", text: "r.go" }] }],
  });
  Object.assign(page.fake, { hidden: false });
  reduced = true;
  workAnswer = workOn("a", sited("a.go", { change: "deleted" }));
  const town = await city(pair as typeof wire, store);
  pass(200);
  const picture = town.lastPicture();
  const reader = picture.findIndex((call) => call.name === "drawImage" && call.args.length === 5);
  const card = picture.findLastIndex((call) => call.name === "roundRect");
  town.leave();
  Object.assign(globalThis, { Image: kept.image });
  page.fake.createElement = kept.create;
  Object.assign(page.fake, { hidden: true });
  reduced = false;
  workAnswer = { status: 200, body: { project: "p", roots: [] } };
  assert.ok(card >= 0 && reader > card, `reader ${reader}, last card ${card}`);
});

test("far out, one person's faces for one task do not crowd each other", async () => {
  const many = { ...wire, roots: [{ ...wire.roots[0], files: Array.from({ length: 2500 }, (_, i) => [`d${i % 3}/f${String(i).padStart(4, "0")}.go`, 40_000, 0]) }] };
  Object.assign(page.fake, { hidden: false });
  reduced = true;
  workAnswer = workOn("a", ...Array.from({ length: 40 }, (_, i) => sited(`d0/f${String(i * 3).padStart(4, "0")}.go`)));
  const store = new Store();
  store.setCapabilities(["snapshot.city_work"]);
  store.setPersonas([{ id: "d", name: "Dinesh" }] as never);
  const town = await city(many as typeof wire, store);
  pass(200);
  const faces = town.lastPicture().filter((call) => call.name === "roundRect" && call.args[4] === 4).map((call) => call.args as number[]);
  town.leave();
  Object.assign(page.fake, { hidden: true });
  reduced = false;
  workAnswer = { status: 200, body: { project: "p", roots: [] } };
  const [size] = [faces[0][2]];
  const step = size + 8;
  assert.ok(faces.length > 1, `${faces.length}`);
  for (const [i, [x, y]] of faces.entries()) for (const [other, z] of faces.slice(i + 1)) assert.ok(Math.hypot(x - other, y - z) > 2 * step, `faces at ${[x, y]} and ${[other, z]}`);
});

test("a new city forgets the old one's faces before it is painted", async () => {
  const town = await onSite({}, "live", true);
  const [[left, top, size]] = town.faces();
  workAnswer = workOn("a");
  page.fireWindow("focus");
  await page.settle();
  pass(3100);
  await page.settle();
  pass(48);
  workAnswer = workOn("a", sited("a.go"));
  page.fireWindow("focus");
  await page.settle();
  pass(3100);
  await page.settle();
  pass(48);
  assert.equal(town.faces().length, 1);
  workAnswer = workOn("a");
  page.fireWindow("focus");
  pass(3100);
  await page.settle();
  town.shown.fire("pointermove", { ...pointer(0), clientX: left + size / 2, clientY: top + size / 2 });
  assert.equal(town.shown.getAttribute("data-hand"), null);
  town.leave();
});

const WALL = Date.parse("2026-12-22T12:00:00Z");
const LINE = "The goal Ship the thing was pushed.";

async function party(sitesThen: unknown[] = [], { motionOff = false, earlier = false, start = wire } = {}) {
  Object.assign(page.fake, { hidden: false });
  reduced = motionOff;
  workAnswer = workOn("a", ...sitesThen);
  const store = new Store();
  store.effectEnv = { wall: () => WALL + clock };
  store.setCapabilities(["snapshot.city_work"]);
  store.setPersonas([{ id: "d", name: "Dinesh" }] as never);
  Object.assign(store, {
    board: { as_of_seq: 1, projects: [], tasks: [{ id: "t1", project_id: "p", title: "Fix the door", persona_id: "d", state: "active", run_id: "r1" }] },
    goals: [goal("g1", { brief: "Ship the thing", state: "shipped" }), goal("g2", { brief: "Elsewhere", project_id: "other", state: "shipped" })],
  });
  let seq = 0;
  const emit = (type: string, data: unknown) => store.ingest({ seq: ++seq, type, v: 1, at: new Date(WALL + clock).toISOString(), data } as never);
  const ship = (goalId = "g1") => emit("goal.shipped", { goal_id: goalId, branch: "b", pull_request: "", compare: "" });
  if (earlier) ship();
  const town = await city(start, store);
  pass(200);
  await page.settle();
  pass(200);
  const line = () => {
    const found = town.host.find("p").find((node) => node.className === "floor-toast" || node.className === "city-line");
    return found === undefined || found.hidden ? "" : found.textContent!;
  };
  const drawn = (colours: readonly string[]) => {
    const xs: number[] = [];
    let path: number[] = [];
    for (const call of town.lastPicture()) {
      if (call.name === "beginPath") path = [];
      else if (call.name === "moveTo" || call.name === "lineTo") path.push(call.args[0] as number);
      else if (call.name === "fill" && colours.includes(call.fill as string)) xs.push(...path);
    }
    return xs;
  };
  const sparks = () => drawn(SPARK_COLOURS.day);
  const dust = () => drawn(DUST_COLOURS.day);
  const cubes = () => {
    const faces = [...SPARK_COLOURS.day, ...SPARK_COLOURS.day.map((colour) => lighten(colour, 0.25)), ...DUST_COLOURS.day, ...TIMBER_COLOURS.day];
    return town.lastPicture().reduce((found, call) => {
      if (call.name === "beginPath") found.open = 0;
      else if (call.name === "moveTo") found.open++;
      else if (call.name === "fill" && faces.includes(call.fill as string)) found.all += found.open;
      return found;
    }, { open: 0, all: 0 }).all;
  };
  const middleOfSparks = () => (Math.min(...sparks()) + Math.max(...sparks())) / 2;
  const files = () => Number(town.host.find("dl")[0].find("dd")[0].find("span")[0].textContent);
  const change = async (next: Answer) => {
    workAnswer = next;
    pass(3100);
    page.fireWindow("focus");
    await page.settle();
    pass(16);
    await page.settle();
  };
  return {
    ...town,
    store,
    emit,
    ship,
    line,
    drawn,
    cubes,
    sparks,
    dust,
    middleOfSparks,
    files,
    change,
    said: () => page.region.textContent,
    leave: () => {
      town.leave();
      Object.assign(page.fake, { hidden: true });
      reduced = false;
      workAnswer = { status: 200, body: { project: "p", roots: [] } };
    },
  };
}

test("a shipped goal of this project says its one line once and shows it for eight seconds", async () => {
  const town = await party();
  town.ship();
  pass(100);
  assert.equal(town.line(), LINE);
  assert.equal(town.said(), LINE);
  page.region.textContent = "";
  town.store.setPersonas([...town.store.roster]);
  pass(7000);
  assert.equal(town.said(), "", "said once");
  assert.equal(town.line(), LINE);
  pass(1100);
  assert.equal(town.line(), "");
  town.leave();
});

test("another project's goal says nothing and plays nothing, and a mark from before the page opened is not played", async () => {
  const town = await party([], { earlier: true });
  assert.equal(town.store.effectMarks.length, 1);
  assert.equal(town.line(), "");
  assert.equal(town.sparks().length, 0);
  town.ship("g2");
  pass(500);
  assert.equal(town.line(), "");
  assert.equal(town.said(), "");
  assert.equal(town.sparks().length, 0);
  town.leave();
});

const quiet = { start: hamlet as typeof wire };

test("fireworks play for five seconds over the city, then nothing is scheduled and the city was never repainted", async () => {
  const town = await party([], quiet);
  const pictures = town.paints().length;
  assert.equal(frameCount(town), 0);
  town.ship();
  pass(600);
  assert.ok(town.sparks().length > 0);
  const painted = frameCount(town);
  assert.ok(painted > 20 && painted <= 31, `${painted}`);
  assert.ok(Math.abs(town.middleOfSparks() - 550) < 200, `none left of its buildings, so over the middle: ${town.middleOfSparks()}`);
  pass(3600);
  assert.equal(town.sparks().length, 0);
  assert.equal(frames.size, 0);
  assert.equal(frameCount(town), 0);
  assert.equal(town.paints().length, pictures);
  town.leave();
});

test("fireworks go off over the goal's buildings and follow them through a pan", async () => {
  const middles = [];
  for (const path of ["d0/f0.go", "d2/f89.go"]) {
    const town = await party([sited(path, { phase: "done", goal: "g1" })]);
    town.ship();
    pass(600);
    middles.push(town.middleOfSparks());
    town.shown.fire("wheel", { clientX: 550, clientY: 400, deltaY: -600, deltaMode: 0 });
    pass(400);
    const before = town.middleOfSparks();
    town.shown.fire("keydown", { key: "ArrowLeft" });
    pass(48);
    assert.ok(town.sparks().length > 0, "a pan does not end them");
    assert.ok(town.middleOfSparks() - before > 20, `${before} ${town.middleOfSparks()}`);
    town.leave();
  }
  assert.ok(Math.abs(middles[0] - middles[1]) > 40, `${middles}`);
});

test("with motion off the line shows and no frame is requested", async () => {
  const town = await party([], { motionOff: true, ...quiet });
  town.ship();
  assert.equal(frames.size, 0);
  pass(100);
  assert.equal(town.line(), LINE);
  assert.equal(town.sparks().length, 0);
  assert.equal(frames.size, 0);
  town.leave();
});

test("a task approved by itself has its line and no fireworks", async () => {
  const town = await party([], quiet);
  town.emit("task.landed", { task_id: "t1", landings: [{ root: "repo", branch: "b", pushed: true, pull_request: "", compare: "" }] });
  pass(600);
  assert.equal(town.line(), "The task Fix the door was pushed.");
  assert.equal(town.sparks().length, 0);
  assert.equal(frameCount(town), 0);
  town.leave();
});

test("the list shows the line and ends the fireworks", async () => {
  const town = await party();
  town.ship();
  pass(600);
  button(town, "Show the list").click();
  pass(100);
  assert.equal(town.line(), LINE);
  assert.equal(frames.size, 0);
  button(town, "Show the map").click();
  pass(100);
  assert.equal(town.sparks().length, 0, "they do not come back");
  assert.equal(town.line(), LINE);
  town.ship();
  button(town, "Show the list").click();
  town.ship();
  pass(100);
  assert.equal(frames.size, 0);
  town.leave();
});

test("a hidden page ends the fireworks, and motion turned off does too", async () => {
  const town = await party();
  town.ship();
  pass(600);
  hide();
  pass(100);
  assert.equal(frames.size, 0);
  Object.assign(page.fake, { hidden: false });
  for (const listener of page.documentListeners.get("visibilitychange") ?? []) listener({});
  pass(100);
  assert.equal(town.sparks().length, 0);
  pass(5000);
  town.ship();
  pass(600);
  assert.ok(town.sparks().length > 0);
  reduced = true;
  sitePrefs.set({ ...sitePrefs.get() });
  pass(100);
  assert.equal(town.sparks().length, 0);
  assert.equal(frames.size, 0);
  town.leave();
});

const building = [sited("d0/f39.go", { goal: "g1" }), sited("d1/fresh.go", { change: "added", goal: "g1" })];
const finished = building.map((site) => ({ ...site, phase: "done" }));

test("finished work topples its scaffolding in a puff of dust for under a second", async () => {
  const town = await party([sited("a.go")], quiet);
  assert.equal(town.dust().length, 0);
  await town.change(workOn("a", sited("a.go", { phase: "done" })));
  pass(200);
  assert.ok(town.dust().length > 0);
  pass(1000);
  assert.equal(town.dust().length, 0);
  assert.equal(frameCount(town), 0);
  town.leave();
});

test("with motion off finished work raises no dust", async () => {
  const town = await party(building, { motionOff: true });
  await town.change(workOn("a", ...finished));
  pass(200);
  assert.equal(town.dust().length, 0);
  assert.equal(frames.size, 0);
  town.leave();
});

test("the first answer after the page was hidden plays nothing", async () => {
  const town = await party(building);
  hide();
  workAnswer = workOn("a", ...finished);
  pass(4000);
  Object.assign(page.fake, { hidden: false });
  for (const listener of page.documentListeners.get("visibilitychange") ?? []) listener({});
  await page.settle();
  pass(200);
  assert.equal(town.dust().length, 0);
  await town.change(workOn("a", ...building));
  await town.change(workOn("a", ...finished));
  pass(200);
  assert.ok(town.dust().length > 0, "the next one does");
  town.leave();
});

const doomed = [sited("d0/f39.go", { change: "deleted", phase: "done" })];
const lacking = (path: string) => ({ ...wire, roots: [{ ...wire.roots[0], files: wire.roots[0].files.filter(([name]) => name !== path) }] });

async function demolishing(options = {}) {
  const town = await party(doomed, options);
  assert.equal(town.files(), 90);
  town.disk(lacking("d0/f39.go"));
  await town.change(workOn("b"));
  return town;
}

test("a deleted building comes down in dust on the city as it was, and only then the city is laid out anew", async () => {
  const town = await demolishing();
  pass(300);
  assert.equal(town.files(), 90);
  assert.ok(town.dust().length > 0);
  const pictures = town.paints().length;
  pass(300);
  assert.equal(town.paints().length, pictures, "the city is painted once without it, not every frame");
  pass(500);
  assert.equal(town.files(), 89);
  pass(1500);
  assert.equal(town.dust().length, 0);
  town.leave();
});

test("the sinking building is drawn again, lower, over the city", async () => {
  const town = await demolishing();
  const tops = () => town.lastPicture().filter((call) => call.name === "translate").map((call) => call.args[1] as number);
  pass(100);
  const [early] = tops();
  pass(400);
  const [later] = tops();
  assert.ok(early > 0 && later > early, `${early} ${later}`);
  town.leave();
});

test("a scan that arrives during a demolition waits for it", async () => {
  const town = await demolishing();
  pass(200);
  await town.rescan({ ...wire, roots: [{ ...wire.roots[0], files: lacking("d0/f39.go").roots[0].files.slice(1) }] });
  pass(100);
  assert.equal(town.files(), 90);
  pass(700);
  assert.equal(town.files(), 88);
  town.leave();
});

for (const [name, end] of [
  ["a press", (town: Awaited<ReturnType<typeof party>>) => town.shown.fire("pointerdown", pointer(20))],
  ["the list", (town: Awaited<ReturnType<typeof party>>) => button(town, "Show the list").click()],
  ["a hidden page", () => hide()],
  ["motion turned off", () => ((reduced = true), sitePrefs.set({ ...sitePrefs.get() }))],
] as const) {
  test(`${name} ends a demolition at once and the new city applies`, async () => {
    const town = await demolishing();
    pass(200);
    assert.equal(town.files(), 90);
    end(town);
    assert.equal(town.files(), 89);
    town.leave();
  });
}

test("with motion off a deleted building is simply gone", async () => {
  const town = await demolishing({ motionOff: true });
  assert.equal(town.files(), 89);
  assert.equal(town.dust().length, 0);
  town.leave();
});


const crowd = wire.roots[0].files.slice(0, 30).map(([path]) => sited(path as string, { goal: "g1" }));

test("thirty finished buildings during fireworks stay within 600 particles on the page", async () => {
  const town = await party(crowd);
  town.ship();
  pass(100);
  await town.change(workOn("a", ...crowd.map((site) => ({ ...site, phase: "done" }))));
  let most = 0;
  let dusty = 0;
  for (let frame = 0; frame < 20; frame++) {
    pass(48);
    most = Math.max(most, town.cubes());
    dusty = Math.max(dusty, town.dust().length);
  }
  assert.ok(dusty > 0, "some dust is still there");
  assert.ok(most > 300 && most <= 600, `${most}`);
  town.leave();
});

test("only this goal's buildings get its shells", async () => {
  const middles = [];
  for (const others of [[], [sited("d2/f89.go", { phase: "done", goal: "g2", task: "t2" })]]) {
    const town = await party([sited("d0/f0.go", { phase: "done", goal: "g1" }), ...others]);
    town.ship();
    pass(1200);
    middles.push(town.middleOfSparks());
    town.leave();
  }
  assert.equal(middles[1], middles[0]);
});

test("fireworks follow a slide to a new layout", async () => {
  const fewer = { ...wire, roots: [{ ...wire.roots[0], files: wire.roots[0].files.filter((_, i) => i % 3 === 2) }] };
  const at = async (rescan: boolean, ms: number) => {
    const town = await party([sited("d2/f89.go", { phase: "done", goal: "g1" })]);
    town.ship();
    pass(1200);
    if (rescan) await town.rescan(fewer);
    pass(ms);
    const middle = town.middleOfSparks();
    town.leave();
    return middle;
  };
  const still = await at(false, 32);
  const sliding = await at(true, 32);
  const landed = await at(true, 640);
  const stillLater = await at(false, 640);
  assert.ok(Math.abs(sliding - still) < 12, `${still} ${sliding}`);
  assert.ok(Math.abs(landed - stillLater) > 30, `${stillLater} ${landed}`);
});

test("a second goal shipped three seconds later waits its turn, then plays", async () => {
  const town = await party([], quiet);
  town.ship();
  pass(3000);
  town.ship();
  pass(6000);
  assert.ok(town.sparks().length > 0, "the second is playing after the first ended");
  pass(1200);
  assert.equal(town.sparks().length, 0);
  assert.equal(frames.size, 0);
  town.leave();
});

test("a goal shipped while the page is hidden is not played on return", async () => {
  const town = await party([], quiet);
  hide();
  town.ship();
  pass(500);
  Object.assign(page.fake, { hidden: false });
  for (const listener of page.documentListeners.get("visibilitychange") ?? []) listener({});
  town.store.setPersonas([...town.store.roster]);
  pass(500);
  assert.equal(town.line(), "");
  assert.equal(town.sparks().length, 0);
  town.leave();
});

test("a second line has eight seconds of its own, and closing the page stops its timer", async () => {
  const town = await party([], { motionOff: true, ...quiet });
  town.ship();
  pass(5000);
  town.ship();
  pass(4000);
  assert.equal(town.line(), LINE, "the first timer does not end the second line");
  pass(4100);
  assert.equal(town.line(), "");
  town.ship();
  const element = town.host.find("p").find((node) => node.className === "floor-toast")!;
  town.leave();
  pass(9000);
  assert.equal(element.hidden, false);
});

test("by night the sparks and the dust take the night colours", async () => {
  sitePrefs.set({ theme: "night" });
  const town = await party([sited("a.go")], quiet);
  town.ship();
  await town.change(workOn("a", sited("a.go", { phase: "done" })));
  pass(200);
  town.ship();
  pass(2000);
  assert.ok(town.drawn(SPARK_COLOURS.night).length > 0);
  assert.equal(town.sparks().length, 0);
  await town.change(workOn("a", sited("a.go")));
  await town.change(workOn("a", sited("a.go", { phase: "done" })));
  pass(100);
  assert.ok(town.drawn(DUST_COLOURS.night).length > 0);
  assert.equal(town.dust().length, 0);
  town.leave();
  sitePrefs.set({ theme: "system" });
});

test("topping out draws the planks and poles of the scaffolding", async () => {
  const town = await party([sited("a.go")], quiet);
  await town.change(workOn("a", sited("a.go", { phase: "done" })));
  pass(100);
  for (const colour of TIMBER_COLOURS.day) assert.ok(town.drawn([colour]).length > 0, colour);
  town.leave();
});

test("a scan that empties the project during fireworks ends them and asks for no frame", async () => {
  const town = await party([], quiet);
  town.ship();
  pass(600);
  assert.ok(town.sparks().length > 0);
  await town.rescan(nothing);
  Object.assign(town.stage, { box: { x: 0, y: 0, left: 0, top: 0, width: 0, height: 0 } });
  resized();
  pass(200);
  assert.equal(frames.size, 0);
  town.leave();
});

const masks = (calls: Recorded["calls"]) => calls.filter((call) => call.name === "clip" && call.args[0] === "evenodd").length;

test("a sinking building is cut at the ground and hidden behind nearer ones, and so is its dust", async () => {
  const town = await demolishing();
  pass(200);
  const calls = town.lastPicture();
  const sinks = calls.findIndex((call) => call.name === "translate");
  const ground = calls.slice(0, sinks).findIndex((call, i) => call.name === "clip" && call.args.length === 0 && calls.slice(i - 8, i).filter((c) => (c.name === "moveTo" || c.name === "lineTo") && c.args[1] === 0).length === 2);
  assert.ok(ground >= 0, "clipped above the ground");
  assert.ok(masks(calls.slice(ground, sinks)) > 0, "masked behind nearer buildings");
  const cloud = calls.findIndex((call) => call.name === "fill" && DUST_COLOURS.day.includes(call.fill as string));
  const since = calls.slice(0, cloud).findLastIndex((call) => call.name === "translate");
  assert.ok(since >= 0 && masks(calls.slice(calls.slice(0, cloud).findLastIndex((call) => call.name === "restore"), cloud)) > 0, "the cloud is masked too");
  town.leave();
});

test("reduced motion turned on in the system during a fall ends it", async () => {
  const town = await demolishing();
  pass(200);
  assert.equal(town.files(), 90);
  reduced = true;
  motionListeners.forEach((run) => run());
  pass(32);
  assert.equal(town.files(), 89);
  assert.equal(town.dust().length, 0);
  town.leave();
});

test("the line is on the stage over the map and above the list over the list", async () => {
  const town = await party([], quiet);
  town.ship();
  const stage = town.host.find("section").find((node) => node.className === "city-stage")!;
  const listing = town.host.find("section").find((node) => node.className === "city-list")!;
  const line = () => town.host.find("p").find((node) => node.textContent === LINE)!;
  assert.equal(line().parentElement, stage);
  assert.equal(line().className, "floor-toast");
  button(town, "Show the list").click();
  assert.equal(line().parentElement, town.host);
  assert.equal(town.host.children.indexOf(line()), town.host.children.indexOf(listing) - 1);
  assert.equal(line().className, "city-line");
  button(town, "Show the map").click();
  assert.equal(line().parentElement, stage);
  town.leave();
});

for (const theme of ["day", "night"] as const) {
  test(`by ${theme} the city is veiled behind the fireworks and cleared after them`, async () => {
    sitePrefs.set({ theme });
    const town = await party([], quiet);
    const veils = () => town.lastPicture().flatMap((call, at) => (call.name === "fillRect" && call.fill === VEILS[theme] ? [at] : []));
    town.ship();
    pass(1000);
    const sparks = town.lastPicture().findIndex((call) => call.name === "fill" && SPARK_COLOURS[theme].includes(call.fill as string));
    assert.equal(veils().length, 1);
    assert.ok(veils()[0]! < sparks);
    pass(SHIP_MS);
    assert.equal(veils().length, 0);
    town.leave();
    sitePrefs.set({ theme: "system" });
  });
}

for (const [what, after] of [
  ["one more site of the goal", [sited("d0/f0.go", { phase: "done", goal: "g1" }), sited("d2/f89.go", { phase: "done", goal: "g1" }), sited("d1/f43.go", { phase: "done", goal: "g1" })]],
  ["one site fewer", [sited("d2/f89.go", { phase: "done", goal: "g1" })]],
  ["another task's new file", [sited("d0/f0.go", { phase: "done", goal: "g1" }), sited("d2/f89.go", { phase: "done", goal: "g1" }), sited("d1/fresh.go", { change: "added", goal: "g2", task: "t2" })]],
] as const) {
  test(`the shells in the air stay over their buildings through ${what}`, async () => {
    const before = [sited("d0/f0.go", { phase: "done", goal: "g1" }), sited("d2/f89.go", { phase: "done", goal: "g1" })];
    const at = async (next: readonly unknown[]) => {
      const town = await party(before);
      town.ship();
      pass(100);
      await town.change(workOn("a", ...next));
      const xs = town.sparks();
      town.leave();
      return xs;
    };
    const still = await at(before);
    const moved = await at(after);
    assert.ok(still.length > 0);
    assert.equal(moved.length, still.length);
    assert.ok(moved.every((x, i) => Math.abs(x - still[i]!) < 12), `${Math.max(...moved.map((x, i) => Math.abs(x - still[i]!)))}`);
  });
}
