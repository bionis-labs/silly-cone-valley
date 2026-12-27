import type { Box } from "./citydepth.ts";
import { GROUND, type Building, type Rect } from "./citymodel.ts";
import { APEX, bodyTop, CRANE_RISE, frameTop, shapeOf } from "./cityshape.ts";
import { inspectorOf, leadSite } from "./citysites.ts";
import { lighten } from "./colour.ts";

export type SitePlan = { scaffold: boolean; fence: "none" | "plain" | "striped"; frame: boolean; crane: "none" | "still" | "swinging"; flag: boolean; faces: string[]; inspector: string; van: string };
export type SiteFacts = { live(taskId: string): boolean; reviewer(taskId: string): string; verifying(taskId: string): boolean; outfit(personaId: string): string };
export type Pen = {
  ctx: CanvasRenderingContext2D;
  px: (x: number, y: number, z: number) => [number, number];
  box: (colour: string, x0: number, y0: number, x1: number, y1: number, z0: number, z1: number) => void;
  s: number;
  c: number;
  lift: number;
  night: boolean;
};

export const FENCE_YELLOW = "#f2b42c";
const LEAST_CRANE_PX = 12;
const SWING_SECONDS = 12;
const SWING_REACH = 0.7;
const HAZARD_DARK = "#2a2438";
const FLAG = "#2fd07f";
const DIRT = "#9a6b45";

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
    inspector: inspectorOf(b.sites, facts),
    van: persona === "" ? "" : facts.outfit(persona),
  };
}

export const isFar = (lift: number): boolean => CRANE_RISE * lift < LEAST_CRANE_PX;

const centreTop = (b: Building): number => {
  const x = b.footprint.x + b.footprint.w / 2;
  const y = b.footprint.y + b.footprint.d / 2;
  return shapeOf(b).parts.reduce((high, part) => (part.x0 <= x && part.x1 >= x && part.y0 <= y && part.y1 >= y ? Math.max(high, part.z1) : high), GROUND);
};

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

type View = { s: number; c: number };

const towards = (pen: View, side: Side): boolean => side.nx * pen.s + side.ny * pen.c > 1e-6;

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

export function parkingOf(pen: View, b: Building): Parking | null {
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
  const high = Math.max(20, pen.lift * 6);
  const wide = Math.max(15, pen.lift * 4);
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

export function siteSolids(view: View, b: Building, plan: SitePlan): Box[] {
  const out: Box[] = [];
  if (plan.crane !== "none") {
    const { x, y, base, top } = mastOf(b, plan, view.s, view.c);
    out.push({ x0: x - 0.8, y0: y - 0.8, x1: x + 0.8, y1: y + 0.8, z0: base, z1: top });
  }
  const parked = plan.van === "" ? null : parkingOf(view, b);
  if (parked !== null) out.push({ x0: parked.x0, y0: parked.y0, x1: parked.x1, y1: parked.y1, z0: GROUND, z1: GROUND + 2 });
  return out;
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
