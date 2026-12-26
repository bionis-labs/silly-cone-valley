import { clamp } from "./colour.ts";
import { deskParts, stateWord, type Desk, type FloorView, type LinePart, type StateKind } from "./floormodel.ts";
import { BALL_HEIGHT, ballSize, type BallState } from "./floorball.ts";
import type { Ball } from "./flooralwaysblue.ts";
import { phaseOf } from "./floorpose.ts";
import type { PropId } from "./deskmodel.ts";
import { SIZES, type ModelName } from "./floormodels.ts";
import { PROP_BASE, PROP_DEPTH, PROP_HEIGHT, PROP_WIDTH, slotsOf } from "./floorprops.ts";
import { FIXTURE_SIZES } from "./floorfixtures.ts";
import { sizeOf, type PetDraw } from "./floorpet.ts";
import { boardOf } from "./floorwall.ts";
import { roomLabel, type FixtureId, type Monitor, type Pack, type Rect, type RoomId, type Side, type Span, type Theme, type WallKind } from "./pack.ts";
import { hrefOf } from "./router.ts";
import type { Look, Pose } from "./voxel.js";
import { quarterOf } from "./voxelturn.ts";
import type { OwnerPose } from "./voxelowner.ts";
import type { Waypoint } from "./floorpath.ts";
import { deskOfPlace, type Walking } from "./floorwalker.ts";

export const ATLAS_SCALE = 4;
export const ATLAS_PAD = 2;
export const VOXELS_PER_TILE = 8;
export const FLOOR_PIXELS_PER_TILE = 56;
export const BAND_HEIGHT = 10;
export const SLAB_DEPTH = 7;
export const SQUASH = 0.9;
export const LIFT_RATIO = 0.875;
export const SHRINK_AT = 0.97;
export const BAR_ROOM = 64;
export const FOLD = 20;
export const TAG_EDGE = 28;
export const FIGURE_HEIGHT = 19;
export const ZOOMED = 1.05;
export const RAISE_MIN = 2;
export const RAISE_MAX = 30;

export type Camera = { x: number; y: number; k: number; r: number };
export type Plan = { w: number; h: number; band: number; zone: number; bx0: number; bx1: number };
export type Layout = { w: number; h: number; cam: Camera; c: number; s: number; base: number; scale: number; voxel: number; lift: number; offset: number };
export type Wall = { x0: number; y0: number; x1: number; y1: number; kind: WallKind; height: number; outer?: Side };
export type Gap = [number, number, number, number];
export type Lod = "dot" | "pill" | "card";

export const rectOf = (pack: Pack, id: RoomId): Rect => {
  const room = pack.rooms.find((candidate) => candidate.id === id);
  if (!room) throw new Error(`the pack has no room ${id}`);
  return room.rect;
};

export function planOf(pack: Pack): Plan {
  const kitchen = rectOf(pack, "soft-serve");
  const bullpen = rectOf(pack, "stealth-garage");
  return { w: kitchen.x + kitchen.w, h: kitchen.y + kitchen.h, band: kitchen.y, zone: bullpen.h, bx0: bullpen.x, bx1: bullpen.x + bullpen.w };
}

export const baysOf = (plan: Plan): [number, number][] => {
  const width = plan.bx1 - plan.bx0;
  const count = Math.floor((width - 0.2) / 2.5);
  const margin = (width - (count * 2.5 - 0.3)) / 2;
  return Array.from({ length: count }, (_, k) => [plan.bx0 + margin + k * 2.5, plan.bx0 + margin + 2.2 + k * 2.5]);
};

export const fitCamera = (plan: Plan, r = 0): Camera => ({ x: plan.w / 2, y: plan.h / 2, k: 1, r });

const QUARTER = Math.PI / 2;

export function layoutOf(plan: Plan, w: number, h: number, cam: Camera): Layout {
  const rotation = cam.r * QUARTER;
  const c = Math.cos(rotation);
  const s = Math.sin(rotation);
  const across = plan.w * Math.abs(c) + plan.h * Math.abs(s) + 0.6;
  const down = (plan.w * Math.abs(s) + plan.h * Math.abs(c)) * SQUASH + ((BAND_HEIGHT + SLAB_DEPTH + 0.4) * LIFT_RATIO) / VOXELS_PER_TILE;
  const base = Math.min((w * SHRINK_AT) / across, (h - BAR_ROOM) / down);
  const scale = base * cam.k;
  const voxel = scale / VOXELS_PER_TILE;
  const lift = voxel * LIFT_RATIO;
  return { w, h, cam, c, s, base, scale, voxel, lift, offset: ((BAND_HEIGHT - SLAB_DEPTH) / 2) * lift };
}

export function project(layout: Layout, x: number, y: number, z = 0): [number, number] {
  const dx = (x - layout.cam.x) * layout.scale;
  const dy = (y - layout.cam.y) * layout.scale;
  return [layout.w / 2 + dx * layout.c - dy * layout.s, layout.h / 2 + FOLD + layout.offset + (dx * layout.s + dy * layout.c) * SQUASH - z * layout.lift];
}

export const lodOf = (scale: number): Lod => (scale < 24 ? "dot" : scale < 50 ? "pill" : "card");

export const isAttention = (kind: StateKind): boolean => kind === "needs_you" || kind === "coned_off";

export const tagLevel = (lod: Lod, kind: StateKind, selected = false): Lod => (lod === "card" ? "card" : selected || isAttention(kind) ? "pill" : "dot");

const facingNormal: Record<Side, [number, number]> = { N: [0, 1], S: [0, -1], W: [1, 0], E: [-1, 0] };

export const facing = (layout: Layout, side: Side): boolean => {
  const [nx, ny] = facingNormal[side];
  return nx * layout.s + ny * layout.c >= -0.25;
};

function horizontal(y: number, from: number, to: number, gaps: Span[], kind: WallKind, height: number, outer: Side | undefined, lights: Gap[]): Wall[] {
  const out: Wall[] = [];
  let at = from;
  for (const [g0, g1] of [...gaps, [to, to] as Span]) {
    if (g0 > at) out.push({ x0: at, y0: y, x1: g0, y1: y, kind, height, outer });
    if (g1 > g0) lights.push([g0, y - 0.12, g1, y + 0.12]);
    at = g1;
  }
  return out;
}

function vertical(x: number, from: number, to: number, gaps: Span[], kind: WallKind, height: number, outer: Side | undefined, lights: Gap[]): Wall[] {
  const out: Wall[] = [];
  let at = from;
  for (const [g0, g1] of [...gaps, [to, to] as Span]) {
    if (g0 > at) out.push({ x0: x, y0: at, x1: x, y1: g0, kind, height, outer });
    if (g1 > g0) lights.push([x - 0.12, g0, x + 0.12, g1]);
    at = g1;
  }
  return out;
}

export function wallsOf(pack: Pack, plan: Plan): { walls: Wall[]; lights: Gap[] } {
  const lights: Gap[] = [];
  const walls = pack.art.walls.flatMap((spec) => {
    const box = spec.room === "plan" ? { x: 0, y: 0, w: plan.w, h: plan.h } : rectOf(pack, spec.room);
    const across = spec.gaps.map(([a, b]): Span => [box.x + a, box.x + b]);
    const down = spec.gaps.map(([a, b]): Span => [box.y + a, box.y + b]);
    switch (spec.side) {
      case "N":
        return horizontal(box.y, box.x, box.x + box.w, across, spec.kind, spec.height, spec.outer, lights);
      case "S":
        return horizontal(box.y + box.h, box.x, box.x + box.w, across, spec.kind, spec.height, spec.outer, lights);
      case "W":
        return vertical(box.x, box.y, box.y + box.h, down, spec.kind, spec.height, spec.outer, lights);
      case "E":
        return vertical(box.x + box.w, box.y, box.y + box.h, down, spec.kind, spec.height, spec.outer, lights);
    }
  });
  return { walls, lights };
}

export function segmentsOf(walls: Wall[]): Wall[] {
  return walls.flatMap((wall) => {
    const flat = wall.y0 === wall.y1;
    const length = flat ? wall.x1 - wall.x0 : wall.y1 - wall.y0;
    const count = Math.max(1, Math.ceil(length / 2));
    return Array.from({ length: count }, (_, i) => {
      const a = (length * i) / count;
      const b = (length * (i + 1)) / count;
      return flat ? { ...wall, x0: wall.x0 + a, x1: wall.x0 + b } : { ...wall, y0: wall.y0 + a, y1: wall.y0 + b };
    });
  });
}

export type Foot = { x0: number; y0: number; x1: number; y1: number };
export type Placed = { kx: number; ky: number; bias: number; foot: Foot; low: number; high: number };
type FigureBase = Placed & { kind: "figure"; state: StateKind | null; phase: number; look: Look; facing?: number; heading?: number; x: number; y: number; zb: number };
export type PersonaFigure = FigureBase & { personaId: string; pose: Pose };
export type OwnerFigure = FigureBase & { personaId: null; pose: OwnerPose | "still" };
export type SceneObject =
  | (Placed & { kind: "model"; model: ModelName; x: number; y: number; zb: number })
  | (Placed & { kind: "table"; size: [number, number]; fit: number; x: number; y: number; zb: number })
  | PersonaFigure
  | OwnerFigure
  | (Placed & { kind: "monitor"; tone: Monitor; x: number; y: number; zb: number })
  | (Placed & { kind: "cone"; x: number; y: number; zb: number })
  | (Placed & { kind: "ball"; state: BallState; spin: number; rise: number; x: number; y: number; zb: number })
  | (Placed & { kind: "prop"; id: PropId; x: number; y: number; zb: number })
  | (Placed & { kind: "siren"; x: number; y: number; zb: number })
  | (Placed & { kind: "pet"; draw: PetDraw; x: number; y: number; zb: number })
  | (Placed & { kind: "fixture"; id: FixtureId; x: number; y: number; zb: number })
  | (Placed & { kind: "wall"; wall: Wall });

const WALL_HALF = 0.19;

export const footOf = (x: number, y: number, wd: number, dd: number): Foot => ({ x0: x - wd / 16, y0: y - dd / 16, x1: x + wd / 16, y1: y + dd / 16 });

export const figureFoot = (x: number, y: number, turns = 0): Foot => (quarterOf(turns) % 2 === 0 ? footOf(x, y, 8, 7) : footOf(x, y, 7, 8));

const SNAPPED = 1e-9;

export function headingFoot(x: number, y: number, heading: number): Foot {
  const quarters = heading / (Math.PI / 2);
  if (Math.abs(quarters - Math.round(quarters)) < SNAPPED) return figureFoot(x, y, Math.round(quarters));
  const across = Math.abs(Math.cos(heading));
  const down = Math.abs(Math.sin(heading));
  return footOf(x, y, 8 * across + 7 * down, 8 * down + 7 * across);
}

export function wallFoot(wall: Wall): Foot {
  const flat = wall.y0 === wall.y1;
  return flat ? { x0: wall.x0, y0: wall.y0 - WALL_HALF, x1: wall.x1 + 0.03, y1: wall.y0 + WALL_HALF } : { x0: wall.x0 - WALL_HALF, y0: wall.y0, x1: wall.x0 + WALL_HALF, y1: wall.y1 + 0.03 };
}

export type Seated = { desk: Desk; at: [number, number]; walking?: [number, number] };

export function seatedOf(view: FloorView): Seated[] {
  return view.desks.flatMap((desk) => (desk.at === null ? [] : [{ desk, at: desk.at }]));
}

const spotKey = (at: [number, number]): string => `${at[0]},${at[1]}`;

export function spareDesks(view: FloorView): [number, number][] {
  const emptied = view.desks.flatMap((desk) => (desk.atWarRoom && desk.seat !== null ? [desk.seat.at] : []));
  return [...view.free, ...emptied];
}

export type Plate = { personaId: string; seat: [number, number]; title: string };

export type Scene = { objects: SceneObject[]; plan: Plan; walls: Wall[]; lights: Gap[]; spare: [number, number][]; seats: Seated[]; plates: Plate[] };

export function sceneOf(pack: Pack, view: FloorView): Scene {
  const plan = planOf(pack);
  const { walls, lights } = wallsOf(pack, plan);
  const spare = spareDesks(view);
  const seats = seatedOf(view);
  const objects: SceneObject[] = [];
  const model = (name: ModelName, x: number, y: number, zb = 0) => objects.push({ kind: "model", model: name, x, y, zb, kx: x, ky: y, bias: 0, foot: footOf(x, y, SIZES[name][0], SIZES[name][1]), low: zb, high: zb + SIZES[name][2] });
  for (const [x, y] of spare) {
    model("desk", x + 1, y + 0.5);
    model("chair", x + 1, y - 0.55);
  }
  for (const spec of pack.art.props) {
    const [x, y] = spec.at;
    if (spec.model === "table") objects.push({ kind: "table", size: spec.size, fit: spec.fit, x, y, zb: 0, kx: x, ky: y, bias: 0, foot: footOf(x, y, spec.size[0], spec.size[1]), low: 0, high: TABLE_HEIGHT });
    else model(spec.model, x, y, spec.zb ?? 0);
  }
  for (const spec of pack.art.fixtures) {
    if (spec.id === "stack" && !stackStands(view)) continue;
    const [x, y] = spec.at;
    const [wd, dd, hd] = FIXTURE_SIZES[spec.id];
    const [kx, ky] = spec.key ?? spec.at;
    objects.push({ kind: "fixture", id: spec.id, x, y, zb: spec.zb, kx, ky, bias: spec.key === undefined ? 0.4 : 0.5, foot: footOf(x, y, wd, dd), low: spec.zb, high: spec.zb + hd });
  }
  for (const { desk, at } of seats) {
    const [tx, ty] = at;
    const kind = desk.atWarRoom && !isAttention(desk.state.kind) ? "in_war_room" : desk.state.kind;
    const art = pack.art.states[kind];
    const cx = tx + 1;
    const cy = ty - 0.55;
    const dx = tx + 1;
    const dy = ty + 0.5;
    if (!desk.atWarRoom) model("chair", cx, cy);
    objects.push({ kind: "figure", personaId: desk.personaId, state: kind, phase: phaseOf(pack, desk.seat), look: desk.look, pose: art.pose, x: cx, y: ty - 0.5, zb: 0, kx: cx, ky: cy, bias: 0.5, foot: figureFoot(cx, ty - 0.5), low: 0, high: FIGURE_HEIGHT });
    if (desk.atWarRoom) continue;
    model("desk", dx, dy);
    objects.push({ kind: "monitor", tone: art.tone, x: dx, y: ty + 0.55, zb: 6, kx: dx, ky: dy, bias: 0.5, foot: footOf(dx, ty + 0.55, 8, 2), low: 6, high: 6 + SIZES.desk[2] });
    if (desk.state.kind === "coned_off") objects.push({ kind: "cone", x: tx + 2.3, y: ty + 0.7, zb: 6, kx: dx, ky: dy, bias: 0.8, foot: footOf(tx + 2.3, ty + 0.7, 6, 6), low: 6, high: 6 + SIZES.cone[2] });
  }
  const plates: Plate[] = [];
  for (const desk of view.desks) {
    if (desk.seat === null) continue;
    const [sx, sy] = desk.seat.at;
    for (const slot of slotsOf(desk.props, desk.seat.at)) objects.push({ kind: "prop", id: slot.id, x: slot.x, y: slot.y, zb: PROP_BASE, kx: sx + 1, ky: sy + 0.5, bias: 0.5, foot: footOf(slot.x, slot.y, PROP_WIDTH, PROP_DEPTH), low: PROP_BASE, high: PROP_BASE + PROP_HEIGHT[slot.id] });
    if (desk.title !== "") plates.push({ personaId: desk.personaId, seat: desk.seat.at, title: desk.title });
    if (desk.folder) objects.push({ kind: "model", model: "folder", x: sx + 1.75, y: sy + 0.8125, zb: PROP_BASE, kx: sx + 1, ky: sy + 0.5, bias: 0.6, foot: footOf(sx + 1.75, sy + 0.8125, SIZES.folder[0], SIZES.folder[1]), low: PROP_BASE, high: PROP_BASE + SIZES.folder[2] });
  }
  const [ux, uy] = pack.you;
  objects.push({ kind: "figure", personaId: null, state: null, phase: 0, look: view.ownerLook ?? pack.youLook, pose: "still", x: ux + 1, y: uy - 0.5, zb: 0, kx: ux + 1, ky: uy - 0.55, bias: 0.5, foot: figureFoot(ux + 1, uy - 0.5), low: 0, high: FIGURE_HEIGHT });
  for (const wall of segmentsOf(walls)) objects.push({ kind: "wall", wall, kx: (wall.x0 + wall.x1) / 2, ky: (wall.y0 + wall.y1) / 2, bias: 0, foot: wallFoot(wall), low: 0, high: wall.height });
  return { objects, plan, walls, lights, spare, seats, plates };
}

const TABLE_HEIGHT = 5;

export const SEATED_BEHIND = 0.05;

function sortedAt(walker: Walking): { kx: number; ky: number; foot: Foot } {
  const [x, y] = walker.seat ?? walker.pos;
  return { kx: x, ky: y - SEATED_BEHIND, foot: walker.heading === undefined ? figureFoot(x, y, walker.facing) : headingFoot(x, y, walker.heading) };
}

const headed = (walker: Walking): { heading?: number } => (walker.heading === undefined ? {} : { heading: walker.heading });

export function withWalkers(scene: Scene, walking: ReadonlyMap<string, Walking>, ghosts: ReadonlyMap<string, Look> = new Map()): Scene {
  if (walking.size === 0) return scene;
  const present = new Set<string>();
  const objects = scene.objects.map((object): SceneObject => {
    if (object.kind !== "figure" || object.personaId === null) return object;
    present.add(object.personaId);
    const walker = walking.get(object.personaId);
    if (walker === undefined) return object;
    const [x, y] = walker.pos;
    return { ...object, state: null, pose: walker.pose, facing: walker.facing, ...headed(walker), x, y, ...sortedAt(walker) };
  });
  const leaving = [...ghosts].flatMap(([personaId, look]): SceneObject[] => {
    const walker = walking.get(personaId);
    if (walker === undefined || present.has(personaId)) return [];
    const [x, y] = walker.pos;
    return [{ kind: "figure", personaId, state: null, phase: 0, look, pose: walker.pose, facing: walker.facing, ...headed(walker), x, y, zb: 0, bias: 0.5, low: 0, high: FIGURE_HEIGHT, ...sortedAt(walker) }];
  });
  const seats = scene.seats.map((seat) => {
    const walker = walking.get(seat.desk.personaId);
    return walker === undefined ? seat : { ...seat, walking: deskOfPlace(walker.pos) };
  });
  return { ...scene, objects: [...objects, ...leaving], seats };
}

export function withBall(scene: Scene, ball: Ball | null): Scene {
  if (ball === null) return scene;
  const [x, y] = ball.pos;
  const size = ballSize(ball.state);
  const object: SceneObject = { kind: "ball", state: ball.state, spin: ball.spin, rise: ball.rise, x, y, zb: ball.z, kx: x, ky: y, bias: 0.6, foot: footOf(x, y, size, size), low: ball.z, high: ball.z + BALL_HEIGHT };
  return { ...scene, objects: [...scene.objects, object] };
}

const DESK_HALF = 0.75;

export function petFoot(draw: PetDraw): Foot {
  const { w, d } = sizeOf(draw.animal, draw.pose);
  const heading = draw.heading ?? (draw.facing * Math.PI) / 2;
  const across = Math.abs(Math.cos(heading));
  const down = Math.abs(Math.sin(heading));
  return footOf(draw.pos[0], draw.pos[1], w * across + d * down, w * down + d * across);
}

export const petHeight = (draw: PetDraw): number => sizeOf(draw.animal, draw.pose).h;

export function withPet(scene: Scene, draw: PetDraw | null): Scene {
  if (draw === null) return scene;
  const [x, y] = draw.pos;
  const onDesk = draw.z > 0;
  const object: SceneObject = { kind: "pet", draw, x, y, zb: draw.z, kx: onDesk ? x - DESK_HALF : x, ky: y, bias: 0.5, foot: petFoot(draw), low: draw.z, high: draw.z + petHeight(draw) };
  return { ...scene, objects: [...scene.objects, object] };
}

export type Carried = { personaId: string; look: Look; pos: Waypoint; hidden: boolean };

type FigureObject = Extract<SceneObject, { kind: "figure" }>;

const stoodAt = (object: FigureObject, { pos: [x, y] }: Carried): FigureObject => ({ ...object, heading: undefined, state: null, pose: "still", facing: 0, x, y, zb: 0, kx: x, ky: y - SEATED_BEHIND, foot: figureFoot(x, y), low: 0, high: FIGURE_HEIGHT });

export function withCarried(scene: Scene, carried: readonly Carried[]): Scene {
  if (carried.length === 0) return scene;
  const byId = new Map(carried.map((entry) => [entry.personaId, entry]));
  const present = new Set<string>();
  const objects = scene.objects.flatMap((object): SceneObject[] => {
    if (object.kind !== "figure" || object.personaId === null) return [object];
    present.add(object.personaId);
    const entry = byId.get(object.personaId);
    return entry === undefined ? [object] : entry.hidden ? [] : [stoodAt(object, entry)];
  });
  const blank = (entry: Carried): FigureObject => ({ kind: "figure", personaId: entry.personaId, state: null, phase: 0, look: entry.look, pose: "still", x: 0, y: 0, zb: 0, kx: 0, ky: 0, bias: 0.5, foot: figureFoot(0, 0), low: 0, high: FIGURE_HEIGHT });
  const added = carried.filter((entry) => !entry.hidden && !present.has(entry.personaId)).map((entry) => stoodAt(blank(entry), entry));
  return { ...scene, objects: [...objects, ...added] };
}

const SEPARATED = 1e-6;

type Behind = Map<SceneObject, SceneObject[]>;
type Shadow = { left: number; right: number; top: number; bottom: number };

function shadowOf(object: SceneObject, c: number, s: number): Shadow {
  const { x0, y0, x1, y1 } = object.foot;
  const rise = LIFT_RATIO / VOXELS_PER_TILE;
  const points = [x0, x1].flatMap((x) => [y0, y1].flatMap((y) => [object.low, object.high].map((z): [number, number] => [x * c - y * s, (x * s + y * c) * SQUASH - z * rise])));
  return { left: Math.min(...points.map((p) => p[0])), right: Math.max(...points.map((p) => p[0])), top: Math.min(...points.map((p) => p[1])), bottom: Math.max(...points.map((p) => p[1])) };
}

function behindOf(live: SceneObject[], c: number, s: number): Behind {
  const sx = side(s);
  const sy = side(c);
  const before: Behind = new Map();
  const add = (later: SceneObject, earlier: SceneObject) => before.set(later, [...(before.get(later) ?? []), earlier]);
  const shadows = live.map((object) => shadowOf(object, c, s));
  for (let i = 0; i < live.length; i++) {
    for (let j = i + 1; j < live.length; j++) {
      const p = shadows[i];
      const q = shadows[j];
      if (p.right <= q.left || q.right <= p.left || p.bottom <= q.top || q.bottom <= p.top) continue;
      const a = live[i].foot;
      const b = live[j].foot;
      const across = sx === 0 ? 0 : a.x1 <= b.x0 + SEPARATED ? sx : b.x1 <= a.x0 + SEPARATED ? -sx : null;
      const down = sy === 0 ? 0 : a.y1 <= b.y0 + SEPARATED ? sy : b.y1 <= a.y0 + SEPARATED ? -sy : null;
      const verdict = across === null || across === 0 ? down : down === null || down === 0 ? across : across === down ? across : 0;
      if (verdict !== null && verdict !== 0) {
        if (verdict > 0) add(live[j], live[i]);
        else add(live[i], live[j]);
      } else if (live[i].low >= live[j].high) add(live[i], live[j]);
      else if (live[j].low >= live[i].high) add(live[j], live[i]);
    }
  }
  return before;
}

const behindCache = new WeakMap<SceneObject[], { key: string; behind: Behind }>();

const SIDES: Side[] = ["N", "S", "W", "E"];

const side = (value: number): -1 | 0 | 1 => (value > SEPARATED ? 1 : value < -SEPARATED ? -1 : 0);

export function depthOrder(layout: Layout, objects: SceneObject[]): { order: SceneObject[]; cycles: number } {
  const live = objects.filter((object) => object.kind !== "wall" || object.wall.outer === undefined || facing(layout, object.wall.outer));
  const key = `${layout.c}|${layout.s}|${SIDES.map((wall) => (facing(layout, wall) ? 1 : 0)).join("")}`;
  const known = behindCache.get(objects);
  const behind = known?.key === key ? known.behind : behindOf(live, layout.c, layout.s);
  behindCache.set(objects, { key, behind });
  const ranked = live.map((object) => ({ object, key: project(layout, object.kx, object.ky)[1] + object.bias })).sort((a, b) => a.key - b.key);
  const placed = new Set<SceneObject>();
  const placing = new Set<SceneObject>();
  const out: SceneObject[] = [];
  let cycles = 0;
  const place = (object: SceneObject) => {
    if (placed.has(object)) return;
    if (placing.has(object)) {
      cycles += 1;
      return;
    }
    placing.add(object);
    for (const earlier of behind.get(object) ?? []) place(earlier);
    placed.add(object);
    out.push(object);
  };
  for (const { object } of ranked) place(object);
  return { order: out, cycles };
}

export const drawOrder = (layout: Layout, objects: SceneObject[]): SceneObject[] => depthOrder(layout, objects).order;

export const stackStands = (view: FloorView): boolean => view.usage.shown.kind !== "unknown";

export const sceneSignature = (view: FloorView): string => JSON.stringify([stackStands(view), view.ownerLook ?? null, view.desks.map((desk) => [desk.personaId, desk.state.kind, desk.room, desk.at, desk.look, desk.title, desk.props, desk.folder])]);

export function ringOf(pack: Pack, kind: StateKind, theme: Theme): string {
  return pack.art.tones[pack.art.states[kind].tone][theme];
}

export const TAG_BOX: Record<Lod, { half: number; tall: number }> = { dot: { half: 14, tall: 28 }, pill: { half: 82, tall: 34 }, card: { half: 108, tall: 64 } };

export function offStage(level: Lod, x: number, y: number, stage: { w: number; h: number }): boolean {
  const half = Math.min(TAG_BOX[level].half, stage.w / 3);
  return x - half < 0 || x + half > stage.w || y - TAG_BOX[level].tall < 0 || y > stage.h;
}

export type Tag = {
  personaId: string;
  name: string;
  label: string;
  href: string;
  state: StateKind;
  word: string;
  parts: LinePart[];
  activity: LinePart[];
  attention: boolean;
  room: RoomId;
  at: [number, number];
  level: Lod;
  off: boolean;
  free: boolean;
  x: number;
  y: number;
};

export const LIFT_PIXELS = 22;

export const TAG_MARGIN = 4;

export type Box = { width: number; height: number };

export function clampTag(at: { x: number; y: number }, box: Box, stage: { w: number; h: number }): { x: number; y: number } {
  const x = box.width + 2 * TAG_MARGIN >= stage.w ? stage.w / 2 : clamp(at.x, box.width / 2 + TAG_MARGIN, stage.w - box.width / 2 - TAG_MARGIN);
  const y = box.height + 2 * TAG_MARGIN >= stage.h ? stage.h : clamp(at.y, box.height + TAG_MARGIN, stage.h - TAG_MARGIN);
  return { x, y };
}

const FORMAT_MARKS = /[\u202A-\u202E\u2066-\u2069\u200E\u200F\u061C]/g;

export const isolate = (text: string): string => `\u2068${text.replace(FORMAT_MARKS, "")}\u2069`;

export function tagLabel(desk: Desk, room: string): string {
  const line = deskParts(desk)
    .map((part) => (part.kind === "model" ? isolate(part.text) : part.text))
    .join("")
    .replace(/\.$/, "");
  return `${isolate(desk.name)}${desk.title === "" ? "" : `, ${isolate(desk.title)}`}, ${stateWord(desk.state).toLowerCase()}${line === "" ? "" : `, ${line}`}. ${desk.role}, ${room}.`;
}

export function lifted(pack: Pack, at: [number, number]): boolean {
  const bullpen = pack.desks.filter((desk) => desk.room === "stealth-garage").map((desk) => desk.at);
  const index = bullpen.findIndex((spot) => spotKey(spot) === spotKey(at));
  return index >= 0 && (index & 1) === 1;
}

const highAt = (pack: Pack, at: [number, number]): boolean => spotKey(at) === spotKey(pack.warRoomSeats.host.at) || lifted(pack, at);

const gliding = (layout: Layout, shown: Layout): boolean => shown.cam.x !== layout.cam.x || shown.cam.y !== layout.cam.y || shown.cam.k !== layout.cam.k || shown.cam.r !== layout.cam.r;

const nearTag = (a: Tag, b: Tag): boolean => Math.abs(a.x - b.x) < 2 * TAG_BOX.pill.half && Math.abs(a.y - b.y) < TAG_BOX.pill.tall + LIFT_PIXELS;

export function tagsOf(pack: Pack, view: FloorView, layout: Layout, selected: string | null = null, shown: Layout = layout, walking: ReadonlyMap<string, Walking> = new Map(), focused: string | null = null): Tag[] {
  const plain = tagsWith(pack, view, layout, selected, shown, walking, focused, new Set());
  const crowded = new Set(plain.filter((tag) => tag.level === "pill" && !tag.attention && plain.some((other) => other.attention && other.level === "pill" && nearTag(tag, other))).map((tag) => tag.personaId));
  return crowded.size === 0 ? plain : tagsWith(pack, view, layout, selected, shown, walking, focused, crowded);
}

function tagsWith(pack: Pack, view: FloorView, layout: Layout, selected: string | null, shown: Layout, walking: ReadonlyMap<string, Walking>, focused: string | null, crowded: ReadonlySet<string>): Tag[] {
  const lod = lodOf(layout.scale);
  const zoomed = layout.cam.k > ZOOMED;
  const loose = zoomed || gliding(layout, shown);
  const order = new Map(pack.rooms.map((room, i) => [room.id, i]));
  return seatedOf(view)
    .flatMap(({ desk, at }) => (desk.room === null ? [] : [{ desk, at, room: desk.room }]))
    .sort((a, b) => (order.get(a.room) ?? 0) - (order.get(b.room) ?? 0))
    .map(({ desk, at, room }) => {
      const kind = desk.state.kind;
      const free = loose && desk.personaId !== selected && desk.personaId !== focused;
      const level = tagLevel(lod, kind, desk.personaId === selected);
      const walker = walking.get(desk.personaId);
      const [fx, fy] = walker?.pos ?? [at[0] + 1, at[1] - 0.5];
      const rest = project(layout, fx, fy, FIGURE_HEIGHT);
      const head = project(shown, fx, fy, FIGURE_HEIGHT);
      const lift = walker === undefined ? Number(highAt(pack, at)) : (1 - walker.progress) * Number(highAt(pack, deskOfPlace(walker.from))) + walker.progress * Number(highAt(pack, at));
      const raise = (kind === "needs_you" ? 4 : 2) + (level === "pill" && (isAttention(kind) || crowded.has(desk.personaId)) ? lift * LIFT_PIXELS : 0) + (level === "card" ? 4 : 0);
      return {
        personaId: desk.personaId,
        name: desk.name,
        label: tagLabel(desk, roomLabel(pack, room)),
        href: hrefOf.persona(desk.personaId),
        state: kind,
        word: stateWord(desk.state),
        parts: deskParts(desk),
        activity: desk.activity,
        attention: isAttention(kind),
        room,
        at,
        level,
        off: zoomed && free && offStage(level, rest[0], rest[1] - raise, layout),
        free,
        x: free ? head[0] : clamp(head[0], TAG_EDGE, Math.max(TAG_EDGE, layout.w - TAG_EDGE)),
        y: free ? head[1] - raise : clamp(head[1] - raise, TAG_EDGE, Math.max(TAG_EDGE, layout.h)),
      };
    });
}

export type RoomTag = { id: RoomId; label: string; count: number; x: number; y: number; width: number };

const BULLPEN_LABEL = 3.2;

const lowestCorner = (corners: [number, number][], layout: Layout, prefer: 1 | -1): [number, number] =>
  corners.reduce((best, corner) => {
    const [bx, by] = project(layout, best[0], best[1]);
    const [cx, cy] = project(layout, corner[0], corner[1]);
    return cy - by > 1e-6 || (Math.abs(cy - by) <= 1e-6 && (cx - bx) * prefer > 0) ? corner : best;
  });

function bullpenAnchor(plan: Plan, target: Layout): [number, number] {
  const lowest = lowestCorner([plan.bx0, plan.bx1].flatMap((x) => [0, plan.zone].map((y): [number, number] => [x, y])), target, 1);
  const acrossX = Math.abs(target.c) >= Math.abs(target.s);
  return acrossX ? [lowest[0] - Math.sign(target.c) * BULLPEN_LABEL, lowest[1]] : [lowest[0], lowest[1] + Math.sign(target.s) * BULLPEN_LABEL];
}

function labelCorner(rect: Rect, target: Layout): [number, number] {
  const { x, y, w, h } = rect;
  const corners = [x + 0.15, x + w - 0.15].flatMap((cx) => [y + 0.05, y + h - 0.05].map((cy): [number, number] => [cx, cy]));
  return lowestCorner(corners, target, -1);
}

export type LabelGlide = { from: Layout; to: Layout; mix: number };

export function roomTagsOf(pack: Pack, view: FloorView, layout: Layout, glide: LabelGlide = { from: layout, to: layout, mix: 1 }): RoomTag[] {
  const plan = planOf(pack);
  return pack.rooms.map((room) => {
    const bullpen = room.id === "stealth-garage";
    const { w: rw, h: rh } = room.rect;
    const place = (target: Layout): [number, number] => {
      const anchor = bullpen ? bullpenAnchor(plan, target) : labelCorner(room.rect, target);
      return project(layout, anchor[0], anchor[1]);
    };
    const start = place(glide.from);
    const end = place(glide.to);
    const at = [start[0] + (end[0] - start[0]) * glide.mix, start[1] + (end[1] - start[1]) * glide.mix];
    const x = at[0] + 4;
    const available = bullpen ? Infinity : (rw * Math.abs(layout.c) + rh * Math.abs(layout.s)) * layout.scale - 6;
    return { id: room.id, label: room.label, count: view.desks.filter((desk) => desk.room === room.id).length, x, y: at[1] - 28, width: Math.max(0, Math.min(available, layout.w - x)) };
  });
}

export type Anchor = { x: number; y: number; off: boolean; free: boolean };

export function anchorTagAt(at: [number, number, number], level: Lod, layout: Layout, shown: Layout = layout, nudge = 0): Anchor {
  const [rx, ry] = project(layout, at[0], at[1], at[2]);
  const [x, y] = project(shown, at[0], at[1], at[2]);
  if (layout.cam.k > ZOOMED) return { x, y: y + nudge, off: offStage(level, rx, ry + nudge, layout), free: true };
  if (gliding(layout, shown)) return { x, y: y + nudge, off: false, free: true };
  return { x: clamp(x, TAG_EDGE, Math.max(TAG_EDGE, layout.w - TAG_EDGE)), y: y + nudge, off: false, free: false };
}

export type ThingId = FixtureId | "wall" | "circle" | "you" | "pet";
export type Thing = { id: ThingId; room: RoomId; centre: [number, number, number]; foot: Foot; low: number; high: number; back: boolean };
export type Area = { x: number; y: number; w: number; h: number };

export const CIRCLE_RADIUS = 1.7;

export function circleOf(pack: Pack): [number, number] | null {
  const spots = pack.leisure.filter((spot) => spot.circle !== undefined);
  if (spots.length === 0) return null;
  return [spots.reduce((sum, spot) => sum + spot.at[0], 0) / spots.length, spots.reduce((sum, spot) => sum + spot.at[1], 0) / spots.length];
}

export function thingsOf(pack: Pack): Thing[] {
  const fixtures = pack.art.fixtures.map((spec): Thing => {
    const [wd, dd, hd] = FIXTURE_SIZES[spec.id];
    return { id: spec.id, room: spec.room, centre: [spec.at[0], spec.at[1], spec.zb + hd / 2], foot: footOf(spec.at[0], spec.at[1], wd, dd), low: spec.zb, high: spec.zb + hd, back: false };
  });
  const board = boardOf(pack);
  const wall: Thing[] = board === null ? [] : [{ id: "wall", room: "office", centre: [board.x0 + board.width / 2, 0, board.top - board.height / 2], foot: { x0: board.x0, y0: 0, x1: board.x0 + board.width, y1: 0 }, low: board.top - board.height, high: board.top, back: true }];
  const middle = circleOf(pack);
  const circle: Thing[] = middle === null ? [] : [{ id: "circle", room: "conjoined-triangles", centre: [middle[0], middle[1], 0], foot: { x0: middle[0] - CIRCLE_RADIUS, y0: middle[1] - CIRCLE_RADIUS, x1: middle[0] + CIRCLE_RADIUS, y1: middle[1] + CIRCLE_RADIUS }, low: 0, high: 0, back: false }];
  const [ux, uy] = pack.you;
  const you: Thing = { id: "you", room: "office", centre: [ux + 1, uy - 0.5, FIGURE_HEIGHT / 2], foot: figureFoot(ux + 1, uy - 0.5), low: 0, high: FIGURE_HEIGHT, back: false };
  return [you, ...fixtures, ...wall, ...circle];
}

export function boxOf(layout: Layout, foot: Foot, low: number, high: number): Area {
  const points = [foot.x0, foot.x1].flatMap((x) => [foot.y0, foot.y1].flatMap((y) => [low, high].map((z) => project(layout, x, y, z))));
  const xs = points.map((point) => point[0]);
  const ys = points.map((point) => point[1]);
  const x = Math.min(...xs);
  const y = Math.min(...ys);
  return { x, y, w: Math.max(...xs) - x, h: Math.max(...ys) - y };
}

export const shownThing = (layout: Layout, thing: Thing): boolean => !thing.back || facing(layout, "N");

export function inCircle(pack: Pack, x: number, y: number): boolean {
  const middle = circleOf(pack);
  return middle !== null && Math.hypot(x - middle[0], y - middle[1]) <= CIRCLE_RADIUS;
}

export function roomAt(pack: Pack, x: number, y: number): RoomId | null {
  return pack.rooms.find(({ rect }) => x >= rect.x && x <= rect.x + rect.w && y >= rect.y && y <= rect.y + rect.h)?.id ?? null;
}
