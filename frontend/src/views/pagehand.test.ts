import assert from "node:assert/strict";
import { test } from "node:test";

import { HAND_STATES } from "../floorhand.ts";
import { recordingCanvas, type Recorded } from "../testing/recording.ts";
import { TestElement, type Owner } from "../testing/testdom.ts";
import type { HandArt } from "./floorcursor.ts";
import { startPageHands, type PagePointer } from "./pagehand.ts";

type Options = { art?: boolean; enabled?: boolean; dpr?: number; corner?: (target: unknown) => boolean };

function open(options: Options = {}) {
  const owner: Owner = { activeElement: null };
  const root = new TestElement("html", owner);
  const body = new TestElement("body", owner);
  root.append(body);
  const overlay = recordingCanvas(owner);
  const listeners = new Map<string, Set<(event: PagePointer) => void>>();
  const watchers = new Set<() => void>();
  const leaving = new Set<() => void>();
  const state = { enabled: options.enabled ?? true, dpr: options.dpr ?? 1 };
  const stop = startPageHands({
    listen: (type, listener) => {
      listeners.set(type, (listeners.get(type) ?? new Set()).add(listener));
      return () => void listeners.get(type)?.delete(listener);
    },
    root,
    overlay: overlay as unknown as HTMLCanvasElement,
    ratio: () => state.dpr,
    enabled: () => state.enabled,
    corner: options.corner === undefined ? undefined : (target) => options.corner!(target),
    watch: (changed) => {
      watchers.add(changed);
      return () => void watchers.delete(changed);
    },
    away: (left) => {
      leaving.add(left);
      return () => void leaving.delete(left);
    },
    sprites: (ready) => {
      if (options.art ?? true) ready(Object.fromEntries(HAND_STATES.map((sprite) => [sprite, { sprite }])) as unknown as HandArt);
    },
  });
  const fire = (type: string, target: TestElement | null, at: [number, number] = [300, 200], extra: Partial<PagePointer> = {}) => {
    const event: PagePointer = { pointerType: "mouse", clientX: at[0], clientY: at[1], button: 0, buttons: 0, target, relatedTarget: target, ...extra };
    for (const listener of listeners.get(type) ?? []) listener(event);
  };
  const add = (tag: string, attributes: Record<string, string> = {}, parent: TestElement = body) => {
    const made = new TestElement(tag, owner);
    for (const [name, value] of Object.entries(attributes)) made.setAttribute(name, value);
    parent.append(made);
    return made;
  };
  return { root, body, overlay, fire, add, state, stop, listeners, leave: () => [...leaving].forEach((left) => left()), settings: () => [...watchers].forEach((changed) => changed()) };
}

type Harness = ReturnType<typeof open>;

const systemCursor = (h: Harness) => h.root.getAttribute("data-hands") === "off" && h.overlay.hidden;

function shown(h: Harness) {
  if (h.overlay.hidden || h.root.getAttribute("data-hands") !== "on") return null;
  const draw = h.overlay.calls.filter((call) => call.name === "drawImage").at(-1)!;
  return { state: (draw.args[0] as { sprite: string }).sprite, size: draw.args.slice(3), smooth: draw.smooth, transform: draw.transform, at: h.overlay.style.transform };
}

test("before a mouse comes, and with no art, the page keeps the system cursor", () => {
  const h = open();
  assert.equal(systemCursor(h), true);
  const none = open({ art: false });
  none.fire("pointermove", none.add("p"));
  assert.equal(systemCursor(none), true, "the sprites never loaded");
});

test("over the page the pointing hand is drawn at 2x, nearest-neighbour, its fingertip on the pointer, and the system cursor is hidden", () => {
  const h = open();
  h.fire("pointermove", h.add("p"), [300.4, 200.6]);
  const hand = shown(h)!;
  assert.deepEqual([hand.state, hand.size, hand.smooth, hand.at], ["point-auto", [64, 64], false, "translate(280px, 185px)"]);
  assert.deepEqual([h.overlay.width, h.overlay.height], [96, 96]);
  assert.equal(h.root.getAttribute("data-hands"), "on");
});

test("a rail link, a button and a link point to say they can be clicked, the press clicks, and the release points again", () => {
  const h = open();
  const rail = h.add("nav");
  const link = h.add("a", { href: "#/inbox" }, rail);
  const icon = h.add("svg", {}, link);
  h.fire("pointermove", icon);
  assert.equal(shown(h)!.state, "hover-pointer");
  h.fire("pointerdown", icon, [300, 200], { buttons: 1 });
  assert.equal(shown(h)!.state, "click");
  h.fire("pointermove", icon, [302, 200], { buttons: 1 });
  assert.equal(shown(h)!.state, "click", "still pressed while it moves");
  h.fire("pointerup", icon);
  assert.equal(shown(h)!.state, "hover-pointer");
  h.fire("pointerover", h.add("button"));
  assert.equal(shown(h)!.state, "hover-pointer", "a pointerover after a scroll counts as a move");
});

const marks = (h: Harness) => h.overlay.calls.filter((call) => call.name === "fillRect").map((call) => [call.fill, ...call.args]);

test("only the pointing hand carries a dot on its fingertip, in the hand's own dark outline and light fill, centred on the pointer", () => {
  const h = open();
  h.fire("pointermove", h.add("p"), [300, 200]);
  assert.deepEqual(marks(h), []);
  h.fire("pointermove", h.add("button"), [300, 200]);
  assert.deepEqual(marks(h), [["#424b66", 16, 12, 8, 8], ["#fafafa", 18, 14, 4, 4]]);
});

test("a text field or text area keeps the hand and puts an I-beam on the fingertip, and moving off brings the dot back", () => {
  const h = open();
  h.fire("pointermove", h.add("input", { type: "text" }));
  assert.equal(shown(h)!.state, "hover-pointer");
  const beam = marks(h);
  assert.equal(beam.length, 6, "a white outline and a black shape for each of the three bars");
  assert.deepEqual(beam.slice(3).map((rect) => rect[0]), ["#424b66", "#424b66", "#424b66"]);
  h.fire("pointermove", h.add("textarea"));
  assert.equal(shown(h)!.state, "hover-pointer");
  h.overlay.calls.length = 0;
  h.fire("pointermove", h.add("button"));
  assert.equal(marks(h).length, 2);
});

test("a disabled button and a select keep the hand too, the select pointing and the disabled one plain", () => {
  const h = open();
  const off = h.add("button");
  off.disabled = true;
  h.fire("pointermove", off);
  assert.equal(shown(h)!.state, "point-auto");
  h.fire("pointermove", h.add("select"));
  assert.equal(shown(h)!.state, "hover-pointer");
});

test("the resize corner of a text area is an open hand, grabbing while pressed, and the dot stays on", () => {
  const h = open({ corner: (target) => (target as TestElement).localName === "textarea" });
  const area = h.add("textarea");
  h.fire("pointermove", area);
  assert.equal(shown(h)!.state, "hand-open");
  h.overlay.calls.length = 0;
  h.fire("pointerdown", area, [300, 200], { buttons: 1 });
  assert.equal(shown(h)!.state, "grab");
  assert.equal(marks(h).length, 2);
  h.fire("pointerup", area);
  h.fire("pointermove", h.add("p"));
  assert.equal(shown(h)!.state, "point-auto");
});

test("over the Floor's map, which draws its own hand, the page's hand hides and the system cursor stays hidden", () => {
  const h = open();
  const stage = h.add("div", { class: "floor-stage", "data-hand": "on" });
  h.fire("pointermove", h.add("canvas", {}, stage));
  assert.deepEqual([h.overlay.hidden, h.root.getAttribute("data-hands")], [true, "on"]);
  stage.setAttribute("data-hand", "off");
  h.fire("pointermove", h.add("canvas", {}, stage));
  assert.equal(shown(h)!.state, "point-auto", "when the map's hand is off the page's hand covers it");
});

test("moving onto a framed preview hides the hand instead of leaving it at the edge, and moving off brings it back", () => {
  const h = open();
  const panel = h.add("div");
  h.fire("pointermove", panel);
  assert.notEqual(shown(h), null);
  h.fire("pointerover", h.add("iframe", {}, panel));
  assert.equal(systemCursor(h), true);
  h.fire("pointerover", panel);
  assert.equal(shown(h)!.state, "point-auto");
});

test("a touch, a pen, leaving the window and a cancelled pointer give the system cursor back; a press that ended outside does not stick", () => {
  const h = open();
  const p = h.add("p");
  h.fire("pointermove", p);
  h.fire("pointermove", p, [300, 200], { pointerType: "touch" });
  assert.equal(systemCursor(h), true, "touch");
  h.fire("pointermove", p);
  h.fire("pointermove", p, [300, 200], { pointerType: "pen" });
  assert.equal(systemCursor(h), true, "pen");
  h.fire("pointermove", p);
  h.fire("pointerout", p, [300, 200], { relatedTarget: h.add("div") });
  assert.equal(shown(h)!.state, "point-auto", "moving between elements is not leaving");
  h.fire("pointerout", p, [300, 200], { relatedTarget: null });
  assert.equal(systemCursor(h), true, "left the window");
  h.fire("pointermove", p);
  h.fire("pointercancel", p);
  assert.equal(systemCursor(h), true, "cancelled");
  h.fire("pointerdown", p, [300, 200], { buttons: 1 });
  h.fire("pointermove", p, [320, 200], { buttons: 0 });
  assert.equal(shown(h)!.state, "point-auto", "the button came up outside the window: no stuck click");
});

test("the Hand cursors setting off gives the system cursor back at once on every page, and on brings the hand back", () => {
  const h = open();
  const button = h.add("button");
  h.fire("pointermove", button);
  assert.equal(shown(h)!.state, "hover-pointer");
  h.state.enabled = false;
  h.settings();
  assert.equal(systemCursor(h), true);
  h.fire("pointermove", button);
  assert.equal(systemCursor(h), true, "and it stays off while the pointer moves");
  h.state.enabled = true;
  h.settings();
  assert.equal(shown(h)!.state, "hover-pointer");
});

test("on a sharp screen the hand is drawn in device pixels, redrawn only when the sprite or the ratio changes", () => {
  const h = open({ dpr: 2 });
  const p = h.add("p");
  h.fire("pointermove", p);
  assert.deepEqual([h.overlay.width, h.overlay.height], [192, 192]);
  assert.deepEqual(shown(h)!.transform, [2, 0, 0, 2, 0, 0]);
  const draws = () => h.overlay.calls.filter((call) => call.name === "drawImage").length;
  const before = draws();
  h.fire("pointermove", p, [310, 220]);
  assert.equal(draws(), before, "a move only moves it");
  assert.equal(h.overlay.style.transform, "translate(290px, 204px)");
});

test("stopping removes every listener and gives the system cursor back", () => {
  const h = open();
  h.fire("pointermove", h.add("p"));
  h.stop();
  assert.equal(systemCursor(h), true);
  assert.equal([...h.listeners.values()].reduce((sum, set) => sum + set.size, 0), 0);
});

test("when the window loses focus or is hidden the hand is forgotten and the system cursor is back until the pointer moves again", () => {
  const h = open();
  const button = h.add("button");
  h.fire("pointermove", button);
  assert.ok(shown(h), "the hand is over the button");

  h.leave();

  assert.ok(systemCursor(h));

  h.fire("pointermove", button, [310, 210]);

  assert.ok(shown(h), "and it comes back with the first move");
  h.stop();
});
