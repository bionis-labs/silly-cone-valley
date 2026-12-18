import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { CAP_FROM, DIAMETERS, DURATION_MS, FRAME_MS, introFrame, LAYERS, layoutOf, playIntro, PLAN, stillCone, TEXT_CELLS, TEXT_COLUMNS, TEXT_HEIGHT, VOXELS, type IntroFrame, type IntroHost } from "./launchintro.ts";
import { TEXT_ROWS, TEXT_TOP } from "./logocells.ts";

test("the lettering is the rail logo's own, read from the page's svg", () => {
  const page = readFileSync(new URL("../index.html", import.meta.url), "utf8");
  const svg = page.slice(page.indexOf('viewBox="0 0 720 576"'), page.indexOf("</svg>"));
  const code: Record<string, string> = { "logo-text": "t", "logo-hyphen": "h" };
  const grid = Array.from({ length: 36 }, () => Array.from({ length: 45 }, () => "."));
  for (const path of svg.matchAll(/<path class="([\w-]+)" d="([^"]+)"/g))
    if (path[1] in code)
      for (const rect of path[2].matchAll(/M(\d+) (\d+)h(\d+)v(\d+)h-\d+Z/g)) {
        const [x, y, w, h] = rect.slice(1).map(Number);
        for (let row = y / 16; row < (y + h) / 16; row++) for (let col = x / 16; col < (x + w) / 16; col++) grid[row][col] = code[path[1]];
      }
  assert.deepEqual(TEXT_ROWS, grid.slice(TEXT_TOP).map((row) => row.join("")));
  assert.equal(TEXT_COLUMNS, 45);
  assert.equal(TEXT_HEIGHT, 20);
});

test("the cone is a stack of round layers growing to a 12 wide rim, like the app icon", () => {
  assert.equal(LAYERS, 10);
  assert.equal(VOXELS[0].length, 4);
  for (const [z, layer] of VOXELS.entries()) {
    const xs = layer.map((cell) => cell.x);
    assert.equal(Math.max(...xs) - Math.min(...xs) + 1, DIAMETERS[z]);
  }
  assert.ok(VOXELS.every((layer, z) => z === 0 || layer.length >= VOXELS[z - 1].length));
  assert.ok(VOXELS.every((layer) => layer.some((cell) => cell.front)));
});

test("the frame is a pure function of time and ends as the assembled cone with its lettering", () => {
  assert.deepEqual(introFrame(700), introFrame(700));
  const done = introFrame(1100);
  assert.equal(done.slabs.length, LAYERS);
  assert.ok(done.slabs.every((slab) => slab.lift === 0));
  assert.equal(done.squash, 1);
  assert.equal(done.textColumns, TEXT_COLUMNS);
  assert.equal(done.alpha, 1);
  assert.deepEqual(stillCone().slabs, done.slabs);
});

test("at the start only the tip has started and no text shows", () => {
  const first = introFrame(0);
  assert.deepEqual(first.slabs.map((slab) => slab.z), [0]);
  assert.equal(first.textColumns, 0);
  assert.equal(first.sparkle, null);
});

test("layers drop in from the tip up and land one after another", () => {
  const counts = [0, 100, 200, 300, 400, 600].map((t) => introFrame(t).slabs.length);
  assert.deepEqual(counts, [...counts].sort((a, b) => a - b));
  assert.ok(introFrame(10).slabs[0].lift > 0);
  assert.deepEqual(introFrame(250).slabs.map((slab) => slab.z), [0, 1, 2, 3, 4, 5]);
});

test("the cap lands with one squash and no more", () => {
  const squashes: number[] = [];
  for (let t = 400; t < 1000; t += 5) squashes.push(introFrame(t).squash);
  assert.ok(squashes.some((s) => s < 1));
  assert.equal(squashes.filter((s, i) => i > 0 && squashes[i - 1] < 1 && s === 1).length, 1);
  assert.ok(CAP_FROM < LAYERS && PLAN === 12);
});

test("the sparkle is brief and the text sweeps in left to right", () => {
  const sparks = Array.from({ length: 150 }, (_, i) => introFrame(i * 10).sparkle).filter((sparkle) => sparkle !== null);
  assert.ok(sparks.length > 0 && sparks.length < 40);
  assert.equal(introFrame(1200).sparkle, null);
  assert.ok(introFrame(750).textColumns < introFrame(850).textColumns);
  assert.ok(TEXT_CELLS.some((cell) => cell.hyphen));
});

test("it fades only at the end", () => {
  assert.equal(introFrame(1299).alpha, 1);
  assert.ok(introFrame(1400).alpha < 1);
  assert.equal(introFrame(DURATION_MS).alpha, 0);
});

test("the layout stays on screen, on whole pixels, from a phone to a big window", () => {
  for (const [w, h] of [[400, 800], [1920, 1080], [3840, 2160], [300, 300]] as const) {
    const layout = layoutOf(w, h);
    assert.ok(layout.coneLeft >= 0 && layout.coneTop >= 0 && layout.textLeft >= 0, `${w}x${h}`);
    assert.equal(layout.voxel % 8, 0);
    assert.ok(layout.textTop + TEXT_HEIGHT * layout.cell <= h + 8 * TEXT_HEIGHT);
  }
});

function host(overrides: Partial<{ allowed: boolean; seen: boolean; visible: boolean }> = {}) {
  let clock = 0;
  const queue: ((now: number) => void)[] = [];
  const painted: IntroFrame[] = [];
  let removed = 0;
  let skip: () => void = () => undefined;
  let unskipped = 0;
  let marked = 0;
  let visible = overrides.visible ?? true;
  const watchers = new Set<() => void>();
  const value: IntroHost = {
    allowed: () => overrides.allowed ?? true,
    visible: () => visible,
    onVisible: (run) => (watchers.add(run), () => void watchers.delete(run)),
    seen: () => overrides.seen ?? false,
    markSeen: () => void marked++,
    now: () => clock,
    next: (run) => queue.push(run),
    stop: () => undefined,
    show: () => ({ paint: (frame) => void painted.push(frame), remove: () => void removed++ }),
    onSkip: (run) => ((skip = run), () => void unskipped++),
  };
  const step = (ms: number) => {
    clock += ms;
    queue.splice(0).forEach((run) => run(clock));
  };
  const show = () => {
    visible = true;
    [...watchers].forEach((run) => run());
  };
  return { value, step, show, waiting: () => watchers.size, painted, removed: () => removed, unskipped: () => unskipped, marked: () => marked, pending: () => queue.length, skip: () => skip() };
}

test("it plays once, at no more than 30 frames a second, then leaves nothing scheduled", () => {
  const h = host();
  assert.ok(playIntro(h.value));
  for (let i = 0; i < 120; i++) h.step(16.7);
  assert.equal(h.removed(), 1);
  assert.equal(h.pending(), 0);
  assert.equal(h.unskipped(), 1);
  assert.equal(h.marked(), 1);
  assert.ok(h.painted.length <= 1 + Math.ceil(DURATION_MS / FRAME_MS) + 2);
  assert.ok(h.painted.length > 20);
});

test("it never starts when motion is off or it already played", () => {
  for (const options of [{ allowed: false }, { seen: true }]) {
    const h = host(options);
    assert.equal(playIntro(h.value), null);
    assert.equal(h.painted.length, 0);
    assert.equal(h.marked(), 0);
  }
});

test("any key or click ends it at once and stops the loop", () => {
  const h = host();
  playIntro(h.value);
  h.step(100);
  h.skip();
  assert.equal(h.removed(), 1);
  h.step(100);
  assert.equal(h.pending(), 0);
  h.skip();
  assert.equal(h.removed(), 1);
});

test("a window that is hidden at load plays it once, when it is first shown", () => {
  const h = host({ visible: false });
  assert.ok(playIntro(h.value));
  assert.equal(h.painted.length, 0);
  assert.equal(h.marked(), 0);
  assert.equal(h.waiting(), 1);
  h.show();
  assert.equal(h.waiting(), 0);
  assert.equal(h.marked(), 1);
  for (let i = 0; i < 120; i++) h.step(16.7);
  assert.equal(h.removed(), 1);
  assert.ok(h.painted.length > 20);
});

test("a hidden window waits for nothing when motion is off or it already played", () => {
  for (const options of [{ allowed: false }, { seen: true }]) {
    const h = host({ ...options, visible: false });
    assert.equal(playIntro(h.value), null);
    assert.equal(h.waiting(), 0);
  }
});
