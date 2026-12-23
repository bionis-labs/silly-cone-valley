import { signFace, signsOf, type Air } from "./cityair.ts";
import { clearOfSigns, drawAir, drawSign, signBox, type SignBox } from "./cityairdraw.ts";
import type { Blimp } from "./cityblimp.ts";
import { drawBlimp } from "./cityblimpdraw.ts";
import { behind, itemsOf, orderOf, PROP_HEIGHT, type Box, type Item } from "./citydepth.ts";
import { project, type CityLayout } from "./citycamera.ts";
import type { Car } from "./citylife.ts";
import { GROUND, MARGIN, SLAB_DEPTH, SQUASH_RATIO, type Building, type City, type Lit } from "./citymodel.ts";
import { hash32, mixed, roofOf, shapeOf, type Prop, type Tone } from "./cityshape.ts";
import { armBounds, drawArm, drawSite, isFar, mastOf, siteSolids, type Pen, type SitePlan } from "./citysitedraw.ts";
import { darken, lighten, mix, rgba } from "./colour.ts";
import { visible } from "./format.ts";
import { drawPixelText, textHeight, textWidth } from "./pixeltext.ts";

export type Palette = {
  night: boolean;
  bg: string;
  text: string;
  line: string;
  road: string;
  pave: string;
  tints: [string, string, string];
  toys: string[];
  grass: string;
  leaf: string;
  trunk: string;
  window: string;
  glow: string;
};

type Tri = { top: string; left: string; right: string; glassLeft: string; glassRight: string };
type Colours = Record<Tone, Tri>;

export type Face = { points: [number, number][] };
export type Pick = { building: number; faces: Face[]; depth: number };
export type Visible = { index: number; x0: number; y0: number; x1: number; y1: number };
export type Frame = { picks: Pick[]; visible: Visible[]; quarter: number };
export type Scene = { city: City; layout: CityLayout; palette: Palette; ratio: number; lit: Lit[]; hover: number | null; selected: number | null; cars: Car[]; rough?: boolean; air?: Air; blimp?: Blimp | null; plans?: ReadonlyMap<number, SitePlan>; swing?: number | null; felled?: ReadonlySet<number>; sunk?: number };

const FACADES = ["#8d7fb0", "#b57a66", "#7291b8", "#c2a184", "#6fa59b", "#a56f8a", "#8c93a8", "#d0b487"];
const CROWDED_PROPS = 2000;
const CLOSE_ZOOM = 2;
const SNOW_DEPTH = 0.35;

export const shareLit = (churn: number): number => (churn <= 0 ? 5 : Math.min(88, 14 + Math.round(Math.log2(1 + churn) * 7.5)));

export function propsShown(zoom: number, props: number): (kind: Prop["kind"]) => boolean {
  const thinned = zoom < CLOSE_ZOOM && props > CROWDED_PROPS;
  return (kind) => !thinned || (kind !== "lamp" && kind !== "bush");
}

const paletteMemo = new Map<string, Palette>();

export function readPalette(style: { getPropertyValue: (name: string) => string }, night: boolean): Palette {
  const get = (name: string, fallback: string) => style.getPropertyValue(name).trim() || fallback;
  const bg = get("--bg", night ? "#060c14" : "#f4f8fd");
  const primary = get("--primary", "#1668c2");
  const accent = get("--accent", "#0092a7");
  const muted = get("--muted", "#566a85");
  const text = get("--text", "#0d1f35");
  const success = get("--success", "#2e8f4e");
  const sunken = get("--sunken", bg);
  const key = [night, bg, primary, accent, muted, text, success, sunken, get("--border-strong", "#748aa6")].join("|");
  const known = paletteMemo.get(key);
  if (known !== undefined) return known;
  const road = night ? mix(bg, muted, 0.22) : mix(bg, muted, 0.3);
  const made: Palette = {
    night,
    bg,
    text,
    line: get("--border-strong", "#748aa6"),
    road,
    pave: night ? mix(road, text, 0.3) : lighten(road, 0.62),
    tints: [primary, accent, mix(primary, accent, 0.5)],
    toys: ["#e8826b", "#e9c46a", "#7bc8a4", "#a99bd6", "#6fb4e8"].map((toy) => mix(toy, primary, night ? 0.18 : 0.12)),
    grass: mix(success, night ? bg : "#ffffff", night ? 0.55 : 0.4),
    leaf: mix(success, accent, 0.2),
    trunk: mix("#7a5638", muted, 0.25),
    window: night ? "#ffd479" : "#ffe7a6",
    glow: "#ffc861",
  };
  if (paletteMemo.size > 8) paletteMemo.clear();
  paletteMemo.set(key, made);
  return made;
}

const triMemo = new Map<string, Tri>();

function triOf(colour: string, night: boolean): Tri {
  const key = `${colour}${night ? "n" : "d"}`;
  const known = triMemo.get(key);
  if (known !== undefined) return known;
  const left = night ? darken(colour, 0.06) : colour;
  const right = darken(colour, night ? 0.4 : 0.3);
  const made: Tri = { top: lighten(colour, night ? 0.14 : 0.24), left, right, glassLeft: darken(left, 0.4), glassRight: darken(right, 0.35) };
  if (triMemo.size > 4000) triMemo.clear();
  triMemo.set(key, made);
  return made;
}

const colourMemo = new WeakMap<Palette, WeakMap<Building, Colours>>();

function coloursOf(palette: Palette, b: Building): Colours {
  let byBuilding = colourMemo.get(palette);
  if (byBuilding === undefined) {
    byBuilding = new WeakMap();
    colourMemo.set(palette, byBuilding);
  }
  const known = byBuilding.get(b);
  if (known !== undefined) return known;
  const index = hash32(`${b.root}/${b.folder}`) % 3;
  const tint = palette.tints[index];
  const toy = mixed(hash32(`${b.root}/${b.path}`));
  const near = mixed(hash32(`${b.root}/${b.folder}`));
  const facade = (toy >>> 12) % 10 < 6 ? near % FACADES.length : (toy >>> 16) % FACADES.length;
  const shade = palette.night ? "#1c1830" : "#ffffff";
  const body = mix(mix(FACADES[facade], tint, 0.14), shade, palette.night ? 0.24 : 0.08);
  const made: Colours = {
    body: triOf(body, palette.night),
    base: triOf(darken(body, 0.16), palette.night),
    roof: triOf(mix(palette.toys[toy % palette.toys.length], body, 0.3), palette.night),
    accent: triOf(palette.toys[(toy >>> 5) % palette.toys.length], palette.night),
    stone: triOf(mix("#d9cdb8", shade, palette.night ? 0.2 : 0.1), palette.night),
    trim: triOf(lighten(body, 0.22), palette.night),
  };
  byBuilding.set(b, made);
  return made;
}

type Geo = { ratio: number; s: number; c: number; w: number; h: number; lift: number; px: (x: number, y: number, z: number) => [number, number] };

function geoOf(layout: CityLayout, ratio: number): Geo {
  const { cam, scale, lift, shift } = layout;
  const ox = layout.w / 2 - (cam.x * layout.c - cam.y * layout.s) * scale;
  const oy = layout.h / 2 + shift - (cam.x * layout.s + cam.y * layout.c) * scale * SQUASH_RATIO;
  const snap = (v: number) => Math.round(v * ratio) / ratio;
  return {
    ratio,
    s: layout.s,
    c: layout.c,
    w: layout.w,
    h: layout.h,
    lift,
    px: (x, y, z) => [snap(ox + (x * layout.c - y * layout.s) * scale), snap(oy + (x * layout.s + y * layout.c) * scale * SQUASH_RATIO - z * lift)],
  };
}

function quad(ctx: CanvasRenderingContext2D, colour: string, stroke: boolean, a: [number, number], b: [number, number], c: [number, number], d: [number, number]) {
  ctx.beginPath();
  ctx.moveTo(a[0], a[1]);
  ctx.lineTo(b[0], b[1]);
  ctx.lineTo(c[0], c[1]);
  ctx.lineTo(d[0], d[1]);
  ctx.closePath();
  ctx.fillStyle = colour;
  ctx.fill();
  if (stroke) {
    ctx.strokeStyle = colour;
    ctx.stroke();
  }
}

type BoxStyle = { tri: Tri; stroke: boolean; windows: number | null; lit: boolean; window: string; seed: number };

function side(ctx: CanvasRenderingContext2D, g: Geo, ax: number, ay: number, bx: number, by: number, z0: number, z1: number, nx: number, ny: number, style: BoxStyle) {
  if (nx * g.s + ny * g.c <= 1e-6) return;
  const left = nx * g.c - ny * g.s <= 0;
  quad(ctx, left ? style.tri.left : style.tri.right, style.stroke, g.px(ax, ay, z0), g.px(bx, by, z0), g.px(bx, by, z1), g.px(ax, ay, z1));
  if (style.windows === null) return;
  const dx = Math.sign(bx - ax);
  const dy = Math.sign(by - ay);
  const n = Math.abs(bx - ax) + Math.abs(by - ay);
  const faceId = nx * 3 + ny + 7;
  const dark = new Path2D();
  const warm = new Path2D();
  let any = false;
  for (let i = 1; i + 1 <= n; i += 2) {
    for (let z = z0 + 1; z + 1 <= z1; z += 2) {
      const pick = (Math.imul(style.seed ^ Math.imul(i + 1, 2654435761) ^ Math.imul(z + 1, 40503) ^ (faceId * 97), 0x9e3779b1) >>> 0) % 100;
      const on = style.lit || pick < style.windows;
      const path = on ? warm : dark;
      const p = g.px(ax + dx * i, ay + dy * i, z);
      const q = g.px(ax + dx * (i + 1), ay + dy * (i + 1), z);
      const r = g.px(ax + dx * (i + 1), ay + dy * (i + 1), z + 1);
      const t = g.px(ax + dx * i, ay + dy * i, z + 1);
      path.moveTo(p[0], p[1]);
      path.lineTo(q[0], q[1]);
      path.lineTo(r[0], r[1]);
      path.lineTo(t[0], t[1]);
      path.closePath();
      any = true;
    }
  }
  if (!any) return;
  ctx.fillStyle = left ? style.tri.glassLeft : style.tri.glassRight;
  ctx.fill(dark);
  ctx.fillStyle = style.window;
  ctx.fill(warm);
}

function drawBox(ctx: CanvasRenderingContext2D, g: Geo, x0: number, y0: number, x1: number, y1: number, z0: number, z1: number, style: BoxStyle) {
  side(ctx, g, x1, y0, x1, y1, z0, z1, 1, 0, style);
  side(ctx, g, x0, y0, x0, y1, z0, z1, -1, 0, style);
  side(ctx, g, x0, y1, x1, y1, z0, z1, 0, 1, style);
  side(ctx, g, x0, y0, x1, y0, z0, z1, 0, -1, style);
  quad(ctx, style.tri.top, style.stroke, g.px(x0, y0, z1), g.px(x1, y0, z1), g.px(x1, y1, z1), g.px(x0, y1, z1));
}

export const anchorOf = (layout: CityLayout, b: Building, plan?: SitePlan): [number, number] => project(layout, b.footprint.x + b.footprint.w / 2, b.footprint.y + b.footprint.d / 2, roofOf(b, plan));

function drawSlab(ctx: CanvasRenderingContext2D, g: Geo, scene: Scene) {
  const { city, palette, layout } = scene;
  const m = MARGIN;
  const c = 3;
  const x0 = -m;
  const y0 = -m;
  const x1 = city.world.w + m;
  const y1 = city.world.d + m;
  const ring: [number, number][] = [
    [x0 + c, y0],
    [x1 - c, y0],
    [x1, y0 + c],
    [x1, y1 - c],
    [x1 - c, y1],
    [x0 + c, y1],
    [x0, y1 - c],
    [x0, y0 + c],
  ];
  const tri = triOf(palette.road, palette.night);
  if (palette.night) {
    const [cx, cy] = g.px(city.world.w / 2, city.world.d / 2, 0);
    const radius = (city.world.w + city.world.d) * layout.scale * 0.55;
    const glow = ctx.createRadialGradient(cx, cy, 0, cx, cy, radius);
    glow.addColorStop(0, `${palette.tints[1]}33`);
    glow.addColorStop(1, `${palette.tints[1]}00`);
    ctx.fillStyle = glow;
    ctx.fillRect(0, 0, g.w, g.h);
  }
  ctx.save();
  ctx.shadowColor = palette.night ? "rgba(0,0,0,0.6)" : "rgba(20,30,50,0.28)";
  ctx.shadowBlur = 30 * g.ratio;
  ctx.shadowOffsetY = 16 * g.ratio;
  ctx.beginPath();
  ring.forEach(([x, y], i) => {
    const p = g.px(x, y, -SLAB_DEPTH);
    if (i === 0) ctx.moveTo(p[0], p[1]);
    else ctx.lineTo(p[0], p[1]);
  });
  ctx.closePath();
  ctx.fillStyle = tri.right;
  ctx.fill();
  ctx.restore();
  ctx.lineJoin = "round";
  ctx.lineWidth = 1;
  for (let i = 0; i < ring.length; i++) {
    const [ax, ay] = ring[i];
    const [bx, by] = ring[(i + 1) % ring.length];
    const nx = by - ay;
    const ny = ax - bx;
    const length = Math.hypot(nx, ny);
    if ((nx / length) * g.s + (ny / length) * g.c <= 1e-6) continue;
    const left = (nx / length) * g.c - (ny / length) * g.s <= 0;
    quad(ctx, left ? tri.left : tri.right, true, g.px(ax, ay, -SLAB_DEPTH), g.px(bx, by, -SLAB_DEPTH), g.px(bx, by, 0), g.px(ax, ay, 0));
  }
  ctx.beginPath();
  ring.forEach(([x, y], i) => {
    const p = g.px(x, y, 0);
    if (i === 0) ctx.moveTo(p[0], p[1]);
    else ctx.lineTo(p[0], p[1]);
  });
  ctx.closePath();
  ctx.fillStyle = palette.road;
  ctx.fill();
  ctx.strokeStyle = palette.road;
  ctx.stroke();
}

function levelOf(scale: number): 0 | 1 | 2 {
  return scale < 1.4 ? 0 : scale < 1.9 ? 1 : 2;
}

function signOf(g: Geo, scene: Scene, building: Building): SignBox | null {
  if (scene.rough || scene.plans?.get(building.id)?.frame || !signsOf(scene.city).includes(building.id)) return null;
  const face = signFace(shapeOf(building), g.s, g.c);
  return face === null ? null : signBox(g.px, g.ratio, face, visible(building.name));
}

function boardsOf(g: Geo, scene: Scene): SignBox[] {
  return scene.rough ? [] : signsOf(scene.city).flatMap((id) => signOf(g, scene, scene.city.buildings[id]) ?? []);
}

function penOf(ctx: CanvasRenderingContext2D, g: Geo, palette: Palette): Pen {
  return {
    ctx,
    px: g.px,
    s: g.s,
    c: g.c,
    lift: g.lift,
    night: palette.night,
    box: (colour, x0, y0, x1, y1, z0, z1) => drawBox(ctx, g, x0, y0, x1, y1, z0, z1, { tri: triOf(colour, palette.night), stroke: true, windows: null, lit: false, window: palette.window, seed: 0 }),
  };
}

function paintItem(ctx: CanvasRenderingContext2D, g: Geo, scene: Scene, item: Item, level: 0 | 1 | 2, litSet: ReadonlySet<number>) {
  const { palette } = scene;
  const colours = coloursOf(palette, item.building);
  const stroke = level >= 1;
  const b = item.box;
  if (item.kind === "pad") {
    const plaza = hash32(`${item.building.root}/${item.building.path}`) % 3 === 0;
    const tri = triOf(plaza ? palette.pave : mix(palette.pave, palette.grass, 0.65), palette.night);
    drawBox(ctx, g, b.x0, b.y0, b.x1, b.y1, b.z0, b.z1, { tri, stroke, windows: null, lit: false, window: palette.window, seed: 0 });
    return;
  }
  if (item.kind === "building") {
    if (scene.felled?.has(item.building.id)) return;
    const shape = shapeOf(item.building);
    const lit = litSet.has(item.building.id);
    const standing = (roof: string | null) => {
      const marked = roof === null ? null : triOf(roof, palette.night);
      for (const part of shape.parts) {
        const tri = marked === null ? colours[part.tone] : part.tone === "roof" ? marked : { ...colours[part.tone], top: marked.top };
        const windows = part.windows && !scene.rough && (level === 2 || palette.night) ? shareLit(item.building.churn) : null;
        drawBox(ctx, g, part.x0, part.y0, part.x1, part.y1, part.z0, part.z1, { tri, stroke, windows, lit, window: palette.window, seed: shape.seed });
        if (scene.air?.snowy && marked === null) drawBox(ctx, g, part.x0, part.y0, part.x1, part.y1, part.z1, part.z1 + SNOW_DEPTH, { tri: triOf(palette.night ? "#9fabc9" : "#eef3fb", palette.night), stroke: false, windows: null, lit: false, window: palette.window, seed: 0 });
      }
      const sign = signOf(g, scene, item.building);
      if (sign !== null) drawSign(ctx, sign, g.ratio, palette.night, shape.seed);
    };
    const plan = scene.plans?.get(item.building.id);
    if (plan === undefined) return standing(null);
    return drawSite(penOf(ctx, g, palette), item.building, plan, isFar(g.lift), standing);
  }
  const prop = item.prop!;
  const plain = { stroke, windows: null, lit: false, window: palette.window, seed: 0 };
  const x = prop.x;
  const y = prop.y;
  if (prop.kind === "pond") {
    const water = triOf(palette.night ? "#2c5f92" : "#79c3ea", palette.night).top;
    const sheet = (x0: number, y0: number, x1: number, y1: number, colour: string) => quad(ctx, colour, stroke, g.px(x0, y0, GROUND + 0.2), g.px(x1, y0, GROUND + 0.2), g.px(x1, y1, GROUND + 0.2), g.px(x0, y1, GROUND + 0.2));
    drawBox(ctx, g, x, y, x + prop.w, y + prop.d, GROUND, GROUND + 0.2, { ...plain, tri: triOf(mix(palette.pave, "#d9cdb8", 0.35), palette.night) });
    sheet(x + 0.6, y + 0.6, x + prop.w - 0.6, y + prop.d - 0.6, water);
    sheet(x + 1.2, y + 1.4, Math.min(x + 2.6, x + prop.w - 0.6), y + 1.8, lighten(water, 0.25));
  } else if (prop.kind === "fountain") {
    drawBox(ctx, g, x, y, x + prop.w, y + prop.d, GROUND, GROUND + 0.7, { ...plain, tri: colours.stone });
    quad(ctx, palette.night ? "#4b86bd" : "#9ad6f5", stroke, g.px(x + 0.4, y + 0.4, GROUND + 0.7), g.px(x + 2.6, y + 0.4, GROUND + 0.7), g.px(x + 2.6, y + 2.6, GROUND + 0.7), g.px(x + 0.4, y + 2.6, GROUND + 0.7));
    drawBox(ctx, g, x + 1.2, y + 1.2, x + 1.8, y + 1.8, GROUND + 0.7, GROUND + 3, { ...plain, tri: triOf("#cfeaf8", palette.night) });
  } else if (prop.kind === "tall" || prop.kind === "tree") {
    const shade = prop.kind === "tall" ? mix(palette.leaf, "#1f6b55", 0.35) : (prop.seed >>> 6) % 2 === 0 ? palette.leaf : lighten(palette.leaf, 0.14);
    const leaf = triOf(level < 2 && palette.night ? darken(shade, 0.4) : shade, palette.night);
    if (level < 2) return drawBox(ctx, g, x + 0.1, y + 0.1, x + 0.9, y + 0.9, GROUND, GROUND + PROP_HEIGHT[prop.kind], { ...plain, stroke: false, tri: leaf });
    if (prop.kind === "tree") quad(ctx, palette.grass, stroke, g.px(x + 0.1, y + 0.1, GROUND), g.px(x + 0.9, y + 0.1, GROUND), g.px(x + 0.9, y + 0.9, GROUND), g.px(x + 0.1, y + 0.9, GROUND));
    const trunk = prop.kind === "tall" ? [0.4, 0.6] : [0.38, 0.62];
    drawBox(ctx, g, x + trunk[0], y + trunk[0], x + trunk[1], y + trunk[1], GROUND, GROUND + 1, { ...plain, tri: triOf(palette.trunk, palette.night) });
    if (prop.kind === "tree") {
      drawBox(ctx, g, x + 0.08, y + 0.08, x + 0.92, y + 0.92, GROUND + 1, GROUND + 2, { ...plain, tri: leaf });
      drawBox(ctx, g, x + 0.26, y + 0.26, x + 0.74, y + 0.74, GROUND + 2, GROUND + 3, { ...plain, tri: leaf });
      return;
    }
    drawBox(ctx, g, x + 0.05, y + 0.05, x + 0.95, y + 0.95, GROUND + 1, GROUND + 2.2, { ...plain, tri: leaf });
    drawBox(ctx, g, x + 0.2, y + 0.2, x + 0.8, y + 0.8, GROUND + 2.2, GROUND + 3.6, { ...plain, tri: leaf });
    drawBox(ctx, g, x + 0.36, y + 0.36, x + 0.64, y + 0.64, GROUND + 3.6, GROUND + 5, { ...plain, tri: leaf });
  } else if (prop.kind === "lamp") {
    drawBox(ctx, g, x + 0.42, y + 0.42, x + 0.58, y + 0.58, GROUND, GROUND + 2, { ...plain, tri: triOf(mix(palette.text, palette.bg, 0.35), palette.night) });
    drawBox(ctx, g, x + 0.3, y + 0.3, x + 0.7, y + 0.7, GROUND + 2, GROUND + 3, { ...plain, tri: triOf(palette.window, palette.night) });
    if (palette.night && level === 2) {
      const [cx, cy] = g.px(x + 0.5, y + 0.5, GROUND + 2.5);
      const glow = ctx.createRadialGradient(cx, cy, 0, cx, cy, 3.2 * scene.layout.scale);
      glow.addColorStop(0, "rgba(255,200,97,0.38)");
      glow.addColorStop(1, "rgba(255,200,97,0)");
      ctx.fillStyle = glow;
      ctx.fillRect(cx - 4 * scene.layout.scale, cy - 4 * scene.layout.scale, 8 * scene.layout.scale, 8 * scene.layout.scale);
    }
  } else {
    drawBox(ctx, g, x + 0.12, y + 0.12, x + 0.88, y + 0.88, GROUND, GROUND + 1, { ...plain, tri: triOf(palette.leaf, palette.night) });
  }
}

function pixelBounds(g: Geo, b: Box): [number, number, number, number] {
  let x0 = Infinity;
  let x1 = -Infinity;
  let y0 = Infinity;
  let y1 = -Infinity;
  for (const x of [b.x0, b.x1]) {
    for (const y of [b.y0, b.y1]) {
      const top = g.px(x, y, b.z1);
      const bottom = g.px(x, y, b.z0);
      x0 = Math.min(x0, top[0]);
      x1 = Math.max(x1, top[0]);
      y0 = Math.min(y0, top[1]);
      y1 = Math.max(y1, bottom[1]);
    }
  }
  return [x0, y0, x1, y1];
}

const standing = (b: Building, top: number): Box => {
  const { x, y, w, d } = b.footprint;
  return { x0: x, y0: y, x1: x + w, y1: y + d, z0: GROUND, z1: top };
};

function boxFaces(g: Geo, { x0, y0, x1, y1, z0, z1: top }: Box): Face[] {
  const [x, y, w, d] = [x0, y0, x1 - x0, y1 - y0];
  const faces: Face[] = [{ points: [g.px(x, y, top), g.px(x + w, y, top), g.px(x + w, y + d, top), g.px(x, y + d, top)] }];
  const sides: [number, number, number, number, number, number][] = [
    [x + w, y, x + w, y + d, 1, 0],
    [x, y, x, y + d, -1, 0],
    [x, y + d, x + w, y + d, 0, 1],
    [x, y, x + w, y, 0, -1],
  ];
  for (const [ax, ay, bx, by, nx, ny] of sides) if (nx * g.s + ny * g.c > 1e-6) faces.push({ points: [g.px(ax, ay, z0), g.px(bx, by, z0), g.px(bx, by, top), g.px(ax, ay, top)] });
  return faces;
}

export function renderCity(ctx: CanvasRenderingContext2D, scene: Scene): Frame {
  const { city, layout } = scene;
  const g = geoOf(layout, scene.ratio);
  const quarter = Math.round(layout.cam.r);
  ctx.clearRect(0, 0, layout.w, layout.h);
  ctx.lineJoin = "round";
  ctx.lineWidth = 1;
  drawSlab(ctx, g, scene);
  const items = itemsOf(city);
  const order = orderOf(city, quarter);
  const level = levelOf(layout.scale);
  const thinned = propsShown(layout.cam.k, items.reduce((count, item) => count + (item.prop === null ? 0 : 1), 0));
  const shown = scene.rough ? () => false : thinned;
  const litSet = new Set(scene.lit.map((entry) => entry.building));
  const picks: Pick[] = [];
  const visible: Visible[] = [];
  const pad = 2;
  for (const index of order) {
    const item = items[index];
    if (item.prop !== null && !shown(item.prop.kind)) continue;
    const [x0, y0, x1, y1] = pixelBounds(g, item.box);
    if (x1 < -pad || x0 > layout.w + pad || y1 < -pad || y0 > layout.h + pad) continue;
    paintItem(ctx, g, scene, item, level, litSet);
    visible.push({ index, x0, y0, x1, y1 });
    if (item.kind !== "building") continue;
    const plan = scene.plans?.get(item.building.id);
    const solids = [standing(item.building, roofOf(item.building, plan)), ...(plan === undefined || isFar(g.lift) ? [] : siteSolids(g, item.building, plan))];
    picks.push({ building: item.building.id, faces: solids.flatMap((box) => boxFaces(g, box)), depth: picks.length });
  }
  return { picks, visible, quarter };
}

const CARS_OVER_CITY_BELOW = 2;
const CAR_TALL_PX = 4;
const HEADLIGHT_REACH = 9;
const HOOK_DROP = 6;
const HIDDEN_CAR = { day: 0.45, night: 0.6 };
const CAR_RIM = "#141a2e";
const CAR_PAINT = ["#d3342a", "#1b58c9", "#7a2fb0"];
const TAXI = "#e8a300";
const HEADLIGHT = "#fff3c4";
const TAILLIGHT = "#ff5d6c";

function drawPaint(ctx: CanvasRenderingContext2D, g: Geo, car: Car, tall: number, night: boolean) {
  const tri = triOf(car.warm ? TAXI : CAR_PAINT[car.tone % CAR_PAINT.length], night);
  drawBox(ctx, g, car.x0, car.y0, car.x1, car.y1, 0, tall, { tri, stroke: false, windows: null, lit: false, window: "", seed: 0 });
}

function drawBody(ctx: CanvasRenderingContext2D, g: Geo, car: Car, tall: number, night: boolean) {
  drawBox(ctx, g, car.x0, car.y0, car.x1, car.y1, 0, tall, { tri: triOf(CAR_RIM, false), stroke: true, windows: null, lit: false, window: "", seed: 0 });
  drawPaint(ctx, g, car, tall, night);
}

function drawLights(ctx: CanvasRenderingContext2D, g: Geo, car: Car, tall: number) {
  const [dx, dy] = car.ahead;
  const end = (way: number) => g.px((car.x0 + car.x1) / 2 + (way * dx * (car.x1 - car.x0)) / 2, (car.y0 + car.y1) / 2 + (way * dy * (car.y1 - car.y0)) / 2, tall / 2);
  const dot = ([x, y]: [number, number], radius: number, paint: string | CanvasGradient) => {
    ctx.beginPath();
    ctx.arc(x, y, radius, 0, 2 * Math.PI);
    ctx.fillStyle = paint;
    ctx.fill();
  };
  const front = end(1);
  const glow = ctx.createRadialGradient(front[0], front[1], 0, front[0], front[1], HEADLIGHT_REACH);
  glow.addColorStop(0, rgba(HEADLIGHT, 0.45));
  glow.addColorStop(1, rgba(HEADLIGHT, 0));
  dot(front, HEADLIGHT_REACH, glow);
  dot(front, 2.5, HEADLIGHT);
  dot(end(-1), 1.8, TAILLIGHT);
}

export function movedFrame(frame: Frame, from: CityLayout, to: CityLayout): Frame {
  const grown = to.scale / from.scale;
  const [x, y] = project(to, 0, 0, 0);
  const [wasX, wasY] = project(from, 0, 0, 0);
  const dx = x - wasX * grown;
  const dy = y - wasY * grown;
  return { ...frame, visible: frame.visible.map((entry) => ({ index: entry.index, x0: entry.x0 * grown + dx, y0: entry.y0 * grown + dy, x1: entry.x1 * grown + dx, y1: entry.y1 * grown + dy })) };
}

function touching(g: Geo, a: Box, b: Box): boolean {
  const corners = (box: Box) => [box.x0, box.x1].flatMap((x) => [box.y0, box.y1].flatMap((y) => [box.z0, box.z1].map((z) => g.px(x, y, z))));
  const [p, q] = [corners(a), corners(b)];
  return ([[1, 0], [-g.c * SQUASH_RATIO, -g.s], [g.s * SQUASH_RATIO, -g.c]] as const).every(([nx, ny]) => {
    const [mine, theirs] = [p, q].map((points) => points.map(([x, y]) => x * nx + y * ny));
    return Math.min(...mine) < Math.max(...theirs) && Math.min(...theirs) < Math.max(...mine);
  });
}

const solidOf = ({ box, kind, building }: Item, scene: Scene): Box => (kind !== "building" || building.sites.length === 0 ? box : standing(building, roofOf(building, scene.plans?.get(building.id))));

const outlineBoxes = (b: Building, plan: SitePlan | undefined): Box[] => (plan?.frame ? [standing(b, roofOf(b, plan))] : shapeOf(b).parts);

function keepBehind(ctx: CanvasRenderingContext2D, g: Geo, boxes: readonly Box[], [left, top, right, bottom]: [number, number, number, number]) {
  const apart: { spans: [number, number, number, number][]; faces: [number, number][][] }[] = [];
  for (const box of boxes) {
    const faces = boxFaces(g, box).map((face) => face.points);
    const xs = faces.flatMap((points) => points.map(([x]) => x));
    const ys = faces.flatMap((points) => points.map(([, y]) => y));
    const span: [number, number, number, number] = [Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys)];
    let batch = apart.find((other) => other.spans.every(([x0, y0, x1, y1]) => span[2] < x0 || span[0] > x1 || span[3] < y0 || span[1] > y1));
    if (batch === undefined) apart.push((batch = { spans: [], faces: [] }));
    batch.spans.push(span);
    batch.faces.push(...faces);
  }
  for (const { faces } of apart) {
    ctx.beginPath();
    ctx.rect(left, top, right - left, bottom - top);
    for (const points of faces) {
      points.forEach(([x, y], i) => (i === 0 ? ctx.moveTo(x, y) : ctx.lineTo(x, y)));
      ctx.closePath();
    }
    ctx.clip("evenodd");
  }
}

function repaintOver(ctx: CanvasRenderingContext2D, g: Geo, scene: Scene, frame: Frame, level: 0 | 1 | 2, litSet: ReadonlySet<number>, [left, top, right, bottom]: [number, number, number, number], inFront: (item: Item) => boolean) {
  const items = itemsOf(scene.city);
  ctx.save();
  ctx.beginPath();
  ctx.rect(left, top, right - left, bottom - top);
  ctx.clip();
  for (const entry of frame.visible) {
    if (entry.x1 < left || entry.x0 > right || entry.y1 < top || entry.y0 > bottom) continue;
    const item = items[entry.index];
    if (inFront(item)) paintItem(ctx, g, scene, item, level, litSet);
  }
  ctx.restore();
}

function drawCranes(ctx: CanvasRenderingContext2D, g: Geo, scene: Scene, frame: Frame) {
  if (scene.plans === undefined || isFar(g.lift)) return;
  const pen = penOf(ctx, g, scene.palette);
  const items = itemsOf(scene.city);
  for (const [id, plan] of scene.plans) {
    if (plan.crane === "none") continue;
    const b = scene.city.buildings[id];
    const bounds = armBounds(pen, b, plan);
    if (bounds[2] < 0 || bounds[0] > scene.layout.w || bounds[3] < 0 || bounds[1] > scene.layout.h) continue;
    const at = mastOf(b, plan, g.s, g.c);
    const column: Box = { x0: at.x - 0.5, y0: at.y - 0.5, x1: at.x + 0.5, y1: at.y + 0.5, z0: GROUND, z1: at.top };
    const nearer: Box[] = [];
    ctx.save();
    for (const entry of frame.visible) {
      if (entry.x1 < bounds[0] || entry.x0 > bounds[2] || entry.y1 < bounds[1] || entry.y0 > bounds[3]) continue;
      const item = items[entry.index];
      if (item.kind !== "building" || item.building.id === id) continue;
      const solid = solidOf(item, scene);
      if (solid.z1 <= at.top - HOOK_DROP || behind(column, solid, frame.quarter) >= 0) continue;
      nearer.push(...outlineBoxes(item.building, scene.plans.get(item.building.id)));
    }
    keepBehind(ctx, g, nearer, bounds);
    drawArm(pen, b, plan, scene.swing ?? null);
    ctx.restore();
  }
}

export function hideNearer(ctx: CanvasRenderingContext2D, scene: Scene, frame: Frame, building: Building, bounds: [number, number, number, number]): number {
  const g = geoOf(scene.layout, scene.ratio);
  const items = itemsOf(scene.city);
  const solid = standing(building, shapeOf(building).top);
  const [left, top, right, bottom] = bounds;
  let highest: number = GROUND;
  const boxes: Box[] = [];
  for (const other of frame.visible) {
    if (other.x1 < left || other.x0 > right || other.y1 < top || other.y0 > bottom) continue;
    const nearer = items[other.index];
    if (nearer.kind !== "building" || nearer.building.id === building.id || scene.felled?.has(nearer.building.id) || behind(solid, solidOf(nearer, scene), frame.quarter) >= 0) continue;
    highest = Math.max(highest, shapeOf(nearer.building).top);
    boxes.push(...outlineBoxes(nearer.building, scene.plans?.get(nearer.building.id)));
  }
  keepBehind(ctx, g, boxes, bounds);
  return highest;
}

function drawFelled(ctx: CanvasRenderingContext2D, g: Geo, scene: Scene, frame: Frame, level: 0 | 1 | 2, litSet: ReadonlySet<number>) {
  const { felled, sunk = 0 } = scene;
  if (felled === undefined || sunk >= 1) return;
  const items = itemsOf(scene.city);
  for (const entry of frame.visible) {
    const item = items[entry.index];
    if (item.kind !== "building" || !felled.has(item.building.id)) continue;
    const { x, y, w, d } = item.building.footprint;
    const top = shapeOf(item.building).top;
    const corners = [g.px(x, y, GROUND), g.px(x + w, y, GROUND), g.px(x + w, y + d, GROUND), g.px(x, y + d, GROUND)];
    const west = corners.reduce((best, p) => (p[0] < best[0] ? p : best));
    const east = corners.reduce((best, p) => (p[0] > best[0] ? p : best));
    const front = corners.reduce((best, p) => (p[1] > best[1] ? p : best));
    ctx.save();
    ctx.beginPath();
    ctx.moveTo(west[0], 0);
    ctx.lineTo(...west);
    ctx.lineTo(...front);
    ctx.lineTo(...east);
    ctx.lineTo(east[0], 0);
    ctx.closePath();
    ctx.clip();
    hideNearer(ctx, scene, frame, item.building, [entry.x0, 0, entry.x1, entry.y1]);
    ctx.translate(0, sunk * (top - GROUND) * g.lift);
    paintItem(ctx, g, { ...scene, felled: undefined, plans: undefined }, item, level, litSet);
    ctx.restore();
  }
}

export function renderOverlay(ctx: CanvasRenderingContext2D, scene: Scene, frame: Frame) {
  const { city, layout, palette } = scene;
  const g = geoOf(layout, scene.ratio);
  const level = levelOf(layout.scale);
  const litSet = new Set(scene.lit.map((entry) => entry.building));
  ctx.lineJoin = "round";
  ctx.lineWidth = 1;
  const overCity = layout.scale < CARS_OVER_CITY_BELOW;
  const tall = Math.max(1, CAR_TALL_PX / g.lift);
  const boards = boardsOf(g, scene);
  drawFelled(ctx, g, scene, frame, level, litSet);
  for (const car of scene.cars) {
    const box: Box = { x0: car.x0, y0: car.y0, x1: car.x1, y1: car.y1, z0: 0, z1: tall };
    const [bx0, by0, bx1, by1] = pixelBounds(g, box);
    if (bx1 < 0 || bx0 > layout.w || by1 < 0 || by0 > layout.h) continue;
    drawBody(ctx, g, car, tall, palette.night);
    if (palette.night) drawLights(ctx, g, car, tall);
    if (overCity) continue;
    const reach = palette.night ? HEADLIGHT_REACH + 1 : 1;
    const [left, top, right, bottom] = [bx0 - reach, by0 - reach, bx1 + reach, by1 + reach];
    let covered = false;
    repaintOver(ctx, g, scene, frame, level, litSet, [left, top, right, bottom], (item) => {
      if (behind(box, item.box, frame.quarter) >= 0) return false;
      covered ||= touching(g, box, solidOf(item, scene));
      return true;
    });
    if (!covered) continue;
    ctx.save();
    for (const board of boards) {
      if (board.left > right || board.left + board.wide < left || board.top > bottom || board.top + board.tall < top) continue;
      ctx.beginPath();
      ctx.rect(left, top, right - left, bottom - top);
      ctx.rect(board.left, board.top, board.wide, board.tall);
      ctx.clip("evenodd");
    }
    ctx.globalAlpha = palette.night ? HIDDEN_CAR.night : HIDDEN_CAR.day;
    drawPaint(ctx, g, car, tall, false);
    ctx.globalAlpha = 1;
    ctx.restore();
  }
  drawCranes(ctx, g, scene, frame);
  const blimp = scene.blimp;
  if (blimp) {
    const own = { ...g, px: blimp.px };
    drawBlimp(ctx, blimp, g.s, g.c, { night: palette.night, primary: palette.tints[0], fin: palette.toys[0], window: palette.window }, (part, colour) =>
      drawBox(ctx, own, part.x0, part.y0, part.x1, part.y1, part.z0, part.z1, { tri: triOf(colour, palette.night), stroke: true, windows: null, lit: false, window: palette.window, seed: 0 }),
    );
  }
  if (scene.air !== undefined) drawAir(ctx, city, layout, palette.night, scene.air);
  drawLabels(ctx, g, scene, boards);
  for (const entry of scene.lit) {
    const b = city.buildings[entry.building];
    const [x, y] = anchorOf(layout, b);
    const radius = Math.max(16, layout.scale * Math.max(b.footprint.w, b.footprint.d) * 1.6);
    const glow = ctx.createRadialGradient(x, y + radius * 0.3, 0, x, y + radius * 0.3, radius);
    glow.addColorStop(0, "rgba(255,200,97,0.34)");
    glow.addColorStop(1, "rgba(255,200,97,0)");
    ctx.fillStyle = glow;
    ctx.fillRect(x - radius, y - radius * 0.7, radius * 2, radius * 2);
    const tip = Math.round(y - 12);
    ctx.beginPath();
    ctx.moveTo(Math.round(x) - 4, tip - 8);
    ctx.lineTo(Math.round(x) + 4, tip - 8);
    ctx.lineTo(Math.round(x), tip);
    ctx.closePath();
    ctx.fillStyle = palette.glow;
    ctx.fill();
  }
  for (const id of [scene.selected, scene.hover]) if (id !== null) outline(ctx, g, scene, id);
}

function outline(ctx: CanvasRenderingContext2D, g: Geo, scene: Scene, id: number) {
  const b = scene.city.buildings[id];
  const { x, y, w, d } = b.footprint;
  const top = roofOf(b, scene.plans?.get(id));
  const corners: [number, number][] = [[x, y], [x + w, y], [x + w, y + d], [x, y + d]];
  ctx.strokeStyle = scene.palette.text;
  ctx.lineWidth = 2;
  ctx.beginPath();
  corners.forEach(([cx, cy], i) => {
    const p = g.px(cx, cy, top);
    if (i === 0) ctx.moveTo(p[0], p[1]);
    else ctx.lineTo(p[0], p[1]);
  });
  ctx.closePath();
  ctx.stroke();
  ctx.beginPath();
  for (const [cx, cy] of corners) {
    const near = g.px(cx, cy, GROUND);
    const far = g.px(cx, cy, top);
    ctx.moveTo(near[0], near[1]);
    ctx.lineTo(far[0], far[1]);
  }
  ctx.globalAlpha = 0.5;
  ctx.stroke();
  ctx.globalAlpha = 1;
  ctx.lineWidth = 1;
}

const LABEL_SCALE = 2;

function drawLabels(ctx: CanvasRenderingContext2D, g: Geo, scene: Scene, boards: readonly SignBox[]) {
  const { city, palette } = scene;
  const taken: { left: number; right: number; top: number; bottom: number }[] = [];
  const room = LABEL_SCALE * 2;
  const screen = (scene.blimp?.screen ?? []).map(({ x0, y0, x1, y1 }) => ({ left: x0, top: y0, wide: x1 - x0, tall: y1 - y0 }));
  const signs = [...boards, ...screen].sort((a, b) => a.top - b.top);
  for (const district of city.districts) {
    if (district.depth > 1 || district.files === 0 || taken.length >= 30) continue;
    const r = district.rect;
    const corners = [g.px(r.x, r.y, 0), g.px(r.x + r.w, r.y, 0), g.px(r.x + r.w, r.y + r.d, 0), g.px(r.x, r.y + r.d, 0)];
    const width = Math.max(...corners.map((p) => p[0])) - Math.min(...corners.map((p) => p[0]));
    const label = district.name;
    const span = textWidth(label, LABEL_SCALE);
    if (width < span * 1.6 + 24) continue;
    const front = corners.reduce((best, p) => (p[1] > best[1] ? p : best), corners[0]);
    const x = Math.round(front[0]);
    const y = clearOfSigns(x, Math.round(front[1] + 11), span / 2 + room, textHeight(LABEL_SCALE) / 2 + room, signs);
    if (x < 0 || x > g.w || y < 0 || y > g.h) continue;
    const box = { left: x - span / 2 - room, right: x + span / 2 + room, top: y - textHeight(LABEL_SCALE) / 2 - room, bottom: y + textHeight(LABEL_SCALE) / 2 + room };
    if (taken.some((other) => box.left < other.right && box.right > other.left && box.top < other.bottom && box.bottom > other.top)) continue;
    taken.push(box);
    drawPixelText(ctx, label, x, y, LABEL_SCALE, palette.text, palette.bg);
  }
}

function inside(poly: readonly [number, number][], x: number, y: number): boolean {
  let hit = false;
  for (let i = 0, j = poly.length - 1; i < poly.length; j = i++) {
    const [xi, yi] = poly[i];
    const [xj, yj] = poly[j];
    if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) hit = !hit;
  }
  return hit;
}

export function pickAt(picks: readonly Pick[], x: number, y: number): number | null {
  for (let i = picks.length - 1; i >= 0; i--) if (picks[i].faces.some((face) => inside(face.points, x, y))) return picks[i].building;
  return null;
}
