import type { ActivityMark } from "./floordoing.ts";

export type CityFile = [path: string, size: number, churn: number];
export type CityRootWire = { id: string; kind: "repository" | "folder"; path: string; branch: string; files: CityFile[]; truncated: boolean; failed?: string };
export type CityWire = { project: string; name: string; days: number; scanned_at: string; roots: CityRootWire[] };

export type Rect = { x: number; y: number; w: number; d: number };
export type District = { id: number; path: string; name: string; root: string; depth: number; rect: Rect; files: number; bytes: number; churn: number };
export type Building = { id: number; root: string; path: string; name: string; folder: string; rect: Rect; footprint: Rect; height: number; size: number; churn: number; district: number };
export type RootInfo = { id: string; kind: "repository" | "folder"; path: string; branch: string; truncated: boolean; failed: boolean; files: number };
export type City = { name: string; days: number; world: { w: number; d: number }; roots: RootInfo[]; districts: District[]; buildings: Building[]; tallest: number };

export const AREA_PER_WEIGHT = 30;
export const MAX_HEIGHT = 30;
export const MAX_VOXELS = 22;
export const MAX_FOOT = 7;
export const WORLD_ASPECT = 1;
export const GROUND = 1;
export const MARGIN = 3;
export const SLAB_DEPTH = 4;
export const CROWN_ROOM = 4;

type Node = { name: string; path: string; root: string; depth: number; children: Map<string, Node>; file: { size: number; churn: number } | null; weight: number };

const folderNode = (name: string, path: string, root: string, depth: number): Node => ({ name, path, root, depth, children: new Map(), file: null, weight: 0 });

export const weightOf = (size: number): number => 1 + Math.sqrt(Math.max(size, 0) / 2048);

export const heightOf = (churn: number): number => (churn <= 0 ? 1 : Math.min(MAX_HEIGHT, 1 + Math.round(2.6 * Math.log2(1 + churn))));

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

function weigh(node: Node): number {
  node.weight = node.file !== null ? weightOf(node.file.size) : Math.max(1, [...node.children.values()].sort(byName).reduce((sum, child) => sum + weigh(child), 0));
  return node.weight;
}

const inset = (r: Rect, by: number): Rect => {
  const m = Math.max(0, Math.min(by, Math.floor((Math.min(r.w, r.d) - 1) / 2)));
  return { x: r.x + m, y: r.y + m, w: r.w - 2 * m, d: r.d - 2 * m };
};

const footprintOf = (plot: Rect): Rect => {
  const least = Math.min(plot.w, plot.d);
  const room = inset(plot, least >= 8 ? 2 : least >= 4 ? 1 : 0);
  const w = Math.min(room.w, MAX_FOOT);
  const d = Math.min(room.d, MAX_FOOT);
  return { x: room.x + Math.floor((room.w - w) / 2), y: room.y + Math.floor((room.d - d) / 2), w, d };
};

export const voxelsOf = (floors: number, footprint: Rect): number => Math.min(MAX_VOXELS, 2 + Math.round(floors * 0.3), 3 + 2 * Math.min(footprint.w, footprint.d));

export const topOf = (b: Building): number => GROUND + voxelsOf(b.height, b.footprint);

function split(items: Node[], rect: Rect, place: (node: Node, rect: Rect) => void) {
  if (items.length === 1) return place(items[0], rect);
  const total = items.reduce((sum, item) => sum + item.weight, 0);
  let run = 0;
  let cut = 1;
  let best = Infinity;
  for (let i = 1; i < items.length; i++) {
    run += items[i - 1].weight;
    const miss = Math.abs(run - total / 2);
    if (miss < best) {
      best = miss;
      cut = i;
    }
  }
  const left = items.slice(0, cut);
  const share = left.reduce((sum, item) => sum + item.weight, 0) / total;
  const along = (length: number): number => (length < 2 ? length : Math.min(length - 1, Math.max(1, Math.round(length * share))));
  if (rect.w >= rect.d) {
    const first = along(rect.w);
    split(left, { ...rect, w: first }, place);
    split(items.slice(cut), { x: rect.x + first, y: rect.y, w: rect.w - first, d: rect.d }, place);
  } else {
    const first = along(rect.d);
    split(left, { ...rect, d: first }, place);
    split(items.slice(cut), { x: rect.x, y: rect.y + first, w: rect.w, d: rect.d - first }, place);
  }
}

export function layoutCity(wire: CityWire): City {
  const { top, roots } = build(wire);
  const total = weigh(top);
  const area = Math.max(total, 1) * AREA_PER_WEIGHT * 1.25;
  const w = Math.ceil(Math.sqrt(area * WORLD_ASPECT));
  const world = { w, d: Math.ceil(area / w) };
  const districts: District[] = [];
  const buildings: Building[] = [];
  const settle = (node: Node, rect: Rect, parent: number) => {
    if (node.file !== null) {
      const folder = node.path.split("/").slice(1, -1).join("/");
      buildings.push({ id: buildings.length, root: node.root, path: node.path.split("/").slice(1).join("/"), name: node.name, folder, rect, footprint: footprintOf(rect), height: heightOf(node.file.churn), size: node.file.size, churn: node.file.churn, district: parent });
      return;
    }
    const plot = inset(rect, node.depth <= 1 ? 2 : 1);
    const id = districts.length;
    districts.push({ id, path: node.path, name: node.name, root: node.root, depth: node.depth, rect: plot, files: 0, bytes: 0, churn: 0 });
    const kids = [...node.children.values()].sort(byName);
    if (kids.length > 0) split(kids, plot, (child, at) => settle(child, at, id));
  };
  const rootNodes = [...top.children.values()].sort(byName);
  if (rootNodes.length > 0) split(rootNodes, { x: 0, y: 0, w: world.w, d: world.d }, (node, at) => settle(node, at, -1));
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
  return { name: wire.name, days: wire.days, world, roots, districts, buildings, tallest: buildings.reduce((tall, building) => Math.max(tall, topOf(building)), GROUND + 1) + CROWN_ROOM };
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
