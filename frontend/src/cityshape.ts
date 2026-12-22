import { GROUND, type Building, type Rect } from "./citymodel.ts";

export type Kind = "code" | "docs" | "test" | "config" | "media" | "hall";
export type Tone = "body" | "base" | "roof" | "accent" | "stone" | "trim";
export type Part = { x0: number; y0: number; x1: number; y1: number; z0: number; z1: number; tone: Tone; windows: boolean };
export type Shape = { kind: Kind; parts: Part[]; top: number; seed: number };
export type Prop = { kind: "tree" | "tall" | "lamp" | "bush" | "pond" | "fountain"; x: number; y: number; w: number; d: number; seed: number };

export function hash32(text: string): number {
  let hash = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) {
    hash ^= text.charCodeAt(i);
    hash = Math.imul(hash, 0x01000193);
  }
  return hash >>> 0;
}

export function mixed(hash: number): number {
  let h = Math.imul(hash ^ (hash >>> 16), 0x85ebca6b);
  h = Math.imul(h ^ (h >>> 13), 0xc2b2ae35);
  return (h ^ (h >>> 16)) >>> 0;
}

const docs = new Set(["md", "mdx", "markdown", "txt", "rst", "adoc", "pdf"]);
const config = new Set(["json", "yaml", "yml", "toml", "ini", "cfg", "conf", "lock", "mod", "sum", "env", "xml", "sh", "bash", "zsh", "sql", "gitignore", "dockerfile", "makefile"]);
const media = new Set(["svg", "png", "jpg", "jpeg", "gif", "webp", "ico", "woff", "woff2", "ttf", "mp3", "mp4", "wav"]);

export function kindOf(b: { name: string; folder: string }): Kind {
  const lower = b.name.toLowerCase();
  if (b.folder === "" && lower.startsWith("readme")) return "hall";
  if (/\.(test|spec)\.|_test\.|^test_/.test(lower)) return "test";
  const dot = lower.lastIndexOf(".");
  const ext = dot < 0 ? lower : lower.slice(dot + 1);
  if (docs.has(ext)) return "docs";
  if (config.has(ext)) return "config";
  if (media.has(ext)) return "media";
  return "code";
}

export const codeHeight = (bytes: number, narrow: number): number => Math.max(2, Math.min(72, 6 + narrow * 7, Math.round(2 + 1.35 * (Math.max(bytes, 0) / 1024) ** 0.93)));

type Draft = {
  w: number;
  d: number;
  cx: number;
  cy: number;
  room: number;
  H: number;
  kb: number;
  v: number;
  box: (x0: number, y0: number, x1: number, y1: number, z0: number, z1: number, tone: Tone, windows?: boolean) => void;
};

function pitched({ box }: Draft, x0: number, y0: number, x1: number, y1: number, z: number, most: number): number {
  const along = x1 - x0 >= y1 - y0;
  const layers = Math.min(most, Math.ceil((along ? y1 - y0 : x1 - x0) / 2));
  for (let i = 0; i < layers; i++) {
    if (along) box(x0, y0 + i, x1, y1 - i, z + i, z + i + 1, "roof");
    else box(x0 + i, y0, x1 - i, y1, z + i, z + i + 1, "roof");
  }
  return z + layers;
}

function banded({ w, d, box }: Draft, from: number, to: number, every: number, thick: number, tone: Tone) {
  for (let z = from; z < to; z += every) {
    box(0, 0, w, d, z, z + every < to ? z + every - thick : to, "body", true);
    if (z + every < to) box(0, 0, w, d, z + every - thick, z + every, tone);
  }
}

function hall({ w, d, cx, cy, room, box }: Draft) {
  box(0, 0, w, d, 0, 1, "stone");
  const inset = room < 3 ? 0 : 1;
  box(inset, inset, w - inset, d - inset, 1, 7, "stone", true);
  box(0, 0, w, d, 7, 8, "trim");
  const q = Math.max(1, Math.floor(room / 2) - 2);
  box(cx - q, cy - q, cx + q + 1, cy + q + 1, 8, 13, "stone", true);
  box(cx - q + 1, cy - q + 1, cx + q, cy + q, 13, 15, "accent");
  box(cx, cy, cx + 1, cy + 1, 15, 21, "trim");
}

function lowCode(draft: Draft) {
  const { w, d, H, v, box } = draft;
  const wall = Math.max(2, Math.min(H, 7));
  box(0, 0, w, d, 0, wall, "body", true);
  if (v < 2) pitched(draft, 0, 0, w, d, wall, 3);
  else if (v === 2) {
    box(0, 0, w, d, wall, wall + 1, "trim");
    box(w - 2, 0, w - 1, 1, wall + 1, wall + 3, "accent");
  } else {
    box(1, 1, w - 1, d - 1, wall, wall + 2, "body", true);
    box(1, 1, w - 1, d - 1, wall + 2, wall + 3, "roof");
  }
}

function midCode(draft: Draft) {
  const { w, d, cx, cy, room, H, v, box } = draft;
  const m = room >= 4 ? 1 : 0;
  box(0, 0, w, d, 0, 2, "base");
  if (v === 0) {
    banded(draft, 2, H, 4, 0.5, "trim");
    box(1, 1, w - 1, d - 1, H, H + 1, "roof");
  } else if (v === 1) {
    const c = Math.max(2, Math.ceil(w * 0.5));
    const low = Math.ceil(H * 0.6);
    box(0, 0, c, d, 2, H, "body", true);
    box(c, 0, w, d, 2, low, "body", true);
    box(0, 0, c, d, H, H + 1, "trim");
    box(c, 0, w, d, low, low + 1, "roof");
  } else if (v === 2) {
    box(0, 0, w, d, 2, H, "body", true);
    pitched(draft, 0, 0, w, d, H, 3);
  } else if (v === 3) {
    box(m, m, w - m, d - m, 2, H, "body", true);
    box(cx - 1, cy - 1, cx + 1, cy + 1, H, H + 1, "trim");
    box(cx - 1, cy - 1, cx + 1, cy + 1, H + 1, H + 4, "accent");
  } else {
    const half = Math.ceil(H * 0.5);
    box(0, 0, w, d, 2, half, "body", true);
    box(0, 0, w, d, half, half + 0.5, "trim");
    box(m, m, w - m, d - m, half + 0.5, H, "body", true);
    box(m, m, w - m, d - m, H, H + 1, "roof");
  }
}

function tallCode(draft: Draft) {
  const { w, d, cx, cy, H, v, box } = draft;
  box(0, 0, w, d, 0, 3, "base", true);
  if (v === 0 && w >= 7) {
    const t = Math.floor((w - 1) / 2);
    const low = Math.floor(H * 0.86);
    const bridge = Math.floor(H * 0.55);
    box(0, 1, t, d - 1, 3, H, "body", true);
    box(w - t, 1, w, d - 1, 3, low, "body", true);
    box(t, cy - 1, w - t, cy + 1, bridge, bridge + 2, "accent");
    box(0, 1, t, d - 1, H, H + 1, "trim");
    box(w - t, 1, w, d - 1, low, low + 1, "trim");
    box(1, cy, 2, cy + 1, H + 1, H + 7, "accent");
  } else if (v === 1) {
    const z = [3, Math.floor(H * 0.45), Math.floor(H * 0.72), Math.floor(H * 0.9), H];
    const tiers = Math.min(4, Math.floor(Math.min(w, d) / 2));
    for (let i = 0; i < tiers; i++) {
      const top = i === tiers - 1 ? H : z[i + 1];
      box(i, i, w - i, d - i, z[i], top, "body", true);
      box(i, i, w - i, d - i, top - 0.5, top, "trim");
    }
    box(cx, cy, cx + 1, cy + 1, H, H + 10, "accent");
  } else if (v === 2) {
    box(1, 0, w - 1, d, 3, H, "body", true);
    box(0, 1, w, d - 1, 3, H - 3, "body", true);
    box(1, 1, w - 1, d - 1, H, H + 2, "accent");
    box(cx, cy, cx + 1, cy + 1, H + 2, H + 6, "trim");
  } else if (v === 3) {
    banded(draft, 3, H, 8, 1, "accent");
    box(1, 1, w - 1, d - 1, H, H + 1, "roof");
    box(1, 1, 3, 3, H + 1, H + 3, "trim");
  } else {
    const step = Math.floor(H * 0.7);
    const c = Math.ceil(w * 0.6);
    box(0, 0, w, d, 3, step, "body", true);
    box(0, 0, w, d, step, step + 1, "roof");
    box(0, 0, c, d, step + 1, H, "body", true);
    box(0, 0, c, d, H, H + 1, "trim");
    box(1, 1, 2, 2, H + 1, H + 8, "accent");
  }
}

function code(draft: Draft) {
  if (draft.H <= 8 || draft.room < 3) lowCode(draft);
  else if (draft.H <= 20) midCode(draft);
  else tallCode(draft);
}

function house(draft: Draft) {
  const { w, d, H, v, box } = draft;
  const wall = Math.min(4, Math.max(2, H >> 1));
  box(0, 0, w, d, 0, wall, "body", true);
  const ridge = pitched(draft, 0, 0, w, d, wall, 4);
  if (v < 3) box(1, 0, 2, 1, wall, ridge + 1, "base");
}

function twoWings(draft: Draft) {
  const { w, d, box } = draft;
  const c = Math.ceil(w * 0.6);
  box(0, 0, c, d, 0, 6, "body", true);
  pitched(draft, 0, 0, c, d, 6, 4);
  box(c, 1, w, d, 0, 3, "body", true);
  pitched(draft, c, 1, w, d, 3, 3);
}

function library(draft: Draft) {
  const { w, d, box } = draft;
  box(0, 0, w, d, 0, 1, "stone");
  box(1, 1, w - 1, d - 1, 1, 8, "stone", true);
  for (let i = 0; i < w; i += 2) box(i, d - 1, i + 1, d, 1, 8, "trim");
  for (let i = 0; i < d; i += 2) box(w - 1, i, w, i + 1, 1, 8, "trim");
  box(0, 0, w, d, 8, 9, "trim");
  pitched(draft, 0, 0, w, d, 9, 3);
}

function clockTower(draft: Draft) {
  const { w, d, cx, cy, H, box } = draft;
  box(0, 0, w, d, 0, 6, "stone", true);
  pitched(draft, 0, 0, w, d, 6, 3);
  box(cx - 2, cy - 2, cx + 2, cy + 2, 6, H, "stone", true);
  box(cx - 2, cy - 2, cx + 2, cy + 2, H, H + 4, "trim");
  box(cx - 1.5, cy - 2.05, cx + 1.5, cy + 2.05, H + 0.7, H + 3.3, "accent");
  for (let i = 0; i < 2; i++) box(cx - 2 + i, cy - 2 + i, cx + 2 - i, cy + 2 - i, H + 4 + i * 2, H + 6 + i * 2, "roof");
}

function paper(draft: Draft) {
  if (draft.kb < 7 || draft.room < 5) house(draft);
  else if (draft.kb < 24) twoWings(draft);
  else if (draft.kb <= 60) library(draft);
  else clockTower(draft);
}

function shed(draft: Draft) {
  const { w, d, H, v, box } = draft;
  const low = Math.min(3, Math.max(2, H >> 1));
  box(0, 0, w, d, 0, low, "body", v > 1);
  if (v < 3) pitched(draft, 0, 0, w, d, low, 2);
  else box(0, 0, w, d, low, low + 1, "roof");
}

function workshop({ w, d, H, v, box }: Draft) {
  const low = Math.min(7, Math.max(3, Math.round(H * 0.45)));
  box(0, 0, w, d, 0, low, "body", true);
  if (v < 3) {
    for (let i = 0; i + 1 < w; i += 3) {
      box(i, 0, i + 1, d, low, low + 2, "roof");
      box(i + 1, 0, i + 2, d, low, low + 1, "roof");
    }
  } else {
    box(0, 0, w, d, low, low + 1, "roof");
    box(1, 1, 2, 2, low + 1, low + 2, "accent");
    box(w - 2, d - 2, w - 1, d - 1, low + 1, low + 2, "accent");
  }
}

function factory(draft: Draft) {
  const { w, d, cx, cy, H, kb, v, box } = draft;
  const low = Math.min(12, Math.max(5, Math.round(H * 0.42)));
  if (v < 2) {
    const high = low + 4 + Math.min(7, Math.round(kb / 9));
    box(0, 0, w, d, 0, low, "body", true);
    for (let i = 0; i + 1 < w - 2; i += 3) {
      box(i, 0, i + 1, d, low, low + 2, "roof");
      box(i + 1, 0, i + 2, d, low, low + 1, "roof");
    }
    const chimneys = kb > 30 ? 3 : v + 1;
    for (let i = 0; i < chimneys && 1 + i * 3 < d; i++) {
      box(w - 2, i * 3, w - 0.5, i * 3 + 1.5, low, high - 3, "stone");
      box(w - 2, i * 3, w - 0.5, i * 3 + 1.5, high - 3, high - 1.5, "accent");
      box(w - 2, i * 3, w - 0.5, i * 3 + 1.5, high - 1.5, high, "stone");
    }
  } else if (v === 2) {
    box(0, 0, w, d, 0, low - 1, "body", true);
    box(0, 0, w, d, low - 1, low, "trim");
    pitched(draft, 0, 0, w, d, low, 4);
  } else if (v === 3) {
    box(0, 0, w, d, 0, 4, "base", true);
    box(1, 1, w - 1, d - 1, 4, low + 3, "body", true);
    box(1, 1, w - 1, d - 1, low + 3, low + 4, "roof");
    box(cx - 1, cy - 1, cx + 1, cy + 1, low + 4, low + 6, "accent");
  } else {
    const c = Math.ceil(w / 2);
    box(0, 0, c, d, 0, low + 4, "body", true);
    box(0, 0, c, d, low + 4, low + 5, "roof");
    box(c, 0, w, d, 0, 5, "body", true);
    for (let j = 0; j + 1 < d; j += 3) {
      box(c, j, w, j + 1, 5, 7, "accent");
      box(c, j + 1, w, j + 2, 5, 6, "accent");
    }
  }
}

function testHouse(draft: Draft) {
  if (draft.kb < 3.5 || draft.room < 4) shed(draft);
  else if (draft.kb < 13) workshop(draft);
  else factory(draft);
}

function canister({ w, d, room, H, box }: Draft) {
  const m = room >= 3 ? 0.5 : 0;
  const high = 1 + Math.min(5, H);
  box(0, 0, w, d, 0, 1, "base");
  box(m, m, w - m, d - m, 1, high, "trim");
  box(m + 0.5, m + 0.5, w - m - 0.5, d - m - 0.5, high, high + 1, "accent");
}

function silos({ w, d, room, H, box }: Draft) {
  const side = Math.floor(room / 2);
  const high = Math.min(H, 16);
  box(0, 0, w, d, 0, 1, "base");
  for (let i = 0; i + side <= w; i += side + 0.5) {
    for (let j = 0; j + side <= d; j += side + 0.5) {
      const k = high - ((i + j) % 2) * 2;
      box(i, j, i + side, j + side, 1, k, "trim");
      box(i, j, i + side, j + side, k - 3, k - 2, "accent");
      box(i + 0.5, j + 0.5, i + side - 0.5, j + side - 0.5, k, k + 1, "stone");
    }
  }
}

function waterTower({ w, d, H, box }: Draft) {
  const across = Math.min(4, Math.ceil(w / 2));
  const deep = Math.min(4, Math.ceil(d / 2));
  const x = Math.floor((w - across) / 2);
  const y = Math.floor((d - deep) / 2);
  const tank = (inset: number, z0: number, z1: number, tone: Tone) => box(x + inset, y + inset, x + across - inset, y + deep - inset, z0, z1, tone);
  const high = Math.min(H, 34);
  const legs = Math.round(high * 0.5);
  for (const i of [x, x + across - 1]) for (const j of [y, y + deep - 1]) box(i, j, i + 1, j + 1, 0, legs, "base");
  tank(0, legs, legs + 2, "trim");
  tank(0, legs + 2, legs + 4, "accent");
  tank(0, legs + 4, high, "trim");
  tank(0.5, high, high + 2, "roof");
  tank(1, high + 2, high + 3, "roof");
}

function works(draft: Draft) {
  if (draft.kb < 3 || draft.room < 4) canister(draft);
  else if (draft.kb < 25) silos(draft);
  else waterTower(draft);
}

function shop({ w, d, cy, H, kb, box }: Draft) {
  const wall = Math.min(14, Math.max(3, Math.round(H * 0.35)));
  box(0, 0, w, d, 0, 2, "body");
  box(0, 0, w, d, 2, 2.6, "accent");
  box(0, 0, w, d, 2.6, wall, "body", true);
  box(0, 0, w, d, wall, wall + 1, "trim");
  if (kb > 12 && w >= 5) {
    box(1, cy, 2, cy + 1, wall + 1, wall + 3, "base");
    box(w - 2, cy, w - 1, cy + 1, wall + 1, wall + 3, "base");
    box(0, cy, w, cy + 1, wall + 3, wall + 3 + Math.min(9, 3 + kb / 20), "accent");
  } else if (w >= 3 && d >= 3) box(w - 2, d - 2, w - 1, d - 1, wall + 1, wall + 3, "accent");
}

const builders: Record<Kind, (draft: Draft) => void> = { hall, code, docs: paper, test: testHouse, config: works, media: shop };

const shapes = new WeakMap<Building, Shape>();

export function shapeOf(b: Building): Shape {
  const known = shapes.get(b);
  if (known !== undefined) return known;
  const made = build(b);
  shapes.set(b, made);
  return made;
}

function build(b: Building): Shape {
  const { x, y, w, d } = b.footprint;
  const seed = mixed(hash32(`${b.root}/${b.path}`));
  const kind = kindOf(b);
  const room = Math.min(w, d);
  const rise = b.rise ?? 1;
  const parts: Part[] = [];
  const box: Draft["box"] = (x0, y0, x1, y1, z0, z1, tone, windows = false) => {
    const part = { x0: x + Math.max(0, x0), y0: y + Math.max(0, y0), x1: x + Math.min(w, x1), y1: y + Math.min(d, y1), z0: GROUND + z0 * rise, z1: GROUND + z1 * rise, tone, windows };
    if (part.x1 > part.x0 && part.y1 > part.y0 && part.z1 > part.z0) parts.push(part);
  };
  builders[kind]({ w, d, cx: Math.floor(w / 2), cy: Math.floor(d / 2), room, H: codeHeight(b.finished ?? b.size, room), kb: (b.finished ?? b.size) / 1024, v: seed % 5, box });
  return { kind, parts, top: parts.reduce((high, part) => Math.max(high, part.z1), GROUND), seed };
}

const inside = (r: Rect, cx: number, cy: number): boolean => cx >= r.x && cx < r.x + r.w && cy >= r.y && cy < r.y + r.d;

const propsMemo = new WeakMap<Building, Prop[]>();

export function propsOf(b: Building): Prop[] {
  const known = propsMemo.get(b);
  if (known !== undefined) return known;
  const { rect: r, footprint: f } = b;
  const out: Prop[] = [];
  let seed = mixed(hash32(`${b.root}/${b.path}#props`));
  const next = () => (seed = mixed(seed + 0x9e3779b9));
  const strips: Rect[] = [
    { x: r.x, y: r.y, w: f.x - r.x, d: r.d },
    { x: f.x + f.w, y: r.y, w: r.x + r.w - f.x - f.w, d: r.d },
    { x: r.x, y: r.y, w: r.w, d: f.y - r.y },
    { x: r.x, y: f.y + f.d, w: r.w, d: r.y + r.d - f.y - f.d },
  ];
  const big = strips.filter((s) => s.w >= 5 && s.d >= 5).sort((p, q) => q.w * q.d - p.w * p.d)[0];
  let water: Prop | null = null;
  if (big !== undefined) {
    const roll = next() % 10;
    if (roll < 5) {
      const w = Math.min(big.w - 2, 7);
      const d = Math.min(big.d - 2, 7);
      water = { kind: "pond", x: big.x + ((big.w - w) >> 1), y: big.y + ((big.d - d) >> 1), w, d, seed };
    } else if (roll < 7) water = { kind: "fountain", x: big.x + (big.w >> 1) - 1, y: big.y + (big.d >> 1) - 1, w: 3, d: 3, seed };
    if (water !== null) out.push(water);
  }
  const free: [number, number][] = [];
  for (let j = r.y; j < r.y + r.d; j++) for (let i = r.x; i < r.x + r.w; i++) if (!inside(f, i, j) && !(water !== null && inside(water, i, j))) free.push([i, j]);
  const count = Math.min(big !== undefined ? 14 : 5, Math.floor(free.length / 8) + (free.length >= 4 ? 1 : 0));
  for (let i = 0; i < count && free.length > 0; i++) {
    const [x, y] = free.splice(next() % free.length, 1)[0];
    const roll = (seed >>> 8) % 12;
    out.push({ kind: roll < 5 ? "tree" : roll < 8 ? "tall" : roll < 10 ? "lamp" : "bush", x, y, w: 1, d: 1, seed });
  }
  propsMemo.set(b, out);
  return out;
}

export const CRANE_RISE = 11;
export const APEX = 4;

export function bodyTop(b: Building): number {
  const least = b.footprint.w * b.footprint.d * 0.25;
  const wide = shapeOf(b).parts.filter((part) => (part.x1 - part.x0) * (part.y1 - part.y0) >= least);
  return wide.length === 0 ? shapeOf(b).top : Math.max(...wide.map((part) => part.z1));
}

export const frameTop = (b: Building): number => GROUND + Math.max(4, Math.min(16, Math.round((bodyTop(b) - GROUND) * 0.6)));

export const roofOf = (b: Building, plan: { frame: boolean } | undefined): number => (plan?.frame ? frameTop(b) : shapeOf(b).top);

export const siteCeiling = (b: Building): number => Math.max(shapeOf(b).top, bodyTop(b)) + CRANE_RISE + APEX;
