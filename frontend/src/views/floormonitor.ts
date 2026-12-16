import { bdi, h } from "../dom.ts";
import { loopWanted } from "../floormotion.ts";
import { NoContextError } from "../floorpaint.ts";
import { isIdle, monitorLabel, REFRESH_MS, rowsOf, scrollOffset, spokenLine, type MonitorView, type Row, type RowKind } from "../monitormodel.ts";
import { paintScreen, rowsFit, SCREEN_HEIGHT, SCREEN_WIDTH, tonesOf } from "../monitorscreen.ts";
import type { Pack } from "../pack.ts";
import type { StageEnv } from "./floorstage.ts";

export type MonitorEnv = Pick<StageEnv, "canvas" | "ratio" | "clock" | "frame" | "later" | "visible">;

export type MonitorHooks = { read: (personaId: string) => Promise<MonitorView | null>; moving: () => boolean };

export type MonitorPanel = { element: HTMLElement; show: (personaId: string, name: string) => void; hide: () => void; stop: () => void; focusTarget: () => HTMLElement };

const FRAME_MS = 1000 / 30;
const MARKS: Partial<Record<RowKind, string>> = { add: "+", remove: "-", hunk: "@", context: " " };

export function createMonitor(pack: Pack, env: MonitorEnv, hooks: MonitorHooks): MonitorPanel {
  const tones = tonesOf(pack);
  const heading = h("h2", { tabindex: "-1" }, "Monitor");
  const canvas = env.canvas(SCREEN_WIDTH, SCREEN_HEIGHT);
  canvas.setAttribute("class", "floor-monitor-screen");
  canvas.setAttribute("aria-hidden", "true");
  const list = h("ul", { class: "floor-monitor-lines" });
  const region = h("div", { class: "floor-monitor-text", role: "region", "aria-label": "Changes in the working folder", tabindex: "0", dir: "ltr" }, list);
  const element = h("section", { class: "panel floor-monitor", "aria-label": "Monitor" }, heading, canvas, region);
  let who: { id: string; name: string } | null = null;
  let rows: Row[] = [];
  let view: MonitorView | null = null;
  let token = 0;
  let startedAt = 0;
  let cancelRefresh: (() => void) | null = null;
  let chain = false;
  let lastPaint = Number.NEGATIVE_INFINITY;
  let broken = false;

  const ratio = () => env.ratio();

  function paint(now: number) {
    if (who === null || broken) return;
    const dpr = ratio();
    const width = Math.round(SCREEN_WIDTH * dpr);
    const height = Math.round(SCREEN_HEIGHT * dpr);
    if (canvas.width !== width) canvas.width = width;
    if (canvas.height !== height) canvas.height = height;
    const ctx = canvas.getContext("2d");
    try {
      if (ctx === null) throw new NoContextError("no 2D canvas");
      const offset = hooks.moving() ? scrollOffset(rows.length, rowsFit(), (now - startedAt) / 1000) : 0;
      paintScreen(ctx, tones, { rows, offset }, dpr);
    } catch (error) {
      if (!(error instanceof NoContextError)) throw error;
      broken = true;
      canvas.hidden = true;
    }
    lastPaint = now;
  }

  const scrolls = (): boolean => who !== null && rows.length > rowsFit() && loopWanted({ motion: hooks.moving(), animating: true, walking: false, visible: env.visible() });

  function frame() {
    if (!scrolls()) {
      chain = false;
      return;
    }
    const now = env.clock();
    if (now - lastPaint >= FRAME_MS) paint(now);
    env.frame(frame);
  }

  function wake() {
    if (chain || !scrolls()) return;
    chain = true;
    env.frame(frame);
  }

  function renderText() {
    list.replaceChildren(
      ...rows.map((row) => {
        const item = h("li", { "data-kind": row.kind });
        const mark = MARKS[row.kind];
        item.append(h("span", { class: "visually-hidden" }, `${spokenLine(row).split(":")[0]}: `), ...(mark === undefined ? [] : [h("span", { "aria-hidden": "true", class: "floor-monitor-mark" }, mark)]));
        if (row.kind === "more") item.append("...");
        else item.append(bdi(row.text), ...(row.stat === undefined ? [] : [` ${row.stat}`]));
        return item;
      }),
    );
  }

  function accept(next: MonitorView | null) {
    view = next;
    rows = next === null || isIdle(next) ? [] : rowsOf(next);
    if (who !== null) element.setAttribute("aria-label", monitorLabel(who.name, view));
    renderText();
    paint(env.clock());
    wake();
  }

  function refresh(id: string, mine: number) {
    void hooks.read(id).then(
      (next) => {
        if (mine !== token) return;
        accept(next);
        schedule(id, mine);
      },
      () => {
        if (mine === token) schedule(id, mine);
      },
    );
  }

  function schedule(id: string, mine: number) {
    cancelRefresh?.();
    cancelRefresh = null;
    if (!hooks.moving() || mine !== token) return;
    cancelRefresh = env.later(REFRESH_MS, () => {
      cancelRefresh = null;
      if (env.visible()) refresh(id, mine);
      else schedule(id, mine);
    });
  }

  return {
    element,
    focusTarget: () => heading,
    show(id, name) {
      who = { id, name };
      token++;
      cancelRefresh?.();
      cancelRefresh = null;
      heading.replaceChildren(bdi(name), "'s monitor");
      element.setAttribute("aria-label", monitorLabel(name, null));
      startedAt = env.clock();
      rows = [];
      view = null;
      renderText();
      canvas.hidden = broken;
      paint(startedAt);
      refresh(id, token);
    },
    hide() {
      who = null;
      token++;
      cancelRefresh?.();
      cancelRefresh = null;
    },
    stop() {
      who = null;
      token++;
      cancelRefresh?.();
      cancelRefresh = null;
    },
  };
}
