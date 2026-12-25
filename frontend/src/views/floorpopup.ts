import { h } from "../dom.ts";
import { placePopup, type Box } from "../floorpopover.ts";
import { EASE_IN, EASE_OUT, MOTION, STAGGER_MS, type MotionEnv } from "./motion.ts";
import { pixelIcon } from "./ui.ts";

export type PopupKind = "details" | "needs" | "menu" | "hire" | "wall" | "usage" | "board" | "help" | "you" | "pet" | "quick" | "monitor";

export type PopupEnv = { size: () => { width: number; height: number }; closed: (kind: PopupKind, restore: boolean) => void; motion?: MotionEnv };

const QUICK_GAP = 4;
const TOAST_COLUMN = 400;

export type Popups = {
  element: HTMLElement;
  add: (kind: PopupKind, node: HTMLElement, title: string) => void;
  open: (kind: PopupKind, anchor: () => Box | null, opener: HTMLElement | null, focusIn?: boolean) => void;
  close: (restore?: boolean) => void;
  current: () => PopupKind | null;
  node: (kind: PopupKind) => HTMLElement | undefined;
  holds: (target: Node | null) => boolean;
  place: () => void;
};

const focusTarget = (node: HTMLElement): HTMLElement | null => node.querySelector<HTMLElement>("h2") ?? node;

export function createPopups(env: PopupEnv): Popups {
  const element = h("div", { class: "floor-popups" });
  const nodes = new Map<PopupKind, HTMLElement>();
  let open: { kind: PopupKind; anchor: () => Box | null; opener: HTMLElement | null } | null = null;

  function place() {
    if (open === null) return;
    const node = nodes.get(open.kind);
    const anchor = open.anchor();
    const { width, height } = env.size();
    if (node === undefined || width <= 0 || height <= 0) return;
    const box = anchor ?? { x: width / 2, y: height / 2, w: 0, h: 0 };
    const placed = placePopup(box, { w: node.offsetWidth, h: node.offsetHeight }, { w: width, h: height }, open.kind === "quick" ? QUICK_GAP : undefined);
    node.style.transform = `translate(${placed.x.toFixed(1)}px, ${placed.y.toFixed(1)}px)`;
    node.setAttribute("data-side", placed.side);
    const layer = element.getBoundingClientRect();
    const left = layer.left + placed.x;
    if (left + node.offsetWidth > layer.right - TOAST_COLUMN) node.setAttribute("data-over-toasts", left < TOAST_COLUMN ? "both" : "end");
    else node.removeAttribute("data-over-toasts");
  }

  const stack = (node: HTMLElement): HTMLElement[] => ([...node.children] as HTMLElement[]).filter((child) => typeof child.animate === "function" && !child.classList.contains("floor-popup-close"));

  function fan(node: HTMLElement, entering: boolean): number {
    const items = stack(node);
    if (items.length < 2 || env.motion === undefined || !env.motion.allowed()) return 0;
    const first = items[0].offsetTop;
    items.forEach((item, index) => {
      const folded = { opacity: 0, transform: `translateY(${first - item.offsetTop}px) scale(0.6)` };
      const open = { opacity: 1, transform: "translateY(0) scale(1)" };
      const order = entering ? index : items.length - 1 - index;
      item.animate(entering ? [folded, open] : [open, folded], { duration: MOTION.quick, delay: order * STAGGER_MS, easing: entering ? EASE_OUT : EASE_IN, fill: entering ? "backwards" : "forwards" });
    });
    return MOTION.quick + (items.length - 1) * STAGGER_MS;
  }

  function settle(node: HTMLElement) {
    for (const item of stack(node)) for (const animation of item.getAnimations?.() ?? []) animation.cancel();
  }

  function close(restore = true) {
    if (open === null) return;
    const { kind, opener } = open;
    const node = nodes.get(kind);
    const inside = node !== undefined && node.contains(document.activeElement);
    open = null;
    if (node !== undefined) {
      const wait = kind === "quick" ? fan(node, false) : 0;
      if (wait === 0) node.hidden = true;
      else
        env.motion?.later(() => {
          if (open?.kind !== kind) node.hidden = true;
          settle(node);
        }, wait);
    }
    if (restore && inside && opener !== null && opener.isConnected) opener.focus({ preventScroll: true });
    env.closed(kind, restore && inside);
  }

  return {
    element,
    add(kind, node, title) {
      node.className = `${node.className} floor-popup`.trim();
      node.setAttribute("role", "dialog");
      if (node.getAttribute("aria-label") === null) node.setAttribute("aria-label", title);
      node.setAttribute("data-popup", kind);
      node.hidden = true;
      const shut = h("button", { type: "button", class: "floor-popup-close", "aria-label": `Close ${title}` }, pixelIcon("close"));
      shut.addEventListener("click", () => close(true));
      node.prepend(shut);
      nodes.set(kind, node);
      element.append(node);
    },
    open(kind, anchor, opener, focusIn = true) {
      if (open !== null && open.kind !== kind) close(false);
      const node = nodes.get(kind);
      if (node === undefined) return;
      open = { kind, anchor, opener };
      settle(node);
      const wasHidden = node.hidden;
      node.hidden = false;
      place();
      if (kind === "quick" && wasHidden) fan(node, true);
      if (focusIn) focusTarget(node)?.focus({ preventScroll: true });
    },
    close,
    current: () => open?.kind ?? null,
    node: (kind) => nodes.get(kind),
    holds: (target) => target !== null && element.contains(target),
    place,
  };
}
