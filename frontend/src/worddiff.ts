type Mark = "same" | "add" | "del";
export type Piece = { mark: Mark; text: string };

export const WORD_CELLS = 250_000;

const tokenPattern = /\s+|[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}]|[\p{L}\p{M}\p{N}_]+|[^\s\p{L}\p{M}\p{N}_]/gu;

export function tokenize(text: string): string[] {
  return text.match(tokenPattern) ?? [];
}

function sharedEnds(before: readonly string[], after: readonly string[]): { head: number; tail: number } {
  let head = 0;
  while (head < before.length && head < after.length && before[head] === after[head]) head++;
  let tail = 0;
  while (tail < before.length - head && tail < after.length - head && before[before.length - 1 - tail] === after[after.length - 1 - tail]) tail++;
  return { head, tail };
}

export function trimmedCells(before: readonly string[], after: readonly string[]): number {
  const { head, tail } = sharedEnds(before, after);
  return (before.length - head - tail + 1) * (after.length - head - tail + 1);
}

export function lcsOps(before: readonly string[], after: readonly string[], maxCells: number): Mark[] | null {
  const { head, tail } = sharedEnds(before, after);
  const rows = before.length - head - tail;
  const columns = after.length - head - tail;
  if ((rows + 1) * (columns + 1) > maxCells) return null;
  const width = columns + 1;
  const length = new Uint32Array((rows + 1) * width);
  for (let i = rows - 1; i >= 0; i--) {
    for (let j = columns - 1; j >= 0; j--) {
      length[i * width + j] = before[head + i] === after[head + j] ? length[(i + 1) * width + j + 1] + 1 : Math.max(length[(i + 1) * width + j], length[i * width + j + 1]);
    }
  }
  const ops: Mark[] = new Array<Mark>(head).fill("same");
  let i = 0;
  let j = 0;
  while (i < rows || j < columns) {
    if (i < rows && j < columns && before[head + i] === after[head + j]) {
      ops.push("same");
      i++;
      j++;
    } else if (j >= columns || (i < rows && length[(i + 1) * width + j] >= length[i * width + j + 1])) {
      ops.push("del");
      i++;
    } else {
      ops.push("add");
      j++;
    }
  }
  for (let k = 0; k < tail; k++) ops.push("same");
  return ops;
}

const isSpace = (text: string) => /^\s+$/.test(text);

function tidy(raw: Piece[]): Piece[] {
  const out: Piece[] = [];
  let gone = "";
  let came = "";
  const flush = () => {
    if (gone !== "") out.push({ mark: "del", text: gone });
    if (came !== "") out.push({ mark: "add", text: came });
    gone = "";
    came = "";
  };
  raw.forEach((piece, at) => {
    if (piece.mark === "del") gone += piece.text;
    else if (piece.mark === "add") came += piece.text;
    else if ((gone !== "" || came !== "") && isSpace(piece.text) && raw[at + 1] !== undefined && raw[at + 1].mark !== "same") {
      gone += piece.text;
      came += piece.text;
    } else {
      flush();
      const last = out[out.length - 1];
      if (last?.mark === "same") last.text += piece.text;
      else out.push({ mark: "same", text: piece.text });
    }
  });
  flush();
  return out;
}

export function diffTokens(oldTokens: string[], newTokens: string[], maxCells = WORD_CELLS): Piece[] | null {
  const ops = lcsOps(oldTokens, newTokens, maxCells);
  if (ops === null) return null;
  let i = 0;
  let j = 0;
  const raw: Piece[] = ops.map((mark) => (mark === "add" ? { mark, text: newTokens[j++] } : mark === "del" ? { mark, text: oldTokens[i++] } : (j++, { mark, text: oldTokens[i++] })));
  return tidy(raw);
}

export function diffWords(before: string, after: string, maxCells = WORD_CELLS): Piece[] | null {
  if (before === after) return before === "" ? [] : [{ mark: "same", text: before }];
  return diffTokens(tokenize(before), tokenize(after), maxCells);
}

export const oldTextOf = (pieces: Piece[]) => pieces.filter((piece) => piece.mark !== "add").map((piece) => piece.text).join("");
export const newTextOf = (pieces: Piece[]) => pieces.filter((piece) => piece.mark !== "del").map((piece) => piece.text).join("");
