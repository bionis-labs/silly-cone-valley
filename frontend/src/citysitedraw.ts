import { frontView, type BustCells } from "./bust.ts";
import { project, type CityLayout } from "./citycamera.ts";
import { GROUND, type Building, type Rect } from "./citymodel.ts";
import { shapeOf } from "./cityshape.ts";
import type { Site } from "./citysites.ts";
import { lighten } from "./colour.ts";
import { charVox, LOOK, type Look } from "./voxel.js";

export type SitePlan = { scaffold: boolean; fence: "none" | "plain" | "striped"; frame: boolean; crane: "none" | "still" | "swinging"; flag: boolean; faces: string[]; inspector: string; van: string };
export type SiteFacts = { live(taskId: string): boolean; reviewer: string; verifying(taskId: string): boolean; outfit(personaId: string): string };
export type Pen = {
  ctx: CanvasRenderingContext2D;
  px: (x: number, y: number, z: number) => [number, number];
  box: (colour: string, x0: number, y0: number, x1: number, y1: number, z0: number, z1: number) => void;
  s: number;
  c: number;
  lift: number;
  night: boolean;
};

export const CRANE_RISE = 11;
export const FENCE_YELLOW = "#f2b42c";
const LEAST_CRANE_PX = 12;
const APEX = 4;
const SWING_SECONDS = 12;
const SWING_REACH = 0.7;
const HAZARD_DARK = "#2a2438";
const FLAG = "#2fd07f";
const DIRT = "#9a6b45";

export const leadSite = (sites: readonly Site[]): Site => sites.find((site) => site.phase !== "done") ?? sites[0];

export function sitePlanOf(b: Building, facts: SiteFacts): SitePlan {
  const site = leadSite(b.sites);
  const done = site.phase === "done";
  const deleting = site.change === "deleted";
  const fresh = !done && !deleting && b.unbuilt === true;
  const persona = done ? "" : site.personaId;
  const moving = persona !== "" && site.phase === "building" && facts.live(site.taskId);
  return {
    scaffold: !done && !deleting && !fresh,
    fence: deleting ? "striped" : fresh ? "plain" : "none",
    frame: fresh,
    crane: done || deleting ? "none" : moving ? "swinging" : "still",
    flag: done,
    faces: persona === "" ? [] : [persona],
    inspector: site.phase === "checking" && facts.verifying(site.taskId) ? facts.reviewer : "",
    van: persona === "" ? "" : facts.outfit(persona),
  };
}

export const isFar = (lift: number): boolean => CRANE_RISE * lift < LEAST_CRANE_PX;

function bodyTop(b: Building): number {
  const least = b.footprint.w * b.footprint.d * 0.25;
  const wide = shapeOf(b).parts.filter((part) => (part.x1 - part.x0) * (part.y1 - part.y0) >= least);
  return wide.length === 0 ? shapeOf(b).top : Math.max(...wide.map((part) => part.z1));
}

const frameTop = (b: Building): number => GROUND + Math.max(4, Math.min(16, Math.round((bodyTop(b) - GROUND) * 0.6)));

export const roofOf = (b: Building, plan: SitePlan | undefined): number => (plan?.frame ? frameTop(b) : shapeOf(b).top);

const centreTop = (b: Building): number => {
  const x = b.footprint.x + b.footprint.w / 2;
  const y = b.footprint.y + b.footprint.d / 2;
  return shapeOf(b).parts.reduce((high, part) => (part.x0 <= x && part.x1 >= x && part.y0 <= y && part.y1 >= y ? Math.max(high, part.z1) : high), GROUND);
};

export const siteCeiling = (b: Building): number => Math.max(shapeOf(b).top, bodyTop(b)) + CRANE_RISE + APEX;

type Mast = { x: number; y: number; base: number; top: number };

export function mastOf(b: Building, plan: SitePlan, s: number, c: number): Mast {
  const { x, y, w, d } = b.footprint;
  if (plan.frame) return { x: s > 0 ? x + w - 0.5 : x + 0.5, y: c > 0 ? y + d - 0.5 : y + 0.5, base: GROUND, top: frameTop(b) + CRANE_RISE };
  const base = centreTop(b);
  return { x: x + w / 2, y: y + d / 2, base, top: Math.max(base, bodyTop(b)) + CRANE_RISE };
}

type Side = { nx: number; ny: number; margin: number };

function sidesOf({ rect, footprint: f }: Building): Side[] {
  return [
    { nx: 1, ny: 0, margin: rect.x + rect.w - f.x - f.w },
    { nx: -1, ny: 0, margin: f.x - rect.x },
    { nx: 0, ny: 1, margin: rect.y + rect.d - f.y - f.d },
    { nx: 0, ny: -1, margin: f.y - rect.y },
  ];
}

const towards = (pen: Pen, side: Side): boolean => side.nx * pen.s + side.ny * pen.c > 1e-6;

function around(b: Building, most: number): Rect {
  const [east, west, south, north] = sidesOf(b).map((side) => Math.max(0, Math.min(most, side.margin)));
  const { x, y, w, d } = b.footprint;
  return { x: x - west, y: y - north, w: w + west + east, d: d + north + south };
}

function edge({ x, y, w, d }: Rect, { nx, ny }: Side): [number, number, number, number] {
  if (nx !== 0) return [nx > 0 ? x + w : x, y, nx > 0 ? x + w : x, y + d];
  return [x, ny > 0 ? y + d : y, x + w, ny > 0 ? y + d : y];
}

function fence(pen: Pen, b: Building, plan: SitePlan, front: boolean) {
  if (plan.fence === "none") return;
  const striped = plan.fence === "striped";
  const high = striped ? Math.max(2.2, Math.min(4, (bodyTop(b) - GROUND) * 0.35)) : 1.8;
  const ground = around(b, 0.5);
  for (const side of sidesOf(b)) {
    if (towards(pen, side) !== front) continue;
    const [ax, ay, bx, by] = edge(ground, side);
    const long = Math.abs(bx - ax) + Math.abs(by - ay);
    const boards = Math.max(2, Math.round(long / (striped ? 0.9 : 1.4)));
    for (let i = 0; i < boards; i++) {
      const [from, to] = [i / boards, (i + 1) / boards];
      const colour = striped ? (i % 2 === 0 ? FENCE_YELLOW : HAZARD_DARK) : i % 2 === 0 ? FENCE_YELLOW : "#e5a31f";
      const x = ax + (bx - ax) * from;
      const y = ay + (by - ay) * from;
      const wide = side.nx !== 0 ? 0.25 : (bx - ax) * (to - from);
      const deep = side.ny !== 0 ? 0.25 : (by - ay) * (to - from);
      const left = side.nx > 0 ? x - 0.25 : x;
      const top = side.ny > 0 ? y - 0.25 : y;
      pen.box(colour, left, top, left + wide, top + deep, GROUND, GROUND + high);
    }
  }
}

function scaffold(pen: Pen, b: Building) {
  const ground = around(b, 0.5);
  const top = bodyTop(b) + 1;
  const { ctx } = pen;
  ctx.save();
  for (const side of sidesOf(b)) {
    if (!towards(pen, side)) continue;
    const [ax, ay, bx, by] = edge(ground, side);
    const at = (t: number, z: number) => pen.px(ax + (bx - ax) * t, ay + (by - ay) * t, z);
    const bays = Math.max(2, Math.round((Math.abs(bx - ax) + Math.abs(by - ay)) / 2.6));
    const net = GROUND + (top - GROUND) * 0.55;
    ctx.globalAlpha = 0.45;
    ctx.fillStyle = "#ff8a3d";
    ctx.beginPath();
    ctx.moveTo(...at(0, GROUND));
    ctx.lineTo(...at(1, GROUND));
    ctx.lineTo(...at(1, net));
    ctx.lineTo(...at(0, net));
    ctx.closePath();
    ctx.fill();
    ctx.globalAlpha = 1;
    ctx.beginPath();
    for (let i = 0; i <= bays; i++) {
      ctx.moveTo(...at(i / bays, GROUND));
      ctx.lineTo(...at(i / bays, top + 0.8));
    }
    for (let z = GROUND + 2.5; z <= top; z += 2.5) {
      ctx.moveTo(...at(0, z));
      ctx.lineTo(...at(1, z));
    }
    ctx.moveTo(...at(0, GROUND));
    ctx.lineTo(...at(1 / bays, Math.min(top, GROUND + 2.5)));
    ctx.strokeStyle = pen.night ? "#ffcf7a" : "#8a5608";
    ctx.lineWidth = Math.max(0.9, pen.lift * 0.22);
    ctx.stroke();
  }
  ctx.restore();
}

function frame(pen: Pen, b: Building) {
  const { x, y, w, d } = b.footprint;
  const post = pen.night ? "#b9b2c9" : "#d9d3c6";
  const slab = pen.night ? "#8f88a3" : "#b9b2a6";
  const top = frameTop(b);
  const thick = Math.min(0.55, w / 4, d / 4);
  const spots = (from: number, span: number): number[] => {
    const bays = Math.max(1, Math.round(span / 3.5));
    return Array.from({ length: bays + 1 }, (_, i) => from + ((span - thick) * i) / bays);
  };
  const columns = spots(x, w)
    .flatMap((cx) => spots(y, d).map((cy): [number, number] => [cx, cy]))
    .sort((p, q) => p[0] * pen.s + p[1] * pen.c - (q[0] * pen.s + q[1] * pen.c));
  pen.box(slab, x, y, x + w, y + d, GROUND, GROUND + 0.6);
  for (let z = GROUND + 0.6; z < top; z += 3) {
    const next = Math.min(top, z + 3);
    for (const [cx, cy] of columns) pen.box(post, cx, cy, cx + thick, cy + thick, z, next);
    if (next < top) pen.box(slab, x, y, x + w, y + d, next - 0.45, next);
  }
}

function mast(pen: Pen, at: Mast) {
  const { ctx } = pen;
  const r = 0.45;
  const corners: [number, number][] = [[at.x - r, at.y - r], [at.x + r, at.y - r], [at.x + r, at.y + r], [at.x - r, at.y + r]];
  pen.box("#8c93a8", at.x - 0.8, at.y - 0.8, at.x + 0.8, at.y + 0.8, at.base, at.base + 0.5);
  ctx.beginPath();
  for (const [x, y] of corners) {
    ctx.moveTo(...pen.px(x, y, at.base));
    ctx.lineTo(...pen.px(x, y, at.top));
  }
  for (let z = at.base; z + 1.6 <= at.top; z += 1.6) {
    for (let i = 0; i < 4; i++) {
      ctx.moveTo(...pen.px(corners[i][0], corners[i][1], z));
      ctx.lineTo(...pen.px(corners[(i + 1) % 4][0], corners[(i + 1) % 4][1], z + 1.6));
    }
  }
  ctx.strokeStyle = steel(pen.night);
  ctx.lineWidth = Math.max(1, pen.lift * 0.2);
  ctx.stroke();
}

const steel = (night: boolean): string => (night ? "#ffc14d" : "#d68a00");

type Parking = { side: Side; x0: number; y0: number; x1: number; y1: number; along: "x" | "y" };

const VAN_LONG = 3.2;
const VAN_WIDE = 1.4;

function parkingOf(pen: Pen, b: Building): Parking | null {
  const off = 0.55;
  const roomy = sidesOf(b).filter((side) => side.margin >= off + VAN_WIDE && (side.nx !== 0 ? b.rect.d : b.rect.w) >= VAN_LONG);
  const best = roomy.sort((p, q) => Number(towards(pen, q)) - Number(towards(pen, p)) || q.margin - p.margin)[0];
  if (best === undefined) return null;
  const { footprint: f, rect } = b;
  if (best.nx !== 0) {
    const x0 = best.nx > 0 ? f.x + f.w + off : f.x - off - VAN_WIDE;
    const y0 = Math.max(rect.y, Math.min(rect.y + rect.d - VAN_LONG, f.y + 0.4));
    return { side: best, x0, y0, x1: x0 + VAN_WIDE, y1: y0 + VAN_LONG, along: "y" };
  }
  const y0 = best.ny > 0 ? f.y + f.d + off : f.y - off - VAN_WIDE;
  const x0 = Math.max(rect.x, Math.min(rect.x + rect.w - VAN_LONG, f.x + 0.4));
  return { side: best, x0, y0, x1: x0 + VAN_LONG, y1: y0 + VAN_WIDE, along: "x" };
}

function van(pen: Pen, colour: string, at: Parking) {
  const { x0, y0, x1, y1, along } = at;
  const slice = (from: number, to: number, tone: string, z0: number, z1: number, inset = 0) =>
    along === "x" ? pen.box(tone, x0 + from, y0 + inset, x0 + to, y1 - inset, GROUND + z0, GROUND + z1) : pen.box(tone, x0 + inset, y0 + from, x1 - inset, y0 + to, GROUND + z0, GROUND + z1);
  const forward = along === "x" ? pen.s > 0 : pen.c > 0;
  const parts: [number, number, string, number, number, number?][] = [
    [0.2, 0.8, HAZARD_DARK, 0, 0.45],
    [2.3, 2.9, HAZARD_DARK, 0, 0.45],
    [0, 2.2, colour, 0.45, 2],
    [2.2, VAN_LONG, colour, 0.45, 1.2],
    [2.2, 2.9, "#cfe8f6", 1.2, 1.7, 0.1],
    [2.2, 2.9, lighten(colour, 0.2), 1.7, 1.9, 0.1],
  ];
  for (const [from, to, tone, z0, z1, inset] of forward ? parts : [parts[1], parts[0], ...parts.slice(3), parts[2]]) slice(from, to, tone, z0, z1, inset);
}

function flag(pen: Pen, b: Building) {
  const { ctx } = pen;
  const { x, y, w, d } = b.footprint;
  const [fx, fy] = pen.px(x + w / 2, y + d / 2, centreTop(b));
  const high = Math.max(14, pen.lift * 5);
  const wide = Math.max(10, pen.lift * 3.2);
  ctx.beginPath();
  ctx.moveTo(fx, fy);
  ctx.lineTo(fx, fy - high);
  ctx.strokeStyle = pen.night ? "#f1ecff" : "#2a2438";
  ctx.lineWidth = Math.max(1.2, pen.lift * 0.25);
  ctx.stroke();
  ctx.beginPath();
  ctx.moveTo(fx, fy - high);
  ctx.lineTo(fx + wide, fy - high + wide * 0.3);
  ctx.lineTo(fx, fy - high + wide * 0.62);
  ctx.closePath();
  ctx.fillStyle = FLAG;
  ctx.fill();
  ctx.strokeStyle = "#0f4a2c";
  ctx.lineWidth = 1;
  ctx.stroke();
}

export function drawSite(pen: Pen, b: Building, plan: SitePlan, far: boolean, building: (roof: string | null) => void) {
  if (far) {
    const mark = plan.flag ? null : plan.van || FENCE_YELLOW;
    const { x, y, w, d } = b.footprint;
    if (plan.frame) {
      pen.box(pen.night ? "#8f88a3" : "#cfc8ba", x, y, x + w, y + d, GROUND, frameTop(b) - 1.5);
      pen.box(mark!, x, y, x + w, y + d, frameTop(b) - 1.5, frameTop(b));
    } else building(mark);
    if (plan.flag) flag(pen, b);
    return;
  }
  const parked = plan.van === "" ? null : parkingOf(pen, b);
  if (plan.frame) {
    const plot = around(b, 0.5);
    pen.box(DIRT, plot.x, plot.y, plot.x + plot.w, plot.y + plot.d, GROUND, GROUND + 0.2);
  }
  fence(pen, b, plan, false);
  if (parked !== null && !towards(pen, parked.side)) van(pen, plan.van, parked);
  if (plan.frame) frame(pen, b);
  else building(null);
  if (plan.scaffold) scaffold(pen, b);
  if (plan.crane !== "none") mast(pen, mastOf(b, plan, pen.s, pen.c));
  fence(pen, b, plan, true);
  if (parked !== null && towards(pen, parked.side)) van(pen, plan.van, parked);
  if (plan.flag) flag(pen, b);
}

const jibOf = (b: Building): number => Math.max(9, Math.min(15, Math.max(b.footprint.w, b.footprint.d) * 1.3));

export function craneAngle(b: Building, seconds: number | null): number {
  const seed = shapeOf(b).seed;
  const home = ((seed % 628) / 100) % (2 * Math.PI);
  return seconds === null ? home : home + SWING_REACH * Math.sin((2 * Math.PI * seconds) / SWING_SECONDS + (seed % 97));
}

export function armBounds(pen: Pen, b: Building, plan: SitePlan): [number, number, number, number] {
  const at = mastOf(b, plan, pen.s, pen.c);
  const long = jibOf(b);
  const [x] = pen.px(at.x, at.y, at.top);
  const [, high] = pen.px(at.x, at.y, at.top + APEX + 1);
  const [, low] = pen.px(at.x, at.y, at.top - 7);
  const reach = long * (pen.lift / 0.866) + 3;
  return [x - reach, high - reach / 2, x + reach, low + reach / 2];
}

export function drawArm(pen: Pen, b: Building, plan: SitePlan, seconds: number | null) {
  const { ctx } = pen;
  const at = mastOf(b, plan, pen.s, pen.c);
  const long = jibOf(b);
  const angle = craneAngle(b, plan.crane === "swinging" ? seconds : null);
  const [ux, uy] = [Math.cos(angle), Math.sin(angle)];
  const along = (t: number, z: number) => pen.px(at.x + ux * t, at.y + uy * t, z);
  const line = (from: [number, number], to: [number, number]) => {
    ctx.moveTo(...from);
    ctx.lineTo(...to);
  };
  const low = at.top + 0.6;
  pen.box(steel(pen.night), at.x - 0.7, at.y - 0.7, at.x + 0.7, at.y + 0.7, at.top - 0.4, at.top + 1);
  ctx.beginPath();
  line(along(-4, low), along(long, low));
  line(along(0, low + 1.4), along(long, low + 0.2));
  for (let t = 0.8; t < long; t += 1.6) {
    line(along(t, low), along(t + 0.8, low + 1.4 - (1.2 * (t + 0.8)) / long));
  }
  line(along(0, low), along(0, at.top + APEX));
  line(along(0, at.top + APEX), along(long * 0.7, low + 0.6));
  line(along(0, at.top + APEX), along(-4, low));
  ctx.strokeStyle = steel(pen.night);
  ctx.lineWidth = Math.max(1.2, pen.lift * 0.24);
  ctx.stroke();
  const [wx, wy] = [at.x - ux * 3.6, at.y - uy * 3.6];
  pen.box("#6b6f85", wx - 0.7, wy - 0.7, wx + 0.7, wy + 0.7, at.top - 0.6, low);
  const hook = long * 0.78;
  const drop = at.top - 5;
  ctx.beginPath();
  line(along(hook, low), along(hook, drop));
  ctx.strokeStyle = pen.night ? "#e8e2f4" : "#4a4660";
  ctx.lineWidth = Math.max(0.8, pen.lift * 0.1);
  ctx.stroke();
  const [lx, ly] = [at.x + ux * hook, at.y + uy * hook];
  pen.box("#ff8a3d", lx - 0.7, ly - 0.7, lx + 0.7, ly + 0.7, drop - 1, drop);
  if (pen.night) {
    const [bx, by] = along(0, at.top + APEX);
    ctx.beginPath();
    ctx.arc(bx, by, Math.max(1.5, pen.lift * 0.35), 0, 2 * Math.PI);
    ctx.fillStyle = "#ff5a46";
    ctx.fill();
  }
}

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
    const board = ["BMMB", "BPPB", "BKKB", "BPPB"];
    const paint: Record<string, string> = { B: "#9a6433", M: "#8c93a8", P: "#fffdf4", K: "#3a3358" };
    board.forEach((line, i) => [...line].forEach((key, j) => (cells[cells.length - board.length + i][4 + j] = paint[key] ?? paint.B)));
  }
  return cells;
}

export type Area = { left: number; top: number; right: number; bottom: number };
export type FaceWant = { building: number; persona: string; inspector: string; task: string; since: string; x: number; y: number };
export type PlacedFace = { building: number; persona: string; wear: Wear; left: number; top: number; size: number; anchor: [number, number] };

const BORDER = 3;
const TAIL = 8;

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

export function placeFaces(wants: readonly FaceWant[], size: number, readers: readonly Area[]): PlacedFace[] {
  const taken: (Area & { who: string })[] = readers.map((area) => ({ ...area, who: "" }));
  const out: PlacedFace[] = [];
  const step = size + 2 * BORDER + 2;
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
    if (blockers.some((other) => other.who === who)) continue;
    const across = [0, ...blockers.flatMap((other) => [other.left - home.right, other.right - home.left])];
    const up = [0, ...blockers.map((other) => other.top - home.bottom)];
    const moves = across
      .flatMap((dx) => up.map((dy): [number, number] => [dx, dy]))
      .filter(([dx, dy]) => Math.hypot(dx, dy) <= step && !taken.some((other) => covers(shifted([dx, dy]), other)))
      .sort((p, q) => Math.hypot(...p) - Math.hypot(...q));
    if (moves.length === 0) continue;
    const spot = shifted(moves[0]);
    taken.push({ ...spot, who });
    heads.forEach(([persona, wear], i) => out.push({ building: want.building, persona, wear, left: Math.round(spot.left + i * step + BORDER), top: Math.round(spot.top + BORDER), size, anchor: [want.x, want.y] }));
  }
  return out;
}

export const faceUnder = (faces: readonly PlacedFace[], x: number, y: number): number | null =>
  faces.findLast((face) => x >= face.left - BORDER && x <= face.left + face.size + BORDER && y >= face.top - BORDER && y <= face.top + face.size + BORDER)?.building ?? null;

export function drawFaces(ctx: CanvasRenderingContext2D, faces: readonly PlacedFace[], cellsOf: (face: PlacedFace) => BustCells, ratio: number) {
  const snap = (v: number) => Math.round(v * ratio) / ratio;
  for (const face of faces) {
    const { left, top, size, anchor } = face;
    ctx.fillStyle = face.wear === "builder" ? "#fff2dc" : "#dfe6ff";
    if (face.wear === "builder") {
      const foot = Math.max(left + 6, Math.min(left + size - 6, anchor[0]));
      ctx.beginPath();
      ctx.moveTo(foot - 6, top + size + 1);
      ctx.lineTo(foot + 6, top + size + 1);
      ctx.lineTo(anchor[0], Math.max(top + size + TAIL, Math.min(anchor[1], top + size + TAIL + size)));
      ctx.closePath();
      ctx.fill();
    }
    ctx.beginPath();
    ctx.roundRect(left - BORDER, top - BORDER, size + 2 * BORDER, size + 2 * BORDER, 7);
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
