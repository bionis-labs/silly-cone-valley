import { signText, type Air, type Face, type SkyColours } from "./cityair.ts";
import { project, type CityLayout } from "./citycamera.ts";
import { MARGIN, SQUASH_RATIO, type City } from "./citymodel.ts";
import { rgba } from "./colour.ts";
import { CELL_ROWS, GLYPH_COLUMNS, GLYPH_ROWS, glyphOf } from "./monitorfont.ts";
import { plain } from "./pixeltext.ts";

const NEON = ["#ff6fb5", "#4ff0e6", "#ffd35c", "#8dff9e"];
const LEAST_LETTERS = 3;
const MOST_UNIT = 4;
const MOST_LETTERS = 12;

export type SignBox = { left: number; top: number; wide: number; tall: number; unit: number; letters: string[] };

export function signBox(px: (x: number, y: number, z: number) => [number, number], ratio: number, face: Face, name: string): SignBox | null {
  const along = face.nx === 0 ? [face.width / 2, 0] : [0, face.width / 2];
  const faceWide = Math.abs(px(face.x + along[0], face.y + along[1], face.z0)[0] - px(face.x - along[0], face.y - along[1], face.z0)[0]);
  const [x, top] = px(face.x, face.y, face.z1);
  const height = px(face.x, face.y, face.z0)[1] - top;
  const label = plain(name);
  const wanted = Math.min(MOST_LETTERS, Math.max(LEAST_LETTERS, [...label].length));
  const down = (value: number) => Math.floor(value * ratio) / ratio;
  const unit = Math.max(1, Math.min(MOST_UNIT, down(faceWide / 7), down(height / (wanted * CELL_ROWS + 3))));
  const pitch = CELL_ROWS * unit;
  const room = Math.floor((height - 3 * unit) / pitch);
  if (room < LEAST_LETTERS) return null;
  const letters = [...signText(label, Math.min(room, MOST_LETTERS))];
  const wide = (GLYPH_COLUMNS + 3) * unit;
  const snap = (value: number) => Math.round(value * ratio) / ratio;
  return { left: snap(x - wide / 2), top: snap(top + unit), wide, tall: letters.length * pitch + 2 * unit, unit, letters };
}

export function drawSign(ctx: CanvasRenderingContext2D, box: SignBox, ratio: number, night: boolean, seed: number) {
  const { left, top: y, wide, tall, unit, letters } = box;
  const neon = NEON[seed % NEON.length];

  ctx.save();
  ctx.beginPath();
  ctx.rect(left, y, wide, tall);
  ctx.fillStyle = night ? "#0b0e1d" : "#f6f0e2";
  ctx.fill();
  ctx.lineWidth = Math.max(1, unit / 2);
  ctx.strokeStyle = night ? neon : "#5a5468";
  if (night) {
    ctx.shadowColor = neon;
    ctx.shadowBlur = 5 * unit * ratio;
  }
  ctx.stroke();
  ctx.beginPath();
  letters.forEach((letter, at) => {
    const letterTop = y + 1.5 * unit + at * CELL_ROWS * unit;
    const dot = (column: number, row: number) => ctx.rect(left + (1.5 + column) * unit, letterTop + row * unit, unit, unit);
    if (letter === "…") return [1, 3, 5].forEach((row) => dot(2, row));
    const columns = glyphOf(letter);
    for (let column = 0; column < GLYPH_COLUMNS; column++) for (let row = 0; row < GLYPH_ROWS; row++) if ((columns[column] >> row) & 1) dot(column, row);
  });
  ctx.fillStyle = night ? neon : "#1c2233";
  ctx.fill();
  ctx.restore();
}

export function drawSky(ctx: CanvasRenderingContext2D, w: number, h: number, sky: SkyColours) {
  const gradient = ctx.createLinearGradient(0, 0, 0, h);
  gradient.addColorStop(0, sky.top);
  gradient.addColorStop(1, sky.bottom);
  ctx.fillStyle = gradient;
  ctx.fillRect(0, 0, w, h);
  if (sky.glow === null || sky.glowAmount <= 0) return;
  const glow = ctx.createLinearGradient(0, h * 0.35, 0, h);
  glow.addColorStop(0, rgba(sky.glow, 0));
  glow.addColorStop(1, rgba(sky.glow, sky.glowAmount));
  ctx.fillStyle = glow;
  ctx.fillRect(0, h * 0.35, w, h * 0.65);
}

function softDisc(ctx: CanvasRenderingContext2D, inner: number, outer: number, stops: [number, string][]) {
  const gradient = ctx.createRadialGradient(0, 0, inner, 0, 0, outer);
  for (const [at, colour] of stops) gradient.addColorStop(at, colour);
  ctx.fillStyle = gradient;
}

function drawShadows(ctx: CanvasRenderingContext2D, city: City, layout: CityLayout, night: boolean, air: Air) {
  if (air.shadows.length === 0) return;
  const { c, s, scale } = layout;
  const [x0, y0] = [-MARGIN, -MARGIN];
  const [x1, y1] = [city.world.w + MARGIN, city.world.d + MARGIN];
  ctx.save();
  ctx.beginPath();
  [[x0, y0], [x1, y0], [x1, y1], [x0, y1]].forEach(([x, y], i) => {
    const [sx, sy] = project(layout, x, y, 0);
    if (i === 0) ctx.moveTo(sx, sy);
    else ctx.lineTo(sx, sy);
  });
  ctx.closePath();
  ctx.clip();
  const [ox, oy] = project(layout, 0, 0, 0);
  ctx.transform(c * scale, s * scale * SQUASH_RATIO, -s * scale, c * scale * SQUASH_RATIO, ox, oy);
  const dark = night ? 0.45 : 0.32;
  for (const shadow of air.shadows) {
    ctx.save();
    ctx.translate((shadow.x + shadow.w / 2) * city.world.w, (shadow.y + shadow.d / 2) * city.world.d);
    ctx.scale((shadow.w / 2) * city.world.w, (shadow.d / 2) * city.world.d);
    softDisc(ctx, 0, 1, [[0, `rgba(10,20,45,${dark})`], [0.65, `rgba(10,20,45,${dark * 0.85})`], [1, "rgba(10,20,45,0)"]]);
    ctx.fillRect(-1, -1, 2, 2);
    ctx.restore();
  }
  ctx.restore();
}

function drawRain(ctx: CanvasRenderingContext2D, w: number, h: number, night: boolean, drops: Air["drops"]) {
  const passes: [string, number][] = night ? [["rgba(8,12,32,0.45)", 1.5], ["rgba(195,218,255,0.7)", 0]] : [["rgba(255,255,255,0.55)", 1.5], ["rgba(34,58,108,0.72)", 0]];
  for (const [colour, offset] of passes) {
    ctx.strokeStyle = colour;
    for (const [near, width, reach] of [[false, 1, 20], [true, 2, 30]] as const) {
      ctx.lineWidth = width;
      ctx.beginPath();
      for (const drop of drops) {
        if (drop.size > 0.75 !== near) continue;
        const length = reach * drop.size;
        const x = drop.x * w + offset;
        ctx.moveTo(x, drop.y * h);
        ctx.lineTo(x - length * 0.18, drop.y * h + length);
      }
      ctx.stroke();
    }
  }
}

function drawSnow(ctx: CanvasRenderingContext2D, w: number, h: number, night: boolean, flakes: Air["flakes"]) {
  const passes: [string, number][] = [[night ? "rgba(8,12,32,0.6)" : "rgba(36,56,100,0.85)", night ? 1 : 1.5], [night ? "rgba(236,243,255,0.95)" : "#ffffff", 0]];
  for (const [colour, offset] of passes) {
    ctx.fillStyle = colour;
    for (const flake of flakes) {
      const size = flake.size > 0.88 ? 5 : flake.size > 0.7 ? 3.5 : 2.5;
      ctx.fillRect(flake.x * w + offset, flake.y * h + offset, size, size);
    }
  }
}

const FOG_SHRINK = 4;
let fogLayer: { key: string; canvas: HTMLCanvasElement } | null = null;

function fogOf(w: number, h: number, night: boolean, amount: number): HTMLCanvasElement {
  const key = [w, h, night, amount].join("|");
  if (fogLayer?.key === key) return fogLayer.canvas;
  const canvas = document.createElement("canvas");
  canvas.width = Math.ceil(w / FOG_SHRINK);
  canvas.height = Math.ceil(h / FOG_SHRINK);
  const ctx = canvas.getContext("2d");
  if (ctx !== null) {
    const fog = night ? "120,138,172" : "222,230,240";
    ctx.translate(canvas.width / 2, canvas.height / 2);
    ctx.scale(canvas.width / 2, canvas.height / 2);
    softDisc(ctx, 0.3, 1.25, [[0, `rgba(${fog},0)`], [0.45, `rgba(${fog},${0.4 * amount})`], [1, `rgba(${fog},${0.95 * amount})`]]);
    ctx.fillRect(-1, -1, 2, 2);
  }
  fogLayer = { key, canvas };
  return canvas;
}

export function drawAir(ctx: CanvasRenderingContext2D, city: City, layout: CityLayout, night: boolean, air: Air) {
  drawShadows(ctx, city, layout, night, air);
  if (air.veil > 0) {
    ctx.fillStyle = night ? `rgba(6,10,28,${0.26 * air.veil})` : `rgba(58,78,116,${0.2 * air.veil})`;
    ctx.fillRect(0, 0, layout.w, layout.h);
  }
  if (air.drops.length > 0) drawRain(ctx, layout.w, layout.h, night, air.drops);
  if (air.flakes.length > 0) drawSnow(ctx, layout.w, layout.h, night, air.flakes);
  if (air.fog > 0) ctx.drawImage(fogOf(layout.w, layout.h, night, air.fog), 0, 0, layout.w, layout.h);
  ctx.lineWidth = 1;
}

export function clearOfSigns(x: number, y: number, halfWide: number, halfTall: number, signs: readonly Pick<SignBox, "left" | "top" | "wide" | "tall">[]): number {
  for (const sign of signs) {
    if (x - halfWide < sign.left + sign.wide && x + halfWide > sign.left && y - halfTall < sign.top + sign.tall && y + halfTall > sign.top) y = Math.ceil(sign.top + sign.tall + halfTall);
  }
  return y;
}
