import assert from "node:assert/strict";
import { test } from "node:test";

import { cellsOf } from "./monitorfont.ts";
import { type Row } from "./monitormodel.ts";
import { BEZEL, IDLE_TEXT, paintScreen, rowsFit, SCALE, tonesOf } from "./monitorscreen.ts";
import { showPack } from "./pack.ts";

type Call = { fill: string; x: number; y: number; w: number; h: number };

function recorder() {
  const calls: Call[] = [];
  const ctx = {
    fillStyle: "",
    imageSmoothingEnabled: true,
    setTransform() {},
    save() {},
    restore() {},
    beginPath() {},
    rect() {},
    clip() {},
    fillRect(x: number, y: number, w: number, h: number) {
      calls.push({ fill: this.fillStyle, x, y, w, h });
    },
  };
  return { calls, ctx: ctx as unknown as CanvasRenderingContext2D };
}

const tones = tonesOf(showPack);
const dots = (text: string) => [...text].reduce((sum, character) => sum + cellsOf(character).flat().filter(Boolean).length, 0);
const small = (calls: Call[], fill: string) => calls.filter((call) => call.fill === fill && call.w === SCALE && call.h === SCALE);

test("the screen takes its colours from the pack's monitor tones and never from the owner's pair", () => {
  assert.equal(tones.ink.add, showPack.art.tones.done.night);
  assert.equal(tones.ink.remove, showPack.art.tones.needs.night);
  assert.equal(tones.ink.hunk, showPack.art.tones.working.night);
});

test("with nothing to show it writes the idle words in pixels and nothing else", () => {
  const { calls, ctx } = recorder();
  paintScreen(ctx, tones, { rows: [], offset: 0 }, 2);
  assert.equal(small(calls, tones.ink.context).length, dots(IDLE_TEXT));
  assert.equal(calls.filter((call) => call.fill === tones.ink.add || call.fill === tones.ink.remove).length, 0);
});

test("an added line is a green row with its text in green pixels and a removed one the same in the removal tone", () => {
  const rows: Row[] = [{ kind: "add", text: "ab" }, { kind: "remove", text: "c" }];
  const { calls, ctx } = recorder();
  paintScreen(ctx, tones, { rows, offset: 0 }, 1);
  assert.equal(small(calls, tones.ink.add).length, dots("+ ab"));
  assert.equal(small(calls, tones.ink.remove).length, dots("- c"));
  assert.ok(calls.some((call) => call.fill === tones.wash.add && call.w > SCALE));
});

test("a line is cut at the screen's edge and a long diff draws only the rows that fit", () => {
  const long: Row[] = [{ kind: "add", text: "x".repeat(500) }];
  const { calls, ctx } = recorder();
  paintScreen(ctx, tones, { rows: long, offset: 0 }, 1);
  const widest = Math.max(...small(calls, tones.ink.add).map((call) => call.x + call.w));
  assert.ok(widest <= 560 - BEZEL);
  const many: Row[] = Array.from({ length: 200 }, (_, i) => ({ kind: "context" as const, text: `line ${i}` }));
  const again = recorder();
  paintScreen(again.ctx, tones, { rows: many, offset: 0 }, 1);
  assert.ok(small(again.calls, tones.ink.context).length <= (rowsFit() + 1) * 40 * 35);
});

test("scrolling moves the text up by whole pixel steps of the font", () => {
  const rows: Row[] = Array.from({ length: 60 }, (_, i) => ({ kind: "context" as const, text: `${i}` }));
  const top = recorder();
  const moved = recorder();
  paintScreen(top.ctx, tones, { rows, offset: 0 }, 1);
  paintScreen(moved.ctx, tones, { rows, offset: 1.5 }, 1);
  assert.ok(moved.calls.every((call) => (call.y - BEZEL) % SCALE === 0 || call.w > SCALE));
  assert.notDeepEqual(top.calls, moved.calls);
});
