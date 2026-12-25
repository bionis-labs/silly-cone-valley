import type { FloorView, NeedReason } from "./floormodel.ts";
import type { Target } from "./floorwalker.ts";
import type { Pack } from "./pack.ts";
import { clampTag, type Area } from "./floorscene.ts";

export const QUEUE_WAIT = 60_000;
export const QUEUE_TEXT = "Waiting at your door";
export const QUEUE_GOING = "Walking to your door";
const QUEUE_SIZE = 5;

type Waiter = { id: string; since: number };

function waitersOf(view: FloorView, away: ReadonlySet<string>): Waiter[] {
  return view.desks.flatMap((desk) => {
    const since = desk.needs.filter((need) => !need.coned).map((need) => need.since);
    const out = since.length === 0 || !desk.waitsOnly || desk.warRooms.length > 0 || desk.seat === null || away.has(desk.personaId);
    return out ? [] : [{ id: desk.personaId, since: Math.min(...since) }];
  });
}

export function lineOf(view: FloorView, now: number, away: ReadonlySet<string>, inLine: ReadonlySet<string>): string[] {
  return waitersOf(view, away)
    .filter((waiter) => inLine.has(waiter.id) || now - waiter.since >= QUEUE_WAIT)
    .sort((a, b) => a.since - b.since || (a.id < b.id ? -1 : 1))
    .slice(0, QUEUE_SIZE)
    .map((waiter) => waiter.id);
}

export function nextDue(view: FloorView, now: number, away: ReadonlySet<string>): number | null {
  const due = waitersOf(view, away).map((waiter) => waiter.since + QUEUE_WAIT).filter((at) => at > now);
  return due.length === 0 ? null : Math.min(...due);
}

export function doorWords(view: FloorView, line: readonly string[]): Map<string, NeedReason> {
  return new Map(
    line.flatMap((id) => {
      const oldest = view.desks.find((desk) => desk.personaId === id)?.needs.filter((need) => !need.coned).sort((a, b) => a.since - b.since)[0];
      return oldest === undefined ? [] : [[id, oldest.reason] as const];
    }),
  );
}

export function queueTargets(pack: Pack, line: readonly string[]): ReadonlyMap<string, Target> {
  return new Map(line.slice(0, pack.queue.length).map((id, i) => [id, { ...pack.queue[i], seated: false }]));
}

export type Kept = { area: Area; weight: number };
export type Head = { mark: Area; w: number; h: number };
export type Lead = { dx: number; dy: number; length: number; turn: number };
export type Spot = { left: number; top: number; lead: Lead | null };

const LEAN = 16;
const STEM = 10;
const UNCLEAR = 2_000;
const CROSSING = 500_000;
const NOWHERE = 1e9;

type Joint = { from: [number, number]; to: [number, number]; length: number };

const within = (value: number, low: number, high: number): number => Math.min(Math.max(value, low), high);
const overlaps = (a: Area, b: Area, gap: number): boolean => a.x < b.x + b.w + gap && a.x + a.w + gap > b.x && a.y < b.y + b.h + gap && a.y + a.h + gap > b.y;

const clearance = (a: Area, b: Area): number => Math.hypot(Math.max(b.x - a.x - a.w, a.x - b.x - b.w, 0), Math.max(b.y - a.y - a.h, a.y - b.y - b.h, 0));

function joint(label: Area, mark: Area): Joint {
  const [x, y] = [mark.x + mark.w / 2, mark.y + mark.h / 2];
  const inset = label.y + label.h <= y || label.y >= y ? Math.min(label.h, label.w) / 2 : 0;
  const from: [number, number] = [within(x, label.x + inset, label.x + label.w - inset), within(y, label.y, label.y + label.h)];
  const to: [number, number] = [within(from[0], mark.x, mark.x + mark.w), within(from[1], mark.y, mark.y + mark.h)];
  return { from, to, length: Math.hypot(to[0] - from[0], to[1] - from[1]) };
}

export function crosses({ from, to }: Pick<Joint, "from" | "to">, box: Area): boolean {
  let [enter, leave] = [0, 1];
  for (const [start, delta, low, high] of [[from[0], to[0] - from[0], box.x, box.x + box.w], [from[1], to[1] - from[1], box.y, box.y + box.h]]) {
    if (delta === 0) {
      if (start <= low || start >= high) return false;
      continue;
    }
    const [a, b] = [(low - start) / delta, (high - start) / delta];
    [enter, leave] = [Math.max(enter, Math.min(a, b)), Math.min(leave, Math.max(a, b))];
  }
  return enter < leave;
}

type Placed = { label: Area; joint: Joint; drawn: boolean; cost: number };

function placeOne(head: Head, rivals: readonly Area[], placed: readonly Placed[], kept: readonly Kept[], stage: { w: number; h: number }, gap: number): Placed {
  const { mark, w, h } = head;
  const middle = mark.x + mark.w / 2;
  const boxes = [...kept.map((entry) => entry.area), ...placed.map((other) => other.label)];
  const lefts = [middle - w / 2, middle - LEAN, middle + LEAN - w, mark.x + mark.w + STEM, mark.x - STEM - w, ...boxes.flatMap((box) => [box.x + box.w + gap, box.x - gap - w])];
  const tops = [...[0, 1, 2, 3, 4].map((row) => mark.y - STEM - h - row * (h + gap)), mark.y + mark.h / 2 - h / 2, mark.y + mark.h + STEM, ...boxes.flatMap((box) => [box.y - gap - h, box.y + box.h + gap])];
  let best: Placed = { label: { x: middle - w / 2, y: mark.y - gap - h, w, h }, joint: joint({ x: middle - w / 2, y: mark.y - gap - h, w, h }, mark), drawn: false, cost: NOWHERE };
  for (const left of lefts) {
    for (const top of tops) {
      const at = clampTag({ x: left + w / 2, y: top + h }, { width: w, height: h }, stage);
      const label = { x: at.x - w / 2, y: at.y - h, w, h };
      const link = joint(label, mark);
      let cost = link.length + Math.abs(at.x - middle) * 0.05;
      if (cost >= best.cost || placed.some((other) => overlaps(label, other.label, gap))) continue;
      const drawn = link.length > 2 * gap;
      for (const entry of kept) if (overlaps(label, entry.area, 0)) cost += entry.weight;
      if (drawn && rivals.some((rival) => crosses(link, rival))) cost += CROSSING;
      if (!drawn && rivals.some((rival) => clearance(label, rival) <= clearance(label, mark) + gap)) cost += UNCLEAR;
      for (const other of placed) {
        if (drawn && crosses(link, other.label)) cost += CROSSING;
        if (other.drawn && crosses(other.joint, label)) cost += CROSSING;
      }
      if (cost < best.cost) best = { label, joint: link, drawn, cost };
    }
  }
  return best;
}

export function labelSpots(heads: readonly Head[], kept: readonly Kept[], stage: { w: number; h: number }, gap: number): Spot[] {
  if (heads.length === 0) return [];
  const reachX = 2 * Math.max(...heads.map((head) => head.w));
  const reachY = 6 * Math.max(...heads.map((head) => head.h));
  const xs = heads.map((head) => head.mark.x);
  const ys = heads.map((head) => head.mark.y);
  const reach = { x: Math.min(...xs) - reachX, y: Math.min(...ys) - reachY, w: Math.max(...xs) - Math.min(...xs) + 2 * reachX, h: Math.max(...ys) - Math.min(...ys) + 2 * reachY };
  const near = kept.filter((entry) => overlaps(entry.area, reach, 0));
  const front = heads.map((_, i) => i);
  const ends = front.map((i) => (i % 2 === 0 ? i / 2 : heads.length - (i + 1) / 2));
  let best: { out: Placed[]; cost: number } | null = null;
  for (const order of [ends, front, [...front].reverse(), [...ends].reverse()]) {
    const placed: Placed[] = [];
    const out: Placed[] = [];
    for (const i of order) {
      out[i] = placeOne(heads[i], heads.flatMap((other, j) => (j === i ? [] : [other.mark])), placed, near, stage, gap);
      placed.push(out[i]);
    }
    const cost = out.reduce((sum, one) => sum + one.cost, 0);
    if (best === null || cost < best.cost) best = { out, cost };
  }
  return best!.out.map(({ label, joint: { from, to, length }, drawn }) => ({
    left: label.x,
    top: label.y,
    lead: drawn ? { dx: from[0] - label.x - label.w / 2, dy: from[1] - label.y - label.h, length, turn: Math.atan2(to[1] - from[1], to[0] - from[0]) } : null,
  }));
}
