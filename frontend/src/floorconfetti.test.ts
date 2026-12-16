import assert from "node:assert/strict";
import { test } from "node:test";

import { SHIP_MS } from "./floorcelebrate.ts";
import { blank, COLOURS, CONFETTI_MAX, confettiOf, FADE_MS, placeAt, seedOf } from "./floorconfetti.ts";
import type { Rect } from "./pack.ts";

const rects: Rect[] = [
  { x: 0, y: 9.6, w: 9, h: 7.6 },
  { x: 9.6, y: 0, w: 18.3, h: 17.4 },
];

test("a celebration has exactly 120 pieces, never more, whatever the id or the rooms", () => {
  assert.equal(CONFETTI_MAX, 120);
  for (const id of ["a", "goal.shipped#1", "x".repeat(500), ""]) assert.equal(confettiOf(id, rects).length, CONFETTI_MAX);
  assert.equal(confettiOf("a", [rects[0]]).length, CONFETTI_MAX);
});

test("the pieces come from the event id alone: the same id is the same confetti, another id is another", () => {
  const a = confettiOf("goal.shipped#1", rects);
  assert.deepEqual(confettiOf("goal.shipped#1", rects), a);
  assert.notDeepEqual(confettiOf("goal.shipped#2", rects), a);
  assert.notEqual(seedOf("a"), seedOf("b"));
  assert.equal(seedOf("goal.shipped#1"), seedOf("goal.shipped#1"));
});

test("every piece starts inside one of the rooms it was given, with a colour from the six", () => {
  for (const piece of confettiOf("seed", rects)) {
    assert.ok(rects.some((rect) => piece.x >= rect.x && piece.x <= rect.x + rect.w && piece.y >= rect.y && piece.y <= rect.y + rect.h), `${piece.x},${piece.y}`);
    assert.ok(Number.isInteger(piece.colour) && piece.colour >= 0 && piece.colour < COLOURS.length);
  }
});

test("both rooms get confetti, the bigger one more", () => {
  const pieces = confettiOf("seed", rects);
  const inDeck = pieces.filter((piece) => piece.x <= 9).length;
  assert.ok(inDeck > 0 && inDeck < CONFETTI_MAX / 2, String(inDeck));
});

test("a piece waits for its delay, falls without ever rising, lands on the floor and stays there, and is gone when the celebration ends", () => {
  const pieces = confettiOf("seed", rects);
  const out = blank();
  for (const piece of pieces) {
    assert.equal(placeAt(piece, piece.delay - 0.01, out), false, "not yet");
    let last = Infinity;
    for (let t = piece.delay; t < SHIP_MS / 1000 - FADE_MS / 1000; t += 0.05) {
      assert.equal(placeAt(piece, t, out), true);
      assert.ok(out.z <= last + 1e-9, "never rises");
      assert.ok(out.z >= 0);
      last = out.z;
    }
    assert.equal(last, 0, "every piece has landed before the fade starts");
    assert.equal(placeAt(piece, SHIP_MS / 1000, out), false, "gone at the end");
    assert.equal(placeAt(piece, SHIP_MS / 1000 + 5, out), false);
  }
});

test("a landed piece stops swaying, so the pile on the floor is still", () => {
  const piece = confettiOf("seed", rects)[0];
  const a = blank();
  const b = blank();
  placeAt(piece, 3.5, a);
  placeAt(piece, 3.8, b);
  assert.equal(a.z, 0);
  assert.equal(a.x, b.x);
});

test("the fade is the last second only, and it only lowers the alpha: a colour never changes by itself, so nothing flashes", () => {
  const piece = confettiOf("seed", rects)[3];
  const out = blank();
  placeAt(piece, 2, out);
  assert.equal(out.alpha, 1);
  const colour = out.colour;
  let previous = 1;
  for (let t = SHIP_MS / 1000 - FADE_MS / 1000; t < SHIP_MS / 1000; t += 0.02) {
    assert.equal(placeAt(piece, t, out), true);
    assert.ok(out.alpha <= previous + 1e-9);
    assert.equal(out.colour, colour);
    previous = out.alpha;
  }
});

test("placing a piece writes into the one object it is given and allocates nothing of its own", () => {
  const out = blank();
  const piece = confettiOf("seed", rects)[0];
  const result = placeAt(piece, 1, out);
  assert.equal(typeof result, "boolean");
  assert.deepEqual(Object.keys(out).sort(), ["alpha", "colour", "size", "x", "y", "z"]);
});
