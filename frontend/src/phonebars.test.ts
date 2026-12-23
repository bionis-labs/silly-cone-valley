import assert from "node:assert/strict";
import { test } from "node:test";

import { startPhoneBars } from "./phonebars.ts";
import { createPrefs, type Theme } from "./prefs.ts";

function rig(theme: Theme, dark: boolean) {
  const kept = new Map<string, string>();
  const prefs = createPrefs(() => ({ getItem: (key) => kept.get(key) ?? null, setItem: (key, value) => void kept.set(key, value) }));
  prefs.set({ theme });
  const media = Object.assign(new EventTarget(), { matches: dark });
  const told: boolean[] = [];
  let picture = false;
  const page = Object.assign(new EventTarget(), { querySelector: () => (picture ? {} : null) });
  startPhoneBars({ scvBars: { light: (on) => void told.push(on) } }, prefs, media as unknown as MediaQueryList, page as unknown as Document);
  const turn = (on: boolean) => {
    media.matches = on;
    media.dispatchEvent(new Event("change"));
  };
  const showPicture = (on: boolean) => {
    picture = on;
    page.dispatchEvent(new Event("toggle"));
  };
  return { prefs, told, turn, showPicture };
}

test("a daylight page on a phone in dark mode asks for light bars, and night asks for dark ones", () => {
  const { prefs, told } = rig("daylight", true);
  assert.deepEqual(told, [true]);

  prefs.set({ theme: "night" });
  assert.deepEqual(told, [true, false]);
});

test("a page on the system theme follows the phone's dark mode, and a fixed theme ignores it", () => {
  const system = rig("system", true);
  system.turn(false);
  assert.deepEqual(system.told, [false, true]);

  const daylight = rig("daylight", false);
  daylight.turn(true);
  assert.deepEqual(daylight.told, [true, true]);
});

test("the dark picture view asks for dark bars while it is open over a daylight page", () => {
  const { told, showPicture } = rig("daylight", true);
  showPicture(true);
  showPicture(false);
  assert.deepEqual(told, [true, false, true]);
});

test("a phone app without the bars bridge is left alone", () => {
  const prefs = createPrefs(() => undefined);
  assert.doesNotThrow(() => startPhoneBars({}, prefs, { matches: true, addEventListener: () => assert.fail("nothing to follow") }, { querySelector: () => null, addEventListener: () => assert.fail("nothing to follow") }));
});
