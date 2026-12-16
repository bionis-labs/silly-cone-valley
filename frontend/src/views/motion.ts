import { motionAllowed, sitePrefs, type PrefStore } from "../prefs.ts";

export type MotionEnv = { readonly allowed: () => boolean; readonly later: (run: () => void, ms: number) => void };

export const MOTION = { micro: 80, quick: 140, base: 240, slow: 480, glow: 600, linger: 900, loop: 1200, breathe: 2800 } as const;

export const EASE_OUT = "cubic-bezier(0.2, 0.8, 0.2, 1)";
export const EASE_IN = "cubic-bezier(0.4, 0, 1, 1)";
export const PIXEL = "steps(4, jump-end)";

export const STAGGER_MAX = 6;
export const STAGGER_MS = 40;
const CURSOR_FRESH_MS = 1000;

export function browserMotion(prefs: PrefStore = sitePrefs): MotionEnv {
  return {
    allowed: () => !document.hidden && motionAllowed(prefs.get().motion, window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false),
    later: (run, ms) => void window.setTimeout(run, ms),
  };
}

const canAnimate = (node: Element): node is HTMLElement => typeof (node as HTMLElement).animate === "function";

const shown = (node: Element): boolean => !(node as HTMLElement).hidden && (node.checkVisibility?.() ?? true);

export function enterPage(page: HTMLElement, env: MotionEnv) {
  if (page.dataset.floor === "map" || !env.allowed()) return;
  const blocks = [...page.children].filter(shown).filter(canAnimate).slice(0, STAGGER_MAX);
  blocks.forEach((block, index) => {
    block.animate([{ opacity: 0, translate: "0 8px" }, { opacity: 1, translate: "0 0" }], { duration: MOTION.base, delay: index * STAGGER_MS, easing: PIXEL, fill: "backwards" });
  });
}

export function leaveWithGhost(node: HTMLElement, env: MotionEnv) {
  if (!canAnimate(node) || !node.isConnected || !env.allowed()) return;
  const box = node.getBoundingClientRect();
  if (box.width === 0 || box.height === 0) return;
  const ghost = node.cloneNode(true) as HTMLElement;
  ghost.removeAttribute("id");
  ghost.setAttribute("aria-hidden", "true");
  ghost.inert = true;
  ghost.classList.add("motion-ghost");
  Object.assign(ghost.style, { position: "fixed", left: `${box.left}px`, top: `${box.top}px`, width: `${box.width}px`, height: `${box.height}px`, margin: "0", animation: "none" });
  document.body.append(ghost);
  const gone = () => ghost.remove();
  ghost.animate([{ opacity: 1, translate: "0 0" }, { opacity: 0, translate: "0 10px" }], { duration: MOTION.quick, easing: EASE_IN, fill: "forwards" }).finished.then(gone, gone);
  env.later(gone, MOTION.quick + 100);
}

const segOf = (target: EventTarget | null): HTMLElement | null => (target instanceof Element ? target.closest<HTMLElement>(".seg") : null);

const checkedChoice = (seg: HTMLElement): HTMLElement | null => seg.querySelector<HTMLElement>(".choice:has(input:checked)");

export function startMotion(root: Document, env: MotionEnv): () => void {
  const from = new WeakMap<HTMLElement, { box: DOMRect; at: number }>();
  const remember = (event: Event) => {
    const seg = segOf(event.target);
    const choice = seg === null ? null : checkedChoice(seg);
    if (seg !== null && choice !== null) from.set(seg, { box: choice.getBoundingClientRect(), at: performance.now() });
  };
  const changed = (event: Event) => {
    const input = event.target;
    if (!(input instanceof HTMLInputElement)) return;
    if (input.getAttribute("role") === "switch") input.dataset.moved = input.checked ? "on" : "off";
    const seg = segOf(input);
    const before = seg === null ? undefined : from.get(seg);
    if (seg === null || before === undefined || input.type !== "radio") return;
    from.delete(seg);
    const choice = checkedChoice(seg);
    if (choice === null || performance.now() - before.at > CURSOR_FRESH_MS || !env.allowed()) return;
    slideCursor(seg, before.box, choice.getBoundingClientRect(), env);
  };
  root.addEventListener("pointerdown", remember, true);
  root.addEventListener("keydown", remember, true);
  root.addEventListener("change", changed, true);
  return () => {
    root.removeEventListener("pointerdown", remember, true);
    root.removeEventListener("keydown", remember, true);
    root.removeEventListener("change", changed, true);
  };
}

function slideCursor(seg: HTMLElement, from: DOMRect, to: DOMRect, env: MotionEnv) {
  if (from.left === to.left && from.top === to.top) return;
  const cursor = document.createElement("span");
  cursor.className = "seg-cursor";
  cursor.setAttribute("aria-hidden", "true");
  seg.append(cursor);
  const origin = cursor.getBoundingClientRect();
  const at = (box: DOMRect) => ({ translate: `${box.left - origin.left}px ${box.bottom - origin.top + 2}px`, width: `${box.width}px` });
  Object.assign(cursor.style, at(to));
  const gone = () => cursor.remove();
  cursor.animate([{ ...at(from), opacity: 1 }, { ...at(to), opacity: 1, offset: 0.7 }, { ...at(to), opacity: 0 }], { duration: MOTION.slow, easing: "steps(6, jump-end)", fill: "forwards" }).finished.then(gone, gone);
  env.later(gone, MOTION.slow + 100);
}
