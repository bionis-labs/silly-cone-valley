import type { Surface } from "../bust.ts";
import type { TestElement } from "./testdom.ts";

export type Rect = { fill: string; x: number; y: number; width: number; height: number };
export type DrawnCanvas = Surface & { rects: Rect[]; hash: () => string };

function fnv1a(text: string): string {
  let hash = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) hash = Math.imul(hash ^ text.charCodeAt(i), 0x01000193) >>> 0;
  return hash.toString(16).padStart(8, "0");
}

export function drawnCanvas(): DrawnCanvas {
  const rects: Rect[] = [];
  const painter = {
    fillStyle: "",
    fillRect(x: number, y: number, width: number, height: number) {
      rects.push({ fill: painter.fillStyle, x, y, width, height });
    },
  };
  const hash = () => fnv1a(JSON.stringify([rects, canvas.width, canvas.height]));
  const canvas: DrawnCanvas = {
    width: 0,
    height: 0,
    rects,
    hash,
    getContext: () => painter,
    toDataURL: () => `data:image/png;base64,${canvas.width}x${canvas.height}-${hash()}`,
  };
  return canvas;
}

export function withCanvases(document: { createElement: (tag: string) => TestElement }, made: DrawnCanvas[] = []) {
  const original = document.createElement;
  document.createElement = (tag: string) => {
    if (tag !== "canvas") return original(tag);
    const canvas = drawnCanvas();
    made.push(canvas);
    return canvas as unknown as TestElement;
  };
  return () => {
    document.createElement = original;
  };
}
