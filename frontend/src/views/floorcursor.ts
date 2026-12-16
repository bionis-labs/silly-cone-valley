import type { Drawer } from "../floordraw.ts";
import { DROP_SHADOW, fallPose, FALL_MS, HAND_ART, HAND_SCALE, handState, heldPose, HOME_SHADOW, shadowOf, SPEED_KEPT, spriteAt, STILL, swingStep, turnAbout, type HandState, type Point } from "../floorhand.ts";
import type { Waypoint } from "../floorpath.ts";
import { project, type Layout } from "../floorscene.ts";
import type { Look } from "../voxel.js";

export type HandArt = Readonly<Record<HandState, CanvasImageSource>>;

export type Holding = { personaId: string; look: Look; px: Point; from: Waypoint | null; at: number; lands: Waypoint | null; home: Waypoint | null };

export type CursorHost = {
  readonly element: HTMLElement;
  canvas: HTMLCanvasElement;
  frame: (run: () => void) => void;
  later: (ms: number, run: () => void) => () => void;
  clock: () => number;
  ratio: () => number;
  layout: () => Layout | null;
  moving: () => boolean;
  enabled: () => boolean;
  drawer: () => Drawer;
  held: () => Holding | null;
  dragging: () => boolean;
  landed: () => void;
  publish?: (state: HandState | null) => void;
};

export type Cursor = {
  art: (art: HandArt) => void;
  point: (at: Point | null, over: boolean) => void;
  press: (down: boolean) => void;
  shift: (held: boolean) => void;
  drop: (holding: Holding, to: Waypoint) => void;
  falling: () => ReadonlyMap<string, Look>;
  changed: () => void;
  stop: () => void;
};

type Fall = { look: Look; from: Point; pivot: Point; turn: number; to: Waypoint; at: number; cancel: () => void };

const SIDE = HAND_ART * HAND_SCALE;

const pointOf = (layout: Layout, [x, y]: Waypoint): Point => {
  const [px, py] = project(layout, x, y);
  return { x: px, y: py };
};

const same = (a: Waypoint, b: Waypoint | null): boolean => b !== null && a[0] === b[0] && a[1] === b[1];

export function createCursor(host: CursorHost): Cursor {
  let art: HandArt | null = null;
  let pointer: Point | null = null;
  let over = false;
  let pressed = false;
  let shifted = false;
  let speed = 0;
  let swing = 0;
  let lastPx: Point | null = null;
  let queued = false;
  let drew = false;
  let stopped = false;
  const falls = new Map<string, Fall>();

  const showing = (): boolean => art !== null && pointer !== null && host.enabled();

  const poseOf = (holding: Holding, layout: Layout, now: number, motion: boolean) =>
    heldPose({ layout, pointer: holding.px, from: holding.from === null ? null : pointOf(layout, holding.from), ms: now - holding.at, motion, swing, seconds: now / 1000 });

  function queue() {
    if (queued || stopped || (!drew && !showing() && host.held() === null && falls.size === 0)) return;
    queued = true;
    host.frame(paint);
  }

  function changed() {
    const on = showing() ? "on" : "off";
    if (host.element.getAttribute("data-hand") !== on) host.element.setAttribute("data-hand", on);
    const holding = host.held();
    if (holding !== null && lastPx !== null && holding.px.x !== lastPx.x) speed = holding.px.x - lastPx.x;
    lastPx = holding?.px ?? null;
    if (host.publish !== undefined) host.publish(plain() && holding === null ? stateNow() : null);
    queue();
  }

  const plain = (): boolean => showing() && falls.size === 0;
  const stateNow = (): HandState => handState({ carrying: false, dragging: host.dragging(), shift: shifted, opening: false, pressed, over });

  function shadow(ctx: CanvasRenderingContext2D, layout: Layout, dpr: number, spot: Waypoint, k: number) {
    const { x, y } = pointOf(layout, spot);
    const { rx, ry, alpha } = shadowOf(layout, k);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.fillStyle = `rgba(0, 0, 0, ${alpha.toFixed(3)})`;
    ctx.beginPath();
    ctx.ellipse(x, y, rx, ry, 0, 0, Math.PI * 2);
    ctx.fill();
  }

  function sprite(ctx: CanvasRenderingContext2D, dpr: number, state: HandState, turn: number, pivot: Point) {
    const corner = spriteAt(pointer!);
    const [a, b, c, d, e, f] = turn === 0 ? [1, 0, 0, 1, 0, 0] : turnAbout(pivot, turn, [1, 0, 0, 1, 0, 0]);
    ctx.setTransform(dpr * a, dpr * b, dpr * c, dpr * d, dpr * e, dpr * f);
    ctx.imageSmoothingEnabled = false;
    ctx.drawImage(art![state], corner.x, corner.y, SIDE, SIDE);
    ctx.imageSmoothingEnabled = true;
  }

  function paint() {
    queued = false;
    const layout = host.layout();
    const ctx = host.canvas.getContext("2d");
    if (stopped || layout === null || ctx === null) return;
    const dpr = host.ratio();
    const width = Math.round(layout.w * dpr);
    const height = Math.round(layout.h * dpr);
    if (host.canvas.width !== width) host.canvas.width = width;
    if (host.canvas.height !== height) host.canvas.height = height;
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.clearRect(0, 0, width, height);
    const now = host.clock();
    const motion = host.moving();
    const holding = host.held();
    speed *= SPEED_KEPT;
    swing = motion && holding !== null ? swingStep(swing, speed) : 0;
    const drawer = host.drawer();
    for (const [personaId, fall] of falls) {
      const pose = fallPose({ from: fall.from, pivot: fall.pivot, turn: fall.turn, to: pointOf(layout, fall.to), ms: now - fall.at, motion });
      shadow(ctx, layout, dpr, fall.to, pose.shadow);
      drawer.hang(ctx, { personaId, look: fall.look, layout, dpr, feet: pose.feet, turn: pose.turn, pivot: pose.pivot });
    }
    let hand = { turn: 0, pivot: { x: 0, y: 0 } };
    if (holding !== null) {
      const pose = poseOf(holding, layout, now, motion);
      if (holding.lands !== null) shadow(ctx, layout, dpr, holding.lands, DROP_SHADOW);
      if (!pose.rising && holding.home !== null && !same(holding.home, holding.lands)) shadow(ctx, layout, dpr, holding.home, HOME_SHADOW);
      drawer.hang(ctx, { personaId: holding.personaId, look: holding.look, layout, dpr, feet: pose.feet, turn: pose.person, pivot: pose.pivot });
      hand = { turn: pose.hand, pivot: pose.pivot };
    }
    drew = holding !== null || falls.size > 0;
    if (host.publish !== undefined && holding === null && falls.size === 0) host.publish(showing() ? stateNow() : null);
    if (showing() && !(host.publish !== undefined && holding === null && falls.size === 0)) {
      const opening = [...falls.values()].some((fall) => now - fall.at < FALL_MS);
      sprite(ctx, dpr, handState({ carrying: holding !== null, dragging: host.dragging(), shift: shifted, opening, pressed, over }), hand.turn, hand.pivot);
      drew = true;
    }
    if (host.canvas.hidden === drew) host.canvas.hidden = !drew;
    if (motion && (holding !== null || falls.size > 0 || Math.abs(swing) > STILL)) queue();
  }

  return {
    art(next) {
      art = next;
      changed();
    },
    point(at, isOver) {
      pointer = at;
      over = isOver;
      changed();
    },
    press(down) {
      pressed = down;
      changed();
    },
    shift(held) {
      shifted = held;
      changed();
    },
    drop(holding, to) {
      const layout = host.layout();
      if (stopped || layout === null || !host.moving()) return;
      const now = host.clock();
      const pose = poseOf(holding, layout, now, true);
      const id = holding.personaId;
      falls.get(id)?.cancel();
      falls.set(id, {
        look: holding.look,
        from: pose.feet,
        pivot: pose.pivot,
        turn: pose.person,
        to,
        at: now,
        cancel: host.later(FALL_MS, () => {
          falls.delete(id);
          changed();
          host.landed();
        }),
      });
      queue();
    },
    falling: () => new Map([...falls].map(([id, fall]) => [id, fall.look])),
    changed,
    stop() {
      stopped = true;
      for (const fall of falls.values()) fall.cancel();
      falls.clear();
    },
  };
}
