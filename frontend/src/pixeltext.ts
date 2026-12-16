import { CELL_COLUMNS, GLYPH_COLUMNS, GLYPH_ROWS, glyphOf } from "./monitorfont.ts";

export const textWidth = (text: string, scale: number): number => (text.length === 0 ? 0 : (text.length * CELL_COLUMNS - (CELL_COLUMNS - GLYPH_COLUMNS)) * scale);

export const textHeight = (scale: number): number => GLYPH_ROWS * scale;

const NEIGHBOURS: readonly [number, number][] = [
  [-1, -1],
  [0, -1],
  [1, -1],
  [-1, 0],
  [1, 0],
  [-1, 1],
  [0, 1],
  [1, 1],
];

function stamp(ctx: CanvasRenderingContext2D, text: string, left: number, top: number, scale: number) {
  [...text].forEach((character, at) => {
    const columns = glyphOf(character);
    for (let column = 0; column < GLYPH_COLUMNS; column++) {
      for (let row = 0; row < GLYPH_ROWS; row++) {
        if (((columns[column] >> row) & 1) === 0) continue;
        ctx.fillRect(left + (at * CELL_COLUMNS + column) * scale, top + row * scale, scale, scale);
      }
    }
  });
}

export function drawPixelText(ctx: CanvasRenderingContext2D, text: string, centreX: number, centreY: number, scale: number, fill: string, outline: string) {
  const left = Math.round(centreX - textWidth(text, scale) / 2);
  const top = Math.round(centreY - textHeight(scale) / 2);
  ctx.save();
  ctx.fillStyle = outline;
  for (const [dx, dy] of NEIGHBOURS) stamp(ctx, text, left + dx * scale, top + dy * scale, scale);
  ctx.fillStyle = fill;
  stamp(ctx, text, left, top, scale);
  ctx.restore();
}
