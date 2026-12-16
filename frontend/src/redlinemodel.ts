import type { TaskKind } from "./api.ts";
import { parseDiff, type DiffLine, type FileDiff, type FileStatus } from "./diffparse.ts";
import { diffTokens, tokenize, trimmedCells, WORD_CELLS, type Piece } from "./worddiff.ts";

export type DiffMode = "redline" | "plain";
export type DiffText = { text: string; truncated: boolean };
type RowChange = "none" | "added" | "removed" | "changed";
export type RedlineRow = { change: RowChange; pieces: Piece[]; note: string };
export type RedlineBlock = { kind: "rows"; rows: RedlineRow[] } | { kind: "gap"; hidden: number };
export type RedlineFile = { path: string; status: FileStatus; blocks: RedlineBlock[]; coarse: boolean };

export const ROWS_LIMIT = 5000;
export const CHANGED_LINES_LIMIT = 3000;
const FILE_CELLS_BUDGET = 4_000_000;
const MIN_SHARED_SHARE = 0.3;

export const defaultDiffMode = (kind: TaskKind): DiffMode => (kind === "document" || kind === "research" ? "redline" : "plain");

const wholeRow = (change: "added" | "removed", text: string): RedlineRow => ({ change, pieces: text === "" ? [] : [{ mark: change === "added" ? "add" : "del", text }], note: "" });

const plainRow = (text: string): RedlineRow => ({ change: "none", pieces: text === "" ? [] : [{ mark: "same", text }], note: "" });

function endNote(gone: DiffLine, came: DiffLine): string {
  if (gone.noEol === came.noEol) return "";
  return came.noEol ? "The final newline was removed." : "A final newline was added.";
}

function sharedShare(pieces: Piece[]): number {
  let shared = 0;
  let before = 0;
  let after = 0;
  for (const piece of pieces) {
    if (piece.mark !== "add") before += piece.text.length;
    if (piece.mark !== "del") after += piece.text.length;
    if (piece.mark === "same") shared += piece.text.length;
  }
  const shorter = Math.min(before, after);
  return shorter === 0 ? 1 : shared / shorter;
}

type Budget = { cells: number; coarse: boolean };

function pairRows(gone: DiffLine[], came: DiffLine[], budget: Budget, wordLevel: boolean, rows: RedlineRow[]) {
  const together = Math.min(gone.length, came.length);
  for (let at = 0; at < together; at++) {
    const old = gone[at];
    const fresh = came[at];
    let pieces: Piece[] | null = null;
    if (old.text === fresh.text) pieces = old.text === "" ? [] : [{ mark: "same", text: old.text }];
    else if (wordLevel) {
      const oldTokens = tokenize(old.text);
      const newTokens = tokenize(fresh.text);
      const cells = trimmedCells(oldTokens, newTokens);
      if (cells <= Math.min(WORD_CELLS, budget.cells)) {
        budget.cells -= cells;
        pieces = diffTokens(oldTokens, newTokens, WORD_CELLS);
      }
    }
    if (pieces === null) {
      budget.coarse = true;
      rows.push(wholeRow("removed", old.text), wholeRow("added", fresh.text));
    } else if (old.text === fresh.text) {
      const note = endNote(old, fresh);
      rows.push({ change: note === "" ? "none" : "changed", pieces, note });
    } else if (sharedShare(pieces) < MIN_SHARED_SHARE) {
      rows.push(wholeRow("removed", old.text), wholeRow("added", fresh.text));
    } else rows.push({ change: "changed", pieces, note: "" });
  }
  for (let at = together; at < gone.length; at++) rows.push(wholeRow("removed", gone[at].text));
  for (let at = together; at < came.length; at++) rows.push(wholeRow("added", came[at].text));
}

function rowsOfHunk(lines: DiffLine[], budget: Budget, wordLevel: boolean, plain: boolean): RedlineRow[] {
  const rows: RedlineRow[] = [];
  let at = 0;
  while (at < lines.length) {
    if (plain || lines[at].kind === "context") {
      rows.push(plainRow(lines[at].text));
      at++;
      continue;
    }
    const gone: DiffLine[] = [];
    const came: DiffLine[] = [];
    while (at < lines.length && lines[at].kind !== "context") {
      (lines[at].kind === "del" ? gone : came).push(lines[at]);
      at++;
    }
    pairRows(gone, came, budget, wordLevel, rows);
  }
  return rows;
}

function redlineFile(file: FileDiff): RedlineFile {
  let changedLines = 0;
  for (const hunk of file.hunks) for (const line of hunk.lines) if (line.kind !== "context") changedLines++;
  const budget: Budget = { cells: FILE_CELLS_BUDGET, coarse: changedLines > CHANGED_LINES_LIMIT };
  const blocks: RedlineBlock[] = [];
  let shownUntil = 1;
  for (const hunk of file.hunks) {
    const hidden = hunk.newStart - shownUntil;
    if (hidden > 0) blocks.push({ kind: "gap", hidden });
    blocks.push({ kind: "rows", rows: rowsOfHunk(hunk.lines, budget, !budget.coarse, file.status === "added") });
    let newSide = 0;
    for (const line of hunk.lines) if (line.kind !== "del") newSide++;
    shownUntil = hunk.newStart + newSide;
  }
  return { path: file.path, status: file.status, blocks, coarse: file.status === "added" ? false : budget.coarse };
}

export function redlineOf(text: string, truncated: boolean): RedlineFile[] | null {
  const files = parseDiff(text);
  if (truncated && files.length > 0 && files[files.length - 1].hunks.length === 0) files.pop();
  let lines = 0;
  for (const file of files) for (const hunk of file.hunks) lines += hunk.lines.length;
  if (lines > ROWS_LIMIT) return null;
  return files.map(redlineFile);
}
