import assert from "node:assert/strict";
import { test } from "node:test";

import { MENU_GAP, MENU_MARGIN, placeMenu } from "./snoozeplace.ts";

const viewport = { w: 1000, h: 600 };
const menu = { w: 150, h: 120 };
const trigger = (x: number, y: number) => ({ x, y, w: 80, h: 32 });

test("the menu opens below the button, left edges together, when there is room", () => {
  assert.deepEqual(placeMenu(trigger(100, 200), menu, viewport), { x: 100, y: 200 + 32 + MENU_GAP, side: "below" });
});

test("with no room below the menu opens above the button", () => {
  const spot = placeMenu(trigger(100, 500), menu, viewport);

  assert.equal(spot.side, "above");
  assert.equal(spot.y, 500 - MENU_GAP - menu.h);
});

test("the menu keeps the margin from the bottom edge instead of touching it", () => {
  const justFits = 600 - MENU_MARGIN - menu.h - MENU_GAP - 32;

  assert.equal(placeMenu(trigger(100, justFits), menu, viewport).side, "below");
  assert.equal(placeMenu(trigger(100, justFits + 1), menu, viewport).side, "above");
});

test("a button too far right gives the menu its right edge, and the menu never leaves the viewport sideways", () => {
  assert.equal(placeMenu(trigger(900, 200), menu, viewport).x, 900 + 80 - 150);
  assert.equal(placeMenu(trigger(960, 200), menu, viewport).x, 1000 - 150 - MENU_MARGIN);
  assert.equal(placeMenu(trigger(-30, 200), menu, viewport).x, MENU_MARGIN);
});

test("with room on neither side the roomier side is used and the menu is held inside the viewport", () => {
  const short = { w: 1000, h: 200 };
  const low = placeMenu(trigger(100, 120), { w: 150, h: 180 }, short);
  const high = placeMenu(trigger(100, 40), { w: 150, h: 180 }, short);

  assert.equal(low.side, "above");
  assert.equal(low.y, MENU_MARGIN);
  assert.equal(high.side, "below");
  assert.equal(high.y, 200 - 180 - MENU_MARGIN);
});

test("a button scrolled above the viewport still gets a menu inside it", () => {
  const spot = placeMenu(trigger(100, -300), menu, viewport);

  assert.equal(spot.y >= MENU_MARGIN, true);
  assert.equal(spot.y + menu.h <= viewport.h, true);
});
