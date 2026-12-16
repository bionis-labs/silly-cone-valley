import { glyph, h } from "../dom.ts";
import { activityDue } from "../floordoing.ts";
import { doneDue } from "../floormodel.ts";
import { coneLabel } from "../floorneeds.ts";
import { bust, bustStateOf } from "../bust.ts";
import { earliest, gridOf, quietNote, tilesOf, type Tile } from "../minimodel.ts";
import { showPack } from "../pack.ts";
import { progressDue } from "../progressmodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { floorViewOf } from "./floorview.ts";
import { stateTones } from "./floorchip.ts";
import { pixelDigits } from "./ui.ts";

export type MiniParts = { needs: HTMLElement; grid: HTMLElement; open: HTMLButtonElement };
export type MiniEnv = { wall: () => number; later: (ms: number, run: () => void) => () => void };

const tileOf = (tile: Tile, pack = showPack): HTMLButtonElement =>
  h(
    "button",
    { type: "button", class: "mini-tile", "data-id": tile.id, "data-state": tile.state, "data-tone": stateTones[tile.state], "aria-label": `${tile.name}, ${tile.word.toLowerCase()}${tile.line === "" ? "" : `, ${tile.line}`}. ${tile.role}.`, tabindex: -1 },
    bust(tile.look, "md", bustStateOf(tile.state)),
    h("span", { class: "mini-name" }, tile.name),
    h("span", { class: "chip", "data-tone": stateTones[tile.state] }, glyph(pack.glyphs[tile.state]), tile.word),
    h("span", { class: "mini-line" }, tile.line),
  );

export function arrowTarget(key: string, index: number, count: number, columns: number): number | null {
  switch (key) {
    case "ArrowRight":
      return Math.min(index + 1, count - 1);
    case "ArrowLeft":
      return Math.max(index - 1, 0);
    case "ArrowDown":
      return Math.min(index + columns, count - 1);
    case "ArrowUp":
      return Math.max(index - columns, 0);
    case "Home":
      return 0;
    case "End":
      return count - 1;
    default:
      return null;
  }
}

export function mountMini(parts: MiniParts, store: Store, env: MiniEnv, go: (href: string) => void, resize: (width: number, height: number) => void): () => void {
  const pack = showPack;
  let shown = "";
  let columns = 3;
  let wakeAt: number | null = null;
  let cancelWake: (() => void) | null = null;
  let sized = "";

  function wake(now: number) {
    const next = earliest([doneDue(store.doneMarks, now), activityDue(store.activityMarks, now), progressDue(store.progressFacts.lists, now)]);
    if (next === null || (wakeAt !== null && next >= wakeAt)) return;
    cancelWake?.();
    wakeAt = next;
    cancelWake = env.later(next - now, () => {
      wakeAt = null;
      cancelWake = null;
      render();
    });
  }

  function tiles(): HTMLButtonElement[] {
    return Array.from(parts.grid.querySelectorAll<HTMLButtonElement>(".mini-tile"));
  }

  function rove(to: HTMLButtonElement | undefined, focus: boolean) {
    if (to === undefined) return;
    for (const tile of tiles()) tile.tabIndex = tile === to ? 0 : -1;
    if (focus) to.focus();
  }

  function render() {
    const now = env.wall();
    const loaded = store.desk !== null;
    const live = loaded && store.connection === "live";
    const view = floorViewOf(store, pack, now);
    wake(now);
    const list = live ? tilesOf(view) : [];
    const waiting = live ? view.waiting : 0;
    const note = quietNote(store.connection, loaded);
    const signature = JSON.stringify([list, waiting, note]);
    if (signature !== shown) {
      shown = signature;
      const focused = (document.activeElement as HTMLElement | null)?.closest<HTMLElement>(".mini-tile")?.dataset.id;
      parts.needs.replaceChildren(glyph(pack.glyphs.needs_you), h("span", { class: "mini-needs-word", "aria-hidden": "true" }, "Needs you"), pixelDigits(waiting));
      parts.needs.setAttribute("aria-label", coneLabel(waiting));
      parts.needs.dataset.waiting = String(waiting);
      const built = list.map((tile) => tileOf(tile, pack));
      parts.grid.replaceChildren(...built, ...(note === "" ? [] : [h("p", { class: "mini-note" }, note)]));
      const back = built.find((tile) => tile.dataset.id === focused);
      rove(back ?? built[0], back !== undefined);
      columns = gridOf(list.length).columns;
    }
    const grid = gridOf(list.length);
    parts.grid.style.setProperty("--mini-columns", String(grid.columns));
    const wanted = `${grid.width} ${grid.height}`;
    if (wanted !== sized) {
      sized = wanted;
      resize(grid.width, grid.height);
    }
  }

  parts.open.addEventListener("click", () => go(hrefOf.floor));
  parts.grid.addEventListener("click", (event) => {
    const tile = (event.target as HTMLElement).closest<HTMLElement>(".mini-tile");
    if (tile?.dataset.id !== undefined) go(hrefOf.persona(tile.dataset.id));
  });
  parts.grid.addEventListener("keydown", (event) => {
    const all = tiles();
    const index = all.findIndex((tile) => tile === document.activeElement);
    if (index < 0) return;
    const to = arrowTarget(event.key, index, all.length, columns);
    if (to === null) return;
    event.preventDefault();
    rove(all[to], true);
  });
  parts.grid.addEventListener("focusin", (event) => {
    const tile = (event.target as HTMLElement).closest<HTMLButtonElement>(".mini-tile");
    if (tile !== null) rove(tile, false);
  });

  render();
  const stopStore = store.subscribe(render);
  const unfollowUsage = store.followUsage();
  return () => {
    stopStore();
    unfollowUsage();
    cancelWake?.();
  };
}
