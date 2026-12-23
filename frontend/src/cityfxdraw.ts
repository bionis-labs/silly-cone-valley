import { project, type CityLayout } from "./citycamera.ts";
import { GROUND, SQUASH_RATIO, type Building } from "./citymodel.ts";
import { bodyTop, hash32, mixed } from "./cityshape.ts";
import { eased } from "./citymove.ts";
import type { Moment } from "./citysites.ts";
import { darken, lighten } from "./colour.ts";
import { SHELL_MS, SHIP_MS, type Burst } from "./floorcelebrate.ts";
import { COLOURS } from "./floorconfetti.ts";

export const MOST_PARTICLES = 600;
const PLANKS = 14;
const PUFFS = 16;
const DUST_EACH = PLANKS + PUFFS;
const SPARKS_BIG = 26;
const SPARKS_SMALL = 18;
const TAIL = [[0, 1], [0.12, 0.65], [0.24, 0.4]] as const;
const TRAIL = 10;
const RISE_MS = 400;
const LINGER_MS = 300;
const CLEAR = 2.5;

export const dustRoom = (sparking: number): number => Math.max(0, Math.floor((MOST_PARTICLES - sparking) / DUST_EACH));

export const SPARK_COLOURS = { day: ["#c4102f", "#c95400", "#0b3fb8", "#7b16a8", "#b3006b", "#8a0f0f"], night: COLOURS };
export const DUST_COLOURS = { day: ["#8a838f", "#bcb5c0"], night: ["#837c9f", "#c6c0da"] };
export const TIMBER_COLOURS = { day: ["#8a5608", "#e0691c"], night: ["#ffcf7a", "#ff8a3d"] };

type Tri = readonly [top: string, left: string, right: string];

const triOf = (colour: string): Tri => [lighten(colour, 0.3), colour, darken(colour, 0.28)];
const tris = (colours: readonly string[]): Tri[] => colours.map(triOf);

const paints = {
  day: { spark: tris(SPARK_COLOURS.day), core: tris(SPARK_COLOURS.day.map((colour) => lighten(colour, 0.25))), dust: tris(DUST_COLOURS.day), timber: tris(TIMBER_COLOURS.day) },
  night: { spark: tris(SPARK_COLOURS.night), core: tris(SPARK_COLOURS.night.map((colour) => lighten(colour, 0.55))), dust: tris(DUST_COLOURS.night), timber: tris(TIMBER_COLOURS.night) },
};

const cells = new Float32Array(MOST_PARTICLES * 4);
let held = 0;

function put(x: number, y: number, half: number, tall: number) {
  cells[held] = x;
  cells[held + 1] = y;
  cells[held + 2] = half;
  cells[held + 3] = tall;
  held += 4;
}

function face(ctx: CanvasRenderingContext2D, colour: string, side: 0 | 1 | 2) {
  ctx.beginPath();
  for (let i = 0; i < held; i += 4) {
    const x = cells[i];
    const y = cells[i + 1];
    const w = cells[i + 2];
    const up = y - cells[i + 3];
    const d = w / 2;
    if (side === 0) {
      ctx.moveTo(x, up - d);
      ctx.lineTo(x + w, up);
      ctx.lineTo(x, up + d);
      ctx.lineTo(x - w, up);
    } else {
      const edge = side === 1 ? x - w : x + w;
      ctx.moveTo(edge, up);
      ctx.lineTo(x, up + d);
      ctx.lineTo(x, y + d);
      ctx.lineTo(edge, y);
    }
    ctx.closePath();
  }
  ctx.fillStyle = colour;
  ctx.fill();
}

function cubes(ctx: CanvasRenderingContext2D, [top, left, right]: Tri) {
  face(ctx, top, 0);
  face(ctx, left, 1);
  face(ctx, right, 2);
  held = 0;
}

const share = (seed: number, i: number, salt: number): number => mixed(seed + i * 31 + salt * 7919) / 4294967296;

export function dustBounds(layout: CityLayout, b: Building): [number, number, number, number] {
  const { x, y, w, d } = b.footprint;
  const [ox, oy] = project(layout, x + w / 2, y + d / 2, GROUND);
  const reach = (Math.max(w, d) * 0.8 + 5) * layout.scale + Math.max(12, layout.scale * 4);
  return [ox - reach, 0, ox + reach, oy + reach];
}

export function drawDust(ctx: CanvasRenderingContext2D, layout: CityLayout, b: Building, kind: Moment["kind"], part: number, night: boolean, clear: number = GROUND) {
  const { x, y, w, d } = b.footprint;
  const [ox, oy] = project(layout, x + w / 2, y + d / 2, GROUND);
  const { s, c, scale, lift } = layout;
  const reach = (Math.max(w, d) / 2) * 1.1;
  const high = bodyTop(b) - GROUND;
  const front = Math.atan2(c, s);
  const seed = hash32(`${b.root}/${b.path}`);
  const tones = paints[night ? "night" : "day"];
  const down = kind === "demolished";
  const at = (i: number, out: number, z: number, half: number, tall: number) => {
    const angle = front + (share(seed, i, 1) - 0.5) * Math.PI * 1.5;
    const ux = Math.cos(angle);
    const uy = Math.sin(angle);
    const edge = reach / Math.max(Math.abs(ux), Math.abs(uy));
    const dx = ux * (edge + out);
    const dy = uy * (edge + out);
    put(ox + (dx * c - dy * s) * scale, oy + (dx * s + dy * c) * scale * SQUASH_RATIO - z * lift, half, tall);
  };
  ctx.save();
  ctx.globalAlpha = part > 0.7 ? (1 - part) / 0.3 : 1;
  if (!down) {
    const fallen = Math.min(1, part / 0.75) ** 2;
    for (const pole of [0, 1]) {
      for (let i = pole; i < PLANKS; i += 2) {
        const half = pole === 1 ? Math.max(1.2, scale * 0.2) : Math.max(3, scale * 0.9);
        const tall = pole === 1 ? Math.max(7, scale * 1.8) : Math.max(1.5, scale * 0.25);
        at(i, part * (0.5 + share(seed, i, 2) * 2), high * (0.2 + 0.8 * share(seed, i, 3)) * (1 - fallen), half, tall);
      }
      cubes(ctx, tones.timber[pole]);
    }
  }
  const count = down ? DUST_EACH : PUFFS;
  const spread = eased(part);
  const size = Math.max(down ? 5 : 4, scale * (down ? 1.6 : 1.25)) * (part < 0.3 ? 0.5 + part / 0.6 : 1 - (part - 0.3) * 0.9);
  const rise = down ? Math.max(5, high * 0.5, clear - GROUND + 3) : 3;
  for (const tone of [0, 1]) {
    for (let i = tone; i < count; i += 2) {
      const half = size * (0.6 + 0.6 * share(seed, i, 4));
      at(PLANKS + i, spread * (0.4 + share(seed, i, 5) * (down ? 4 : 2.2)) - reach * (down ? share(seed, i, 6) * 0.8 : 0), share(seed, i, 7) * rise * spread, half, half);
    }
    cubes(ctx, tones.dust[tone]);
  }
  ctx.restore();
}

export const VEILS = { day: "rgba(255,255,255,0.4)", night: "rgba(4,8,26,0.55)" };
const DIM_MS = 400;
const LIFT_MS = 700;

export function drawVeil(ctx: CanvasRenderingContext2D, width: number, height: number, ms: number, night: boolean) {
  ctx.save();
  ctx.globalAlpha = Math.max(0, Math.min(1, ms / DIM_MS, (SHIP_MS - ms) / LIFT_MS));
  ctx.fillStyle = VEILS[night ? "night" : "day"];
  ctx.fillRect(0, 0, width, height);
  ctx.restore();
}

const sizeOf = (seed: number): number => 0.65 + share(seed, 0, 8) * 0.5;
const sparksOf = (seed: number): number => (sizeOf(seed) >= 0.9 ? SPARKS_BIG : SPARKS_SMALL);
const clamp = (value: number, low: number, high: number): number => Math.min(high, Math.max(low, value));

export const shellCost = ({ age, seed }: Burst): number => (age < RISE_MS ? TRAIL : sparksOf(seed) * TAIL.length + (age < RISE_MS + LINGER_MS ? TRAIL : 0));

export function drawShell(ctx: CanvasRenderingContext2D, burst: Burst, x: number, y: number, radius: number, night: boolean, width: number, height: number) {
  const { age, seed } = burst;
  const tones = paints[night ? "night" : "day"];
  const r = Math.min(radius * sizeOf(seed), Math.max(24, y / (CLEAR + 1)));
  const unit = Math.max(night ? 4 : 5, r * (night ? 0.065 : 0.085));
  const reach = r * 1.15 + unit;
  const toX = clamp(x + (share(seed, 0, 1) - 0.5) * r * 1.6, reach, width - reach);
  const toY = clamp(y - r * (CLEAR + share(seed, 0, 2) * 0.5), reach, height - r * 1.85 - unit);
  ctx.save();
  if (age < RISE_MS + LINGER_MS) {
    const climbed = 1 - (1 - Math.min(1, age / RISE_MS)) ** 2;
    const left = Math.max(0, age - RISE_MS) / LINGER_MS;
    for (let i = 0; i < TRAIL; i++) {
      const at = left + (climbed - left) * (i / (TRAIL - 1));
      const half = i === TRAIL - 1 && age < RISE_MS ? unit : unit * 0.5;
      put(x + (toX - x) * at, y + (toY - y) * at, half, half);
    }
    cubes(ctx, tones.spark[burst.colour]);
  }
  if (age >= RISE_MS) {
    const part = (age - RISE_MS) / (SHELL_MS - RISE_MS);
    const sparks = sparksOf(seed);
    const turn = share(seed, 0, 3) * Math.PI;
    ctx.globalAlpha = part > 0.65 ? (1 - part) / 0.35 : 1;
    for (const core of [false, true]) {
      for (let i = 0; i < sparks; i++) {
        if ((i % 3 === 0) !== core) continue;
        const angle = turn + ((i + share(seed, i, 9) * 0.9) / sparks) * Math.PI * 2;
        const reach = core ? 0.25 + 0.45 * share(seed, i, 10) : 0.8 + 0.35 * share(seed, i, 10);
        for (const [lag, small] of TAIL) {
          const at = Math.max(0, part - lag);
          const out = (1 - (1 - at) ** 3) * r * reach;
          const half = unit * small * (core ? 0.8 : 1) * (1 - part * 0.35);
          put(toX + Math.cos(angle) * out, toY + Math.sin(angle) * out * 0.9 + r * 0.8 * at * at, half, half);
        }
      }
      cubes(ctx, (core ? tones.core : tones.spark)[burst.colour]);
    }
  }
  ctx.restore();
}
