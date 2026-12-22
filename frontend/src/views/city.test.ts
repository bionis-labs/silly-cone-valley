import assert from "node:assert/strict";
import { test } from "node:test";

import { Store } from "../store.ts";
import { installPage } from "../testing/pageenv.ts";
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
  matchMedia: (query: string) => ({ matches: query.includes("reduced-motion") ? reduced : dark }),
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
performance.now = () => clock;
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

async function city(start = wire) {
  let answer = start;
  page.reset({ "/api/v1/snapshot/city-file": () => ({ status: 200, body: {} }), "/api/v1/snapshot/city": () => ({ status: 200, body: answer }) });
  made.length = 0;
  timers.clear();
  frames.clear();
  const { mountCity } = await import("./city.ts");
  const host = new TestElement("div", page.fake);
  page.body.append(host);
  const leave = mountCity(host as unknown as HTMLElement, new Store(), "p");
  await page.settle();
  const shown = host.querySelector("canvas") as unknown as Recorded & { box: unknown };
  const still = made.find((canvas) => canvas !== (shown as unknown))!;
  Object.assign(host.find("section")[0], { box: { x: 0, y: 0, left: 0, top: 0, width: 1100, height: 800 } });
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
  return { shown, leave, paints, lastPicture, picture, rescan, opened };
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

async function movedPoint() {
  const { shown, leave, opened } = await city();
  const spots: [number, number][] = [];
  for (let x = 200; x <= 900; x += 70) for (let y = 200; y <= 600; y += 50) spots.push([x, y]);
  const pick = async (at: [number, number]) => {
    const before = opened().length;
    click(shown, at);
    await page.settle();
    pass(48);
    return opened()[before] ?? null;
  };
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
