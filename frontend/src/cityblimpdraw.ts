import { CELL, HULL_RADIUS, SCREEN_HALF_HEIGHT, SCREEN_LIFT, SCREEN_PAD, TEXT_SCALE, hullLength, screenLines, type Blimp, type Part, type Tone } from "./cityblimp.ts";
import { SQUASH_RATIO } from "./citymodel.ts";
import { mix, rgba } from "./colour.ts";
import { GLYPH_COLUMNS, GLYPH_ROWS, glyphOf } from "./monitorfont.ts";

const LINE = (GLYPH_ROWS + 2) * TEXT_SCALE;
const LAMP = "#ff5d6c";

type Skin = { night: boolean; primary: string; fin: string; window: string };

const coloursOf = ({ night, primary, fin, window }: Skin): Record<Tone, string> => ({
  hull: night ? mix("#545f8c", primary, 0.2) : mix("#dbe2ef", primary, 0.14),
  band: primary,
  fin,
  gondola: night ? "#333a5e" : "#76809f",
  window,
});

function order(parts: readonly Part[], s: number, c: number): Part[] {
  const depth = (part: Part) => {
    if (part.layer === 1) return ((part.y0 + part.y1) * c > 0 ? 6 : 1) * 1e6;
    const a = ((part.x0 + part.x1) / 2) * s;
    return part.layer * 1e6 + a;
  };
  return [...parts].sort((p, q) => depth(p) - depth(q));
}

function path(ctx: CanvasRenderingContext2D, points: [number, number][]) {
  ctx.beginPath();
  points.forEach(([x, y], i) => (i === 0 ? ctx.moveTo(x, y) : ctx.lineTo(x, y)));
  ctx.closePath();
}

function drawScreen(ctx: CanvasRenderingContext2D, blimp: Blimp, s: number, c: number, night: boolean) {
  if (Math.abs(c) < 0.25) return;
  const { px, half, room, face } = blimp;
  const [low, high] = [SCREEN_LIFT - SCREEN_HALF_HEIGHT, SCREEN_LIFT + SCREEN_HALF_HEIGHT];
  const corners: [number, number][] = [px(-half, face, low), px(half, face, low), px(half, face, high), px(-half, face, high)];
  const neon = "#4ff0e6";
  ctx.save();
  path(ctx, corners);
  ctx.fillStyle = night ? "#080b1a" : "#131c38";
  ctx.fill();
  if (night) {
    ctx.lineWidth = 9;
    ctx.strokeStyle = rgba(neon, 0.28);
    ctx.stroke();
  }
  ctx.lineWidth = 2;
  ctx.strokeStyle = night ? neon : "#2b3a66";
  ctx.stroke();
  const wide = room * CELL + SCREEN_PAD;
  const squeeze = Math.min(1, (2 * half * Math.abs(c)) / wide);
  const [x, y] = px(0, face, SCREEN_LIFT);
  ctx.translate(x, y);
  ctx.transform(squeeze, (squeeze * s * SQUASH_RATIO) / c, 0, 1, 0, 0);
  const lines = screenLines(blimp.goal.name, room);
  ctx.beginPath();
  lines.forEach((line, row) => {
    const letters = [...line];
    const left = -(letters.length * CELL - TEXT_SCALE) / 2;
    const top = Math.round((row - (lines.length - 1) / 2) * LINE - (GLYPH_ROWS * TEXT_SCALE) / 2);
    letters.forEach((letter, at) => {
      const dot = (column: number, across: number) => ctx.rect(left + at * CELL + column * TEXT_SCALE, top + across * TEXT_SCALE, TEXT_SCALE, TEXT_SCALE);
      if (letter === "…") return [0, 2, 4].forEach((column) => dot(column, GLYPH_ROWS - 1));
      const columns = glyphOf(letter);
      for (let column = 0; column < GLYPH_COLUMNS; column++) for (let across = 0; across < GLYPH_ROWS; across++) if ((columns[column] >> across) & 1) dot(column, across);
    });
  });
  ctx.fillStyle = night ? "#b8fff8" : "#eafffd";
  ctx.fill();
  ctx.restore();
}

export function drawBlimp(ctx: CanvasRenderingContext2D, blimp: Blimp, s: number, c: number, skin: Skin, block: (part: Part, colour: string) => void) {
  const { px, half, parts } = blimp;
  const colours = coloursOf(skin);
  ctx.save();
  ctx.globalAlpha = blimp.fade;
  let screened = false;
  for (const part of order(parts, s, c)) {
    if (!screened && part.layer > 3) {
      drawScreen(ctx, blimp, s, c, skin.night);
      screened = true;
    }
    block(part, colours[part.tone]);
  }
  if (skin.night) {
    for (const [a, z] of [[hullLength(half) + 2, 0], [-hullLength(half) + 4, HULL_RADIUS + 14]]) {
      const [x, y] = px(a, 0, z);
      const glow = ctx.createRadialGradient(x, y, 0, x, y, 14);
      glow.addColorStop(0, rgba(LAMP, 1));
      glow.addColorStop(0.25, rgba(LAMP, 0.8));
      glow.addColorStop(1, rgba(LAMP, 0));
      ctx.fillStyle = glow;
      ctx.fillRect(x - 14, y - 14, 28, 28);
    }
  }
  ctx.restore();
}
