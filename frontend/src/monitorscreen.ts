import { lighten, mix } from "./colour.ts";
import { INK } from "./floorpaint.ts";
import { CELL_COLUMNS, CELL_ROWS, cellsOf, GLYPH_ROWS } from "./monitorfont.ts";
import type { Row, RowKind } from "./monitormodel.ts";
import type { Pack } from "./pack.ts";

export const SCREEN_WIDTH = 560;
export const SCREEN_HEIGHT = 340;
export const BEZEL = 10;
export const SCALE = 2;
export const IDLE_TEXT = "No changes yet";

const SCREEN = "#0b1020";
const MORE_MARK = "...";
const GLYPH_HEIGHT = GLYPH_ROWS * SCALE;

export type ScreenTones = { background: string; bezel: string; ink: Record<RowKind, string>; wash: Partial<Record<RowKind, string>> };

export function tonesOf(pack: Pack): ScreenTones {
  const { working, needs, done, idle } = pack.art.tones;
  const context = lighten(idle.night, 0.4);
  return {
    background: SCREEN,
    bezel: INK,
    ink: { root: lighten(working.night, 0.5), file: lighten(working.night, 0.7), hunk: working.night, add: done.night, remove: needs.night, context, more: idle.night },
    wash: { add: mix(SCREEN, done.night, 0.16), remove: mix(SCREEN, needs.night, 0.16), file: mix(SCREEN, working.night, 0.22) },
  };
}

export const columnsOf = (): number => Math.floor((SCREEN_WIDTH - BEZEL * 2) / (CELL_COLUMNS * SCALE));

export const rowsFit = (): number => Math.floor((SCREEN_HEIGHT - BEZEL * 2) / (CELL_ROWS * SCALE));

function paintText(ctx: CanvasRenderingContext2D, text: string, x: number, y: number, colour: string, limit: number): number {
  ctx.fillStyle = colour;
  let column = 0;
  for (const character of text) {
    if (column >= limit) break;
    const cells = cellsOf(character);
    for (let row = 0; row < cells.length; row++)
      for (let across = 0; across < cells[row].length; across++) if (cells[row][across]) ctx.fillRect(x + (column * CELL_COLUMNS + across) * SCALE, y + row * SCALE, SCALE, SCALE);
    column++;
  }
  return column;
}

export type Scene = { rows: Row[]; offset: number };

export function paintScreen(ctx: CanvasRenderingContext2D, tones: ScreenTones, scene: Scene, dpr: number): void {
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.imageSmoothingEnabled = false;
  ctx.fillStyle = tones.bezel;
  ctx.fillRect(0, 0, SCREEN_WIDTH, SCREEN_HEIGHT);
  const left = BEZEL;
  const top = BEZEL;
  const width = SCREEN_WIDTH - BEZEL * 2;
  const height = SCREEN_HEIGHT - BEZEL * 2;
  ctx.fillStyle = tones.background;
  ctx.fillRect(left, top, width, height);
  const columns = columnsOf();
  if (scene.rows.length === 0) {
    const x = left + CELL_COLUMNS * SCALE * 2;
    const y = top + CELL_ROWS * SCALE * 2;
    const written = paintText(ctx, IDLE_TEXT, x, y, tones.ink.context, columns);
    ctx.fillStyle = tones.ink.hunk;
    ctx.fillRect(x + written * CELL_COLUMNS * SCALE, y, (CELL_COLUMNS - 1) * SCALE, GLYPH_HEIGHT);
    return;
  }
  ctx.save();
  ctx.beginPath();
  ctx.rect(left, top, width, height);
  ctx.clip();
  const rowHeight = CELL_ROWS * SCALE;
  const first = Math.floor(scene.offset);
  const shift = Math.round((scene.offset - first) * rowHeight);
  for (let index = first; index < Math.min(scene.rows.length, first + rowsFit() + 1); index++) {
    const row = scene.rows[index];
    const y = top + (index - first) * rowHeight - shift;
    const wash = tones.wash[row.kind];
    if (wash !== undefined) {
      ctx.fillStyle = wash;
      ctx.fillRect(left, y, width, rowHeight);
    }
    const prefix = row.kind === "add" ? "+ " : row.kind === "remove" ? "- " : row.kind === "context" ? "  " : row.kind === "hunk" ? "@ " : "";
    const text = row.kind === "more" ? MORE_MARK : prefix + row.text;
    const x = left + CELL_COLUMNS * SCALE;
    const written = paintText(ctx, text, x, y, tones.ink[row.kind], row.stat === undefined ? columns - 2 : columns - 2 - row.stat.length - 1);
    if (row.stat !== undefined) paintText(ctx, row.stat, x + Math.max(written + 1, columns - 2 - row.stat.length) * CELL_COLUMNS * SCALE, y, tones.ink.context, columns);
  }
  ctx.restore();
}
