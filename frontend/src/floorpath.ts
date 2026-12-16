import { CELL, gridOf, walkOf, type Grid, type Office } from "./floorwalk.ts";

export type Facing = 0 | 1 | 2 | 3;
export type Waypoint = readonly [number, number];
export type Path = readonly Waypoint[];
export type PathFinder = {
  pathOf: (from: Waypoint, to: Waypoint) => Path | null;
  lengthOf: (path: Path) => number;
  snap: (point: Waypoint, reach?: number) => Waypoint | null;
  approachOf: (seat: Waypoint, facing?: Facing) => Waypoint | null;
  approachesOf: (seat: Waypoint, facing?: Facing) => Waypoint[];
};

const SNAP = 1;
export const APPROACH_REACH = 2;
export const PATHS_KEPT = 256;
export const FINDERS_KEPT = 8;

const DIAGONAL = Math.SQRT2;
const TIE = 1e-9;
const STEPS = [[1, 0], [-1, 0], [0, 1], [0, -1], [1, 1], [1, -1], [-1, 1], [-1, -1]] as const;

export function facingOf(from: Waypoint, to: Waypoint): Facing {
  const dx = to[0] - from[0];
  const dy = to[1] - from[1];
  if (Math.abs(dy) >= Math.abs(dx)) return dy >= 0 ? 0 : 2;
  return dx < 0 ? 1 : 3;
}

export const headingOf = (from: Waypoint, to: Waypoint): number => {
  const turn = Math.atan2(from[0] - to[0], to[1] - from[1]);
  return turn < 0 ? turn + 2 * Math.PI : turn;
};

const lengthOf = (path: Path): number => path.reduce((sum, point, i) => (i === 0 ? 0 : sum + Math.hypot(point[0] - path[i - 1][0], point[1] - path[i - 1][1])), 0);

const cellAt = (value: number): number => Math.floor(value / CELL);

const waypoint = (x: number, y: number): Waypoint => Object.freeze([x, y] as const);

const centreOf = (grid: Grid, cell: number): Waypoint => {
  const i = cell % grid.nx;
  return waypoint((i + 0.5) * CELL, ((cell - i) / grid.nx + 0.5) * CELL);
};

const isFree = (grid: Grid, i: number, j: number): boolean => i >= 0 && j >= 0 && i < grid.nx && j < grid.ny && grid.free[j * grid.nx + i] === 1;

export function clear(grid: Grid, a: Waypoint, b: Waypoint): boolean {
  let i = cellAt(a[0]);
  let j = cellAt(a[1]);
  const ei = cellAt(b[0]);
  const ej = cellAt(b[1]);
  if (!isFree(grid, i, j)) return false;
  const dx = (b[0] - a[0]) / CELL;
  const dy = (b[1] - a[1]) / CELL;
  const si = Math.sign(dx);
  const sj = Math.sign(dy);
  const ax = a[0] / CELL;
  const ay = a[1] / CELL;
  let tx = si === 0 ? Infinity : ((si > 0 ? i + 1 : i) - ax) / dx;
  let ty = sj === 0 ? Infinity : ((sj > 0 ? j + 1 : j) - ay) / dy;
  const stepX = si === 0 ? Infinity : 1 / Math.abs(dx);
  const stepY = sj === 0 ? Infinity : 1 / Math.abs(dy);
  for (let budget = Math.abs(ei - i) + Math.abs(ej - j) + 2; (i !== ei || j !== ej) && budget > 0; budget--) {
    if (Math.abs(tx - ty) < TIE) {
      if (!isFree(grid, i + si, j) || !isFree(grid, i, j + sj)) return false;
      i += si;
      j += sj;
      tx += stepX;
      ty += stepY;
    } else if (tx < ty) {
      i += si;
      tx += stepX;
    } else {
      j += sj;
      ty += stepY;
    }
    if (!isFree(grid, i, j)) return false;
  }
  return i === ei && j === ej;
}

export function smooth(grid: Grid, points: Path): Path {
  if (points.length < 3) return [...points];
  const out: Waypoint[] = [points[0]];
  let at = 0;
  while (at < points.length - 1) {
    let next = points.length - 1;
    while (next > at + 1 && !clear(grid, points[at], points[next])) next--;
    out.push(points[next]);
    at = next;
  }
  return out;
}

type Heap = { f: number[]; g: number[]; cell: number[] };

function push(heap: Heap, f: number, g: number, cell: number): void {
  let at = heap.cell.length;
  heap.f.push(f);
  heap.g.push(g);
  heap.cell.push(cell);
  while (at > 0) {
    const up = (at - 1) >> 1;
    if (heap.f[up] < f || (heap.f[up] === f && heap.g[up] >= g)) break;
    heap.f[at] = heap.f[up];
    heap.g[at] = heap.g[up];
    heap.cell[at] = heap.cell[up];
    at = up;
  }
  heap.f[at] = f;
  heap.g[at] = g;
  heap.cell[at] = cell;
}

function pop(heap: Heap): { g: number; cell: number } {
  const top = { g: heap.g[0], cell: heap.cell[0] };
  const f = heap.f.pop()!;
  const g = heap.g.pop()!;
  const cell = heap.cell.pop()!;
  const size = heap.cell.length;
  if (size === 0) return top;
  let at = 0;
  for (;;) {
    let child = 2 * at + 1;
    if (child >= size) break;
    if (child + 1 < size && (heap.f[child + 1] < heap.f[child] || (heap.f[child + 1] === heap.f[child] && heap.g[child + 1] > heap.g[child]))) child++;
    if (f < heap.f[child] || (f === heap.f[child] && g >= heap.g[child])) break;
    heap.f[at] = heap.f[child];
    heap.g[at] = heap.g[child];
    heap.cell[at] = heap.cell[child];
    at = child;
  }
  heap.f[at] = f;
  heap.g[at] = g;
  heap.cell[at] = cell;
  return top;
}

type Scratch = { g: Float64Array; parent: Int32Array; stamp: Uint32Array; run: number };

const scratchOf = (grid: Grid): Scratch => ({ g: new Float64Array(grid.nx * grid.ny), parent: new Int32Array(grid.nx * grid.ny), stamp: new Uint32Array(grid.nx * grid.ny), run: 0 });

export function cellPath(grid: Grid, from: number, to: number, scratch: Scratch = scratchOf(grid)): number[] | null {
  const { nx } = grid;
  const ti = to % nx;
  const tj = (to - ti) / nx;
  const octile = (cell: number): number => {
    const i = cell % nx;
    const dx = Math.abs(i - ti);
    const dy = Math.abs((cell - i) / nx - tj);
    return dx + dy + (DIAGONAL - 2) * Math.min(dx, dy);
  };
  scratch.run++;
  const { g, parent, stamp, run } = scratch;
  const heap: Heap = { f: [], g: [], cell: [] };
  g[from] = 0;
  parent[from] = -1;
  stamp[from] = run;
  push(heap, octile(from), 0, from);
  while (heap.cell.length > 0) {
    const { g: cost, cell } = pop(heap);
    if (cost > g[cell]) continue;
    if (cell === to) {
      const out: number[] = [];
      for (let at = to; at !== -1; at = parent[at]) out.push(at);
      return out.reverse();
    }
    const i = cell % nx;
    const j = (cell - i) / nx;
    for (const [di, dj] of STEPS) {
      const diagonal = di !== 0 && dj !== 0;
      if (!isFree(grid, i + di, j + dj)) continue;
      if (diagonal && (!isFree(grid, i + di, j) || !isFree(grid, i, j + dj))) continue;
      const next = (j + dj) * nx + i + di;
      const through = cost + (diagonal ? DIAGONAL : 1);
      if (stamp[next] === run && g[next] <= through) continue;
      stamp[next] = run;
      g[next] = through;
      parent[next] = cell;
      push(heap, through + octile(next), through, next);
    }
  }
  return null;
}

function snapOf(grid: Grid, point: Waypoint, reach: number): Waypoint | null {
  const i = cellAt(point[0]);
  const j = cellAt(point[1]);
  if (isFree(grid, i, j)) return waypoint(point[0], point[1]);
  const span = Math.ceil(reach / CELL) + 1;
  let best: Waypoint | null = null;
  let nearest = reach;
  for (let dj = -span; dj <= span; dj++) {
    for (let di = -span; di <= span; di++) {
      if (!isFree(grid, i + di, j + dj)) continue;
      const centre = centreOf(grid, (j + dj) * grid.nx + i + di);
      const distance = Math.hypot(centre[0] - point[0], centre[1] - point[1]);
      if (distance < nearest) {
        nearest = distance;
        best = centre;
      }
    }
  }
  return best;
}

const keyOf = (point: Waypoint): string => `${Math.round(point[0] * 1000)},${Math.round(point[1] * 1000)}`;

const FACE: Record<Facing, Waypoint> = { 0: [0, 1], 1: [-1, 0], 2: [0, -1], 3: [1, 0] };
const NEAR = 1e-6;
const BEHIND = 0;
const FRONT = 1;
const LEFT = 2;
const RIGHT = 3;

export function newPathFinder(office: Office): PathFinder {
  const grid = gridOf(office);
  const scratch = scratchOf(grid);
  const kept = new Map<string, Path | null>();
  const snap = (point: Waypoint, reach = SNAP): Waypoint | null => snapOf(grid, point, reach);
  const search = (from: Waypoint, to: Waypoint): Path | null => {
    const a = snap(from);
    const b = snap(to);
    if (a === null || b === null) return null;
    if (a[0] === b[0] && a[1] === b[1]) return Object.freeze([a]);
    const start = cellAt(a[1]) * grid.nx + cellAt(a[0]);
    const end = cellAt(b[1]) * grid.nx + cellAt(b[0]);
    if (start > end) {
      const back = search(b, a);
      return back && Object.freeze([...back].reverse());
    }
    const cells = start === end ? [start] : cellPath(grid, start, end, scratch);
    if (cells === null) return null;
    const middle = cells.slice(1, -1).map((cell) => centreOf(grid, cell));
    return Object.freeze(smooth(grid, [a, ...middle, b]));
  };
  const pathOf = (from: Waypoint, to: Waypoint): Path | null => {
    const key = `${keyOf(from)}>${keyOf(to)}`;
    const hit = kept.get(key);
    if (hit !== undefined) {
      kept.delete(key);
      kept.set(key, hit);
      return hit;
    }
    const found = search(from, to);
    kept.set(key, found);
    if (kept.size > PATHS_KEPT) kept.delete(kept.keys().next().value!);
    return found;
  };
  let reached: Uint8Array | null = null;
  const ranked = (seat: Waypoint, facing: Facing): { at: Waypoint; way: number }[] => {
    reached ??= walkOf(office).reached;
    const back = FACE[facing];
    const side = FACE[((facing + 1) % 4) as Facing];
    const i = cellAt(seat[0]);
    const j = cellAt(seat[1]);
    const span = Math.ceil(APPROACH_REACH / CELL);
    const found: { cell: number; at: Waypoint; distance: number; behind: number; beside: number }[] = [];
    for (let dj = -span; dj <= span; dj++) {
      for (let di = -span; di <= span; di++) {
        if (!isFree(grid, i + di, j + dj)) continue;
        const cell = (j + dj) * grid.nx + i + di;
        if (!reached![cell]) continue;
        const at = centreOf(grid, cell);
        const distance = Math.hypot(at[0] - seat[0], at[1] - seat[1]);
        if (distance > APPROACH_REACH) continue;
        const [ox, oy] = [at[0] - seat[0], at[1] - seat[1]];
        found.push({ cell, at, distance: Math.round(distance / NEAR), behind: -(ox * back[0] + oy * back[1]), beside: ox * side[0] + oy * side[1] });
      }
    }
    found.sort((p, q) => p.distance - q.distance || Math.round((q.behind - p.behind) / NEAR) || Math.round((q.beside - p.beside) / NEAR) || p.cell - q.cell);
    return found.map((entry) => ({ at: entry.at, way: Math.abs(entry.behind) >= Math.abs(entry.beside) ? (entry.behind >= 0 ? BEHIND : FRONT) : entry.beside > 0 ? LEFT : RIGHT }));
  };
  const approachOf = (seat: Waypoint, facing: Facing = 0): Waypoint | null => ranked(seat, facing)[0]?.at ?? null;
  const approachesOf = (seat: Waypoint, facing: Facing = 0): Waypoint[] => {
    const found = ranked(seat, facing);
    if (found.length === 0) return [];
    const other = found.find((entry) => entry.way === (found[0].way ^ 1) && stepClear(office, seat, entry.at));
    return other === undefined ? [found[0].at] : [found[0].at, other.at];
  };
  return { pathOf, lengthOf, snap, approachOf, approachesOf };
}

const STEP_SAMPLES = 0.01;

function stepClear(office: Office, from: Waypoint, to: Waypoint): boolean {
  const boxes = [...office.walls, ...office.props].filter((box) => !(from[0] > box.x0 && from[0] < box.x1 && from[1] > box.y0 && from[1] < box.y1));
  const steps = Math.ceil(Math.hypot(to[0] - from[0], to[1] - from[1]) / STEP_SAMPLES);
  for (let k = 1; k <= steps; k++) {
    const x = from[0] + ((to[0] - from[0]) * k) / steps;
    const y = from[1] + ((to[1] - from[1]) * k) / steps;
    if (boxes.some((box) => x > box.x0 + NEAR && x < box.x1 - NEAR && y > box.y0 + NEAR && y < box.y1 - NEAR)) return false;
  }
  return true;
}

const finders = new Map<string, PathFinder>();

const officeKey = (office: Office): string => `${office.w},${office.h}|${[...office.walls, ...office.props].map((box) => `${box.x0},${box.y0},${box.x1},${box.y1}`).sort().join(";")}`;

export function pathFinder(office: Office): PathFinder {
  const key = officeKey(office);
  let finder = finders.get(key);
  if (finder) finders.delete(key);
  else {
    finder = newPathFinder(office);
    if (finders.size >= FINDERS_KEPT) finders.delete(finders.keys().next().value!);
  }
  finders.set(key, finder);
  return finder;
}
