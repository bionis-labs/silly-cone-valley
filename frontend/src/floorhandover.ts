import type { AnyEvent } from "./events.ts";
import { KEEP_MS, MAX_MARKS, RECEIVE_MS } from "./floorcelebrate.ts";
import type { Desk, FloorView } from "./floormodel.ts";
import type { PathFinder, Waypoint } from "./floorpath.ts";
import { CELL } from "./floorwalk.ts";
import type { Target, Walking } from "./floorwalker.ts";

export const HAND_DELAY = 3;
export const HAND_PAUSE = 1;
const REVIEW_GATE = "review";

export type HandMark = { id: string; at: number; way: "submitted" | "returned"; taskId: string };
export type Errand = { id: string; carrier: string; to: string; taskId: string; target: Target; arrived: number | null };

function handOf(event: AnyEvent): Pick<HandMark, "way" | "taskId"> | null {
  switch (event.type) {
    case "task.submitted":
      return { way: "submitted", taskId: event.data.task_id };
    case "task.changes_requested":
      return event.data.gate === REVIEW_GATE ? { way: "returned", taskId: event.data.task_id } : null;
    default:
      return null;
  }
}

export function noteHand(marks: readonly HandMark[], event: AnyEvent, wall: number): readonly HandMark[] {
  const hand = handOf(event);
  const at = Date.parse(event.at);
  if (hand === null || Number.isNaN(at) || wall - at > RECEIVE_MS) return marks;
  const id = `${event.type}#${event.seq}`;
  if (marks.some((known) => known.id === id)) return marks;
  return [...marks.filter((known) => wall - known.at < KEEP_MS), { id, at: Math.min(at, wall), ...hand }].slice(-MAX_MARKS);
}

export function visitTarget([x, y]: readonly [number, number], free: (place: Waypoint) => boolean): Target | null {
  const spots: Target[] = [
    { place: [x + 1, y + 1.7], facing: 2, seated: false },
    { place: [x - 1.1, y + 0.35], facing: 3, seated: false },
  ];
  return spots.find((spot) => free(spot.place)) ?? null;
}

export const roomIn = (finder: Pick<PathFinder, "snap">) => (place: Waypoint): boolean => finder.snap(place, CELL) !== null;

export const inWarRoom = (desk: Desk): boolean => desk.atWarRoom || desk.state.kind === "in_war_room";

export function carrierOf(mark: HandMark, view: FloorView): string | null {
  if (mark.way === "submitted") return view.reviewables.find((task) => task.taskId === mark.taskId)?.personaId ?? null;
  return view.desks.find((desk) => desk.role === "reviewer")?.personaId ?? null;
}

export function errandOf(mark: HandMark, view: FloorView, busy: ReadonlySet<string>, free: (place: Waypoint) => boolean): Errand | null {
  const task = view.reviewables.find((candidate) => candidate.taskId === mark.taskId);
  if (task === undefined || (mark.way === "submitted" && !task.verifying)) return null;
  const builder = view.desks.find((desk) => desk.personaId === task.personaId);
  const reviewer = view.desks.find((desk) => desk.role === "reviewer");
  if (builder === undefined || reviewer === undefined || builder === reviewer) return null;
  if ([builder, reviewer].some((desk) => desk.seat === null || busy.has(desk.personaId) || inWarRoom(desk))) return null;
  const [carrier, to] = mark.way === "submitted" ? [builder, reviewer] : [reviewer, builder];
  const target = visitTarget(to.seat!.at, free);
  return target === null ? null : { id: mark.id, carrier: carrier.personaId, to: to.personaId, taskId: mark.taskId, target, arrived: null };
}

export function stepErrands(errands: readonly Errand[], arrived: ReadonlySet<string>, now: number): readonly Errand[] {
  return errands.flatMap((errand) => {
    if (errand.arrived !== null) return now >= errand.arrived + HAND_PAUSE ? [] : [errand];
    return [arrived.has(errand.carrier) ? { ...errand, arrived: now } : errand];
  });
}

export function carrying(shown: ReadonlyMap<string, Walking>, errands: readonly Errand[]): ReadonlyMap<string, Walking> {
  if (errands.length === 0) return shown;
  const out = new Map(shown);
  for (const { carrier } of errands) {
    const walker = out.get(carrier);
    if (walker !== undefined) out.set(carrier, { ...walker, pose: walker.pose.endsWith("1") ? "carry1" : "carry0" });
  }
  return out;
}
