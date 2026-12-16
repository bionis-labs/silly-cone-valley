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
