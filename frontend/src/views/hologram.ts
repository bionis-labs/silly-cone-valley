import type { Task } from "../api.ts";
import { frontView } from "../bust.ts";
import { h } from "../dom.ts";
import { glyphRows, HOLOGRAM_DELAY_MS, HOLOGRAM_FRAME_MS, hologramAllowed, hologramOf, type Hologram } from "../hologram.ts";
import { lookOfPersona, showPack } from "../pack.ts";
import type { Store } from "../store.ts";
import { charVox } from "../voxel.js";
import type { MotionEnv } from "./motion.ts";

const VOXEL = 3;
const GLYPH = 2;
const WIDTH = 52;
const HEIGHT = 19 * VOXEL;
const EDGE = 12;

function paint(canvas: HTMLCanvasElement, spec: Hologram, frame: number, task: Task, store: Store) {
  const ratio = window.devicePixelRatio || 1;
  canvas.width = WIDTH * ratio;
  canvas.height = HEIGHT * ratio;
  const context = canvas.getContext("2d");
  if (context === null) return;
  context.setTransform(ratio, 0, 0, ratio, 0, 0);
  context.clearRect(0, 0, WIDTH, HEIGHT);
  const unit = spec.person ? GLYPH : VOXEL;
  const rows = glyphRows[spec.glyph];
  const left = spec.person ? 28 : (WIDTH - 12 * unit) / 2;
  const top = spec.person ? 0 : HEIGHT - 12 * unit - 4;
  context.fillStyle = getComputedStyle(canvas).color;
  rows.forEach((row, y) =>
    [...row].forEach((cell, x) => {
      if (cell === "#") context.fillRect(left + x * unit, top + y * unit, unit, unit);
    }),
  );
  if (!spec.person) return;
  const persona = store.bustOf(task.persona_id || task.owner || "");
  const model = charVox(lookOfPersona(showPack, persona), spec.frames[frame], 0);
  const cells = frontView(model, 0, model.hd - 1);
  const offset = HEIGHT - cells.length * VOXEL;
  cells.forEach((row, y) =>
    row.forEach((colour, x) => {
      if (colour === null) return;
      context.fillStyle = colour;
      context.fillRect(x * VOXEL, offset + y * VOXEL, VOXEL, VOXEL);
    }),
  );
}

export function createHologram(hosts: HTMLElement[], store: Store, motion: MotionEnv): () => void {
  const canvas = h("canvas", { class: "holo-figure" });
  const root = h("div", { class: "holo", hidden: true, "aria-hidden": "true" }, h("span", { class: "holo-glow" }), canvas);
  document.body.append(root);
  let waiting = 0;
  let ticking = 0;
  let card: HTMLElement | null = null;
  let pending: HTMLElement | null = null;
  let frame = 0;

  const hide = () => {
    window.clearTimeout(waiting);
    window.clearInterval(ticking);
    window.removeEventListener("scroll", hide, true);
    waiting = 0;
    ticking = 0;
    card = null;
    pending = null;
    root.hidden = true;
  };

  const cardOf = (target: EventTarget | null): HTMLElement | null => {
    const found = target instanceof Element ? target.closest<HTMLElement>(".board-card, .goal-task") : null;
    return found !== null && hosts.some((host) => host.contains(found)) ? found : null;
  };

  const taskOf = (item: HTMLElement): Task | undefined => {
    const href = item.querySelector("a[href^='#/tasks/']")?.getAttribute("href") ?? "";
    const id = decodeURIComponent(href.slice("#/tasks/".length));
    return store.tasks.find((task) => task.id === id);
  };

  const place = (item: HTMLElement) => {
    const box = item.getBoundingClientRect();
    const inRow = item.classList.contains("goal-task");
    const left = inRow ? box.right - WIDTH - EDGE : Math.min(box.left + box.width * 0.55, box.right - WIDTH - EDGE);
    root.style.left = `${Math.max(4, left)}px`;
    root.style.top = `${Math.max(4, inRow ? box.bottom - HEIGHT - 2 : box.top - HEIGHT + 3)}px`;
  };

  const show = (item: HTMLElement) => {
    const task = taskOf(item);
    if (task === undefined || !item.isConnected) return;
    const spec = hologramOf(task);
    card = item;
    frame = 0;
    root.hidden = false;
    paint(canvas, spec, frame, task, store);
    place(item);
    window.addEventListener("scroll", hide, { capture: true, passive: true });
    if (spec.frames[0] === spec.frames[1]) return;
    ticking = window.setInterval(() => {
      const current = card === null ? undefined : taskOf(card);
      if (card === null || !card.isConnected || current === undefined || !motion.allowed()) return hide();
      frame = 1 - frame;
      paint(canvas, hologramOf(current), frame, current, store);
      place(card);
    }, HOLOGRAM_FRAME_MS);
  };

  const begin = (item: HTMLElement | null, allowed: boolean) => {
    if (item === null || item === card || item === pending || !allowed || !motion.allowed()) return;
    hide();
    pending = item;
    waiting = window.setTimeout(() => show(item), HOLOGRAM_DELAY_MS);
  };

  const over = (event: PointerEvent) => begin(cardOf(event.target), hologramAllowed(true, event.pointerType));
  const out = (event: PointerEvent) => {
    const item = cardOf(event.target);
    if (item !== null && !item.contains(event.relatedTarget as Node | null)) hide();
  };
  const focus = (event: FocusEvent) => begin(cardOf(event.target), (event.target as Element).matches(":focus-visible"));
  const blur = (event: FocusEvent) => {
    if (cardOf(event.target) !== null) hide();
  };

  const on = <E extends Event>(type: string, run: (event: E) => void) => {
    for (const host of hosts) host.addEventListener(type, run as EventListener);
  };
  on("pointerover", over);
  on("pointerout", out);
  on("pointerdown", hide);
  on("focusin", focus);
  on("focusout", blur);
  return () => {
    hide();
    root.remove();
  };
}
