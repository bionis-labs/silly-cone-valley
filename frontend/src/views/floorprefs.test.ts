import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, beforeEach, test } from "node:test";

import type { Persona } from "../api.ts";
import { presets } from "../colour.ts";
import { chatHelp } from "../dockmodel.ts";
import { commandOf, floorHelp, floorHelpWithoutLetters } from "../floornav.ts";
import { blueTint, tintOf } from "../floortint.ts";
import { motionLocked, type Prefs } from "../prefs.ts";
import { memoryPrefs } from "../testing/prefskit.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf, team } from "../testing/floorkit.ts";
import { testStage } from "../testing/stageenv.ts";
import { installDocument, TestElement, type FakeEvent } from "../testing/testdom.ts";
import { mountFloor } from "./floor.ts";
import { browserEnv } from "./floorstage.ts";

const fake = installDocument();
const roster = team(readFileSync(new URL("../../../domain/testdata/default_team.txt", import.meta.url), "utf8"));
const realWindow = (globalThis as { window?: unknown }).window;
const none = { ctrl: false, meta: false, alt: false };

beforeEach(() => {
  (globalThis as { window?: unknown }).window = { setTimeout: () => 0, clearTimeout: () => undefined };
});

afterEach(() => {
  (globalThis as { window?: unknown }).window = realWindow;
});

function open(stored: Partial<Prefs> = {}, reduced = false, people: Persona[] = roster) {
  fake.activeElement = null;
  const t = testStage(fake, { reduced, narrow: false, width: 1000, height: 700 }, stored);
  const store = new Store();
  store.setPersonas(people);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, host };
}

const byClass = (host: TestElement, tag: string, className: string) => host.find(tag).filter((node) => node.className === className);
const regionOf = (host: TestElement) => byClass(host, "section", "floor-region")[0];
const menuItem = (host: TestElement, text: string) => byClass(host, "button", "floor-menu-item").find((node) => node.textContent.startsWith(text))!;
const popupOf = (host: TestElement, kind: string) => host.find("*").find((node) => node.getAttribute("data-popup") === kind)!;
const press = (host: TestElement, key: string): FakeEvent => regionOf(host).fire("keydown", { key, ctrlKey: false, metaKey: false, altKey: false, target: fake.activeElement });
const motionButton = (host: TestElement) => byClass(host, "button", "floor-menu-item floor-motion")[0];
const helpOf = (host: TestElement) => host.find("p").find((node) => node.id === "floor-help")!.textContent;

test("with shortcuts off no letter, number or symbol makes a command, and the arrows, paging, Home, End and Escape still do", () => {
  for (const key of ["l", "L", "d", "D", "o", "O", "n", "N", "?", "+", "=", "-", "_", "0", "q", "Q", "e", "E"]) {
    assert.notEqual(commandOf(key, none), null, `${key} on`);
    assert.equal(commandOf(key, none, false), null, `${key} off`);
  }
  for (const key of ["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "PageUp", "PageDown", "Home", "End", "Escape"]) assert.deepEqual(commandOf(key, none, false), commandOf(key, none), key);
});

test("the Floor's keys follow the stored switch: on by default, off when the owner turned them off", () => {
  const on = open();
  assert.equal(press(on.host, "l").defaultPrevented, true);
  assert.equal(press(on.host, "d").defaultPrevented, true);
  assert.equal(on.t.spoken.length, 1, "D described the floor");
  const off = open({ shortcuts: false });
  for (const key of ["l", "d", "o", "n", "?", "q", "e", "0", "+", "-"]) assert.equal(press(off.host, key).defaultPrevented, false, key);
  assert.equal(off.t.spoken.length, 0, "D did not describe the floor");
  assert.equal(popupOf(off.host, "menu").hidden, true, "O did not open the office menu");
  assert.equal(popupOf(off.host, "help").hidden, true, "the question mark did not open the keys");
  assert.equal(off.host.getAttribute("data-floor"), "map", "the Map is still showing");
});

test("with shortcuts off the turn and zoom keys do nothing, the menu does not advertise keys, and the help text drops the letters", () => {
  const on = open();
  assert.equal(menuItem(on.host, "Show the list").getAttribute("aria-keyshortcuts"), "L");
  assert.equal(menuItem(on.host, "Keys and gestures").getAttribute("aria-keyshortcuts"), "?");
  assert.equal(helpOf(on.host), `${floorHelp} ${chatHelp}`);
  press(on.host, "e");
  assert.deepEqual(on.t.spoken, ["Floor turned to 90 degrees, window wall on the right."]);
  const off = open({ shortcuts: false });
  const painted = off.t.draws.length;
  for (const key of ["q", "Q", "e", "E", "0", "+", "=", "-", "_"]) press(off.host, key);
  off.t.flush();
  assert.deepEqual(off.t.spoken, []);
  assert.equal(off.t.draws.length, painted, "the camera did not move");
  assert.equal(menuItem(off.host, "Show the list").getAttribute("aria-keyshortcuts"), null);
  assert.equal(menuItem(off.host, "Keys and gestures").getAttribute("aria-keyshortcuts"), null);
  const menu = off.host.find("nav").find((node) => node.getAttribute("aria-label") === "Office menu")!;
  assert.equal(menu.find("kbd").length, 0, "no key is drawn in the menu");
  assert.equal(helpOf(off.host), floorHelpWithoutLetters);
  assert.doesNotMatch(floorHelpWithoutLetters, /\b[LDMNOQE]\b|zero|Plus|minus/);
});

test("Show the list and Show the map write the stored default view, and the List key does too when shortcuts are on", () => {
  const { t, host } = open();
  menuItem(host, "Show the list").fire("click");
  assert.equal(t.prefs.get().floorView, "list");
  byClass(host, "button", "floor-show-map")[0].fire("click");
  assert.equal(t.prefs.get().floorView, "map");
  const again = open();
  press(again.host, "l");
  assert.equal(again.t.prefs.get().floorView, "list");
});

test("the Motion button reads and writes the stored motion choice, and starts from it", () => {
  const first = open();
  assert.equal(motionButton(first.host).getAttribute("aria-pressed"), "true");
  motionButton(first.host).fire("click");
  assert.equal(first.t.prefs.get().motion, "reduced");
  assert.equal(motionButton(first.host).getAttribute("aria-pressed"), "false");
  const reduced = open({ motion: "reduced" });
  assert.equal(motionButton(reduced.host).getAttribute("aria-pressed"), "false");
  const full = open({ motion: "full" });
  assert.equal(motionButton(full.host).getAttribute("aria-pressed"), "true");
});

function openUnderSystemReduced(stored: Partial<Prefs> = {}) {
  fake.activeElement = null;
  const t = testStage(fake, { narrow: false, width: 1000, height: 700 }, stored);
  t.env.reduced = () => motionLocked(t.prefs.get().motion, true);
  t.prefs.subscribe(t.changed);
  const store = new Store();
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  const host = new TestElement("section", fake);
  mountFloor(host as unknown as HTMLElement, store, t.env);
  t.flush();
  return { t, host };
}

const noteOf = (host: TestElement) => host.find("p").find((node) => node.id === "floor-motion-note")!;
const pressedOf = (host: TestElement) => motionButton(host).getAttribute("aria-pressed");
const disabledOf = (host: TestElement) => motionButton(host).getAttribute("disabled");

test("a system that asks for reduced motion locks the Motion button and shows why, with a link to Settings", () => {
  const { host } = openUnderSystemReduced();
  assert.equal(disabledOf(host), "");
  assert.equal(pressedOf(host), "false");
  assert.equal(noteOf(host).hidden, false);
  assert.match(noteOf(host).textContent, /reduced motion/);
  assert.equal(noteOf(host).find("a")[0].getAttribute("href"), "#/settings");
});

test("choosing Full in Settings unlocks the button and turns motion on, and the button then turns it off and on without locking itself", () => {
  const { t, host } = openUnderSystemReduced();
  t.prefs.set({ motion: "full" });
  assert.equal(disabledOf(host), null);
  assert.equal(pressedOf(host), "true");
  assert.equal(noteOf(host).hidden, true);
  motionButton(host).fire("click");
  assert.equal(t.prefs.get().motion, "reduced");
  assert.equal(pressedOf(host), "false");
  assert.equal(disabledOf(host), null, "an owner's Reduced is not the system's lock");
  assert.equal(noteOf(host).hidden, true);
  motionButton(host).fire("click");
  assert.equal(t.prefs.get().motion, "full");
  assert.equal(pressedOf(host), "true");
  assert.equal(disabledOf(host), null);
});

test("an owner's Reduced under a system that asks for reduced motion keeps the button usable and off", () => {
  const { t, host } = openUnderSystemReduced({ motion: "reduced" });
  assert.equal(disabledOf(host), null);
  assert.equal(pressedOf(host), "false");
  motionButton(host).fire("click");
  assert.equal(t.prefs.get().motion, "full");
  assert.equal(pressedOf(host), "true");
});

type Matches = { dark: boolean; reduced: boolean };

function withMedia(matches: Matches, run: () => void) {
  const before = (globalThis as { window?: unknown }).window;
  (globalThis as { window?: unknown }).window = {
    devicePixelRatio: 1,
    matchMedia: (media: string) => ({ get matches() { return media.includes("dark") ? matches.dark : media.includes("reduced-motion") ? matches.reduced : false; }, addEventListener() {}, removeEventListener() {} }),
  };
  try {
    run();
  } finally {
    (globalThis as { window?: unknown }).window = before;
  }
}

test("the map's canvas is night or day by the stored theme first and by the system when the theme matches it", () => {
  const { prefs } = memoryPrefs();
  withMedia({ dark: true, reduced: false }, () => {
    const env = browserEnv(prefs);
    assert.equal(env.dark(), true, "system dark");
    prefs.set({ theme: "daylight" });
    assert.equal(env.dark(), false, "daylight against a dark system");
    prefs.set({ theme: "system" });
    assert.equal(env.dark(), true);
  });
  withMedia({ dark: false, reduced: false }, () => {
    const env = browserEnv(prefs);
    assert.equal(env.dark(), false);
    prefs.set({ theme: "night" });
    assert.equal(env.dark(), true, "night against a light system");
  });
});

test("motion is locked by the system's wish only while the owner has made no choice", () => {
  const { prefs } = memoryPrefs();
  withMedia({ dark: false, reduced: true }, () => {
    const env = browserEnv(prefs);
    assert.equal(env.reduced(), true);
    prefs.set({ motion: "full" });
    assert.equal(env.reduced(), false, "Full overrides the system");
    prefs.set({ motion: "reduced" });
    assert.equal(env.reduced(), false, "an owner's Reduced is the stage's own choice and not the system's lock");
  });
  withMedia({ dark: false, reduced: false }, () => {
    const env = browserEnv(prefs);
    prefs.set({ motion: "system" });
    assert.equal(env.reduced(), false);
  });
});

test("a change of the stored choices redraws a mounted stage", () => {
  const { prefs } = memoryPrefs();
  withMedia({ dark: false, reduced: false }, () => {
    const env = browserEnv(prefs);
    let changes = 0;
    const originalObserver = (globalThis as { ResizeObserver?: unknown }).ResizeObserver;
    (globalThis as { ResizeObserver?: unknown }).ResizeObserver = class {
      observe() {}
      disconnect() {}
    };
    const page = document as unknown as Record<string, unknown>;
    page.addEventListener = () => {};
    page.removeEventListener = () => {};
    const stop = env.watch({} as HTMLElement, () => void changes++);
    prefs.set({ theme: "night" });
    assert.equal(changes, 1);
    stop();
    prefs.set({ theme: "daylight" });
    assert.equal(changes, 1, "the stage let go");
    (globalThis as { ResizeObserver?: unknown }).ResizeObserver = originalObserver;
  });
});

test("the office follows the stored colours: a new pair repaints a mounted Map at once", () => {
  const { prefs } = memoryPrefs();
  withMedia({ dark: true, reduced: false }, () => {
    const env = browserEnv(prefs);
    assert.equal(env.tint(), blueTint);
    prefs.set({ primary: presets[1].primary, accent: presets[1].accent });
    assert.equal(env.tint(), tintOf(presets[1].primary, presets[1].accent));
  });
  const { t } = open();
  const painted = t.draws.length;
  t.changed();
  t.flush();
  assert.equal(t.draws.length, painted, "nothing changed, nothing painted");
  t.prefs.set({ primary: presets[1].primary, accent: presets[1].accent });
  t.changed();
  t.flush();
  assert.ok(t.draws.length > painted, "the Map was painted again");
});

test("the Floor's help names the C key only while there is a host to chat with", () => {
  const withoutHost = open({}, false, roster.map((persona) => (persona.role === "host" ? { ...persona, role: "pm" } : persona)));

  assert.equal(helpOf(withoutHost.host), floorHelp);
});
