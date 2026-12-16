import type { Task } from "./api.ts";
import { blockedTargets, isOffer, moveTargets, stages, stageOf, stageTitle, type MoveTarget, type Offer, type Stage } from "./board.ts";

export type Dir = "up" | "down" | "left" | "right";

export type Column = { group: string; stage: Stage; ids: string[] };

export type Where = { group: string; stage: Stage; after: string[]; before: string[] };

export type BoardCommand =
  | { kind: "step"; dir: Dir }
  | { kind: "edge"; end: "first" | "last" }
  | { kind: "menu" }
  | { kind: "shift"; way: 1 | -1 }
  | { kind: "need"; way: 1 | -1 }
  | { kind: "filter" };

export type Mods = { ctrl: boolean; meta: boolean; alt: boolean; shift: boolean };

const arrows: Record<string, Dir> = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right" };

export function commandOf(key: string, mods: Mods, shortcuts: boolean): BoardCommand | null {
  if (mods.ctrl || mods.meta || mods.alt) return null;
  if (!shortcuts && key.length === 1) return null;
  const dir = arrows[key];
  if (dir !== undefined) {
    if (!mods.shift) return { kind: "step", dir };
    return dir === "left" || dir === "right" ? { kind: "shift", way: dir === "right" ? 1 : -1 } : null;
  }
  switch (key) {
    case "Home":
      return mods.shift ? null : { kind: "edge", end: "first" };
    case "End":
      return mods.shift ? null : { kind: "edge", end: "last" };
    case "m":
    case "M":
      return mods.shift ? null : { kind: "menu" };
    case "n":
    case "N":
      return { kind: "need", way: mods.shift ? -1 : 1 };
    case "f":
    case "F":
      return mods.shift ? null : { kind: "filter" };
    default:
      return null;
  }
}

export function stepFrom(columns: Column[], from: string, dir: Dir): string | null {
  const at = columns.findIndex((column) => column.ids.includes(from));
  if (at < 0) return null;
  const column = columns[at];
  const row = column.ids.indexOf(from);
  if (dir === "up") return column.ids[row - 1] ?? null;
  if (dir === "down") return column.ids[row + 1] ?? null;
  const way = dir === "right" ? 1 : -1;
  for (let i = at + way; columns[i]?.group === column.group; i += way) {
    const ids = columns[i].ids;
    if (ids.length > 0) return ids[Math.min(row, ids.length - 1)];
  }
  return null;
}

export function edgeFrom(columns: Column[], from: string, end: "first" | "last"): string | null {
  const ids = columns.find((column) => column.ids.includes(from))?.ids ?? [];
  return (end === "first" ? ids[0] : ids[ids.length - 1]) ?? null;
}

export function needStep(order: string[], needing: ReadonlySet<string>, from: string, way: 1 | -1): string | null {
  const start = order.indexOf(from);
  for (let step = 1; step <= order.length; step++) {
    const id = order[(((start + way * step) % order.length) + order.length) % order.length];
    if (needing.has(id)) return id;
  }
  return null;
}

export function whereIs(columns: Column[], id: string): Where | null {
  const column = columns.find((candidate) => candidate.ids.includes(id));
  if (column === undefined) return null;
  const at = column.ids.indexOf(id);
  return { group: column.group, stage: column.stage, after: column.ids.slice(at + 1), before: column.ids.slice(0, at).reverse() };
}

export const headingKey = (group: string, stage: Stage): string => `${group}|${stage}`;

export function stopsOf(columns: Column[], rover: string): string[] {
  const groups = [...new Set(columns.map((column) => column.group))];
  return groups.flatMap((group) => {
    const ids = columns.filter((column) => column.group === group).flatMap((column) => column.ids);
    const stop = ids.includes(rover) ? rover : ids[0];
    return stop === undefined ? [] : [stop];
  });
}

export type Landing = { kind: "card"; id: string } | { kind: "heading"; group: string; stage: Stage } | { kind: "filters" };

export function landingAfter(was: Where | null, columns: Column[]): Landing {
  if (was === null) return { kind: "filters" };
  const column = columns.find((candidate) => candidate.group === was.group && candidate.stage === was.stage);
  const near = [...was.after, ...was.before].find((id) => column?.ids.includes(id));
  if (near !== undefined) return { kind: "card", id: near };
  return column === undefined ? { kind: "filters" } : { kind: "heading", group: was.group, stage: was.stage };
}

export type ShiftOutcome = { kind: "move"; target: MoveTarget } | { kind: "refused"; text: string };

export function shiftOutcome(task: Task, way: 1 | -1): ShiftOutcome {
  const here = stages.findIndex((stage) => stage.id === stageOf(task));
  if (here < 0) return { kind: "refused", text: `${task.title} is off the board. Use the Move to button to bring it back or cancel it.` };
  const next = stages[here + way];
  if (next === undefined) return { kind: "refused", text: `${task.title} has no column to the ${way > 0 ? "right" : "left"}.` };
  const target = moveTargets(task).find((candidate) => candidate.to === next.id);
  if (target !== undefined) return { kind: "move", target };
  const reason = blockedTargets(task).find((candidate) => candidate.stage === next.id)?.reason ?? "";
  return { kind: "refused", text: refusal(task, next.id, reason) };
}

export const refusal = (task: Task, stage: Stage | Offer, reason: string): string =>
  isOffer(stage) ? `${task.title} can't be ${stage === "deferred" ? "set aside" : "cancelled"}. ${reason}` : `${task.title} can't move to ${stageTitle(stage)}. ${reason}`;

export function roveIndex(key: string, at: number, count: number): number | null {
  if (count === 0) return null;
  switch (key) {
    case "ArrowDown":
      return (at + 1) % count;
    case "ArrowUp":
      return at <= 0 ? count - 1 : at - 1;
    case "Home":
      return 0;
    case "End":
      return count - 1;
    default:
      return null;
  }
}

export const boardHelp =
  "On a card: arrow keys move between cards, Home and End go to the ends of a column, Enter opens the task, M opens Move to, Shift with Left or Right moves it one column, N and Shift N go to tasks that need you, and F goes to the filters. With a pointer, drag a card onto a column; on a touch screen, hold the card for a moment first.";

export const boardHelpWithoutLetters =
  "On a card: arrow keys move between cards, Home and End go to the ends of a column, Enter opens the task, and Shift with Left or Right moves it one column. Single-key shortcuts are off in Settings. Use the Move to button. With a pointer, drag a card onto a column; on a touch screen, hold the card for a moment first.";
