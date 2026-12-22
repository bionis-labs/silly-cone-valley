import { hash32, mixed } from "./cityshape.ts";
import type { AnyEvent } from "./events.ts";
import { DRILL_NOTE } from "./floordrill.ts";
import { shownName } from "./floordoing.ts";

export const SHIP_MS = 5000;
export const SIREN_MS = 8000;
export const HEADS_MS = 5000;
export const RECEIVE_MS = 10_000;
export const NOTE_MS = 30_000;
export const KEEP_MS = 30_000;
export const MAX_MARKS = 16;
export const MAX_SIRENS = 3;
export const NAME_LIMIT = 40;
export const SHELL_MS = 1300;
export const MOST_BURSTS = 12;
const LEAST_SHELLS = 8;
const SHELL_COLOURS = 6;

export type EffectMark =
  | { kind: "ship"; id: string; at: number; what: "goal" | "task"; name: string; goalId: string; taskId: string }
  | { kind: "siren"; id: string; at: number; subject: string; what: "task" | "persona"; name: string; personaId: string }
  | { kind: "heads"; id: string; at: number; away: readonly string[] };

export type Names = {
  goal: (goalId: string) => string;
  task: (taskId: string) => { title: string; personaId: string } | null;
  runPersona: (runId: string) => string;
  persona: (personaId: string) => string;
};

export type Receipt = { wall: number; names: Names };

const stops = new Set(["stop", "freeze"]);

function markOf(event: AnyEvent, at: number, names: Names): EffectMark | null {
  const id = `${event.type}#${event.seq}`;
  switch (event.type) {
    case "goal.shipped":
      return { kind: "ship", id, at, what: "goal", name: names.goal(event.data.goal_id), goalId: event.data.goal_id, taskId: "" };
    case "task.landed":
      return event.data.landings.length === 0 ? null : { kind: "ship", id, at, what: "task", name: names.task(event.data.task_id)?.title ?? "", goalId: "", taskId: event.data.task_id };
    case "room.opened":
      return { kind: "heads", id, at, away: [...event.data.parties, event.data.moderator] };
    case "run.breaker_tripped": {
      if (!event.data.enforced || !stops.has(event.data.action)) return null;
      const personaId = names.runPersona(event.data.run_id);
      return { kind: "siren", id, at, subject: `persona:${personaId}`, what: "persona", name: names.persona(personaId), personaId };
    }
    case "task.breaker_tripped": {
      if (!event.data.enforced || !stops.has(event.data.action)) return null;
      const task = names.task(event.data.task_id);
      return { kind: "siren", id, at, subject: `task:${event.data.task_id}`, what: "task", name: task?.title ?? "", personaId: task?.personaId ?? "" };
    }
    default:
      return null;
  }
}

const sameSubject = (a: EffectMark, b: EffectMark): boolean => a.kind === "siren" && b.kind === "siren" && (a.subject === b.subject || (a.personaId !== "" && a.personaId === b.personaId));

export function noteEffect(marks: readonly EffectMark[], event: AnyEvent, receipt: Receipt): readonly EffectMark[] {
  const at = Date.parse(event.at);
  if (Number.isNaN(at) || receipt.wall - at > RECEIVE_MS) return marks;
  const mark = markOf(event, Math.min(at, receipt.wall), receipt.names);
  if (mark === null || marks.some((known) => known.id === mark.id)) return marks;
  if (marks.some((known) => sameSubject(known, mark) && receipt.wall - known.at < SIREN_MS)) return marks;
  return [...marks.filter((known) => receipt.wall - known.at < KEEP_MS), mark].slice(-MAX_MARKS);
}

export type Admission = { seen: ReadonlySet<string>; fresh: EffectMark[] };

export function admit(seen: ReadonlySet<string> | null, marks: readonly EffectMark[], open: boolean): Admission {
  const now = new Set(marks.map((mark) => mark.id));
  if (seen === null || !open) return { seen: now, fresh: [] };
  return { seen: now, fresh: marks.filter((mark) => !seen.has(mark.id)) };
}

export type ShipRun = { id: string; start: number };

export function shipRuns(marks: readonly EffectMark[]): ShipRun[] {
  const ships = marks.flatMap((mark) => (mark.kind === "ship" ? [mark] : [])).sort((a, b) => a.at - b.at || (a.id < b.id ? -1 : 1));
  const runs: ShipRun[] = [];
  let free = Number.NEGATIVE_INFINITY;
  for (const ship of ships) {
    if (runs.some((run) => run.start > ship.at)) continue;
    const start = Math.max(ship.at, free);
    free = start + SHIP_MS;
    runs.push({ id: ship.id, start });
  }
  return runs;
}

export type Spot = { x: number; y: number; z: number };
export type Burst = Spot & { age: number; colour: number; seed: number };

export function burstsAt(marks: readonly Spot[], id: string, ms: number): Burst[] {
  if (marks.length === 0 || ms < 0 || ms >= SHIP_MS) return [];
  const over = marks.slice(0, MOST_BURSTS);
  const shells = Math.max(over.length, LEAST_SHELLS);
  const gap = (SHIP_MS - SHELL_MS) / (shells - 1);
  const seed = hash32(id);
  const bursts: Burst[] = [];
  for (let i = 0; i < shells; i++) {
    const age = ms - i * gap;
    if (age < 0 || age >= SHELL_MS) continue;
    const { x, y, z } = over[(seed + i) % over.length];
    bursts.push({ x, y, z, age, colour: (seed + i) % SHELL_COLOURS, seed: mixed(seed + i) });
  }
  return bursts;
}

export type Show = {
  ship: { id: string; age: number } | null;
  pending: boolean;
  sirens: { id: string; personaId: string; age: number }[];
  heads: { id: string; away: readonly string[]; age: number } | null;
};

export const nothing: Show = { ship: null, pending: false, sirens: [], heads: null };

export function showAt(marks: readonly EffectMark[], now: number): Show {
  const runs = shipRuns(marks);
  const running = runs.find((run) => run.start <= now && now < run.start + SHIP_MS);
  const sirens = marks
    .flatMap((mark) => (mark.kind === "siren" && mark.personaId !== "" && mark.at <= now && now - mark.at < SIREN_MS ? [mark] : []))
    .sort((a, b) => b.at - a.at || (a.id < b.id ? -1 : 1))
    .filter((mark, i, all) => all.findIndex((other) => other.personaId === mark.personaId) === i)
    .slice(0, MAX_SIRENS)
    .map((mark) => ({ id: mark.id, personaId: mark.personaId, age: now - mark.at }));
  const heads = marks
    .flatMap((mark) => (mark.kind === "heads" && mark.at <= now && now - mark.at < HEADS_MS ? [mark] : []))
    .sort((a, b) => b.at - a.at || (a.id < b.id ? -1 : 1))[0];
  return {
    ship: running === undefined ? null : { id: running.id, age: now - running.start },
    pending: runs.some((run) => run.start > now),
    sirens,
    heads: heads === undefined ? null : { id: heads.id, away: heads.away, age: now - heads.at },
  };
}

export const showing = (show: Show): boolean => show.ship !== null || show.pending || show.sirens.length > 0 || show.heads !== null;

export const FX_FRAME_MS = 1000 / 30;

export const showKey = (show: Show): string =>
  [show.ship === null ? "" : `${show.ship.id}:${Math.floor(show.ship.age / FX_FRAME_MS)}`, show.sirens.map((siren) => siren.id).join(), show.heads?.id ?? ""].join("|");

export function effectText(mark: EffectMark, fishbowl: string, looked = false, drilled = false): string {
  switch (mark.kind) {
    case "ship": {
      const name = shownName(mark.name, NAME_LIMIT);
      return name === "" ? `A ${mark.what} was pushed.` : `The ${mark.what} ${name} was pushed.`;
    }
    case "siren": {
      const name = shownName(mark.name, NAME_LIMIT);
      const stopped = name === "" ? "A circuit breaker stopped a run." : mark.what === "task" ? `A circuit breaker stopped the task ${name}.` : `A circuit breaker stopped ${name}.`;
      return drilled ? `${stopped}${DRILL_NOTE}` : stopped;
    }
    case "heads":
      return `A war room opened in the ${fishbowl}.${looked ? " People nearby looked towards it." : ""}`;
  }
}

export function remainingMs(show: Show): number | null {
  const left = [...show.sirens.map((siren) => SIREN_MS - siren.age), ...(show.heads === null ? [] : [HEADS_MS - show.heads.age])];
  return left.length === 0 ? null : Math.min(...left);
}
