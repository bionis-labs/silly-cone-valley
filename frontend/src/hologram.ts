import type { Task } from "./api.ts";
import { FIGURE_FRAME_MS } from "./floorpose.ts";
import { pixelIcons } from "./pixelart.ts";
import type { Pose } from "./voxel.js";

export const HOLOGRAM_DELAY_MS = 180;
export const HOLOGRAM_FRAME_MS = FIGURE_FRAME_MS;

const extraGlyphs = {
  search: ["............", "...####.....", "..#....#....", ".#......#...", ".#......#...", ".#......#...", "..#....#....", "...####.....", "......###...", ".......###..", "........###.", "............"],
  sleep: ["............", ".######.....", "....#.......", "...#........", "..#.........", ".######.....", "........####", ".........##.", "........##..", "........####", "............", "............"],
} as const;

export const glyphRows = { ...pixelIcons, ...extraGlyphs };
export type Glyph = keyof typeof glyphRows;

export type Hologram = { frames: readonly [Pose, Pose]; glyph: Glyph; person: boolean };

type Subject = Pick<Task, "kind" | "state" | "persona_id" | "owner">;

const kindGlyph = (kind: Task["kind"]): Glyph => (kind === "research" ? "knowledge" : kind === "document" ? "records" : "monitor");

const activeFrames = (kind: Task["kind"]): readonly [Pose, Pose] => (kind === "research" ? ["work0", "still"] : ["work0", "work1"]);

export function hologramOf(task: Subject): Hologram {
  const person = Boolean(task.persona_id || task.owner);
  const glyph = kindGlyph(task.kind);
  const shown = (frames: readonly [Pose, Pose], withGlyph: Glyph = glyph): Hologram => ({ frames, glyph: withGlyph, person });
  switch (task.state) {
    case "active":
      return shown(activeFrames(task.kind));
    case "verifying":
      return shown(["still", "work1"], "search");
    case "changes_requested":
      return shown(["wave0", "wave1"], "alert");
    case "frozen":
      return shown(["freeze", "freeze"], "alert");
    case "verified":
    case "done":
      return shown(["done0", "done1"], "check");
    case "ready":
      return task.persona_id ? shown(["still", "still"]) : shown(["sleep", "sleep"], "sleep");
    case "deferred":
    case "cancelled":
      return shown(["sleep", "sleep"], "sleep");
    default:
      return shown(["still", "still"]);
  }
}

export const hologramAllowed = (motion: boolean, pointerType: string): boolean => motion && pointerType === "mouse";
