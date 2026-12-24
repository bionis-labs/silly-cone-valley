import type { ThreadItem } from "./api.ts";

export type MarkKind = "ask" | "room" | "share" | "owner" | "card" | "compaction" | "run" | "reply";

export const TICK_PX = 2;
export const MIN_MARKER_PX = 12;

const priority: readonly MarkKind[] = ["ask", "room", "share", "owner", "card", "compaction", "run", "reply"];

export function markKindOf(kind: ThreadItem["kind"]): MarkKind {
  switch (kind) {
    case "ask":
      return "ask";
    case "room":
      return "room";
    case "share":
      return "share";
    case "owner":
    case "queued":
      return "owner";
    case "goal":
    case "task":
    case "schedule":
    case "schedule_notice":
      return "card";
    case "compaction":
      return "compaction";
    case "persona":
      return "reply";
  }
}

export type Placed = { kind: ThreadItem["kind"]; runId: string; top: number };

export type Mark = { kind: MarkKind; top: number };

export function marksOf(placed: readonly Placed[]): Mark[] {
  const marks: Mark[] = [];
  let run = "";
  for (const item of placed) {
    if (item.runId !== "") {
      if (run !== "" && item.runId !== run) marks.push({ kind: "run", top: item.top });
      run = item.runId;
    }
    marks.push({ kind: markKindOf(item.kind), top: item.top });
  }
  return marks;
}

export type Tick = { kind: MarkKind; y: number; count: number };

const strongest = (a: MarkKind, b: MarkKind): MarkKind => (priority.indexOf(a) <= priority.indexOf(b) ? a : b);

export function ticksOf(marks: readonly Mark[], content: number, track: number): Tick[] {
  if (content <= 0 || track <= 0) return [];
  const slots = new Map<number, Tick>();
  const last = Math.max(0, Math.floor((track - TICK_PX) / TICK_PX));
  for (const mark of marks) {
    const slot = Math.min(last, Math.max(0, Math.floor(((mark.top / content) * track) / TICK_PX)));
    const there = slots.get(slot);
    slots.set(slot, there === undefined ? { kind: mark.kind, y: slot * TICK_PX, count: 1 } : { ...there, kind: strongest(there.kind, mark.kind), count: there.count + 1 });
  }
  return [...slots.values()].sort((a, b) => a.y - b.y);
}

export type Scroll = { content: number; view: number; top: number };

export type Marker = { top: number; height: number };

export function markerOf(scroll: Scroll, track: number): Marker | null {
  const range = scroll.content - scroll.view;
  if (track <= 0 || scroll.view <= 0 || range <= 0) return null;
  const height = Math.min(track, Math.max(MIN_MARKER_PX, (track * scroll.view) / scroll.content));
  const share = Math.min(1, Math.max(0, scroll.top / range));
  return { top: (track - height) * share, height };
}

export function grabOf(y: number, scroll: Scroll, track: number): number {
  const marker = markerOf(scroll, track);
  if (marker === null) return 0;
  return y >= marker.top && y <= marker.top + marker.height ? y - marker.top : marker.height / 2;
}

export function scrollAt(y: number, grab: number, scroll: Scroll, track: number): number {
  const marker = markerOf(scroll, track);
  if (marker === null) return 0;
  const travel = track - marker.height;
  if (travel <= 0) return 0;
  const share = Math.min(1, Math.max(0, (y - grab) / travel));
  return Math.round(share * (scroll.content - scroll.view));
}
