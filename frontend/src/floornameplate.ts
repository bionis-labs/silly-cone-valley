import { clamp } from "./colour.ts";
import { FIGURE_HEIGHT, project, TAG_BOX, type Layout } from "./floorscene.ts";
import { fitText } from "./floorprops.ts";
import { blueTint, type Tint } from "./floortint.ts";

export const PLATE_MIN_FONT = 8;
export const PLATE_MAX_FONT = 16;
export const PLATE_PAD = 0.55;

export type Plate = { x: number; y: number; width: number; height: number; text: string; size: number };

export function plateOf(measure: (text: string, size: number) => number, title: string, cx: number, cy: number, maxWidth: number, scale: number): Plate | null {
  if (title === "" || maxWidth <= 0) return null;
  const size = clamp(scale * 0.2, PLATE_MIN_FONT, PLATE_MAX_FONT);
  const pad = size * PLATE_PAD;
  const room = maxWidth - 2 * pad;
  const text = fitText((candidate) => measure(candidate, size), title, room);
  if (text === "") return null;
  const width = Math.min(maxWidth, measure(text, size) + 2 * pad);
  const height = size * 1.7;
  return { x: cx - width / 2, y: cy - height / 2, width, height, text, size };
}

const RIGHT_TO_LEFT = /[\u0590-\u08ff\ufb1d-\ufdff\ufe70-\ufeff\u{10800}-\u{10fff}\u{1e800}-\u{1efff}]/u;

const isolated = (text: string): string => (RIGHT_TO_LEFT.test(text) ? `\u2068${text}\u2069` : text);

const FONT = "600 {size}px system-ui, -apple-system, 'Segoe UI', sans-serif";

export function paintNameplate(ctx: CanvasRenderingContext2D, title: string, cx: number, cy: number, maxWidth: number, scale: number, night: boolean, tint: Tint = blueTint): Plate | null {
  ctx.save();
  ctx.direction = "ltr";
  ctx.font = FONT.replace("{size}", String(clamp(scale * 0.2, PLATE_MIN_FONT, PLATE_MAX_FONT)));
  const plate = plateOf(
    (text, size) => {
      ctx.font = FONT.replace("{size}", String(size));
      return ctx.measureText(text).width;
    },
    title,
    cx,
    cy,
    maxWidth,
    scale,
  );
  if (plate === null) {
    ctx.restore();
    return null;
  }
  ctx.font = FONT.replace("{size}", String(plate.size));
  const radius = plate.height * 0.22;
  ctx.beginPath();
  ctx.roundRect(plate.x, plate.y, plate.width, plate.height, radius);
  ctx.fillStyle = night ? tint.primary("#1c2340") : "#fffdf5";
  ctx.fill();
  ctx.lineWidth = Math.max(1, plate.size * 0.1);
  ctx.strokeStyle = night ? tint.primary("#6f84c4") : "#8a7a5a";
  ctx.stroke();
  ctx.beginPath();
  ctx.rect(plate.x, plate.y, plate.width, plate.height);
  ctx.clip();
  ctx.fillStyle = tint.primary(night ? "#e8eeff" : "#1b2236");
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  ctx.fillText(isolated(plate.text), plate.x + plate.width / 2, plate.y + plate.height / 2 + plate.size * 0.05);
  ctx.restore();
  return plate;
}

export type Rect = { x0: number; y0: number; x1: number; y1: number };

export const overlaps = (a: Rect, b: Rect): boolean => a.x0 < b.x1 && b.x0 < a.x1 && a.y0 < b.y1 && b.y0 < a.y1;

function boxOf(points: [number, number][]): Rect {
  return { x0: Math.min(...points.map((p) => p[0])), y0: Math.min(...points.map((p) => p[1])), x1: Math.max(...points.map((p) => p[0])), y1: Math.max(...points.map((p) => p[1])) };
}

type Seat = readonly [number, number];

const corners = (x0: number, y0: number, x1: number, y1: number, zs: number[]): [number, number, number][] => [x0, x1].flatMap((x) => [y0, y1].flatMap((y) => zs.map((z): [number, number, number] => [x, y, z])));

export const figureBox = (layout: Layout, [tx, ty]: Seat): Rect => boxOf(corners(tx + 0.5, ty - 0.95, tx + 1.5, ty - 0.05, [0, FIGURE_HEIGHT]).map(([x, y, z]) => project(layout, x, y, z)));

export const deskBox = (layout: Layout, [tx, ty]: Seat, high: number): Rect => boxOf(corners(tx, ty, tx + 2, ty + 1, [high]).map(([x, y, z]) => project(layout, x, y, z)));

export function tagBox(layout: Layout, [tx, ty]: Seat): Rect {
  const [x, y] = project(layout, tx + 1, ty - 0.5, FIGURE_HEIGHT);
  const { half, tall } = TAG_BOX.card;
  return { x0: x - half, x1: x + half, y0: y - 8 - tall, y1: y - 8 };
}

export type PlateSpot = { x: number; y: number; width: number };

const PLATE_GAP = 3;
const TOP_OF_MONITOR = 14;
const SURFACE = 6;
const WIDTHS = [2.2, 1.6, 1.2];
const SHIFTS = [0, -0.4, 0.4];

export function plateSpot(layout: Layout, seat: Seat, seats: readonly Seat[]): PlateSpot | null {
  const scale = layout.scale;
  const height = clamp(scale * 0.2, PLATE_MIN_FONT, PLATE_MAX_FONT) * 1.7;
  const surface = deskBox(layout, seat, SURFACE);
  const monitor = deskBox(layout, seat, TOP_OF_MONITOR);
  const here = seat.join(",");
  const others = seats.filter((other) => other.join(",") !== here);
  const hard = [figureBox(layout, seat), ...others.map((other) => tagBox(layout, other))];
  const soft = others.map((other) => figureBox(layout, other));
  const x = (surface.x0 + surface.x1) / 2;
  const spots: { box: Rect; width: number; x: number }[] = [];
  for (const edge of ["below", "above"] as const) {
    for (const wide of WIDTHS) {
      for (const shift of SHIFTS) {
        const width = scale * wide;
        const centre = x + shift * width;
        const top = edge === "below" ? surface.y1 + PLATE_GAP : monitor.y0 - PLATE_GAP - height;
        spots.push({ box: { x0: centre - width / 2, x1: centre + width / 2, y0: top, y1: top + height }, width, x: centre });
      }
    }
  }
  const free = spots.filter(({ box }) => !hard.some((blocker) => overlaps(box, blocker)));
  const chosen = free.find(({ box }) => !soft.some((blocker) => overlaps(box, blocker))) ?? free[0];
  return chosen === undefined ? null : { x: chosen.x, y: (chosen.box.y0 + chosen.box.y1) / 2, width: chosen.width };
}
