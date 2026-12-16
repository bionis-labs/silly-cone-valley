import assert from "node:assert/strict";
import { test } from "node:test";

import type { AlwaysBlueBoard } from "./api.ts";
import { boardText, EMPTY_TEXT, LOADING_TEXT, moreText, SHOWN, UNREAD_TEXT } from "./alwaysbluemodel.ts";

const names = new Map([["a", "Ann"], ["b", "Bo"]]);
const board = (games: number, ranking: AlwaysBlueBoard["ranking"], longest: AlwaysBlueBoard["office"]["longest"] = null): AlwaysBlueBoard => ({ version: 1, office: { games, blue: 4, yellow: games, longest }, ranking });

test("no board yet is said as loading, and a failed read as unread, and no game as nobody has played", () => {
  assert.deepEqual(boardText(null, names), { empty: true, summary: LOADING_TEXT, rows: [], more: 0 });
  assert.deepEqual(boardText(null, names, true), { empty: true, summary: UNREAD_TEXT, rows: [], more: 0 });
  assert.deepEqual(boardText(board(0, []), names), { empty: true, summary: EMPTY_TEXT, rows: [], more: 0 });
  assert.equal(EMPTY_TEXT, "Nobody has played Always Blue yet.");
});

test("a played board has no summary sentence and rows of rank, name and best only, whoever else was in the game", () => {
  const text = boardText(board(1, [{ persona: "a", best: 3, games: 1, blue: 3, yellow: 0 }], { streak: 3, players: ["a", "b", "x"], at: "2026-12-03T10:00:00Z" }), names);
  assert.equal(text.summary, "");
  assert.deepEqual(Object.keys(text).sort(), ["empty", "more", "rows", "summary"]);
  assert.deepEqual(text.rows, [{ rank: 1, id: "a", name: "Ann", best: 3 }]);
});

test("rows keep the engine's order, are numbered from one, and are cut at the shown count with the rest counted", () => {
  const ranking = Array.from({ length: SHOWN + 2 }, (_, i) => ({ persona: `p${i}`, best: 50 - i, games: 1, blue: 0, yellow: 1 }));
  const text = boardText(board(5, ranking), names);
  assert.equal(text.rows.length, SHOWN);
  assert.deepEqual(text.rows.map((row) => row.rank), Array.from({ length: SHOWN }, (_, i) => i + 1));
  assert.equal(text.rows[0].name, "p0", "an unknown id is shown as it is");
  assert.equal(text.more, 2);
  assert.equal(moreText(1), "and 1 more player");
  assert.equal(moreText(2), "and 2 more players");
});
