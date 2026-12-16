import { HAND_ART, HAND_SCALE, HAND_STATES, HOTSPOT, spriteAt, type HandState, type Point } from "../floorhand.ts";
import { pageHand, type Mark, type Pointed } from "../pagehand.ts";
import { sitePrefs, type PrefStore } from "../prefs.ts";
import type { HandArt } from "./floorcursor.ts";

let handArt: Promise<HandArt> | null = null;

export const loadHands = (): Promise<HandArt> =>
  (handArt ??= Promise.all(
    HAND_STATES.map(async (state) => {
      const image = new Image();
      image.src = `/hands/TJ_white_${state}.png`;
      await image.decode();
      return [state, image] as const;
    }),
  ).then((pairs) => Object.fromEntries(pairs) as HandArt));

export type PagePointer = { pointerType: string; clientX: number; clientY: number; button: number; buttons: number; target: unknown; relatedTarget?: unknown };

export type PageHandEnv = {
  listen: (type: string, listener: (event: PagePointer) => void) => () => void;
  root: { getAttribute: (name: string) => string | null; setAttribute: (name: string, value: string) => void };
  overlay: HTMLCanvasElement;
  ratio: () => number;
  enabled: () => boolean;
  corner?: (target: unknown, x: number, y: number) => boolean;
  watch: (changed: () => void) => () => void;
  sprites: (ready: (art: HandArt) => void) => void;
  resume?: (resumed: () => void) => () => void;
  away?: (left: () => void) => () => void;
};

const SIDE = HAND_ART * HAND_SCALE;
export const MARGIN = 16;
export const FRAME = SIDE + 2 * MARGIN;
const GRIP_SIZE = 16;

const OUTLINE = "#424b66";
const LIGHT = "#fafafa";

type Box = readonly [number, number, number, number];

const BEAM: readonly Box[] = [
  [-2, -6, 6, 2],
  [0, -6, 2, 12],
  [-2, 4, 6, 2],
];

function fill(ctx: CanvasRenderingContext2D, colour: string, [x, y, width, height]: Box, grow = 0) {
  ctx.fillStyle = colour;
  ctx.fillRect(MARGIN + HOTSPOT.x * HAND_SCALE + x - grow, MARGIN + HOTSPOT.y * HAND_SCALE + y - grow, width + 2 * grow, height + 2 * grow);
}

export function drawMark(ctx: CanvasRenderingContext2D, mark: Mark) {
  if (mark === "none") return;
  if (mark === "dot") {
    fill(ctx, OUTLINE, [-4, -4, 8, 8]);
    fill(ctx, LIGHT, [-2, -2, 4, 4]);
    return;
  }
  for (const box of BEAM) fill(ctx, LIGHT, box, 2);
  for (const box of BEAM) fill(ctx, OUTLINE, box);
}

const isPointed = (value: unknown): value is Pointed =>
  typeof value === "object" && value !== null && typeof (value as { localName?: unknown }).localName === "string" && typeof (value as { getAttribute?: unknown }).getAttribute === "function";

export function startPageHands(env: PageHandEnv): () => void {
  const { overlay } = env;
  let art: HandArt | null = null;
  let pointer: Point | null = null;
  let target: Pointed | null = null;
  let pressed = false;
  let cornered = false;
  let drawn = "";
  let stopped = false;
  overlay.hidden = true;

  function paint(state: HandState, mark: Mark) {
    const dpr = env.ratio();
    const key = `${state} ${mark} ${dpr}`;
    const ctx = overlay.getContext("2d");
    if (key === drawn || ctx === null || art === null) return;
    drawn = key;
    if (overlay.width !== FRAME * dpr) overlay.width = FRAME * dpr;
    if (overlay.height !== FRAME * dpr) overlay.height = FRAME * dpr;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, FRAME, FRAME);
    ctx.imageSmoothingEnabled = false;
    ctx.drawImage(art[state], MARGIN, MARGIN, SIDE, SIDE);
    drawMark(ctx, mark);
  }

  function update() {
    const hand = stopped || art === null || pointer === null || !env.enabled() ? ({ kind: "system" } as const) : pageHand(target, pressed, cornered);
    const on = hand.kind === "system" ? "off" : "on";
    if (env.root.getAttribute("data-hands") !== on) env.root.setAttribute("data-hands", on);
    overlay.hidden = hand.kind !== "hand";
    if (hand.kind !== "hand" || pointer === null) return;
    paint(hand.state, hand.mark);
    const corner = spriteAt(pointer);
    overlay.style.transform = `translate(${corner.x - MARGIN}px, ${corner.y - MARGIN}px)`;
  }

  let flip = false;
  function resync() {
    flip = !flip;
    env.root.setAttribute("data-hand-flip", flip ? "b" : "a");
  }

  function point(event: PagePointer) {
    if (event.pointerType !== "mouse") {
      pointer = null;
      pressed = false;
    } else {
      pointer = { x: event.clientX, y: event.clientY };
      target = isPointed(event.target) ? event.target : null;
      cornered = env.corner?.(event.target, event.clientX, event.clientY) === true;
      if (event.buttons === 0) pressed = false;
    }
    update();
  }

  const stops = [
    env.listen("pointermove", point),
    env.listen("pointerover", point),
    env.listen("pointerdown", (event) => {
      if (event.pointerType === "mouse" && event.button === 0) pressed = true;
      point(event);
    }),
    env.listen("pointerup", (event) => {
      pressed = false;
      point(event);
      resync();
    }),
    env.listen("lostpointercapture", resync),
    env.listen("pointercancel", () => {
      pressed = false;
      pointer = null;
      update();
    }),
    env.listen("pointerout", (event) => {
      if (event.relatedTarget !== null && event.relatedTarget !== undefined) return;
      pointer = null;
      update();
    }),
    env.watch(update),
    ...(env.resume ? [env.resume(resync)] : []),
    ...(env.away
      ? [
          env.away(() => {
            pointer = null;
            pressed = false;
            update();
          }),
        ]
      : []),
  ];
  env.sprites((loaded) => {
    art = loaded;
    drawn = "";
    update();
  });

  return () => {
    stopped = true;
    for (const stop of stops) stop();
    update();
  };
}

export function browserPageHands(prefs: PrefStore = sitePrefs): PageHandEnv {
  const overlay = document.createElement("canvas");
  overlay.className = "page-hand";
  overlay.setAttribute("aria-hidden", "true");
  overlay.setAttribute("popover", "manual");
  document.body.append(overlay);
  const raise = () => {
    if (typeof overlay.showPopover !== "function") return;
    if (overlay.matches(":popover-open")) overlay.hidePopover();
    overlay.showPopover();
  };
  raise();
  const intoDialog = (event: FocusEvent) => {
    if (event.target instanceof Element && event.target.closest("dialog") !== null) raise();
  };
  const intoPopover = (event: Event) => {
    if (event.target !== overlay && (event as ToggleEvent).newState === "open") raise();
  };
  return {
    listen: (type, listener) => {
      const handler = (event: Event) => void (event instanceof PointerEvent && listener(event));
      document.addEventListener(type, handler, { passive: true });
      return () => document.removeEventListener(type, handler);
    },
    root: document.documentElement,
    overlay,
    ratio: () => Math.min(window.devicePixelRatio || 1, 2),
    corner: (target, x, y) => {
      if (!(target instanceof HTMLTextAreaElement) || getComputedStyle(target).resize === "none") return false;
      const box = target.getBoundingClientRect();
      return x >= box.right - GRIP_SIZE && x <= box.right && y >= box.bottom - GRIP_SIZE && y <= box.bottom;
    },
    enabled: () => prefs.get().hands,
    watch: (changed) => {
      const stopPrefs = prefs.subscribe(changed);
      document.addEventListener("focusin", intoDialog);
      document.addEventListener("toggle", intoPopover, true);
      document.addEventListener("handstate", changed);
      return () => {
        stopPrefs();
        document.removeEventListener("focusin", intoDialog);
        document.removeEventListener("toggle", intoPopover, true);
        document.removeEventListener("handstate", changed);
      };
    },
    sprites: (ready) => void loadHands().then(ready, () => {}),
    away: (left) => {
      const hidden = () => {
        if (document.hidden) left();
      };
      window.addEventListener("blur", left);
      document.addEventListener("visibilitychange", hidden);
      return () => {
        window.removeEventListener("blur", left);
        document.removeEventListener("visibilitychange", hidden);
      };
    },
    resume: (resumed) => {
      const visible = () => {
        if (!document.hidden) resumed();
      };
      window.addEventListener("focus", resumed);
      window.addEventListener("blur", resumed);
      document.addEventListener("visibilitychange", visible);
      document.addEventListener("dragend", resumed);
      document.documentElement.addEventListener("pointerenter", resumed);
      return () => {
        window.removeEventListener("focus", resumed);
        window.removeEventListener("blur", resumed);
        document.removeEventListener("visibilitychange", visible);
        document.removeEventListener("dragend", resumed);
        document.documentElement.removeEventListener("pointerenter", resumed);
      };
    },
  };
}
