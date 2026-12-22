import { GROUND, SQUASH_RATIO, type Building, type City } from "./citymodel.ts";
import { propsOf, shapeOf, type Prop } from "./cityshape.ts";
import { siteCeiling } from "./citysitedraw.ts";

export type Box = { x0: number; y0: number; x1: number; y1: number; z0: number; z1: number };
export type Item = { box: Box; kind: "pad" | "building" | "prop"; building: Building; prop: Prop | null };

const LIFT = 0.866;
const GRID = 12;

export const PROP_HEIGHT: Record<Prop["kind"], number> = { tree: 3, tall: 5, lamp: 3, bush: 1, pond: 0.2, fountain: 3 };

const memo = new WeakMap<City, Item[]>();

export function itemsOf(city: City): Item[] {
  const known = memo.get(city);
  if (known !== undefined) return known;
  const items: Item[] = [];
  for (const building of city.buildings) {
    const { rect, footprint } = building;
    items.push({ box: { x0: rect.x, y0: rect.y, x1: rect.x + rect.w, y1: rect.y + rect.d, z0: 0, z1: GROUND }, kind: "pad", building, prop: null });
    const sited = building.sites.length > 0;
    const held = sited ? rect : footprint;
    items.push({ box: { x0: held.x, y0: held.y, x1: held.x + held.w, y1: held.y + held.d, z0: GROUND, z1: sited ? siteCeiling(building) : shapeOf(building).top }, kind: "building", building, prop: null });
    for (const prop of city.bare || sited ? [] : propsOf(building)) items.push({ box: { x0: prop.x, y0: prop.y, x1: prop.x + prop.w, y1: prop.y + prop.d, z0: GROUND, z1: GROUND + PROP_HEIGHT[prop.kind] }, kind: "prop", building, prop });
  }
  memo.set(city, items);
  return items;
}

const angleOf = (quarter: number): [number, number] => {
  const angle = (quarter * Math.PI) / 2 + Math.PI / 4;
  return [Math.sin(angle), Math.cos(angle)];
};

export function behind(p: Box, q: Box, quarter: number): number {
  const [s, c] = angleOf(quarter);
  const xo = p.x0 < q.x1 && q.x0 < p.x1;
  const yo = p.y0 < q.y1 && q.y0 < p.y1;
  if (xo && yo) return p.z1 <= q.z0 ? -1 : q.z1 <= p.z0 ? 1 : 0;
  let verdict = 0;
  const vote = (value: number) => {
    if (verdict === 0) verdict = value;
    else if (verdict !== value) verdict = 2;
  };
  if (!xo) vote((p.x1 <= q.x0) === s > 0 ? -1 : 1);
  if (!yo) vote((p.y1 <= q.y0) === c > 0 ? -1 : 1);
  return verdict === 2 ? 0 : verdict;
}

export function boundsOf(box: Box, quarter: number): [number, number, number, number] {
  const [s, c] = angleOf(quarter);
  let x0 = Infinity;
  let x1 = -Infinity;
  let y0 = Infinity;
  let y1 = -Infinity;
  for (const x of [box.x0, box.x1]) {
    for (const y of [box.y0, box.y1]) {
      const rx = x * c - y * s;
      const ry = (x * s + y * c) * SQUASH_RATIO;
      x0 = Math.min(x0, rx);
      x1 = Math.max(x1, rx);
      y0 = Math.min(y0, ry - box.z1 * LIFT);
      y1 = Math.max(y1, ry - box.z0 * LIFT);
    }
  }
  return [x0, y0, x1, y1];
}

const orders = new WeakMap<City, Map<number, number[]>>();

export function orderOf(city: City, quarter: number): number[] {
  const q = ((Math.round(quarter) % 4) + 4) % 4;
  let byQuarter = orders.get(city);
  if (byQuarter === undefined) {
    byQuarter = new Map();
    orders.set(city, byQuarter);
  }
  const known = byQuarter.get(q);
  if (known !== undefined) return known;
  const made = sortItems(itemsOf(city), q);
  byQuarter.set(q, made);
  return made;
}

function sortItems(items: readonly Item[], quarter: number): number[] {
  const [s, c] = angleOf(quarter);
  const n = items.length;
  const bounds = items.map((item) => boundsOf(item.box, quarter));
  const cells = new Map<number, number[]>();
  const cellKey = (gx: number, gy: number) => gx * 65536 + gy;
  for (let i = 0; i < n; i++) {
    const [x0, y0, x1, y1] = bounds[i];
    for (let gx = Math.floor(x0 / GRID); gx <= Math.floor(x1 / GRID); gx++) {
      for (let gy = Math.floor(y0 / GRID); gy <= Math.floor(y1 / GRID); gy++) {
        const key = cellKey(gx, gy);
        const list = cells.get(key);
        if (list === undefined) cells.set(key, [i]);
        else list.push(i);
      }
    }
  }
  const before: number[][] = Array.from({ length: n }, () => []);
  for (const [key, list] of cells) {
    for (let a = 0; a < list.length; a++) {
      for (let b = a + 1; b < list.length; b++) {
        const i = list[a];
        const j = list[b];
        const bi = bounds[i];
        const bj = bounds[j];
        const left = Math.max(bi[0], bj[0]);
        const top = Math.max(bi[1], bj[1]);
        if (left >= Math.min(bi[2], bj[2]) || top >= Math.min(bi[3], bj[3])) continue;
        if (cellKey(Math.floor(left / GRID), Math.floor(top / GRID)) !== key) continue;
        const verdict = behind(items[i].box, items[j].box, quarter);
        if (verdict < 0) before[j].push(i);
        else if (verdict > 0) before[i].push(j);
      }
    }
  }
  const scalar = items.map((item) => {
    const cx = (item.box.x0 + item.box.x1) / 2;
    const cy = (item.box.y0 + item.box.y1) / 2;
    return cx * s + cy * c;
  });
  const start = Array.from({ length: n }, (_, i) => i).sort((a, b) => scalar[a] - scalar[b] || a - b);
  const state = new Uint8Array(n);
  const out: number[] = [];
  for (const root of start) {
    if (state[root] !== 0) continue;
    const stack: [number, number][] = [[root, 0]];
    state[root] = 1;
    while (stack.length > 0) {
      const top = stack[stack.length - 1];
      const preds = before[top[0]];
      if (top[1] < preds.length) {
        const next = preds[top[1]++];
        if (state[next] === 0) {
          state[next] = 1;
          stack.push([next, 0]);
        }
      } else {
        state[top[0]] = 2;
        out.push(top[0]);
        stack.pop();
      }
    }
  }
  return out;
}
