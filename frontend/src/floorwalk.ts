export type Box = { x0: number; y0: number; x1: number; y1: number };
export type Block = Box & { name: string };
export type Point = [number, number];
export type Door = { space: string; a: Point; b: Point; inward: Point };
export type Office = { name: string; w: number; h: number; walls: Box[]; props: Block[]; rooms: Block[]; doors: Door[]; entrance: Door; stops: Block[]; windowWall?: Box };
export type Rule = "doorway narrower than 2 tiles" | "something stands in front of the doorway" | "no way in from the entrance" | "a side is open to the outside";
export type Finding = { space: string; rule: Rule; detail: string };

export const CELL = 0.1;
export const WALKER = 0.75;
export const DOOR_MIN = 2;
export const FRONT = 1;
export const TOUCH = WALKER + 0.35;

const EPS = 1e-6;
const LANDING = 0.5;

const widthOf = (door: Door): number => Math.hypot(door.b[0] - door.a[0], door.b[1] - door.a[1]);

const centreOf = (door: Door): Point => [(door.a[0] + door.b[0]) / 2, (door.a[1] + door.b[1]) / 2];

const spanOf = (door: Door): Box => ({ x0: Math.min(door.a[0], door.b[0]), y0: Math.min(door.a[1], door.b[1]), x1: Math.max(door.a[0], door.b[0]), y1: Math.max(door.a[1], door.b[1]) });

function band(door: Door, from: number, to: number): Box {
  const span = spanOf(door);
  const [dx, dy] = door.inward;
  const [x, y] = centreOf(door);
  if (dx === 0) {
    const a = y + dy * from;
    const b = y + dy * to;
    return { x0: span.x0, x1: span.x1, y0: Math.min(a, b), y1: Math.max(a, b) };
  }
  const a = x + dx * from;
  const b = x + dx * to;
  return { y0: span.y0, y1: span.y1, x0: Math.min(a, b), x1: Math.max(a, b) };
}

const frontOf = (door: Door, side: 1 | -1): Box => band(side === 1 ? door : { ...door, inward: [-door.inward[0], -door.inward[1]] }, 0, FRONT);

const landingOf = (door: Door, side: 1 | -1): Box => band(side === 1 ? door : { ...door, inward: [-door.inward[0], -door.inward[1]] }, WALKER - EPS, WALKER + LANDING);

const overlap = (a: Box, b: Box): boolean => a.x0 < b.x1 - EPS && b.x0 < a.x1 - EPS && a.y0 < b.y1 - EPS && b.y0 < a.y1 - EPS;

const grow = (box: Box, by: number): Box => ({ x0: box.x0 - by, y0: box.y0 - by, x1: box.x1 + by, y1: box.y1 + by });

const within = (box: Box, x: number, y: number): boolean => x > box.x0 + EPS && x < box.x1 - EPS && y > box.y0 + EPS && y < box.y1 - EPS;

const tidy = (n: number): string => (Math.round(n * 100) / 100).toString();

const at = (box: Box): string => `${tidy((box.x0 + box.x1) / 2)},${tidy((box.y0 + box.y1) / 2)}`;

const distance = (box: Box, x: number, y: number): number => Math.hypot(Math.max(box.x0 - x, 0, x - box.x1), Math.max(box.y0 - y, 0, y - box.y1));

function turnBox(box: Box, h: number): Box {
  return { x0: h - box.y1, x1: h - box.y0, y0: box.x0, y1: box.x1 };
}

function turnPoint([x, y]: Point, h: number): Point {
  return [h - y, x];
}

export function turned(office: Office, quarters: number): Office {
  const turns = ((Math.round(quarters) % 4) + 4) % 4;
  let out = office;
  for (let i = 0; i < turns; i++) {
    const { w, h } = out;
    const door = (d: Door): Door => ({ space: d.space, a: turnPoint(d.a, h), b: turnPoint(d.b, h), inward: [-d.inward[1], d.inward[0]] });
    const block = (b: Block): Block => ({ ...turnBox(b, h), name: b.name });
    out = { name: out.name, w: h, h: w, walls: out.walls.map((b) => turnBox(b, h)), props: out.props.map(block), rooms: out.rooms.map(block), doors: out.doors.map(door), entrance: door(out.entrance), stops: out.stops.map(block), windowWall: out.windowWall && turnBox(out.windowWall, h) };
  }
  return out;
}

export type Grid = { nx: number; ny: number; free: Uint8Array };

export function gridOf(office: Office): Grid {
  const nx = Math.ceil(office.w / CELL);
  const ny = Math.ceil(office.h / CELL);
  const free = new Uint8Array(nx * ny).fill(1);
  for (const box of [...office.walls, ...office.props]) {
    const wide = grow(box, WALKER);
    const i0 = Math.max(0, Math.floor((wide.x0 + EPS) / CELL - 0.5));
    const i1 = Math.min(nx - 1, Math.ceil((wide.x1 - EPS) / CELL - 0.5));
    const j0 = Math.max(0, Math.floor((wide.y0 + EPS) / CELL - 0.5));
    const j1 = Math.min(ny - 1, Math.ceil((wide.y1 - EPS) / CELL - 0.5));
    for (let j = j0; j <= j1; j++) {
      for (let i = i0; i <= i1; i++) if (within(wide, (i + 0.5) * CELL, (j + 0.5) * CELL)) free[j * nx + i] = 0;
    }
  }
  return { nx, ny, free };
}

function reach(grid: Grid, seeds: number[]): Uint8Array {
  const seen = new Uint8Array(grid.nx * grid.ny);
  const queue: number[] = [];
  for (const cell of seeds) {
    if (grid.free[cell] && !seen[cell]) {
      seen[cell] = 1;
      queue.push(cell);
    }
  }
  for (let head = 0; head < queue.length; head++) {
    const cell = queue[head];
    const i = cell % grid.nx;
    const j = (cell - i) / grid.nx;
    const next = [i > 0 ? cell - 1 : -1, i < grid.nx - 1 ? cell + 1 : -1, j > 0 ? cell - grid.nx : -1, j < grid.ny - 1 ? cell + grid.nx : -1];
    for (const n of next) {
      if (n >= 0 && grid.free[n] && !seen[n]) {
        seen[n] = 1;
        queue.push(n);
      }
    }
  }
  return seen;
}

function cellsIn(grid: Grid, box: Box): number[] {
  const out: number[] = [];
  const i0 = Math.max(0, Math.floor(box.x0 / CELL - 0.5));
  const i1 = Math.min(grid.nx - 1, Math.ceil(box.x1 / CELL - 0.5));
  const j0 = Math.max(0, Math.floor(box.y0 / CELL - 0.5));
  const j1 = Math.min(grid.ny - 1, Math.ceil(box.y1 / CELL - 0.5));
  for (let j = j0; j <= j1; j++) {
    for (let i = i0; i <= i1; i++) {
      const x = (i + 0.5) * CELL;
      const y = (j + 0.5) * CELL;
      if (x >= box.x0 - EPS && x <= box.x1 + EPS && y >= box.y0 - EPS && y <= box.y1 + EPS) out.push(j * grid.nx + i);
    }
  }
  return out;
}

function blockers(office: Office, box: Box): string {
  const centre: Point = [(box.x0 + box.x1) / 2, (box.y0 + box.y1) / 2];
  const near = office.props
    .map((prop) => ({ prop, d: distance(prop, centre[0], centre[1]) }))
    .filter(({ d }) => d < 2.5)
    .sort((a, b) => a.d - b.d)
    .slice(0, 6)
    .map(({ prop }) => `${prop.name} ${at(prop)}`);
  return near.length === 0 ? "nothing near, walls close it" : `near: ${near.join("; ")}`;
}

export type Walk = { findings: Finding[]; reached: Uint8Array; grid: Grid };

export function walkOf(office: Office, seed?: Box): Walk {
  const grid = gridOf(office);
  const findings: Finding[] = [];
  const doors = [office.entrance, ...office.doors];
  for (const door of doors) {
    if (widthOf(door) < DOOR_MIN - EPS) findings.push({ space: door.space, rule: "doorway narrower than 2 tiles", detail: `${tidy(widthOf(door))} wide at ${at(spanOf(door))}` });
    for (const side of [1, -1] as const) {
      const strip = frontOf(door, side);
      const hits = office.props.filter((prop) => overlap(prop, strip));
      if (hits.length > 0) findings.push({ space: door.space, rule: "something stands in front of the doorway", detail: `${side === 1 ? "inside" : "outside"} at ${at(spanOf(door))}: ${hits.map((hit) => `${hit.name} ${at(hit)}`).join("; ")}` });
    }
  }
  const reached = reach(grid, cellsIn(grid, seed ?? landingOf(office.entrance, 1)));
  const seen = (cells: number[]) => cells.some((cell) => reached[cell]);
  for (const room of office.rooms) {
    const mine = office.doors.filter((door) => door.space === room.name);
    if (mine.length === 0) {
      if (!seen(cellsIn(grid, room))) findings.push({ space: room.name, rule: "no way in from the entrance", detail: `no door and no reachable floor; ${blockers(office, room)}` });
      continue;
    }
    if (!mine.some((door) => seen(cellsIn(grid, landingOf(door, 1))))) findings.push({ space: room.name, rule: "no way in from the entrance", detail: `${mine.length} doorway${mine.length === 1 ? "" : "s"}, none leads in; ${mine.map((door) => blockers(office, landingOf(door, 1))).join(" | ")}` });
    for (const door of mine) {
      if (!seen(cellsIn(grid, landingOf(door, 1)))) findings.push({ space: `${room.name} doorway at ${at(spanOf(door))}`, rule: "no way in from the entrance", detail: `the inside of this doorway cannot be reached; ${blockers(office, landingOf(door, 1))}` });
      if (!seen(cellsIn(grid, landingOf(door, -1)))) findings.push({ space: `${room.name} doorway at ${at(spanOf(door))}`, rule: "no way in from the entrance", detail: `the outside of this doorway cannot be reached; ${blockers(office, landingOf(door, -1))}` });
    }
  }
  for (const stop of office.stops) {
    if (!seen(cellsIn(grid, grow(stop, TOUCH)))) findings.push({ space: stop.name, rule: "no way in from the entrance", detail: `no free spot within ${tidy(TOUCH)} tiles of ${at(stop)}; ${blockers(office, stop)}` });
  }
  return { findings, reached, grid };
}

export const findingsOf = (office: Office): Finding[] => walkOf(office).findings;

export const describeFindings = (findings: Finding[]): string[] => findings.map((finding) => `${finding.space}: ${finding.rule} (${finding.detail})`);

export const keysOf = (findings: Finding[]): string[] => findings.map((finding) => `${finding.space.replace(/ doorway at .*/, " doorway")}|${finding.rule}`).sort();

export function mapOf(office: Office, walk: Walk = walkOf(office)): string {
  const rows: string[] = [];
  const step = 0.5;
  for (let y = step / 2; y < office.h; y += step) {
    let row = "";
    for (let x = step / 2; x < office.w; x += step) {
      const cell = Math.min(walk.grid.ny - 1, Math.floor(y / CELL)) * walk.grid.nx + Math.min(walk.grid.nx - 1, Math.floor(x / CELL));
      if (office.walls.some((wall) => within(wall, x, y))) row += "#";
      else if (office.props.some((prop) => within(prop, x, y))) row += "o";
      else if (walk.reached[cell]) row += ".";
      else if (walk.grid.free[cell]) row += ":";
      else row += " ";
    }
    rows.push(row);
  }
  return rows.join("\n");
}

const SIDES = ["west", "east", "north", "south"] as const;
const THIN = 0.5;
const SHUT = 0.05;

function coverOf(boxes: Box[], vertical: boolean, line: number, from: number, to: number): number {
  const spans = boxes
    .filter((b) => (vertical ? b.x1 - b.x0 : b.y1 - b.y0) <= THIN && Math.abs(vertical ? (b.x0 + b.x1) / 2 - line : (b.y0 + b.y1) / 2 - line) <= THIN / 2)
    .map((b): [number, number] => (vertical ? [Math.max(from, b.y0), Math.min(to, b.y1)] : [Math.max(from, b.x0), Math.min(to, b.x1)]))
    .filter(([a, z]) => z > a)
    .sort((p, q) => p[0] - q[0]);
  let covered = 0;
  let reach = from;
  for (const [a, z] of spans) {
    if (z <= reach) continue;
    covered += z - Math.max(a, reach);
    reach = z;
  }
  return covered;
}

export function enclosureOf(office: Office): Finding[] {
  const findings: Finding[] = [];
  const plan: Block = { name: "Floor plan", x0: 0, y0: 0, x1: office.w, y1: office.h };
  const sealed = [...office.rooms.filter((room) => office.doors.some((door) => door.space === room.name)), plan];
  for (const room of sealed) {
    const doors = (room === plan ? [office.entrance] : office.doors.filter((door) => door.space === room.name)).map((door): Box => ({ ...spanOf(door) }));
    const covers = [...office.walls, ...doors, ...(office.windowWall ? [office.windowWall] : [])];
    const sides: [(typeof SIDES)[number], boolean, number, number, number][] = [
      ["west", true, room.x0, room.y0, room.y1],
      ["east", true, room.x1, room.y0, room.y1],
      ["north", false, room.y0, room.x0, room.x1],
      ["south", false, room.y1, room.x0, room.x1],
    ];
    for (const [side, vertical, line, from, to] of sides) {
      const open = to - from - coverOf(covers, vertical, line, from, to);
      if (open > SHUT) findings.push({ space: room.name, rule: "a side is open to the outside", detail: `the ${side} side is open for ${tidy(open)} tiles of ${tidy(to - from)}` });
    }
  }
  return findings;
}
