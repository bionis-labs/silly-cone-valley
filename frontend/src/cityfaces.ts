import { frontView, type BustCells } from "./bust.ts";
import { project, type CityLayout } from "./citycamera.ts";
import { GROUND, type Building } from "./citymodel.ts";
import { APEX, roofOf } from "./cityshape.ts";
import { isFar, mastOf, type SitePlan } from "./citysitedraw.ts";
import { charVox, LOOK, type Look } from "./voxel.js";

export type Wear = "builder" | "inspector";

export function siteBust(look: Look, wear: Wear): BustCells {
  const bare = { ...look, acc: look.acc.filter((id) => !LOOK.fun.some(([fun]) => fun === id)) };
  const top = 16;
  const cells = frontView(charVox(bare, "work0", 0), 7, top);
  const [hat, brim, shine] = wear === "builder" ? ["#ffcc2e", "#e29d00", "#fff0a8"] : ["#f4f6fb", "#b9c0d4", "#ffffff"];
  const row = (z: number, from: number, to: number, colour: string) => {
    for (let x = 0; x < cells[top - z].length; x++) cells[top - z][x] = x >= from && x <= to ? colour : null;
  };
  row(16, 2, 5, hat);
  row(15, 1, 6, hat);
  row(14, 0, 7, brim);
  cells[0][3] = shine;
  cells[1][3] = shine;
  if (wear === "inspector") {
    ["#9a6433", "#fffdf4", "#fffdf4"].forEach((colour, i) => cells[cells.length - 3 + i].fill(colour, 6));
  }
  return cells;
}

export type Area = { left: number; top: number; right: number; bottom: number };
export type FaceWant = { building: number; persona: string; inspector: string; task: string; since: string; x: number; y: number };
export type PlacedFace = { building: number; persona: string; wear: Wear; left: number; top: number; size: number; anchor: [number, number] };

const BORDER = 3;
const TAIL = 8;
const CARD: Record<Wear, string> = { builder: "#fff2dc", inspector: "#dfe6ff" };

export const faceSize = (scale: number): number => Math.round(Math.max(30, Math.min(56, scale * 7)));

export function faceAnchor(layout: CityLayout, b: Building, plan: SitePlan, size: number): [number, number] {
  const mast = !isFar(layout.lift) && plan.crane !== "none" ? mastOf(b, plan, layout.s, layout.c) : null;
  const [cx, cy] = [b.footprint.x + b.footprint.w / 2, b.footprint.y + b.footprint.d / 2];
  const [x, y] = mast === null ? project(layout, cx, cy, roofOf(b, plan) + 1) : project(layout, mast.x, mast.y, mast.top + APEX + 0.5);
  const highest = size + 2 * BORDER + TAIL;
  const [, ground] = project(layout, cx, cy, GROUND);
  return [x, Math.max(y, Math.min(highest, ground))];
}

const covers = (a: Area, b: Area): boolean => a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top;

export function placeFaces(wants: readonly FaceWant[], size: number, readers: readonly Area[], far = false): PlacedFace[] {
  const taken: (Area & { who: string })[] = readers.map((area) => ({ ...area, who: "" }));
  const out: PlacedFace[] = [];
  const step = size + 2 * BORDER + 2;
  const near: { who: string; x: number; y: number }[] = [];
  for (const want of [...wants].sort((a, b) => (a.since < b.since ? 1 : a.since > b.since ? -1 : a.building - b.building))) {
    const heads: [string, Wear][] = [];
    if (want.persona !== "") heads.push([want.persona, "builder"]);
    if (want.inspector !== "") heads.push([want.inspector, "inspector"]);
    if (heads.length === 0) continue;
    const wide = heads.length * step;
    const home: Area = { left: want.x - step / 2, top: want.y - TAIL - step, right: want.x - step / 2 + wide, bottom: want.y - TAIL };
    const shifted = ([dx, dy]: [number, number]): Area => ({ left: home.left + dx, top: home.top + dy, right: home.right + dx, bottom: home.bottom + dy });
    const blockers = taken.filter((other) => covers(home, other));
    const who = `${want.persona} ${want.task}`;
    if (blockers.some((other) => other.who === who) || (far && near.some((other) => other.who === who && Math.hypot(other.x - want.x, other.y - want.y) <= 3 * step))) continue;
    const across = [0, ...blockers.flatMap((other) => [other.left - home.right, other.right - home.left])];
    const up = [0, ...blockers.map((other) => other.top - home.bottom)];
    const moves = across
      .flatMap((dx) => up.map((dy): [number, number] => [dx, dy]))
      .filter(([dx, dy]) => Math.hypot(dx, dy) <= step && !taken.some((other) => covers(shifted([dx, dy]), other)))
      .sort((p, q) => Math.hypot(...p) - Math.hypot(...q));
    if (moves.length === 0) continue;
    const spot = shifted(moves[0]);
    taken.push({ ...spot, who });
    near.push({ who, x: want.x, y: want.y });
    heads.forEach(([persona, wear], i) => out.push({ building: want.building, persona, wear, left: Math.round(spot.left + i * step + BORDER), top: Math.round(spot.top + BORDER), size, anchor: [want.x, want.y] }));
  }
  return out;
}

export const faceUnder = (faces: readonly PlacedFace[], x: number, y: number): number | null =>
  faces.findLast((face) => x >= face.left - BORDER && x <= face.left + face.size + BORDER && y >= face.top - BORDER && y <= face.top + face.size + BORDER)?.building ?? null;

function drawPointer(ctx: CanvasRenderingContext2D, { wear, left, top, size, anchor }: PlacedFace) {
  if (wear !== "builder") return;
  const foot = Math.max(left + 6, Math.min(left + size - 6, anchor[0]));
  ctx.beginPath();
  ctx.moveTo(foot - 6, top + size + 1);
  ctx.lineTo(foot + 6, top + size + 1);
  ctx.lineTo(anchor[0], Math.max(top + size + TAIL, Math.min(anchor[1], top + size + TAIL + size)));
  ctx.closePath();
  ctx.fillStyle = CARD.builder;
  ctx.fill();
}

export function drawFaces(ctx: CanvasRenderingContext2D, faces: readonly PlacedFace[], cellsOf: (face: PlacedFace) => BustCells, ratio: number) {
  const snap = (v: number) => Math.round(v * ratio) / ratio;
  for (const face of faces) drawPointer(ctx, face);
  for (const face of faces) {
    const { left, top, size } = face;
    ctx.beginPath();
    ctx.roundRect(left - BORDER, top - BORDER, size + 2 * BORDER, size + 2 * BORDER, 7);
    ctx.fillStyle = CARD[face.wear];
    ctx.fill();
    ctx.strokeStyle = "#2a2438";
    ctx.lineWidth = 1;
    ctx.stroke();
    ctx.beginPath();
    ctx.roundRect(left, top, size, size, 4);
    ctx.fillStyle = "#4a4370";
    ctx.fill();
    const cells = cellsOf(face);
    const cell = size / cells.length;
    const from = left + (size - cell * cells[0].length) / 2;
    cells.forEach((line, y) =>
      line.forEach((colour, x) => {
        if (colour === null) return;
        ctx.fillStyle = colour;
        ctx.fillRect(snap(from + x * cell), snap(top + y * cell), snap(from + (x + 1) * cell) - snap(from + x * cell), snap(top + (y + 1) * cell) - snap(top + y * cell));
      }),
    );
  }
}
