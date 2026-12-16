import assert from "node:assert/strict";
import { test } from "node:test";

import { placePopup, placeSign, POPUP_GAP, POPUP_MARGIN, SIGN_CLEAR, type Box, type Size } from "./floorpopover.ts";

const stage: Size = { w: 1200, h: 800 };
const card: Size = { w: 320, h: 400 };

const within = (at: { x: number; y: number }, size: Size, area: Size) => at.x >= POPUP_MARGIN && at.y >= POPUP_MARGIN && at.x + size.w <= area.w - POPUP_MARGIN && at.y + size.h <= area.h - POPUP_MARGIN;
const apart = (at: { x: number; y: number }, size: Size, anchor: Box) => at.x >= anchor.x + anchor.w || at.x + size.w <= anchor.x || at.y >= anchor.y + anchor.h || at.y + size.h <= anchor.y;

test("a card goes to the right of what it is about, a gap away, centred on it", () => {
  const person: Box = { x: 400, y: 300, w: 30, h: 60 };
  const placed = placePopup(person, card, stage);
  assert.equal(placed.side, "right");
  assert.equal(placed.x, 430 + POPUP_GAP);
  assert.equal(placed.y, 330 - 200);
  assert.equal(placed.covers, false);
});

test("near the right edge it goes to the left, near both sides below, and at the bottom above", () => {
  assert.equal(placePopup({ x: 1100, y: 300, w: 30, h: 60 }, card, stage).side, "left");
  const narrow: Size = { w: 500, h: 900 };
  assert.equal(placePopup({ x: 230, y: 100, w: 30, h: 60 }, card, narrow).side, "below");
  assert.equal(placePopup({ x: 230, y: 700, w: 30, h: 60 }, card, narrow).side, "above");
});

test("a card near the top or the bottom slides along its side to stay inside the stage", () => {
  const high = placePopup({ x: 400, y: 10, w: 30, h: 40 }, card, stage);
  assert.equal(high.side, "right");
  assert.equal(high.y, POPUP_MARGIN);
  const low = placePopup({ x: 400, y: 760, w: 30, h: 30 }, card, stage);
  assert.equal(low.y, stage.h - card.h - POPUP_MARGIN);
});

test("wherever the anchor is, a card that can fit beside it is wholly inside the stage and never covers it", () => {
  for (let x = 0; x <= stage.w - 30; x += 37) {
    for (let y = 0; y <= stage.h - 60; y += 41) {
      const anchor = { x, y, w: 30, h: 60 };
      const placed = placePopup(anchor, card, stage);
      assert.ok(within(placed, card, stage), `${x},${y}`);
      assert.ok(apart(placed, card, anchor), `${x},${y} covers the anchor`);
      assert.equal(placed.covers, false);
    }
  }
});

test("a stage too small for any side keeps the card inside and says it covers the anchor", () => {
  const phone: Size = { w: 360, h: 520 };
  const placed = placePopup({ x: 160, y: 200, w: 40, h: 80 }, card, phone);
  assert.ok(within(placed, card, phone));
  assert.equal(placed.covers, true);
});

const sign: Size = { w: 320, h: 150 };
const bullpen: Box = { x: 400, y: 80, w: 640, h: 600 };

test("the empty office's sign sits across the middle of its room, a third of the way down", () => {
  const at = placeSign(bullpen, sign, stage, [])!;
  assert.equal(at.x, 400 + (640 - 320) / 2);
  assert.equal(at.y, 80 + (600 - 150) * 0.3);
});

test("the sign moves down the room rather than cover a free desk and its hire chip, keeping a clear gap", () => {
  const desk: Box = { x: 700, y: 230, w: 60, h: 40 };
  const at = placeSign(bullpen, sign, stage, [desk])!;
  assert.ok(apart(at, sign, { x: desk.x - SIGN_CLEAR, y: desk.y - SIGN_CLEAR, w: desk.w + 2 * SIGN_CLEAR, h: desk.h + 2 * SIGN_CLEAR }));
  assert.ok(at.y > desk.y + desk.h, "below the desk");
  assert.ok(within(at, sign, stage));
});

test("in a room too short to keep clear of the desk, the sign goes to the top of the stage, to the foot when the top is taken too, and nowhere when every spot is taken", () => {
  const short: Box = { x: 400, y: 300, w: 640, h: 200 };
  const desk: Box = { x: 700, y: 380, w: 60, h: 40 };
  assert.deepEqual(placeSign(short, sign, stage, [desk]), { x: 560, y: POPUP_MARGIN });
  const top: Box = { x: 600, y: 20, w: 100, h: 40 };
  assert.deepEqual(placeSign(short, sign, stage, [desk, top]), { x: 560, y: stage.h - sign.h - POPUP_MARGIN });
  assert.equal(placeSign(short, sign, { w: 1200, h: 520 }, [desk, top, { x: 600, y: 470, w: 100, h: 40 }]), null, "nowhere clear leaves the sign out, so it never covers a desk");
});

test("zoomed in, the sign stays in the part of the room the stage shows, inside the stage's margins", () => {
  const huge: Box = { x: -900, y: -400, w: 3000, h: 2600 };
  const at = placeSign(huge, sign, stage, [])!;
  assert.ok(within(at, sign, stage));
  assert.equal(at.x, (stage.w - sign.w) / 2);
});

test("the sign goes when its room is off the stage, or only a sliver of it shows", () => {
  assert.equal(placeSign({ x: 1300, y: 80, w: 600, h: 600 }, sign, stage, []), null);
  assert.equal(placeSign({ x: stage.w - 100, y: 80, w: 600, h: 600 }, sign, stage, []), null);
  assert.equal(placeSign({ x: 80, y: -560, w: 600, h: 600 }, sign, stage, []), null);
});
