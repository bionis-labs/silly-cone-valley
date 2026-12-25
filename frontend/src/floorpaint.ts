import { rgba } from "./colour.ts";

export class NoContextError extends Error {}

export type MakeCanvas = (width: number, height: number) => HTMLCanvasElement;

export const TAPE = "#ffc857";
export const INK = "#1c2030";

export const sleepInk = (night: boolean): string => (night ? "#aab6d8" : "#566b85");

export function canvasKit(make: MakeCanvas) {
  return {
    surface: (width: number, height: number): HTMLCanvasElement => make(Math.max(1, Math.ceil(width)), Math.max(1, Math.ceil(height))),
    context(canvas: HTMLCanvasElement): CanvasRenderingContext2D {
      const ctx = canvas.getContext("2d");
      if (ctx === null) throw new NoContextError("no 2D canvas");
      return ctx;
    },
  };
}

export function paintGlow(ctx: CanvasRenderingContext2D, colour: string): void {
  const gradient = ctx.createRadialGradient(32, 32, 0, 32, 32, 32);
  gradient.addColorStop(0, rgba(colour, 1));
  gradient.addColorStop(0.35, rgba(colour, 0.35));
  gradient.addColorStop(1, rgba(colour, 0));
  ctx.fillStyle = gradient;
  ctx.fillRect(0, 0, 64, 64);
}

export function markBox(headX: number, headY: number, scale: number, away = false): { x: number; y: number; w: number; h: number } {
  return { x: headX + scale * (away ? -0.4 : 0.45), y: headY - scale * 0.55, w: scale * 0.8, h: scale * 0.7 };
}

export function speechBubble(ctx: CanvasRenderingContext2D, colour: string, bx: number, by: number, width: number, height: number): void {
  ctx.save();
  ctx.shadowColor = "rgba(0,0,0,0.4)";
  ctx.shadowBlur = 5;
  ctx.shadowOffsetY = 2;
  ctx.fillStyle = "#ffffff";
  ctx.beginPath();
  ctx.moveTo(bx, by);
  ctx.lineTo(bx + width, by);
  ctx.lineTo(bx + width, by + height);
  ctx.lineTo(bx + width * 0.34, by + height);
  ctx.lineTo(bx + width * 0.1, by + height * 1.3);
  ctx.lineTo(bx + width * 0.16, by + height);
  ctx.lineTo(bx, by + height);
  ctx.closePath();
  ctx.fill();
  ctx.restore();
  ctx.fillStyle = colour;
  ctx.fillRect(bx + width * 0.44, by + height * 0.16, width * 0.12, height * 0.4);
  ctx.fillRect(bx + width * 0.44, by + height * 0.68, width * 0.12, height * 0.14);
}
