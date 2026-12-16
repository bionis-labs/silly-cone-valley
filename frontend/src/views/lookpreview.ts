import { h } from "../dom.ts";
import { createShot } from "../floorcloseup.ts";
import { createDrawer } from "../floordraw.ts";
import { LIFT_RATIO } from "../floorscene.ts";
import { tintOf } from "../floortint.ts";
import type { MakeCanvas } from "../floorpaint.ts";
import { showPack } from "../pack.ts";
import { nightOn, sitePrefs } from "../prefs.ts";
import type { Look } from "../voxel.js";
import { quarterOf } from "../voxelturn.ts";

const FIGURE = { width: 200, height: 240 };
const DIORAMA = { width: 304, height: 228 };
const QUARTER = Math.PI / 2;
const DRAG_PER_QUARTER = 90;

export const turnWord = (turns: number): string => ["Front", "Turned 90 degrees", "Turned 180 degrees", "Turned 270 degrees"][quarterOf(turns)];

const browserCanvas: MakeCanvas = (width, height) => {
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  return canvas;
};

export type LookPreview = { node: HTMLElement; set: (look: Look) => void; stop: () => void };

export function createLookPreview(make: MakeCanvas = browserCanvas): LookPreview {
  const ratio = () => Math.min(window.devicePixelRatio || 1, 2);
  let figureCanvas!: HTMLCanvasElement;
  let dioramaCanvas!: HTMLCanvasElement;
  const turnLeft = h("button", { type: "button", class: "look-turn", id: "look-turn-left", "aria-label": "Turn the figure left" }, "Turn left");
  const turnRight = h("button", { type: "button", class: "look-turn", id: "look-turn-right", "aria-label": "Turn the figure right" }, "Turn right");
  const facing = h("p", { class: "hint", id: "look-facing", role: "status" });
  const turnerBox = h("div", { class: "look-turner-box" }, h("div", { class: "look-turn-row" }, turnLeft, turnRight), facing);
  const node = h("div", { class: "look-stage" }, turnerBox);
  const drawer = createDrawer(make);
  const shot = createShot(make);
  let look: Look | null = null;
  let heading = 0;
  let broken = false;
  let ready = false;

  function mount() {
    if (ready) return;
    figureCanvas = h("canvas", { class: "look-turner", "aria-hidden": "true" });
    dioramaCanvas = h("canvas", { class: "look-diorama", "aria-hidden": "true" });
    figureCanvas.addEventListener("pointerdown", (event) => {
      dragFrom = event.clientX;
      figureCanvas.setPointerCapture?.(event.pointerId);
    });
    figureCanvas.addEventListener("pointermove", (event) => {
      if (dragFrom === null) return;
      heading -= ((event.clientX - dragFrom) / DRAG_PER_QUARTER) * QUARTER;
      dragFrom = event.clientX;
      paint();
    });
    figureCanvas.addEventListener("pointerup", release);
    figureCanvas.addEventListener("pointercancel", release);
    turnerBox.prepend(figureCanvas);
    node.append(dioramaCanvas);
    ready = true;
  }

  function size(canvas: HTMLCanvasElement, box: { width: number; height: number }) {
    const dpr = ratio();
    canvas.width = Math.round(box.width * dpr);
    canvas.height = Math.round(box.height * dpr);
    canvas.style.width = `${box.width}px`;
    canvas.style.height = `${box.height}px`;
    return dpr;
  }

  function drawFigure(current: Look) {
    const dpr = size(figureCanvas, FIGURE);
    const ctx = figureCanvas.getContext("2d");
    if (ctx === null) throw new Error("no 2D canvas");
    const model = drawer.figure("look-preview", current, "still");
    const voxel = Math.min((FIGURE.height * 0.82) / (model.hd * LIFT_RATIO), (FIGURE.width * 0.7) / Math.max(model.wd, model.dd));
    const feet = { x: FIGURE.width / 2, y: FIGURE.height * 0.9 };
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, FIGURE.width, FIGURE.height);
    ctx.fillStyle = "rgba(0, 0, 0, 0.28)";
    ctx.beginPath();
    ctx.ellipse(feet.x, feet.y, model.wd * voxel * 0.9, model.wd * voxel * 0.4, 0, 0, Math.PI * 2);
    ctx.fill();
    drawer.stand(ctx, { personaId: "look-preview", look: current, dpr, x: feet.x, y: feet.y, voxel, heading });
  }

  function drawDiorama(current: Look) {
    const dpr = size(dioramaCanvas, DIORAMA);
    const ctx = dioramaCanvas.getContext("2d");
    if (ctx === null) throw new Error("no 2D canvas");
    const prefs = sitePrefs.get();
    const theme = nightOn(prefs.theme, window.matchMedia("(prefers-color-scheme: dark)").matches) ? "night" : "day";
    shot.draw(ctx, { pack: showPack, station: { personaId: "look-preview", look: current, title: "", props: [], state: "working", room: null, away: false }, theme, width: DIORAMA.width, height: DIORAMA.height, dpr, tint: tintOf(prefs.primary, prefs.accent) });
  }

  function paint() {
    if (look === null) return;
    facing.textContent = `Figure: ${turnWord(quarterOf(Math.round(heading / QUARTER))).toLowerCase()}.`;
    if (broken) return;
    try {
      mount();
      drawFigure(look);
      drawDiorama(look);
    } catch {
      broken = true;
      if (ready) {
        figureCanvas.hidden = true;
        dioramaCanvas.hidden = true;
      }
    }
  }

  const turn = (by: number) => {
    heading = Math.round(heading / QUARTER + by) * QUARTER;
    paint();
  };
  turnLeft.addEventListener("click", () => turn(-1));
  turnRight.addEventListener("click", () => turn(1));
  let dragFrom: number | null = null;
  const release = () => {
    if (dragFrom === null) return;
    dragFrom = null;
    turn(0);
  };
  const stopPrefs = sitePrefs.subscribe(() => paint());

  return {
    node,
    set: (next) => {
      look = next;
      paint();
    },
    stop: stopPrefs,
  };
}
