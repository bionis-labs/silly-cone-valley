import { hash32, mixed, shapeOf } from "./cityshape.ts";
import type { Site } from "./citysites.ts";
import { bytes } from "./format.ts";
import type { ActivityMark } from "./floordoing.ts";

export type CityFile = [path: string, size: number, churn: number];
export type CityRootWire = { id: string; kind: "repository" | "folder"; path: string; branch: string; files: CityFile[]; truncated: boolean; failed?: string };
export type CityWire = { project: string; name: string; days: number; scanned_at: string; roots: CityRootWire[] };

export type Rect = { x: number; y: number; w: number; d: number };
export type District = { id: number; path: string; name: string; root: string; depth: number; rect: Rect; files: number; bytes: number; churn: number };
export type Building = { id: number; root: string; path: string; name: string; folder: string; rect: Rect; footprint: Rect; size: number; churn: number; district: number; sites: readonly Site[]; unbuilt?: true; finished?: number; rise?: number };
export type RootInfo = { id: string; kind: "repository" | "folder"; path: string; branch: string; truncated: boolean; failed: boolean; files: number };
export type Lotless = Pick<Building, "root" | "path" | "sites" | "unbuilt">;
export type City = { lotless: Lotless[]; name: string; days: number; world: { w: number; d: number }; roots: RootInfo[]; districts: District[]; buildings: Building[]; tallest: number; bare?: true };

export const AREA_PER_WEIGHT = 30;
export const GROUND = 1;
export const MARGIN = 3;
export const SLAB_DEPTH = 4;
export const CROWN_ROOM = 4;

const LONE_SHARE = 0.6;
const LEAST_SHARE = 0.25;
const LEAST_THICKNESS = 0.8;

type Node = { name: string; path: string; root: string; depth: number; children: Map<string, Node>; file: Pick<Building, "size" | "churn" | "sites" | "unbuilt" | "finished"> | null };

const folderNode = (name: string, path: string, root: string, depth: number): Node => ({ name, path, root, depth, children: new Map(), file: null });

export const weightOf = (size: number): number => 1 + Math.sqrt(Math.max(size, 0) / 2048);

const byName = (a: Node, b: Node): number => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0);

function lotOf(root: Node, path: string): Node | null {
  const parts = path.split("/");
  let at = root;
  let depth = 0;
  for (; depth < parts.length; depth++) {
    const next = at.children.get(parts[depth]);
    if (next === undefined) break;
    at = next;
    if (at.file !== null) return depth === parts.length - 1 ? at : null;
  }
  if (depth === parts.length) return null;
  for (const part of parts.slice(depth)) {
    const next = folderNode(part, `${at.path}/${part}`, at.root, at.depth + 1);
    at.children.set(part, next);
    at = next;
  }
  return at;
}

const scanned = (root: Node, path: string): boolean => path.split("/").reduce<Node | undefined>((at, part) => at?.children.get(part), root)?.file != null;

function buildOn(root: Node, sites: readonly Site[], lotless: Lotless[]) {
  const byPath = new Map<string, Site[]>();
  for (const site of sites) if (site.root === root.root) byPath.set(site.path, [...(byPath.get(site.path) ?? []), site]);
  for (const [path, here] of [...byPath].sort(([a], [b]) => (a < b ? -1 : 1))) {
    const standing = here.find((site) => site.change !== "deleted");
    const lot = standing === undefined && !scanned(root, path) ? null : lotOf(root, path);
    if (lot === null) {
      if (standing !== undefined) lotless.push({ root: root.root, path, sites: here, unbuilt: true });
      continue;
    }
    if (lot.file === null) lot.file = { size: standing!.size, churn: 0, sites: here, unbuilt: true };
    else {
      const grown = here.every((site) => site.phase === "done") && here[0].change === "changed";
      lot.file = { ...lot.file, sites: here, ...(grown ? { finished: here[0].size } : {}) };
    }
  }
}

function build(wire: CityWire, sites: readonly Site[]): { top: Node; roots: RootInfo[]; lotless: Lotless[] } {
  const top = folderNode("", "", "", -1);
  const roots: RootInfo[] = [];
  const lotless: Lotless[] = [];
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
        if (last) next.file = { size, churn, sites: [] };
        at = next;
      }
    }
    buildOn(node, sites, lotless);
  }
  return { top, roots, lotless };
}

type Weighed = { node: Node; key: number; raw: number; weight: number; split: Split | null };
type Split = Weighed | { a: Split; b: Split; raw: number; weight: number };

const up = (weight: number, step: number): number => step ** Math.ceil(Math.log(weight) / Math.log(step) - 1e-9);

const reversed = (key: number): number => {
  let out = 0;
  for (let bit = 0; bit < 32; bit++) out = out * 2 + ((key >>> bit) & 1);
  return out;
};

const sharedBits = (a: number, b: number): number => Math.clz32(a ^ b);

type Ordered = { item: Weighed; order: number };

const join = (a: Split, b: Split): Split => {
  const raw = a.raw + b.raw;
  return { a, b, raw, weight: up(raw, raw > 200 ? 2 : 1.4) };
};

function boundaryOf(run: Ordered[], total: number): number {
  let roundest: number | null = null;
  let fewest = Infinity;
  let balanced = 1;
  let gap = Infinity;
  let before = 0;
  for (let i = 1; i < run.length; i++) {
    before += run[i - 1].item.weight;
    const off = Math.abs(before / total - 0.5);
    if (off < gap) {
      gap = off;
      balanced = i;
    }
    const shared = sharedBits(run[i - 1].order, run[i].order);
    if (off <= 0.5 - LEAST_SHARE && shared < fewest) {
      fewest = shared;
      roundest = i;
    }
  }
  return roundest ?? balanced;
}

function halve(run: Ordered[]): Split {
  if (run.length === 1) return run[0].item;
  const total = run.reduce((sum, { item }) => sum + item.weight, 0);
  const heaviest = run.reduce((most, next) => (next.item.weight > most.item.weight ? next : most));
  if (heaviest.item.weight >= total * LONE_SHARE) {
    const rest = halve(run.filter((next) => next !== heaviest));
    return heaviest.order % 2 === 0 ? join(heaviest.item, rest) : join(rest, heaviest.item);
  }
  const at = boundaryOf(run, total);
  return join(halve(run.slice(0, at)), halve(run.slice(at)));
}

function weigh(node: Node): Weighed {
  const key = mixed(hash32(node.path));
  if (node.file !== null) {
    const weight = up(weightOf(node.file.size), 1.4);
    return { node, key, raw: weight, weight, split: null };
  }
  const kids = [...node.children.values()].sort(byName).map(weigh);
  if (kids.length === 0) return { node, key, raw: 1, weight: 1, split: null };
  const split = halve(kids.map((item) => ({ item, order: reversed(item.key) })).sort((a, b) => a.order - b.order || byName(a.item.node, b.item.node)));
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
  const short = wide ? rect.d : rect.w;
  const least = (part: Split): number => Math.min(short * 0.5, LEAST_THICKNESS * Math.sqrt(part.weight * AREA_PER_WEIGHT));
  const reserve = (part: Split, street: number): number => Math.min(Math.floor(long * 0.45), Math.ceil(least(part) + street));
  const share = Math.round((long * a.weight) / (a.weight + b.weight));
  const wanted = a.weight < b.weight ? Math.max(share, reserve(a, before)) : Math.min(share, long - reserve(b, after));
  const cut = long < 2 ? long : Math.min(long - 1 - after, Math.max(1 + before, wanted));
  if (wide) return [{ ...rect, w: cut - before }, { ...rect, x: rect.x + cut + after, w: rect.w - cut - after }];
  return [{ ...rect, d: cut - before }, { ...rect, y: rect.y + cut + after, d: rect.d - cut - after }];
}

function place(whole: Weighed, area: number): Pick<City, "world" | "districts" | "buildings"> {
  const w = Math.ceil(Math.sqrt(area));
  const world = { w, d: Math.ceil(area / w) };
  const districts: District[] = [];
  const buildings: Building[] = [];
  const settle = ({ node, split: within }: Weighed, rect: Rect, parent: number) => {
    if (node.file !== null) {
      const folder = node.path.split("/").slice(1, -1).join("/");
      buildings.push({ id: buildings.length, root: node.root, path: node.path.split("/").slice(1).join("/"), name: node.name, folder, rect, footprint: footprintOf(rect, node.file.size), district: parent, ...node.file });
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
  return { world, districts, buildings };
}

export function layoutCity(wire: CityWire, sites: readonly Site[] = []): City {
  const { top, roots, lotless } = build(wire, sites);
  const whole = weigh(top);
  let area = up(whole.raw, 1.25) * AREA_PER_WEIGHT * 1.45;
  let laid = place(whole, area);
  while (laid.buildings.some(({ rect }) => rect.w < 1 || rect.d < 1)) {
    area *= 1.25;
    laid = place(whole, area);
  }
  const { world, districts, buildings } = laid;
  const parentOf = new Map(districts.map((district) => [district.path, district]));
  for (const building of buildings.filter((building) => !building.unbuilt)) {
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
  return { lotless, name: wire.name, days: wire.days, world, roots, districts, buildings, tallest: buildings.reduce((tall, building) => Math.max(tall, shapeOf(building).top), GROUND + 1) + CROWN_ROOM };
}

export const pathOf = (building: Pick<Building, "root" | "path">): string => `${building.root}/${building.path}`;

export function topFiles(city: City, district: District, count: number): Building[] {
  const inside = (building: Building) => `${building.root}${building.folder === "" ? "" : `/${building.folder}`}` === district.path || `${building.root}/${building.folder}`.startsWith(`${district.path}/`);
  return city.buildings.filter((building) => !building.unbuilt && inside(building)).sort((a, b) => b.churn - a.churn || b.size - a.size || (a.path < b.path ? -1 : 1)).slice(0, count);
}

export const folderRows = (city: City): District[] => city.districts.filter((district) => district.files > 0 && (district.depth === 1 || (district.depth === 0 && !city.districts.some((other) => other.root === district.root && other.depth === 1 && other.files > 0)))).sort((a, b) => (a.root === b.root ? b.churn - a.churn || (a.path < b.path ? -1 : 1) : a.root < b.root ? -1 : 1));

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
    for (const building of matches.filter((building) => building.sites.length === 0)) lit.push({ building: building.id, runId: mark.runId, until: mark.at + LIT_MS });
  }
  return lit;
}

export const litDue = (lit: Lit[]): number | null => (lit.length === 0 ? null : Math.min(...lit.map((entry) => entry.until)));

export const numbersLine = (building: Building, days: number): string =>
  building.unbuilt ? bytes(building.size) : `${bytes(building.finished ?? building.size)}, ${building.churn === 0 ? "no changes" : `${building.churn} changed ${building.churn === 1 ? "line" : "lines"}`} in ${days} days`;

export const SQUASH_RATIO = 0.5;
