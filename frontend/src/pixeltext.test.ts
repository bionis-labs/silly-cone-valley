import assert from "node:assert/strict";
import { test } from "node:test";
import { drawPixelText, textHeight, textWidth } from "./pixeltext.ts";

test("text width counts the gap between letters but not after the last one", () => {
  assert.equal(textWidth("", 2), 0);
  assert.equal(textWidth("a", 2), 10);
  assert.equal(textWidth("ab", 2), 22);
  assert.equal(textHeight(2), 14);
});

test("drawing paints the outline first and the letters on top, all on whole pixels", () => {
  const rects: { fill: string; x: number; y: number; w: number; h: number }[] = [];
  const ctx = {
    fillStyle: "",
    save() {},
    restore() {},
    fillRect(x: number, y: number, w: number, h: number) {
      rects.push({ fill: this.fillStyle, x, y, w, h });
    },
  } as unknown as CanvasRenderingContext2D;
  drawPixelText(ctx, "i", 100.4, 50.6, 2, "#fff", "#000");
  assert.equal(rects[0].fill, "#000");
  assert.equal(rects[rects.length - 1].fill, "#fff");
  assert.equal(rects.every((r) => Number.isInteger(r.x) && Number.isInteger(r.y) && r.w === 2 && r.h === 2), true);
  assert.equal(rects.some((r) => r.fill === "#fff"), true);
});

test("accents are dropped before the pixel font draws and measures a name", () => {
  const drawn = (text: string) => {
    const rects: number[][] = [];
    const ctx = { save() {}, restore() {}, fillRect: (...args: number[]) => rects.push(args) } as unknown as CanvasRenderingContext2D;
    drawPixelText(ctx, text, 100, 50, 2, "#fff", "#000");
    return rects;
  };
  for (const name of ["caf\u00e9", "cafe\u0301"]) {
    assert.deepEqual(drawn(name), drawn("cafe"));
    assert.equal(textWidth(name, 2), textWidth("cafe", 2));
  }
});
