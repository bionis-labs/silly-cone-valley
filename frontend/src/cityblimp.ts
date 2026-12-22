import type { Goal, Task } from "./api.ts";
import { signText } from "./cityair.ts";
import { LIFT, project, type CityLayout } from "./citycamera.ts";
import type { Box } from "./citydepth.ts";
import { MARGIN, SQUASH_RATIO, type City } from "./citymodel.ts";
import { clamp } from "./colour.ts";
import { h } from "./dom.ts";
import { shownName } from "./floordoing.ts";
import { firstLine } from "./goalmodel.ts";
import { plain } from "./pixeltext.ts";
import { hrefOf } from "./router.ts";

export const BLIMP_PASS_S = 60;
export const TEXT_SCALE = 2;
export const CELL = 6 * TEXT_SCALE;
export const SCREEN_PAD = 14;
export const SCREEN_HALF_HEIGHT = 23;
export const SCREEN_LIFT = 12;
export const HULL_RADIUS = 52;

const CLEARANCE = 6;
const EDGE = 8;
const HIT_STEP = 40;
const TAIL_ROOM = 56;
const SLICE = 16;
const RINGS = [
  [-1, -0.82, 0.55],
  [-0.82, -0.52, 0.83],
  [-0.52, 0.52, 1],
  [0.52, 0.82, 0.83],
  [0.82, 1, 0.55],
];
const FADE_PER_PASS = 20;

export type FlownGoal = { id: string; name: string };
export type Flight = { goal: FlownGoal; x: number; y: number; z: number };
export type HitBox = { x0: number; y0: number; x1: number; y1: number };
export type Tone = "hull" | "band" | "fin" | "gondola" | "window";
export type Part = Box & { tone: Tone; layer: number };
export type Blimp = {
  goal: FlownGoal;
  x: number;
  y: number;
  fade: number;
  half: number;
  face: number;
  room: number;
  parts: Part[];
  boxes: HitBox[];
  screen: HitBox[];
  px: (a: number, b: number, z: number) => [number, number];
};

export function blimpAt(city: City, goals: readonly FlownGoal[], seconds: number, motion: boolean): Flight | null {
  if (goals.length === 0) return null;
  const pass = motion ? Math.floor(seconds / BLIMP_PASS_S) : 0;
  const along = motion ? seconds / BLIMP_PASS_S - pass : 0.5;
  return { goal: goals[pass % goals.length], x: -MARGIN + along * (city.world.w + 2 * MARGIN), y: city.world.d / 2, z: city.tallest + CLEARANCE };
}

export const blimpHit = (box: HitBox, x: number, y: number): boolean => x >= box.x0 && x <= box.x1 && y >= box.y0 && y <= box.y1;

export function screenLines(name: string, room: number): string[] {
  const words = plain(name).split(" ");
  let first = "";
  while (words.length > 0) {
    const joined = first === "" ? words[0] : `${first} ${words[0]}`;
    if ([...joined].length > room) break;
    first = joined;
    words.shift();
  }
  if (first === "") {
    const letters = [...words[0]];
    first = letters.slice(0, room).join("");
    words[0] = letters.slice(room).join("");
  }
  const rest = words.join(" ");
  return rest === "" ? [first] : [first, signText(rest, room)];
}

export const hullLength = (half: number): number => half + TAIL_ROOM;

function partsOf(half: number): Part[] {
  const end = hullLength(half);
  const R = HULL_RADIUS;
  const part = (tone: Tone, layer: number, a0: number, a1: number, b0: number, b1: number, z0: number, z1: number): Part => ({ tone, layer, x0: a0, x1: a1, y0: b0, y1: b1, z0, z1 });
  const slices = Math.ceil((2 * end) / SLICE);
  const hull = Array.from({ length: slices }, (_, i) => {
    const a0 = -end + (i * 2 * end) / slices;
    const a1 = -end + ((i + 1) * 2 * end) / slices;
    const middle = (a0 + a1) / 2;
    const r = Math.max(8, Math.round((R * Math.sqrt(1 - (middle / end) ** 2)) / 4) * 4);
    return RINGS.map(([low, high, width], ring) => part(ring === 1 ? "band" : "hull", 2 + ring / 10, a0, a1, -width * r, width * r, low * r, high * r));
  }).flat();
  const fin = (layer: number, a0: number, a1: number, b0: number, b1: number, z0: number, z1: number) => part("fin", layer, -end + a0, -end + a1, b0, b1, z0, z1);
  return [
    part("gondola", 0, -48, 48, -24, 24, -R - 32, -R + 2),
    part("window", 0.1, -40, 40, -25, 25, -R - 24, -R - 13),
    fin(0.5, -4, 40, -3, 3, -R + 4, -8),
    fin(1, -4, 40, 8, R + 6, -4, 4),
    fin(1, -4, 40, -R - 6, -8, -4, 4),
    ...hull,
    fin(5, -4, 54, -3, 3, 10, R - 8),
    fin(5, -4, 36, -3, 3, R - 8, R + 4),
    fin(5, -4, 18, -3, 3, R + 4, R + 14),
  ];
}

function cornersOf(px: Blimp["px"], part: Box, a0 = part.x0, a1 = part.x1): HitBox {
  const points = [a0, a1].flatMap((a) => [part.y0, part.y1].flatMap((b) => [part.z0, part.z1].map((z) => px(a, b, z))));
  const xs = points.map(([x]) => x);
  const ys = points.map(([, y]) => y);
  return { x0: Math.min(...xs), y0: Math.min(...ys), x1: Math.max(...xs), y1: Math.max(...ys) };
}

function hitBoxes(px: Blimp["px"], parts: readonly Box[]): HitBox[] {
  return parts.flatMap((part) => {
    const steps = Math.ceil((part.x1 - part.x0) / HIT_STEP);
    const step = (part.x1 - part.x0) / steps;
    return Array.from({ length: steps }, (_, i) => cornersOf(px, part, part.x0 + i * step, part.x0 + (i + 1) * step));
  });
}

export function placeBlimp(city: City, layout: CityLayout, flight: Flight): Blimp {
  const { c, s, w, h: height } = layout;
  const room = clamp(Math.floor(w / 72), 9, 15);
  const half = (room * CELL + SCREEN_PAD) / Math.SQRT1_2 / 2;
  const parts = partsOf(half);
  const face = Math.sign(c) * (HULL_RADIUS + 2);
  const local = (a: number, b: number, z: number): [number, number] => [a * c - b * s, (a * s + b * c) * SQUASH_RATIO - z * LIFT];
  const extents = parts.map((part) => cornersOf(local, part));
  const span = city.world.w + 2 * MARGIN;
  const along = (flight.x + MARGIN) / span;
  const [ax, ay] = project(layout, -MARGIN, flight.y, flight.z);
  const [bx, by] = project(layout, city.world.w + MARGIN, flight.y, flight.z);
  const axes = [
    { from: ax, to: bx, size: w, min: Math.min(...extents.map((e) => e.x0)), max: Math.max(...extents.map((e) => e.x1)), band: [0.3, 0.7] },
    { from: ay, to: by, size: height, min: Math.min(...extents.map((e) => e.y0)), max: Math.max(...extents.map((e) => e.y1)), band: [0.18, 0.5] },
  ];
  let lo = -0.5;
  let hi = 0.5;
  const [x, y] = axes.map(({ from, to, size, min, max, band }) => {
    const least = EDGE - min;
    const most = Math.max(least, size - EDGE - max);
    const middle = (from + to) / 2;
    const held = clamp(clamp(middle, size * band[0], size * band[1]), least, most);
    const run = to - from;
    if (Math.abs(run) > 1e-6) {
      const one = (least - held) / run;
      const other = (most - held) / run;
      lo = Math.max(lo, Math.min(one, other));
      hi = Math.min(hi, Math.max(one, other));
    }
    return { held, run };
  });
  const t = lo + along * (hi - lo);
  const anchor: [number, number] = [Math.round((x.held + t * x.run) * 2) / 2, Math.round((y.held + t * y.run) * 2) / 2];
  const px: Blimp["px"] = (a, b, z) => {
    const [dx, dy] = local(a, b, z);
    return [anchor[0] + dx, anchor[1] + dy];
  };
  return {
    goal: flight.goal,
    x: anchor[0],
    y: anchor[1],
    fade: Math.min(1, along * FADE_PER_PASS, (1 - along) * FADE_PER_PASS),
    half,
    room,
    parts,
    boxes: hitBoxes(px, parts),
    screen: hitBoxes(px, [{ x0: -half, x1: half, y0: face, y1: face, z0: SCREEN_LIFT - SCREEN_HALF_HEIGHT, z1: SCREEN_LIFT + SCREEN_HALF_HEIGHT }]),
    face,
    px,
  };
}

export function workOf(goals: readonly Goal[], tasks: readonly Task[], projectId: string): { goals: FlownGoal[]; working: number } {
  return {
    goals: goals.filter((goal) => goal.project_id === projectId && goal.state === "running").map((goal) => ({ id: goal.id, name: shownName(firstLine(goal.brief)) || "Untitled goal" })),
    working: new Set(tasks.filter((task) => task.project_id === projectId && task.state === "active").map((task) => task.persona_id)).size,
  };
}

export function goalLinks(id: string): { element: HTMLElement; show: (goals: readonly FlownGoal[]) => void } {
  const label = h("span", { id, class: "row-meta" }, "Running goals");
  const list = h("ul", {});
  const element = h("nav", { class: "city-goals", "aria-labelledby": id, hidden: true }, label, list);
  let shown = "[]";
  return {
    element,
    show(goals) {
      const next = JSON.stringify(goals);
      if (next === shown) return;
      shown = next;
      element.hidden = goals.length === 0;
      list.replaceChildren(...goals.map((goal) => h("li", {}, h("a", { href: hrefOf.goal(goal.id) }, h("bdi", {}, goal.name)))));
    },
  };
}
