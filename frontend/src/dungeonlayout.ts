export const ROOM_W = 8;
export const ROOM_H = 6;
export const GAP_X = 4;
export const GAP_Y = 1;
export const MARGIN = 2;
export const EXIT_ID = "@exit";

export type Item = { id: string; deps: string[] };
export type Cell = { x: number; y: number };
export type Room = { id: string; layer: number; slot: number; col: number; row: number; w: number; h: number; exit: boolean };
export type Corridor = { from: string; to: string; points: Cell[] };
export type Dungeon = { rooms: Room[]; corridors: Corridor[]; cols: number; rows: number; layers: number };
export type Direction = "left" | "right" | "up" | "down";

type Edge = { from: string; to: string };

function cleanItems(items: readonly Item[]): Item[] {
  const known = new Set<string>();
  const unique: Item[] = [];
  for (const item of items) {
    if (item.id === EXIT_ID || known.has(item.id)) continue;
    known.add(item.id);
    unique.push(item);
  }
  return unique.map((item) => ({ id: item.id, deps: [...new Set(item.deps)].filter((dep) => known.has(dep) && dep !== item.id) }));
}

function acyclicEdges(items: readonly Item[]): Edge[] {
  const byId = new Map(items.map((item) => [item.id, item]));
  const mark = new Map<string, "open" | "done">();
  const edges: Edge[] = [];
  const visit = (id: string) => {
    mark.set(id, "open");
    for (const dep of byId.get(id)!.deps) {
      const seen = mark.get(dep);
      if (seen === "open") continue;
      edges.push({ from: dep, to: id });
      if (seen === undefined) visit(dep);
    }
    mark.set(id, "done");
  };
  for (const item of items) if (!mark.has(item.id)) visit(item.id);
  return edges;
}

function layersOf(items: readonly Item[], edges: readonly Edge[]): Map<string, number> {
  const depsOf = new Map<string, string[]>(items.map((item) => [item.id, []]));
  for (const edge of edges) depsOf.get(edge.to)!.push(edge.from);
  const depth = new Map<string, number>();
  const of = (id: string): number => {
    const known = depth.get(id);
    if (known !== undefined) return known;
    const value = Math.max(-1, ...depsOf.get(id)!.map(of)) + 1;
    depth.set(id, value);
    return value;
  };
  for (const item of items) of(item.id);
  return depth;
}

function ordered(columns: string[][], edges: readonly Edge[]) {
  const place = new Map<string, number>();
  const settle = () => columns.forEach((column) => column.forEach((id, slot) => place.set(id, (slot + 0.5) / column.length)));
  const neighbours = (id: string, forward: boolean) => edges.filter((edge) => (forward ? edge.to : edge.from) === id).map((edge) => place.get(forward ? edge.from : edge.to)!);
  const sweep = (layer: number, forward: boolean) => {
    const keyed = columns[layer].map((id) => {
      const near = neighbours(id, forward);
      return { id, key: near.length === 0 ? place.get(id)! : near.reduce((sum, value) => sum + value, 0) / near.length };
    });
    keyed.sort((a, b) => a.key - b.key || place.get(a.id)! - place.get(b.id)!);
    columns[layer] = keyed.map((entry) => entry.id);
    columns[layer].forEach((id, slot) => place.set(id, (slot + 0.5) / columns[layer].length));
  };
  settle();
  for (let layer = 1; layer < columns.length; layer++) sweep(layer, true);
  for (let layer = columns.length - 2; layer >= 0; layer--) sweep(layer, false);
  for (let layer = 1; layer < columns.length; layer++) sweep(layer, true);
}

const gapStart = (layer: number): number => MARGIN + layer * (ROOM_W + GAP_X) + ROOM_W;
const busOf = (layer: number): number => gapStart(layer) + Math.floor(GAP_X / 2);
const midRow = (room: Room): number => room.row + Math.floor(room.h / 2);

function simplify(points: Cell[]): Cell[] {
  const kept = points.filter((point, at) => at === 0 || point.x !== points[at - 1].x || point.y !== points[at - 1].y);
  return kept.filter((point, at) => {
    if (at === 0 || at === kept.length - 1) return true;
    const before = kept[at - 1];
    const after = kept[at + 1];
    return !((before.x === point.x && point.x === after.x) || (before.y === point.y && point.y === after.y));
  });
}

function channelRow(rooms: readonly Room[], from: Room, to: Room, rows: number): number {
  const between = rooms.filter((room) => room.layer > from.layer && room.layer < to.layer);
  const free = (y: number) => between.every((room) => y < room.row || y >= room.row + room.h);
  const target = (midRow(from) + midRow(to)) / 2;
  let best = -1;
  for (let y = 0; y < rows; y++) {
    if (!free(y)) continue;
    if (best < 0 || Math.abs(y - target) < Math.abs(best - target)) best = y;
  }
  return best;
}

function route(rooms: readonly Room[], from: Room, to: Room, rows: number): Cell[] {
  const start = { x: from.col + from.w - 1, y: midRow(from) };
  const end = { x: to.col, y: midRow(to) };
  const out = busOf(from.layer);
  if (to.layer === from.layer + 1) return simplify([start, { x: out, y: start.y }, { x: out, y: end.y }, end]);
  const into = busOf(to.layer - 1);
  const lane = channelRow(rooms, from, to, rows);
  return simplify([start, { x: out, y: start.y }, { x: out, y: lane }, { x: into, y: lane }, { x: into, y: end.y }, end]);
}

export function layoutDungeon(input: readonly Item[]): Dungeon {
  const items = cleanItems(input);
  const edges = acyclicEdges(items);
  const depth = layersOf(items, edges);
  const exitLayer = Math.max(-1, ...depth.values()) + 1;
  const hasDependents = new Set(edges.map((edge) => edge.from));
  const exitEdges = items.filter((item) => !hasDependents.has(item.id)).map((item) => ({ from: item.id, to: EXIT_ID }));
  const all = [...edges, ...exitEdges];
  const columns: string[][] = Array.from({ length: exitLayer + 1 }, () => []);
  for (const item of items) columns[depth.get(item.id)!].push(item.id);
  columns[exitLayer].push(EXIT_ID);
  ordered(columns, all);
  const heightOf = (count: number) => count * ROOM_H + (count - 1) * GAP_Y;
  const tallest = Math.max(...columns.map((column) => heightOf(column.length)));
  const rooms: Room[] = columns.flatMap((column, layer) => {
    const top = MARGIN + Math.floor((tallest - heightOf(column.length)) / 2);
    return column.map((id, slot) => ({ id, layer, slot, col: MARGIN + layer * (ROOM_W + GAP_X), row: top + slot * (ROOM_H + GAP_Y), w: ROOM_W, h: ROOM_H, exit: id === EXIT_ID }));
  });
  const cols = 2 * MARGIN + columns.length * ROOM_W + (columns.length - 1) * GAP_X;
  const rowCount = 2 * MARGIN + tallest;
  const byId = new Map(rooms.map((room) => [room.id, room]));
  const corridors = all.map((edge) => ({ from: edge.from, to: edge.to, points: route(rooms, byId.get(edge.from)!, byId.get(edge.to)!, rowCount) }));
  return { rooms, corridors, cols, rows: rowCount, layers: columns.length };
}

export function cellsOf(corridor: Corridor): Cell[] {
  const cells: Cell[] = [];
  corridor.points.forEach((point, at) => {
    if (at === 0) {
      cells.push({ ...point });
      return;
    }
    const before = corridor.points[at - 1];
    const stepX = Math.sign(point.x - before.x);
    const stepY = Math.sign(point.y - before.y);
    for (let x = before.x + stepX, y = before.y + stepY; ; x += stepX, y += stepY) {
      cells.push({ x: stepX === 0 ? before.x : x, y: stepY === 0 ? before.y : y });
      if ((stepX === 0 || x === point.x) && (stepY === 0 || y === point.y)) break;
    }
  });
  return cells;
}

export function moveFrom(dungeon: Dungeon, id: string, direction: Direction): string | null {
  const room = dungeon.rooms.find((candidate) => candidate.id === id);
  if (room === undefined) return null;
  if (direction === "left") return dungeon.corridors.find((corridor) => corridor.to === id)?.from ?? null;
  if (direction === "right") return dungeon.corridors.find((corridor) => corridor.from === id)?.to ?? null;
  const column = dungeon.rooms.filter((candidate) => candidate.layer === room.layer);
  return column.find((candidate) => candidate.slot === room.slot + (direction === "down" ? 1 : -1))?.id ?? null;
}
