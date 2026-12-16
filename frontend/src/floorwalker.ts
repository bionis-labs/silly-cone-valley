import { facingOf, headingOf, type Facing, type PathFinder, type Waypoint } from "./floorpath.ts";
import type { Pose } from "./voxel.js";

export const WALK_SPEED = 2.4;
export const WALK_LIMIT = 10;
export const STRIDE = 0.5;
export const MAX_FRAME = 0.1;
export const HIDDEN_SNAP = 1;
const TURN_SECONDS = 0.15;
export const TURN_RATE = Math.PI / TURN_SECONDS;

const FULL_TURN = 2 * Math.PI;

const SAME = 1e-9;

export type Target = { place: Waypoint; facing: Facing; seated: boolean; lounge?: boolean };
export type Route = { points: readonly Waypoint[]; index: number; speed: number; length: number; out: boolean; into: boolean; outSeat?: Waypoint; inSeat?: Waypoint };
export type Figure = { pos: Waypoint; facing: Facing; heading: number; stride: number; goal: Target; home: Waypoint; walk: Route | null };
export type WalkState = { figures: ReadonlyMap<string, Figure>; unreachable: readonly string[] };
export type Finder = Pick<PathFinder, "pathOf" | "approachesOf" | "lengthOf">;
export type Walking = { pos: Waypoint; facing: Facing; heading?: number; pose: Pose; from: Waypoint; progress: number; seat?: Waypoint };

export const emptyWalk: WalkState = { figures: new Map(), unreachable: [] };

export const seatTarget = (at: readonly [number, number]): Target => ({ place: [at[0] + 1, at[1] - 0.5], facing: 0, seated: true });

export const deskOfPlace = (place: Waypoint): [number, number] => [place[0] - 1, place[1] + 0.5];

export const quarterHeading = (facing: Facing): number => (facing * Math.PI) / 2;

const wrapped = (angle: number): number => {
  const rest = angle % FULL_TURN;
  return rest < 0 ? rest + FULL_TURN : rest;
};

export const arcBetween = (from: number, to: number): number => {
  const arc = wrapped(to - from);
  return arc > Math.PI ? arc - FULL_TURN : arc;
};

export function turnToward(heading: number, target: number, limit: number): number {
  const arc = arcBetween(heading, target);
  return Math.abs(arc) <= limit ? wrapped(target) : wrapped(heading + Math.sign(arc) * limit);
}

const sameTarget = (a: Target, b: Target): boolean => Math.abs(a.place[0] - b.place[0]) < SAME && Math.abs(a.place[1] - b.place[1]) < SAME && a.facing === b.facing && a.seated === b.seated;

export const placed = (target: Target): Figure => ({ pos: target.place, facing: target.facing, heading: quarterHeading(target.facing), stride: 0, goal: target, home: target.place, walk: null });

export function reached(state: WalkState, id: string, target: Target): boolean {
  const figure = state.figures.get(id);
  return figure !== undefined && figure.walk === null && sameTarget(figure.goal, target);
}

export const isWalking = (state: WalkState): boolean => [...state.figures.values()].some((figure) => figure.walk !== null);

export const poseOf = (figure: Figure): Pose => (Math.floor(figure.stride) % 2 === 0 ? "walk0" : "walk1");

const remaining = (figure: Figure): number => {
  const { points, index } = figure.walk!;
  let left = Math.hypot(points[index + 1][0] - figure.pos[0], points[index + 1][1] - figure.pos[1]);
  for (let k = index + 1; k + 1 < points.length; k++) left += Math.hypot(points[k + 1][0] - points[k][0], points[k + 1][1] - points[k][1]);
  return left;
};

function seatStepOf(walk: Route): Waypoint | undefined {
  if (walk.into && walk.index === walk.points.length - 2) return walk.inSeat;
  return walk.out && walk.index === 0 ? walk.outSeat : undefined;
}

export function walkingOf(state: WalkState): Map<string, Walking> {
  const out = new Map<string, Walking>();
  for (const [id, figure] of state.figures) {
    if (figure.walk === null) continue;
    const progress = Math.min(1, Math.max(0, 1 - remaining(figure) / figure.walk.length));
    out.set(id, { pos: figure.pos, facing: figure.facing, heading: figure.heading, pose: poseOf(figure), from: figure.home, progress, seat: seatStepOf(figure.walk) });
  }
  return out;
}

const dropRepeats = (points: Waypoint[]): Waypoint[] => points.filter((point, i) => i === 0 || Math.hypot(point[0] - points[i - 1][0], point[1] - points[i - 1][1]) > SAME);

function planned(figure: Figure, target: Target, finder: Finder): Figure | null {
  const walk = figure.walk;
  const sitting = walk === null && figure.goal.seated;
  const stepping = walk !== null && walk.out && walk.index === 0;
  const settling = walk !== null && walk.into && walk.index === walk.points.length - 2;
  const starts = sitting ? finder.approachesOf(figure.goal.place, figure.goal.facing) : stepping ? [walk.points[1]] : settling ? [walk.points[walk.points.length - 2]] : [figure.pos];
  const ends = target.seated ? finder.approachesOf(target.place, target.facing) : [target.place];
  let best: { points: Waypoint[]; length: number } | null = null;
  for (const start of starts)
    for (const end of ends) {
      const between = finder.pathOf(start, end);
      if (between === null) continue;
      const points = dropRepeats([figure.pos, start, ...between, ...(target.seated ? [target.place] : [])]);
      const length = finder.lengthOf(points);
      if (best === null || length < best.length - SAME) best = { points, length };
    }
  if (best === null) return null;
  if (best.points.length < 2) return placed(target);
  const speed = Math.max(WALK_SPEED, best.length / WALK_LIMIT);
  const outSeat = sitting ? (figure.goal.lounge ? figure.goal.place : undefined) : stepping ? walk.outSeat : settling ? walk.inSeat : undefined;
  const route: Route = { points: best.points, index: 0, speed, length: best.length, out: sitting || stepping || settling, into: target.seated, outSeat, inSeat: target.lounge ? target.place : undefined };
  return { ...figure, goal: target, facing: facingOf(best.points[0], best.points[1]), walk: route };
}

function step(figure: Figure, seconds: number): Figure {
  const walk = figure.walk!;
  let { pos, facing, heading, stride } = figure;
  let { index } = walk;
  let left = walk.speed * seconds;
  const legs = STRIDE * (walk.speed / WALK_SPEED);
  const reach = TURN_SECONDS * walk.speed;
  const aim = quarterHeading(figure.goal.facing);
  while (left > 0 && index + 1 < walk.points.length) {
    const end = walk.points[index + 1];
    const away = Math.hypot(end[0] - pos[0], end[1] - pos[1]);
    const last = index === walk.points.length - 2;
    const seatStep = walk.into && last;
    const approaching = last && !walk.into && away > reach + SAME;
    facing = seatStep ? figure.goal.facing : facingOf(pos, end);
    const run = Math.min(left, approaching ? away - reach : away);
    if (away > 0) {
      const settling = last && !approaching;
      const target = settling ? aim : headingOf(pos, end);
      const limit = (TURN_RATE * run) / walk.speed;
      heading = turnToward(heading, target, settling ? Math.max(limit, Math.abs(arcBetween(heading, target)) * (run / away)) : limit);
    }
    if (run >= away) {
      pos = end;
      index++;
    } else {
      const k = run / away;
      pos = [pos[0] + (end[0] - pos[0]) * k, pos[1] + (end[1] - pos[1]) * k];
    }
    left -= run;
    stride += run / legs;
  }
  if (index + 1 >= walk.points.length) return placed(figure.goal);
  return { ...figure, pos, facing, heading, stride, walk: { ...walk, index } };
}

export function advance(state: WalkState, seconds: number, targets: ReadonlyMap<string, Target>, finder: Finder): WalkState {
  const figures = new Map<string, Figure>();
  const unreachable: string[] = [];
  for (const [id, target] of targets) {
    let figure = state.figures.get(id);
    if (figure === undefined) figure = placed(target);
    else if (!sameTarget(figure.goal, target)) {
      const plan = planned(figure, target, finder);
      if (plan === null) unreachable.push(id);
      figure = plan ?? placed(target);
    }
    figures.set(id, figure.walk !== null && seconds > 0 ? step(figure, seconds) : figure);
  }
  return { figures, unreachable };
}

export function settle(targets: ReadonlyMap<string, Target>): WalkState {
  return { figures: new Map([...targets].map(([id, target]) => [id, placed(target)])), unreachable: [] };
}
