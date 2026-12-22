import { hash32, mixed, shapeOf } from "./cityshape.ts";
import type { ActivityMark } from "./floordoing.ts";

export type CityFile = [path: string, size: number, churn: number];
export type CityRootWire = { id: string; kind: "repository" | "folder"; path: string; branch: string; files: CityFile[]; truncated: boolean; failed?: string };
export type CityWire = { project: string; name: string; days: number; scanned_at: string; roots: CityRootWire[] };

export type Rect = { x: number; y: number; w: number; d: number };
export type District = { id: number; path: string; name: string; root: string; depth: number; rect: Rect; files: number; bytes: number; churn: number };
export type Building = { id: number; root: string; path: string; name: string; folder: string; rect: Rect; footprint: Rect; size: number; churn: number; district: number };
export type RootInfo = { id: string; kind: "repository" | "folder"; path: string; branch: string; truncated: boolean; failed: boolean; files: number };
export type City = { name: string; days: number; world: { w: number; d: number }; roots: RootInfo[]; districts: District[]; buildings: Building[]; tallest: number };

export const AREA_PER_WEIGHT = 30;
export const GROUND = 1;
export const MARGIN = 3;
export const SLAB_DEPTH = 4;
export const CROWN_ROOM = 4;

type Node = { name: string; path: string; root: string; depth: number; children: Map<string, Node>; file: { size: number; churn: number } | null };

const folderNode = (name: string, path: string, root: string, depth: number): Node => ({ name, path, root, depth, children: new Map(), file: null });

export const weightOf = (size: number): number => 1 + Math.sqrt(Math.max(size, 0) / 2048);

const byName = (a: Node, b: Node): number => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0);

function build(wire: CityWire): { top: Node; roots: RootInfo[] } {
  const top = folderNode("", "", "", -1);
  const roots: RootInfo[] = [];
  for (const root of wire.roots) {
    const node = folderNode(root.id, root.id, root.id, 0);
    top.children.set(root.id, node);
    roots.push({ id: root.id, kind: root.kind, path: root.path, branch: root.branch, truncated: root.truncated, failed: (root.failed ?? "") !== "", files: root.files.length });
    for (const [path, size, churn] of root.files) {
      const parts = path.split("/");
      let at = node;
      for (const [index, part] of parts.entries()) {
        const last = index === parts.length - 1;
        let next = at.children.get(part);
        if (next === undefined) {
          next = folderNode(part, `${at.path}/${part}`, root.id, at.depth + 1);
          at.children.set(part, next);
        }
        if (last) next.file = { size, churn };
        at = next;
      }
    }
  }
  return { top, roots };
}

type Weighed = { node: Node; key: number; raw: number; weight: number; split: Split | null };
type Split = Weighed | { a: Split; b: Split; raw: number; weight: number };

const up = (weight: number, step: number): number => step ** Math.ceil(Math.log(weight) / Math.log(step) - 1e-9);

function halve(items: Weighed[], bit: number): Split {
  if (items.length === 1) return items[0];
  const second = (item: Weighed, index: number): boolean => (bit > 31 ? index >= items.length >> 1 : ((item.key >>> bit) & 1) === 1);
  const low = items.filter((item, index) => !second(item, index));
  const high = items.filter(second);
  if (low.length === 0 || high.length === 0) return halve(items, bit + 1);
  const a = halve(low, bit + 1);
  const b = halve(high, bit + 1);
  const raw = a.raw + b.raw;
  return { a, b, raw, weight: up(raw, raw > 200 ? 2 : 1.4) };
}

function weigh(node: Node): Weighed {
  const key = mixed(hash32(node.path));
  if (node.file !== null) {
    const weight = up(weightOf(node.file.size), 1.4);
    return { node, key, raw: weight, weight, split: null };
  }
  const kids = [...node.children.values()].sort(byName).map(weigh);
  if (kids.length === 0) return { node, key, raw: 1, weight: 1, split: null };
  const split = halve(kids, 0);
  return { node, key, raw: split.raw, weight: split.weight, split };
}

const inset = (r: Rect, by: number): Rect => {
  const m = Math.max(0, Math.min(by, Math.floor((Math.min(r.w, r.d) - 1) / 2)));
  return { x: r.x + m, y: r.y + m, w: r.w - 2 * m, d: r.d - 2 * m };
};

const footprintOf = (plot: Rect, size: number): Rect => {
  const least = Math.min(plot.w, plot.d);
  const room = inset(plot, least >= 8 ? 2 : least >= 4 ? 1 : 0);
  const most = Math.min(12, 6 + Math.floor(Math.sqrt(size / 1024) * 0.7));
  const w = Math.min(room.w, most);
  const d = Math.min(room.d, most);
  const end = hash32(`${plot.x},${plot.y}`) % 2 === 0;
  const put = (from: number, span: number, length: number, other: number) => (span > other * 1.7 ? (end ? from : from + span - length) : from + Math.floor((span - length) / 2));
  return { x: put(room.x, room.w, w, room.d), y: put(room.y, room.d, d, room.w), w, d };
};

function halves(rect: Rect, a: Split, b: Split): [Rect, Rect] {
  const wide = rect.w >= rect.d;
  const long = wide ? rect.w : rect.d;
  const raw = a.raw + b.raw;
  const street = raw > 260 && long > 60 ? 3 : raw > 34 && long > 24 ? 2 : 0;
  const before = street >> 1;
  const after = street - before;
  const share = a.weight / (a.weight + b.weight);
  const cut = long < 2 ? long : Math.min(long - 1 - after, Math.max(1 + before, Math.round(long * share)));
  if (wide) return [{ ...rect, w: cut - before }, { ...rect, x: rect.x + cut + after, w: rect.w - cut - after }];
  return [{ ...rect, d: cut - before }, { ...rect, y: rect.y + cut + after, d: rect.d - cut - after }];
}

export function layoutCity(wire: CityWire): City {
  const { top, roots } = build(wire);
  const whole = weigh(top);
  const area = up(whole.raw, 1.25) * AREA_PER_WEIGHT * 1.45;
  const w = Math.ceil(Math.sqrt(area));
  const world = { w, d: Math.ceil(area / w) };
  const districts: District[] = [];
  const buildings: Building[] = [];
  const settle = ({ node, split: within }: Weighed, rect: Rect, parent: number) => {
    if (node.file !== null) {
      const folder = node.path.split("/").slice(1, -1).join("/");
      buildings.push({ id: buildings.length, root: node.root, path: node.path.split("/").slice(1).join("/"), name: node.name, folder, rect, footprint: footprintOf(rect, node.file.size), size: node.file.size, churn: node.file.churn, district: parent });
      return;
    }
    const plot = inset(rect, node.depth <= 1 ? 2 : 1);
    const id = districts.length;
    districts.push({ id, path: node.path, name: node.name, root: node.root, depth: node.depth, rect: plot, files: 0, bytes: 0, churn: 0 });
    if (within !== null) cut(within, plot, id);
  };
  const cut = (split: Split, rect: Rect, parent: number) => {
    if ("node" in split) return settle(split, rect, parent);
    const [first, second] = halves(rect, split.a, split.b);
    cut(split.a, first, parent);
    cut(split.b, second, parent);
  };
  if (whole.split !== null) cut(whole.split, { x: 0, y: 0, w: world.w, d: world.d }, -1);
  const parentOf = new Map(districts.map((district) => [district.path, district]));
  for (const building of buildings) {
    let path = `${building.root}${building.folder === "" ? "" : `/${building.folder}`}`;
    for (;;) {
      const district = parentOf.get(path);
      if (district !== undefined) {
        district.files += 1;
        district.bytes += building.size;
        district.churn += building.churn;
      }
      const cut = path.lastIndexOf("/");
      if (cut < 0) break;
      path = path.slice(0, cut);
    }
  }
  return { name: wire.name, days: wire.days, world, roots, districts, buildings, tallest: buildings.reduce((tall, building) => Math.max(tall, shapeOf(building).top), GROUND + 1) + CROWN_ROOM };
}

export const pathOf = (building: Building): string => `${building.root}/${building.path}`;

export function topFiles(city: City, district: District, count: number): Building[] {
  const inside = (building: Building) => `${building.root}${building.folder === "" ? "" : `/${building.folder}`}` === district.path || `${building.root}/${building.folder}`.startsWith(`${district.path}/`);
  return city.buildings.filter(inside).sort((a, b) => b.churn - a.churn || b.size - a.size || (a.path < b.path ? -1 : 1)).slice(0, count);
}

export const folderRows = (city: City): District[] => city.districts.filter((district) => district.depth === 1 || (district.depth === 0 && district.files > 0 && !city.districts.some((other) => other.root === district.root && other.depth === 1))).sort((a, b) => (a.root === b.root ? b.churn - a.churn || (a.path < b.path ? -1 : 1) : a.root < b.root ? -1 : 1));

export const LIT_MS = 8000;

export type Seen = { runId: string; at: number; name: string };
export type Lit = { building: number; runId: string; until: number };

const verbs = new Set(["Reading ", "Editing ", "Writing "]);

export function seenOf(marks: ActivityMark[]): Seen[] {
  const out: Seen[] = [];
  for (const mark of marks) {
    const [verb, file] = mark.parts;
    if (mark.parts.length === 2 && verb.kind === "app" && verbs.has(verb.text) && file.kind === "model") out.push({ runId: mark.runId, at: mark.at, name: file.text });
  }
  return out;
}

export function litOf(city: City, seen: Seen[], now: number, allow: (runId: string) => boolean): Lit[] {
  const lit: Lit[] = [];
  for (const mark of seen) {
    if (now - mark.at >= LIT_MS || !allow(mark.runId)) continue;
    const cut = mark.name.endsWith("…");
    const stem = cut ? mark.name.slice(0, -1) : mark.name;
    const matches = city.buildings.filter((building) => (cut ? building.name.startsWith(stem) : building.name === stem));
    if (matches.length > 4) continue;
    for (const building of matches) lit.push({ building: building.id, runId: mark.runId, until: mark.at + LIT_MS });
  }
  return lit;
}

export const litDue = (lit: Lit[]): number | null => (lit.length === 0 ? null : Math.min(...lit.map((entry) => entry.until)));

export const numbersLine = (building: Building, days: number): string => `${building.churn === 0 ? "No changes" : `${building.churn} changed ${building.churn === 1 ? "line" : "lines"}`} in ${days} days`;

export const SQUASH_RATIO = 0.5;
