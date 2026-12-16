import { HEART } from "./floorpet.ts";
import { INK } from "./floorpaint.ts";

export function paintHeart(ctx: CanvasRenderingContext2D, x: number, y: number, size: number) {
  const half = size * 0.5;
  ctx.save();
  ctx.fillStyle = HEART;
  ctx.strokeStyle = INK;
  ctx.lineWidth = Math.max(1, size * 0.12);
  ctx.lineJoin = "round";
  ctx.beginPath();
  ctx.moveTo(x, y + half * 0.9);
  ctx.bezierCurveTo(x - half * 1.6, y - half * 0.1, x - half * 0.7, y - half * 1.2, x, y - half * 0.35);
  ctx.bezierCurveTo(x + half * 0.7, y - half * 1.2, x + half * 1.6, y - half * 0.1, x, y + half * 0.9);
  ctx.closePath();
  ctx.fill();
  ctx.stroke();
  ctx.restore();
}
