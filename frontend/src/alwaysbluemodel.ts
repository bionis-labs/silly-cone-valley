import type { AlwaysBlueBoard, AlwaysBlueStanding } from "./api.ts";

export const SHOWN = 10;
export const EMPTY_TEXT = "Nobody has played Always Blue yet.";
export const UNREAD_TEXT = "The board could not be read.";
export const LOADING_TEXT = "Loading the board.";
export const RULE_TEXT = "One player throws until the first yellow and the others chant. Best is the most blue throws a player made as the thrower in one game.";
export const CAPTION = "Always Blue, ranked by best game";

export type BoardRow = { rank: number; id: string; name: string; best: number };
export type BoardText = { empty: boolean; summary: string; rows: BoardRow[]; more: number };

const count = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`;

export function boardText(board: AlwaysBlueBoard | null, names: ReadonlyMap<string, string>, failed = false): BoardText {
  if (board === null) return { empty: true, summary: failed ? UNREAD_TEXT : LOADING_TEXT, rows: [], more: 0 };
  const { office, ranking } = board;
  if (office.games === 0) return { empty: true, summary: EMPTY_TEXT, rows: [], more: 0 };
  const nameOf = (id: string): string => names.get(id) ?? id;
  return {
    empty: false,
    summary: "",
    rows: ranking.slice(0, SHOWN).map((standing, i) => ({ rank: i + 1, id: standing.persona, name: nameOf(standing.persona), best: standing.best })),
    more: Math.max(0, ranking.length - SHOWN),
  };
}

export const standingText = (standing: AlwaysBlueStanding): string => `Always Blue: best game ${count(standing.best, "blue throw", "blue throws")}, ${count(standing.games, "game", "games")}`;

export const moreText = (more: number): string => `and ${count(more, "more player", "more players")}`;
