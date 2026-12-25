import type { FloorView, NeedReason } from "./floormodel.ts";
import type { Target } from "./floorwalker.ts";
import type { Pack } from "./pack.ts";
import type { Area } from "./floorscene.ts";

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

const BESIDE_RIGHT = 1.3;
const BESIDE_LEFT = 0.7;
const BESIDE_DOWN = 0.6;

export type Beside = { x: number; top: number; w: number; h: number };

export function besideSpots(line: readonly Beside[], scale: number, keep: readonly Area[], gap: number): { x: number; y: number }[] {
  return line.map(({ x, top, w, h }, i) => {
    const [side, clear] = i % 2 === 0 ? [1, BESIDE_RIGHT] : [-1, BESIDE_LEFT];
    const y = top + scale * BESIDE_DOWN;
    const out = keep
      .filter((area) => area.y < y && area.y + area.h > y - h)
      .sort((a, b) => side * (a.x - b.x))
      .reduce((at, area) => (at - w / 2 < area.x + area.w && at + w / 2 > area.x ? (side > 0 ? area.x + area.w + gap + w / 2 : area.x - gap - w / 2) : at), x + side * (w / 2 + scale * clear));
    return { x: out, y };
  });
}

const LEAN = 16;

export type Head = { x: number; top: number; w: number; h: number };
export type Label = { left: number; bottom: number };

export function labelSpots(heads: readonly Head[], keep: readonly Area[], gap: number): Label[] {
  if (heads.length === 0) return [];
  const toFront = heads[0].x < heads[heads.length - 1].x ? -1 : 1;
  const base = Math.min(...heads.map((head) => head.top));
  const lean = Math.max(0, Math.min(LEAN, ...heads.slice(1).map((head, i) => Math.abs(head.x - heads[i].x) / 2 - gap)));
  const front = heads.map((_, i) => i).slice(0, Math.ceil(heads.length / 2));
  const back = heads.map((_, i) => i).slice(front.length).reverse();
  const out: Label[] = [];
  for (const [side, column] of [[toFront, front], [-toFront, back]] as const) {
    const blocks = keep.map((area) => ({ near: side > 0 ? area.x : -(area.x + area.w), far: side > 0 ? area.x + area.w : -area.x, y: area.y, h: area.h })).sort((a, b) => a.near - b.near);
    let bottom = base - gap;
    const stack = column.map((i) => {
      const at = bottom;
      bottom -= heads[i].h + gap;
      return { i, bottom: at };
    });
    let pushed = -Infinity;
    for (const { i, bottom: at } of stack.reverse()) {
      const { x, w, h } = heads[i];
      const natural = heads.length === 1 ? side * x - w / 2 : side * x - lean;
      let edge = Math.max(natural, pushed);
      for (const block of blocks) if (edge < block.far + gap && edge + w > block.near - gap && at > block.y - gap && at - h < block.y + block.h + gap) edge = block.far + gap;
      if (edge > natural) pushed = edge;
      out[i] = { left: side > 0 ? edge : -(edge + w), bottom: at };
    }
  }
  return out;
}

export type Lead = { dx: number; length: number; turn: number };

export function leadOf(head: Head, label: Label, gap: number): Lead | null {
  const inset = Math.min(head.h, head.w) / 2;
  const x = Math.min(Math.max(head.x, label.left + inset), label.left + head.w - inset);
  const across = head.x - x;
  const down = head.top - label.bottom;
  if (down <= gap && Math.abs(across) <= 1) return null;
  return { dx: x - label.left - head.w / 2, length: Math.hypot(across, down), turn: Math.atan2(down, across) };
}
