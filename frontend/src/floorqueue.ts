import type { FloorView } from "./floormodel.ts";
import type { Target } from "./floorwalker.ts";
import type { Pack } from "./pack.ts";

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

export function queueTargets(pack: Pack, line: readonly string[]): ReadonlyMap<string, Target> {
  return new Map(line.slice(0, pack.queue.length).map((id, i) => [id, { ...pack.queue[i], seated: false }]));
}
