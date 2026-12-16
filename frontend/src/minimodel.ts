import type { ConnectionState } from "./connection.ts";
import { byAttention, deskLine, loadingText, stateWord, type Desk, type FloorView, type StateKind } from "./floormodel.ts";
import type { Look } from "./voxel.js";
import { hrefOf } from "./router.ts";

export type MiniMessage = { kind: "open"; href: string } | { kind: "hide" } | { kind: "size"; width: number; height: number };

export const messageText = (message: MiniMessage): string => {
  switch (message.kind) {
    case "hide":
      return "scv:hide";
    case "size":
      return `scv:size ${message.width} ${message.height}`;
    case "open":
      return `scv:open ${message.href}`;
  }
};

export type Tile = { id: string; name: string; role: string; look: Look; state: StateKind; word: string; line: string; href: string };

const lineOfDesk = (desk: Desk): string => {
  if (desk.state.kind === "working" && desk.doingNow !== "") return desk.doingNow;
  if (desk.state.kind === "working" && desk.activity.length > 0) return desk.activity.map((part) => part.text).join("");
  return deskLine(desk);
};

export const tilesOf = (view: FloorView): Tile[] =>
  byAttention(view).flatMap((group) =>
    group.desks.map((desk) => ({ id: desk.personaId, name: desk.name, role: desk.role, look: desk.look, state: desk.state.kind, word: stateWord(desk.state), line: lineOfDesk(desk), href: hrefOf.persona(desk.personaId) })),
  );

export const TILE_WIDTH = 124;
export const TILE_HEIGHT = 120;
export const GAP = 8;
export const PADDING = 12;
export const HEADER_HEIGHT = 52;
export const MAX_HEIGHT = 500;

export type Grid = { columns: number; rows: number; width: number; height: number; scrolls: boolean };

export function gridOf(count: number): Grid {
  const columns = Math.min(4, Math.max(3, Math.ceil(count / 3)));
  const rows = Math.max(1, Math.ceil(count / columns));
  const width = columns * TILE_WIDTH + (columns - 1) * GAP + 2 * PADDING;
  const wanted = HEADER_HEIGHT + rows * TILE_HEIGHT + (rows - 1) * GAP + 2 * PADDING;
  return { columns, rows, width, height: Math.min(wanted, MAX_HEIGHT), scrolls: wanted > MAX_HEIGHT };
}

export const earliest = (times: readonly (number | null)[]): number | null => {
  const due = times.filter((at): at is number => at !== null);
  return due.length === 0 ? null : Math.min(...due);
};

export const quietNote = (connection: ConnectionState, loaded: boolean): string => (!loaded || connection !== "live" ? loadingText(connection) : "");
