import { h } from "./dom.ts";
import type { StateKind } from "./floormodel.ts";
import { lookOfPersona, showPack, type Pack } from "./pack.ts";
import type { Look, Pose, VoxelModel } from "./voxel.js";
import { bustTop, charVox } from "./voxel.js";

export type BustSize = "sm" | "md" | "xl";
export type BustState = "working" | "idle" | "waiting" | "done";
export type BustCells = (string | null)[][];
export type Painter = { fillStyle: CanvasRenderingContext2D["fillStyle"]; fillRect: (x: number, y: number, width: number, height: number) => void };
export type Surface = { width: number; height: number; getContext: (kind: "2d") => Painter | null; toDataURL: () => string };

const pixelsPerVoxel: Record<BustSize, number> = { sm: 4, md: 6, xl: 8 };
const shoulders = 7;

export type BustView = { pose: Pose; from: number };
export const headAndShoulders: BustView = { pose: "work0", from: shoulders };
export const toTheWaist = (pose: Pose): BustView => ({ pose, from: 3 });

export function frontView(model: VoxelModel, from: number, to: number): BustCells {
  const rows: BustCells = [];
  for (let z = to; z >= from; z--) {
    rows.push(
      Array.from({ length: model.wd }, (_, x) => {
        for (let y = model.dd - 1; y >= 0; y--) if (model.vox[z][y][x]) return model.vox[z][y][x];
        return null;
      }),
    );
  }
  return rows;
}

export function bustCells(look: Look, { pose, from }: BustView = headAndShoulders): BustCells {
  return frontView(charVox(look, pose, pose.endsWith("1") ? 1 : 0), from, bustTop(charVox(look, "work0", 0)));
}

export function paintBust(cells: BustCells, px: number, painter: Painter) {
  cells.forEach((row, y) =>
    row.forEach((colour, x) => {
      if (colour === null) return;
      painter.fillStyle = colour;
      painter.fillRect(x * px, y * px, px, px);
    }),
  );
}

const urls = new Map<string, string>();

const newCanvas = (): Surface => document.createElement("canvas");

export function bustUrl(look: Look, size: BustSize, make: () => Surface = newCanvas, remember = true, view: BustView = headAndShoulders): string | null {
  const px = pixelsPerVoxel[size];
  const key = `${px}${view.pose}${view.from}${JSON.stringify(look)}`;
  const known = remember ? urls.get(key) : undefined;
  if (known !== undefined) return known;
  const cells = bustCells(look, view);
  const surface = make();
  surface.width = (cells[0]?.length ?? 1) * px;
  surface.height = cells.length * px;
  const painter = surface.getContext?.("2d") ?? null;
  if (painter === null || surface.toDataURL === undefined) return null;
  paintBust(cells, px, painter);
  const url = surface.toDataURL();
  if (remember) urls.set(key, url);
  return url;
}

export function bust(look: Look, size: BustSize, state: BustState, remember = true, view: BustView = headAndShoulders): HTMLElement {
  const src = bustUrl(look, size, newCanvas, remember, view);
  return h("span", { class: size === "md" ? "bust" : `bust ${size}`, "data-state": state, "aria-hidden": "true" }, h("img", { alt: "", src: src ?? undefined }));
}

export const personaBust = (persona: { id: string; look?: Look }, size: BustSize, state: BustState, pack: Pack = showPack): HTMLElement => bust(lookOfPersona(pack, persona), size, state);

const ringOf: Record<StateKind, BustState> = {
  needs_you: "waiting",
  coned_off: "waiting",
  working: "working",
  in_war_room: "working",
  done: "done",
  in_review: "working",
  away: "idle",
  idle: "idle",
};

export const bustStateOf = (kind: StateKind): BustState => ringOf[kind];

export const personaRing = (thread: { live: boolean; turn_running: boolean }): BustState => (thread.live && thread.turn_running ? "working" : "idle");

export const portraitVisible = (thread: object | null, notFound: boolean): boolean => thread !== null && !notFound;
