import type { Task } from "../api.ts";
import { isOffer, type MoveTarget, type Offer, type Stage } from "../board.ts";
import { refusal } from "../boardnav.ts";
import { captionFor, dropHint, edgeScroll, goneText, holdMs, liftedText, movingText, pointerKind, press, step, stayText, verdictFor, type Abort, type Drag, type Input, type Point, type Rect, type Verdict, type Zone } from "../boarddrag.ts";
import { announce, h } from "../dom.ts";

export type DragEnv = {
  on: (type: string, listener: (event: Event) => void) => () => void;
  body: () => HTMLElement;
  rectOf: (node: HTMLElement) => Rect;
  viewportHeight: () => number;
  scrollBy: (dy: number) => boolean;
  hidden: () => boolean;
  later: (run: () => void, ms: number) => () => void;
  frame: (run: () => void) => () => void;
};

export function pageEnv(): DragEnv {
  return {
    on: (type, listener) => {
      document.addEventListener(type, listener);
      return () => document.removeEventListener(type, listener);
    },
    body: () => document.body,
    rectOf: (node) => node.getBoundingClientRect(),
    viewportHeight: () => window.innerHeight,
    scrollBy: (dy) => {
      const before = window.scrollY;
      window.scrollBy({ top: dy, behavior: "instant" });
      return window.scrollY !== before;
    },
    hidden: () => document.visibilityState === "hidden",
    later: (run, ms) => {
      const handle = window.setTimeout(run, ms);
      return () => window.clearTimeout(handle);
    },
    frame: (run) => {
      const handle = window.requestAnimationFrame(run);
      return () => window.cancelAnimationFrame(handle);
    },
  };
}

export type DragColumn = { group: string; stage: Stage | Offer; node: HTMLElement };

export type Offered = { zones: DragColumn[]; bar: HTMLElement | null };

export type DragHooks = {
  taskOf: (id: string) => Task | undefined;
  itemOf: (id: string) => HTMLElement | undefined;
  columns: () => DragColumn[];
  offers: (task: Task | null) => Offered;
  busy: (id: string) => boolean;
  settle: (id: string) => void;
  drop: (task: Task, target: MoveTarget) => void;
  say: (text: string) => void;
};

const touchLift = 56;

export function createBoardDrag(env: DragEnv, hooks: DragHooks) {
  let state: Drag = { phase: "idle" };
  let item: HTMLElement | null = null;
  let title = "";
  let group = "";
  let held = -1;
  let grab: Point = { x: 0, y: 0 };
  let ghost: HTMLElement | null = null;
  let card: HTMLElement | null = null;
  let caption: HTMLElement | null = null;
  let painted: HTMLElement[] = [];
  let overNode: HTMLElement | null = null;
  let overKey = "";
  let extra: DragColumn[] = [];
  let bar: HTMLElement | null = null;
  let swallowing = false;
  let moved = false;
  let offDrag: (() => void)[] = [];
  let offEnd: (() => void)[] = [];
  let stopHold = () => {};
  let stopFrame = () => {};
  let stopSwallow = () => {};

  const pointOf = (event: Event): Point => ({ x: (event as PointerEvent).clientX, y: (event as PointerEvent).clientY });
  const pointerOf = (event: Event): number => (event as PointerEvent).pointerId;

  const floorOf = (): number => (bar === null ? env.viewportHeight() : Math.min(env.viewportHeight(), env.rectOf(bar).top));

  function view(): { zone: Zone; node: HTMLElement }[] {
    const covered = bar === null ? Infinity : env.rectOf(bar).top;
    return [...extra, ...hooks.columns()].map(({ group, stage, node }) => {
      const rect = env.rectOf(node);
      return { zone: { group, stage, rect: isOffer(stage) ? rect : { left: rect.left, top: rect.top, right: rect.right, bottom: Math.min(rect.bottom, covered) } }, node };
    });
  }

  const zones = (): Zone[] => view().map((entry) => entry.zone);

  function clearMarks() {
    for (const node of painted) {
      node.removeAttribute("data-drop");
      node.removeAttribute("data-over");
    }
    painted = [];
    overNode = null;
    overKey = "";
  }

  const verdictOf = (task: Task, zone: Zone): Verdict => verdictFor(task, group, zone);

  function paint() {
    if (state.phase !== "dragging") return;
    const task = hooks.taskOf(state.id);
    if (task === undefined) return;
    clearMarks();
    const over = state.over;
    for (const { zone, node } of view()) {
      node.setAttribute("data-drop", verdictOf(task, zone).kind);
      painted.push(node);
      if (over !== null && over.group === zone.group && over.stage === zone.stage) {
        node.setAttribute("data-over", "");
        overNode = node;
      }
    }
    overKey = over === null ? "" : `${over.group}|${over.stage}`;
    describe(task, over);
  }

  function describe(task: Task, over: Zone | null) {
    if (card === null || caption === null) return;
    const verdict = over === null ? null : verdictOf(task, over);
    caption.textContent = over === null || verdict === null ? dropHint : captionFor(over, verdict);
    card.setAttribute("data-verdict", verdict?.kind ?? "none");
  }

  function place(at: Point, kind: string) {
    if (ghost === null) return;
    ghost.style.transform = `translate(${at.x - grab.x}px, ${at.y - grab.y - (kind === "touch" ? touchLift : 0)}px)`;
  }

  function pump() {
    stopFrame();
    stopFrame = () => {};
    if (state.phase !== "dragging" || !moved || (state.over !== null && isOffer(state.over.stage))) return;
    const dy = edgeScroll(state.at.y, floorOf());
    if (dy === 0) return;
    stopFrame = env.frame(() => {
      if (env.scrollBy(dy)) apply({ type: "look" });
    });
  }

  function track(): void {
    if (state.phase !== "dragging") return;
    place(state.at, state.kind);
    const over = state.over;
    const key = over === null ? "" : `${over.group}|${over.stage}`;
    if (key !== overKey) {
      const task = hooks.taskOf(state.id);
      if (task === undefined) return apply({ type: "abort", why: "gone" });
      overNode?.removeAttribute("data-over");
      overNode = null;
      if (over !== null) {
        const next = view().find((entry) => entry.zone.group === over.group && entry.zone.stage === over.stage);
        next?.node.setAttribute("data-over", "");
        overNode = next?.node ?? null;
      }
      overKey = key;
      describe(task, over);
    }
    pump();
  }

  function listen(pointer: number) {
    for (const off of [...offDrag, ...offEnd]) off();
    const mine = (run: (event: Event) => void) => (event: Event) => {
      if (pointerOf(event) === pointer) run(event);
    };
    offDrag = [
      env.on(
        "pointermove",
        mine((event) => {
          if ((event as PointerEvent).pointerType === "mouse" && (event as PointerEvent).buttons === 0) return apply({ type: "abort", why: "released" });
          apply({ type: "move", at: pointOf(event) });
        }),
      ),
      env.on(
        "lostpointercapture",
        mine(() => {
          if (state.phase === "dragging" && item?.hasPointerCapture(pointer) !== true) apply({ type: "abort", why: "capture" });
        }),
      ),
      env.on("keydown", (event) => {
        if ((event as KeyboardEvent).key !== "Escape" || state.phase === "idle") return;
        event.preventDefault();
        apply({ type: "abort", why: "escape" });
      }),
    ];
    offEnd = [
      env.on(
        "pointerup",
        mine((event) => {
          if (state.phase === "idle") return afterRelease();
          apply({ type: "release", at: pointOf(event) });
        }),
      ),
      env.on(
        "pointercancel",
        mine(() => {
          if (state.phase === "idle") return afterRelease();
          apply({ type: "abort", why: "cancelled" });
        }),
      ),
      env.on("pointerdown", () => {
        if (state.phase === "idle") endWait();
      }),
      env.on("visibilitychange", () => {
        if (!env.hidden()) return;
        if (state.phase === "idle") endWait();
        else apply({ type: "abort", why: "cancelled" });
      }),
    ];
  }

  function endWait() {
    for (const off of offEnd) off();
    offEnd = [];
    stopSwallow();
    swallowing = false;
  }

  function swallowNextClick() {
    swallowing = true;
    stopSwallow();
    stopSwallow = env.later(() => void (swallowing = false), 0);
  }

  function afterRelease() {
    swallowNextClick();
    for (const off of offEnd) off();
    offEnd = [];
  }

  function release() {
    const node = item;
    for (const off of offDrag) off();
    offDrag = [];
    stopHold();
    stopHold = () => {};
    stopFrame();
    stopFrame = () => {};
    clearMarks();
    extra = [];
    bar = null;
    hooks.offers(null);
    if (ghost !== null) {
      ghost.remove();
      env.body().removeAttribute("data-board-dragging");
    }
    ghost = card = caption = null;
    if (node !== null) {
      node.removeAttribute("data-dragging");
      if (node.hasPointerCapture(held)) node.releasePointerCapture(held);
    }
    item = null;
  }

  function finish(awaitRelease: boolean) {
    release();
    if (!awaitRelease) {
      for (const off of offEnd) off();
      offEnd = [];
    }
  }

  function lift(): void {
    if (state.phase !== "dragging" || item === null) return;
    const task = hooks.taskOf(state.id);
    if (task === undefined) return apply({ type: "abort", why: "gone" });
    try {
      item.setPointerCapture(state.pointer);
    } catch {
      return apply({ type: "abort", why: "capture" });
    }
    stopHold();
    stopHold = () => {};
    item.setAttribute("data-dragging", "");
    ({ zones: extra, bar } = hooks.offers(task));
    caption = h("p", { class: "drag-caption" });
    card = h("div", { class: "drag-ghost-card" }, h("strong", {}, task.title), caption);
    ghost = h("div", { class: "drag-ghost", "aria-hidden": "true" }, card);
    const box = env.rectOf(item);
    ghost.style.width = `${box.right - box.left}px`;
    env.body().append(ghost);
    env.body().setAttribute("data-board-dragging", "");
    announce(liftedText(task.title, state.kind, extra.flatMap((column) => (isOffer(column.stage) ? [column.stage] : []))));
    paint();
    place(state.at, state.kind);
  }

  function land(on: Zone | null, id: string) {
    finish(false);
    swallowNextClick();
    const task = hooks.taskOf(id);
    if (task === undefined) return hooks.say(goneText(title));
    hooks.settle(id);
    const verdict = on === null ? null : verdictFor(task, group, on);
    if (on === null || verdict === null || verdict.kind === "home") return announce(stayText(task));
    if (verdict.kind === "refused") return hooks.say(refusal(task, on.stage, verdict.reason));
    if (hooks.busy(id)) return hooks.say(movingText(task.title));
    hooks.drop(task, verdict.target);
  }

  function abort(why: Abort, id: string, wasLifted: boolean) {
    finish(why === "escape");
    if (!wasLifted || why === "unmounted") return;
    const task = hooks.taskOf(id);
    if (why === "gone" || task === undefined) return hooks.say(goneText(title));
    announce(stayText(task));
    hooks.settle(id);
  }

  function apply(input: Input): void {
    const before = state;
    const { state: next, outcome } = step(state, input, zones);
    state = next;
    switch (outcome.kind) {
      case "lifted":
        return lift();
      case "moved":
        if (input.type === "move") moved = true;
        return track();
      case "tap":
      case "scroll":
        return finish(false);
      case "drop":
        return before.phase === "dragging" ? land(outcome.on, before.id) : undefined;
      case "abort":
        return before.phase === "idle" ? undefined : abort(outcome.why, before.id, outcome.lifted);
      case "none":
        return;
    }
  }

  return {
    press(event: PointerEvent, id: string, groupOfCard: string, node: HTMLElement) {
      if (state.phase !== "idle" || !event.isPrimary || event.button !== 0 || hooks.busy(id)) return;
      const task = hooks.taskOf(id);
      if (task === undefined) return;
      const kind = pointerKind(event.pointerType);
      const rect = env.rectOf(node);
      item = node;
      title = task.title;
      held = event.pointerId;
      moved = false;
      group = groupOfCard;
      grab = { x: event.clientX - rect.left, y: event.clientY - rect.top };
      state = press(id, group, event.pointerId, kind, { x: event.clientX, y: event.clientY });
      listen(event.pointerId);
      if (kind === "touch") stopHold = env.later(() => apply({ type: "hold" }), holdMs);
    },
    rebind() {
      if (state.phase === "idle") return;
      const next = hooks.itemOf(state.id);
      if (next === undefined || hooks.taskOf(state.id) === undefined) return apply({ type: "abort", why: "gone" });
      if (state.phase === "pressed") {
        item = next;
        return;
      }
      if (next !== item) {
        item = next;
        next.setAttribute("data-dragging", "");
        try {
          next.setPointerCapture(state.pointer);
        } catch {
          return apply({ type: "abort", why: "capture" });
        }
      }
      const task = hooks.taskOf(state.id);
      if (task !== undefined) ({ zones: extra, bar } = hooks.offers(task));
      paint();
      pump();
    },
    block(event: Event) {
      if (state.phase === "dragging" || (state.phase === "pressed" && state.kind === "touch" && event.type !== "touchmove")) event.preventDefault();
    },
    click(event: Event) {
      if (!swallowing) return;
      swallowing = false;
      event.preventDefault();
      event.stopPropagation();
    },
    destroy() {
      if (state.phase !== "idle") apply({ type: "abort", why: "unmounted" });
      finish(false);
      stopSwallow();
      swallowing = false;
    },
  };
}
