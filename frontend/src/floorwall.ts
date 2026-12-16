import type { Task } from "./api.ts";
import { groupByStage, stages, type Stage } from "./board.ts";
import type { Pack } from "./pack.ts";

export const WALL_CAP = 60;

export type WallStage = Exclude<Stage, "off">;
export type WallNote = { id: string; stage: WallStage };
export type WallCount = { stage: WallStage; title: string; count: number };
export type WallView = { counts: WallCount[]; notes: WallNote[]; more: number; total: number };
export type Board = { left: number; x0: number; width: number; top: number; height: number };
export type Placed = { x: number; w: number; top: number; h: number; stage: WallStage };

const columns = stages.filter((column): column is { id: WallStage; title: string; empty: string } => column.id !== "off");

export const NOTE_COLOURS: Record<WallStage, string> = {
  plan: "#c5c9d6",
  ready: "#7ad6ff",
  working: "#ffd24a",
  checking: "#ff9ec4",
  changes: "#ff8a4a",
  push: "#b79bff",
  done: "#8fdc7a",
};

export const WALL_GLYPH = "M2.4 3h11.2v8.4H2.4zM5 5.4h2.2M8.8 5.4h2.2M5 8.2h2.2M8.8 8.2h2.2M5.4 13.6h5.2";

export const emptyWall: WallView = { counts: columns.map(({ id, title }) => ({ stage: id, title, count: 0 })), notes: [], more: 0, total: 0 };

type Aged = { id: string; at: number };

const older = (a: Aged, b: Aged): number => (a.at !== b.at ? (a.at < b.at ? -1 : 1) : a.id < b.id ? -1 : a.id > b.id ? 1 : 0);

const agedOf = (task: Task): Aged => {
  const at = Date.parse(task.state_since);
  return { id: task.id, at: Number.isNaN(at) ? Number.POSITIVE_INFINITY : at };
};

export function quotasOf(sizes: number[], cap: number): number[] {
  const shares = sizes.map(() => 0);
  let left = cap;
  for (let moved = true; moved && left > 0; ) {
    moved = false;
    for (let i = 0; i < sizes.length && left > 0; i++) {
      if (shares[i] >= sizes[i]) continue;
      shares[i] += 1;
      left -= 1;
      moved = true;
    }
  }
  return shares;
}

export function wallOf(tasks: Task[]): WallView {
  const groups = groupByStage(tasks);
  const sorted = columns.map(({ id }) => groups[id].map(agedOf).sort(older));
  const shares = quotasOf(sorted.map((group) => group.length), WALL_CAP);
  const notes = columns.flatMap(({ id }, i) => sorted[i].slice(0, shares[i]).map((aged): WallNote => ({ id: aged.id, stage: id })));
  const total = sorted.reduce((sum, group) => sum + group.length, 0);
  return { counts: columns.map(({ id, title }, i) => ({ stage: id, title, count: sorted[i].length })), notes, more: total - notes.length, total };
}

export const taskCount = (total: number): string => (total === 0 ? "No tasks" : total === 1 ? "1 task" : `${total} tasks`);

const wording = (count: WallCount): string => `${count.count} ${count.title.toLowerCase()}`;

export function wallLabel(view: WallView): string {
  const parts = view.counts.filter((count) => count.count > 0).map(wording);
  return parts.length === 0 ? "Task wall: no tasks" : `Task wall: ${taskCount(view.total)}, ${parts.join(", ")}`;
}

export const wallMore = (view: WallView): string => (view.more === 0 ? "" : `+${view.more} more are not drawn on the wall`);

const TIERS = [
  { max: 14, cols: 7, rows: 2 },
  { max: 30, cols: 10, rows: 3 },
  { max: WALL_CAP, cols: 20, rows: 3 },
];

export const gridOf = (count: number): { cols: number; rows: number } => TIERS.find((tier) => count <= tier.max) ?? TIERS[TIERS.length - 1];

const PAD_X = 0.3;
const AREA_TOP = 8.2;
const AREA_HEIGHT = 4.6;

export function boardOf(pack: Pack): Board | null {
  const room = pack.rooms.find((candidate) => candidate.id === "office");
  return room === undefined ? null : { left: room.rect.x, x0: room.rect.x + 2.1, width: 4.8, top: 8.6, height: 6.2 };
}

export function placeNotes(board: Board, notes: WallNote[]): Placed[] {
  const { cols, rows } = gridOf(notes.length);
  const pitchX = (board.width - 2 * PAD_X) / cols;
  const pitchZ = AREA_HEIGHT / rows;
  return notes.map((note, i) => ({ x: board.x0 + PAD_X + (i % cols) * pitchX, w: pitchX * 0.72, top: AREA_TOP - Math.floor(i / cols) * pitchZ, h: pitchZ * 0.8, stage: note.stage }));
}

export const wallAnchor = (board: Board): [number, number, number] => [board.x0 + board.width / 2, 0, board.top];
