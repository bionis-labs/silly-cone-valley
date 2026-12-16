import assert from "node:assert/strict";
import { test } from "node:test";

import { motionAllowed } from "../prefs.ts";
import { enterPage, leaveWithGhost, MOTION, STAGGER_MAX, STAGGER_MS, startMotion, type MotionEnv } from "./motion.ts";

type Played = { frames: Keyframe[]; options: KeyframeAnimationOptions };

function block(hidden = false) {
  const played: Played[] = [];
  const node = { hidden, checkVisibility: () => !hidden, animate: (frames: Keyframe[], options: KeyframeAnimationOptions) => (played.push({ frames, options }), { finished: Promise.resolve() }) };
  return { node, played };
}

const env = (allowed: boolean, later: (() => void)[] = []): MotionEnv => ({ allowed: () => allowed, later: (run) => void later.push(run) });

function pageOf(blocks: ReturnType<typeof block>[], floor?: string) {
  return { dataset: floor === undefined ? {} : { floor }, children: blocks.map((item) => item.node) } as unknown as HTMLElement;
}

test("Motion follows the owner's choice first and the device only under Match system", () => {
  assert.equal(motionAllowed("full", true), true);
  assert.equal(motionAllowed("reduced", false), false);
  assert.equal(motionAllowed("system", false), true);
  assert.equal(motionAllowed("system", true), false);
});

test("a page rises in at most six steps a stagger apart, skipping what is hidden", () => {
  const blocks = [block(), block(true), ...Array.from({ length: 8 }, () => block())];
  enterPage(pageOf(blocks), env(true));
  const played = blocks.flatMap((item) => item.played);
  assert.equal(played.length, STAGGER_MAX);
  assert.equal(blocks[1].played.length, 0);
  assert.deepEqual(played.map(({ options }) => options.delay), Array.from({ length: STAGGER_MAX }, (_, index) => index * STAGGER_MS));
  for (const { frames, options } of played) {
    assert.equal(options.duration, MOTION.base);
    assert.equal(options.fill, "backwards");
    assert.deepEqual(Object.keys(frames[0]).sort(), ["opacity", "translate"]);
  }
});

test("with motion off, a hidden page or the Floor's map, a page enters at once", () => {
  const off = [block(), block()];
  enterPage(pageOf(off), env(false));
  const map = [block(), block()];
  enterPage(pageOf(map, "map"), env(true));
  assert.equal([...off, ...map].flatMap((item) => item.played).length, 0);
});

function leaving(allowed: boolean) {
  const appended: unknown[] = [];
  const later: (() => void)[] = [];
  (globalThis as { document?: unknown }).document = { hidden: false, body: { append: (node: unknown) => appended.push(node) } };
  const ghost = {
    attributes: new Map<string, string>([["id", "toast-1"]]),
    classes: new Set<string>(),
    style: {} as Record<string, string>,
    inert: false,
    removed: 0,
    removeAttribute(name: string) {
      this.attributes.delete(name);
    },
    setAttribute(name: string, value: string) {
      this.attributes.set(name, value);
    },
    classList: { add: (name: string) => ghost.classes.add(name) },
    remove() {
      ghost.removed++;
    },
    animate: () => ({ finished: new Promise<void>(() => {}) }),
  };
  const node = { isConnected: true, getBoundingClientRect: () => ({ left: 10, top: 20, width: 300, height: 48 }), cloneNode: () => ghost, animate: () => ({ finished: Promise.resolve() }) } as unknown as HTMLElement;
  leaveWithGhost(node, env(allowed, later));
  return { appended, later, ghost };
}

test("a toast that leaves fades out as a copy no one can reach, and the copy is gone once the fade ends", () => {
  const { appended, later, ghost } = leaving(true);
  assert.deepEqual(appended, [ghost]);
  assert.equal(ghost.attributes.get("aria-hidden"), "true");
  assert.equal(ghost.attributes.has("id"), false);
  assert.equal(ghost.inert, true);
  assert.ok(ghost.classes.has("motion-ghost"));
  assert.equal(ghost.style.animation, "none");
  assert.equal(ghost.style.position, "fixed");
  assert.equal(later.length, 1);
  later[0]();
  assert.equal(ghost.removed, 1);
});

test("with motion off nothing is copied, so a dismissed toast simply goes", () => {
  const { appended, later } = leaving(false);
  assert.deepEqual(appended, []);
  assert.deepEqual(later, []);
});

test("a switch remembers which way it moved, so its knob slides that way, and stopping removes every listener", () => {
  class FakeElement {}
  class FakeInput extends FakeElement {
    type = "checkbox";
    checked = true;
    dataset: Record<string, string> = {};
    getAttribute = (name: string) => (name === "role" ? "switch" : null);
    closest = () => null;
  }
  Object.assign(globalThis, { Element: FakeElement, HTMLInputElement: FakeInput });
  const listeners = new Map<string, (event: Event) => void>();
  const root = { addEventListener: (type: string, run: (event: Event) => void) => listeners.set(type, run), removeEventListener: (type: string) => listeners.delete(type) } as unknown as Document;
  const stop = startMotion(root, env(true));
  const input = new FakeInput();
  listeners.get("change")!({ target: input } as unknown as Event);
  assert.equal(input.dataset.moved, "on");
  input.checked = false;
  listeners.get("change")!({ target: input } as unknown as Event);
  assert.equal(input.dataset.moved, "off");
  stop();
  assert.equal(listeners.size, 0);
});
