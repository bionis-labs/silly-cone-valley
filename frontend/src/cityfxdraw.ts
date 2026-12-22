import { project, type CityLayout } from "./citycamera.ts";
import { GROUND, SQUASH_RATIO, type Building } from "./citymodel.ts";
import { bodyTop, hash32, mixed } from "./cityshape.ts";
import { eased } from "./citymove.ts";
import type { Moment } from "./citysites.ts";
import { darken, lighten } from "./colour.ts";
import { MOST_BURSTS, SHELL_MS, SHIP_MS, type Burst } from "./floorcelebrate.ts";
import { COLOURS } from "./floorconfetti.ts";

export const MOST_PARTICLES = 600;
const PLANKS = 14;
const PUFFS = 16;
const DUST_EACH = PLANKS + PUFFS;
const SPARKS = 54;
const TRAIL = 6;
const RISE_MS = 350;
export const FIRE_MOST = Math.ceil(SHELL_MS / ((SHIP_MS - SHELL_MS) / (MOST_BURSTS - 1))) * SPARKS;

export const dustRoom = (firing: boolean): number => Math.floor((MOST_PARTICLES - (firing ? FIRE_MOST : 0)) / DUST_EACH);

export const SPARK_COLOURS = { day: ["#e3173e", "#e06c00", "#00966f", "#1a6ee0", "#9a32d6", "#cf1577"], night: COLOURS };
export const DUST_COLOURS = { day: ["#8a838f", "#bcb5c0"], night: ["#837c9f", "#c6c0da"] };
const TIMBER = { day: ["#8a5608", "#e0691c"], night: ["#ffcf7a", "#ff8a3d"] };

type Tri = readonly [top: string, left: string, right: string];

const triOf = (colour: string): Tri => [lighten(colour, 0.3), colour, darken(colour, 0.28)];
const tris = (colours: readonly string[]): Tri[] => colours.map(triOf);

const paints = {
  day: { spark: tris(SPARK_COLOURS.day), core: tris(SPARK_COLOURS.day.map((colour) => lighten(colour, 0.25))), dust: tris(DUST_COLOURS.day), timber: tris(TIMBER.day) },
  night: { spark: tris(SPARK_COLOURS.night), core: tris(SPARK_COLOURS.night.map((colour) => lighten(colour, 0.55))), dust: tris(DUST_COLOURS.night), timber: tris(TIMBER.night) },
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

export function drawDust(ctx: CanvasRenderingContext2D, layout: CityLayout, b: Building, kind: Moment["kind"], part: number, night: boolean) {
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
  const rise = down ? Math.max(5, high * 0.5) : 3;
  for (const tone of [0, 1]) {
    for (let i = tone; i < count; i += 2) {
      const half = size * (0.6 + 0.6 * share(seed, i, 4));
      at(PLANKS + i, spread * (0.4 + share(seed, i, 5) * (down ? 4 : 2.2)) - reach * (down ? share(seed, i, 6) * 0.8 : 0), share(seed, i, 7) * rise * spread, half, half);
    }
    cubes(ctx, tones.dust[tone]);
  }
  ctx.restore();
}

const RINGS = [1, 0.66, 0.34];

export function drawShell(ctx: CanvasRenderingContext2D, burst: Burst, x: number, y: number, radius: number, night: boolean) {
  const { age, seed } = burst;
  const tones = paints[night ? "night" : "day"];
  const toX = x + (share(seed, 0, 1) - 0.5) * radius * 1.6;
  const toY = Math.max(radius * 0.9, y - radius * 1.3 - share(seed, 0, 2) * radius * 0.5);
  ctx.save();
  if (age < RISE_MS) {
    const climbed = 1 - (1 - age / RISE_MS) ** 2;
    for (let i = 0; i < TRAIL; i++) {
      const at = Math.max(0, climbed - i * 0.07);
      const half = Math.max(1.5, radius * 0.07 * (1 - i / TRAIL));
      put(x + (toX - x) * at, y + (toY - y) * at, half, half);
    }
    cubes(ctx, tones.spark[burst.colour]);
  } else {
    const part = (age - RISE_MS) / (SHELL_MS - RISE_MS);
    const out = eased(part) * radius;
    const half = Math.max(1.5, radius * 0.075 * (1 - part * 0.55));
    const turn = share(seed, 0, 3) * Math.PI;
    ctx.globalAlpha = part > 0.6 ? (1 - part) / 0.4 : 1;
    for (const core of [false, true]) {
      for (let i = 0; i < SPARKS; i++) {
        const ring = i % RINGS.length;
        if ((ring === 2) !== core) continue;
        const angle = turn + ring * 0.2 + ((i - ring) / SPARKS) * Math.PI * 2;
        put(toX + Math.cos(angle) * out * RINGS[ring], toY + Math.sin(angle) * out * RINGS[ring] * 0.85 + radius * 0.45 * part * part, half, half);
      }
      cubes(ctx, (core ? tones.core : tones.spark)[burst.colour]);
    }
  }
  ctx.restore();
}
