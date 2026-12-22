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
  matchMedia: (query: string) => ({ matches: query.includes("reduced-motion") && reduced }),
  setTimeout: (run: () => void, delay: number) => (timers.set(++ids, { due: clock + delay, run }), ids),
  clearTimeout: (id: number) => void timers.delete(id),
});
Object.assign(globalThis, {
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  requestAnimationFrame: (run: (now: number) => void) => (frames.set(++ids, run), ids),
  cancelAnimationFrame: (id: number) => void frames.delete(id),
  Path2D: class {
    moveTo() {}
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

async function city() {
  page.reset({ "/api/v1/snapshot/city": () => ({ status: 200, body: wire }) });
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
  return { shown, leave, paints, lastPicture };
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
