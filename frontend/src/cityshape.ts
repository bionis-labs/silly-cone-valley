import { GROUND, voxelsOf, type Building, type Rect } from "./citymodel.ts";

export type Kind = "tower" | "house" | "warehouse" | "silo" | "shop";
export type Tone = "body" | "base" | "roof" | "accent";
export type Part = { x0: number; y0: number; x1: number; y1: number; z0: number; z1: number; tone: Tone; windows: boolean };
export type Shape = { kind: Kind; parts: Part[]; top: number; seed: number };
export type Prop = { kind: "tree" | "lamp" | "bush"; x: number; y: number; seed: number };

export function hash32(text: string): number {
  let hash = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) {
    hash ^= text.charCodeAt(i);
    hash = Math.imul(hash, 0x01000193);
  }
  return hash >>> 0;
}

const docs = new Set(["md", "mdx", "markdown", "txt", "rst", "adoc", "pdf"]);
const config = new Set(["json", "yaml", "yml", "toml", "ini", "cfg", "conf", "lock", "mod", "sum", "env", "xml", "sh", "bash", "zsh", "sql", "gitignore", "dockerfile", "makefile"]);
const shop = new Set(["html", "htm", "css", "scss", "svg", "png", "jpg", "jpeg", "gif", "webp", "ico", "woff", "woff2", "ttf", "mp3", "mp4", "wav"]);

export function kindOf(name: string): Kind {
  const lower = name.toLowerCase();
  if (/\.(test|spec)\.|_test\.|^test_/.test(lower)) return "warehouse";
  const dot = lower.lastIndexOf(".");
  const ext = dot < 0 ? lower : lower.slice(dot + 1);
  if (docs.has(ext)) return "house";
  if (config.has(ext)) return "silo";
  if (shop.has(ext)) return "shop";
  return "tower";
}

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
  const seed = hash32(`${b.root}/${b.path}`);
  const kind = kindOf(b.name);
  const H = voxelsOf(b.height, b.footprint);
  const parts: Part[] = [];
  const box = (x0: number, y0: number, x1: number, y1: number, z0: number, z1: number, tone: Tone, windows = false) => {
    if (x1 > x0 && y1 > y0 && z1 > z0) parts.push({ x0: x + x0, y0: y + y0, x1: x + x1, y1: y + y1, z0, z1, tone, windows });
  };
  const top = GROUND + H;
  const room = Math.min(w, d);
  const m = room >= 4 ? 1 : 0;
  const crown = (seed >>> 8) % 4;
  const sx = (seed >>> 4) % 2 === 0 ? 0 : 1;
  switch (kind) {
    case "tower": {
      if (H <= 3 || room < 3) {
        box(0, 0, w, d, GROUND, top, "body", H >= 3);
        box(Math.min(1, w - 1), Math.min(1, d - 1), w - Math.min(1, w - 1), d - Math.min(1, d - 1), top, top + 1, "roof");
        break;
      }
      const podium = H >= 9 ? 2 : 1;
      box(0, 0, w, d, GROUND, GROUND + podium, "base");
      const split = H >= 14 && w - 2 * m >= 4 && d - 2 * m >= 4 ? GROUND + podium + Math.ceil((H - podium) * 0.6) : top;
      box(m, m, w - m, d - m, GROUND + podium, split, "body", true);
      const upper = split < top ? m + 1 : m;
      if (split < top) box(upper, upper, w - upper, d - upper, split, top, "body", true);
      const cx = Math.floor(w / 2);
      const cy = Math.floor(d / 2);
      if (crown === 1) box(cx, cy, cx + 1, cy + 1, top, top + 2 + (H >> 3), "accent");
      else if (crown === 2 && w - 2 * upper >= 3 && d - 2 * upper >= 3) box(upper + sx, upper, upper + 2 + sx, upper + 2, top, top + 2, "accent");
      else if (crown === 3 && w - 2 * upper >= 3 && d - 2 * upper >= 3) {
        box(cx - 1, cy - 1, cx + 1, cy + 1, top, top + 1, "roof");
        box(cx - 1, cy - 1, cx, cy, top + 1, top + 4, "accent");
      } else box(upper, upper, w - upper, d - upper, top, top + 1, "roof");
      break;
    }
    case "house": {
      const wall = Math.min(4, Math.max(2, H >> 1));
      box(0, 0, w, d, GROUND, GROUND + wall, "body", true);
      const along = w >= d;
      const across = along ? d : w;
      const layers = Math.min(3, Math.ceil(across / 2));
      for (let i = 0; i < layers; i++) {
        if (across - 2 * i < 1) break;
        if (along) box(0, i, w, d - i, GROUND + wall + i, GROUND + wall + i + 1, "roof");
        else box(i, 0, w - i, d, GROUND + wall + i, GROUND + wall + i + 1, "roof");
      }
      break;
    }
    case "warehouse": {
      const low = Math.min(5, Math.max(2, H >> 1));
      box(0, 0, w, d, GROUND, GROUND + low, "body", true);
      box(m, m, w - m, d - m, GROUND + low, GROUND + low + 1, "roof");
      if (w >= 3 && d >= 3) box(sx === 0 ? 0 : w - 1, 0, sx === 0 ? 1 : w, 1, GROUND + low, GROUND + low + 3, "accent");
      break;
    }
    case "silo": {
      const body = Math.min(10, Math.max(2, H - 1));
      box(0, 0, w, d, GROUND, GROUND + 1, "base");
      box(m, m, w - m, d - m, GROUND + 1, GROUND + 1 + body, "body");
      const cap = m + (room >= 5 ? 1 : 0);
      box(cap, cap, w - cap, d - cap, GROUND + 1 + body, GROUND + 2 + body, "accent");
      break;
    }
    case "shop": {
      const wall = Math.min(4, Math.max(2, (H >> 1) + 1));
      box(0, 0, w, d, GROUND, GROUND + wall, "body", true);
      box(0, 0, w, d, GROUND + wall, GROUND + wall + 1, "accent");
      if (w >= 3 && d >= 3) box(w - 2, d - 2, w - 1, d - 1, GROUND + wall + 1, GROUND + wall + 3, "roof");
      break;
    }
  }
  const high = parts.reduce((tall, part) => Math.max(tall, part.z1), GROUND);
  return { kind, parts, top: high, seed };
}

const inside = (r: Rect, cx: number, cy: number): boolean => cx >= r.x && cx < r.x + r.w && cy >= r.y && cy < r.y + r.d;

const propsMemo = new WeakMap<Building, Prop[]>();

export function propsOf(b: Building): Prop[] {
  const known = propsMemo.get(b);
  if (known !== undefined) return known;
  const { rect, footprint } = b;
  const free: [number, number][] = [];
  for (let cy = rect.y; cy < rect.y + rect.d; cy++) for (let cx = rect.x; cx < rect.x + rect.w; cx++) if (!inside(footprint, cx, cy)) free.push([cx, cy]);
  const count = Math.min(5, Math.floor(free.length / 9) + (free.length >= 4 ? 1 : 0));
  const out: Prop[] = [];
  let seed = hash32(`${b.root}/${b.path}#props`);
  const taken = new Set<number>();
  for (let i = 0; i < count; i++) {
    seed = Math.imul(seed ^ (seed >>> 15), 0x2c1b3c6d) >>> 0;
    let at = seed % free.length;
    let tries = 0;
    while (taken.has(at) && tries++ < free.length) at = (at + 1) % free.length;
    if (taken.has(at)) break;
    taken.add(at);
    const roll = (seed >>> 8) % 10;
    out.push({ kind: roll < 6 ? "tree" : roll < 8 ? "lamp" : "bush", x: free[at][0], y: free[at][1], seed });
  }
  propsMemo.set(b, out);
  return out;
}
