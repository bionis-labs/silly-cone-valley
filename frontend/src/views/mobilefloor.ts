import { bust, bustStateOf } from "../bust.ts";
import { glyph, h } from "../dom.ts";
import { activityDue } from "../floordoing.ts";
import { doneDue } from "../floormodel.ts";
import { hireListOf } from "../hiremodel.ts";
import { rowsOf, routeHref, type PersonRow } from "../mobilemodel.ts";
import { showPack } from "../pack.ts";
import { progressDue } from "../progressmodel.ts";
import type { Store } from "../store.ts";
import { floorViewOf } from "./floorview.ts";
import { createHireList } from "./hirelist.ts";
import { createPendingList } from "./pending.ts";
import { stateTones } from "./floorchip.ts";
import { cornerButton } from "./mobilecorner.ts";
import { screenHead } from "./pagehead.ts";
import { emptyState, sectionHead, skeleton } from "./ui.ts";

const earliest = (times: readonly (number | null)[]): number | null => {
  const due = times.filter((at) => at !== null);
  return due.length === 0 ? null : Math.min(...due);
};

export type MobileFloor = { node: HTMLElement; render: () => void; stop: () => void };

const rowOf = (row: PersonRow): HTMLLIElement =>
  h(
    "li",
    {},
    h(
      "a",
      { class: "person-row", href: row.href, "data-id": row.id, "data-state": row.state, "aria-label": [row.name, row.word, row.line].filter((text) => text !== "").join(", ") },
      bust(row.look, "md", bustStateOf(row.state)),
      h("span", { class: "person-name" }, row.name),
      h("span", { class: "chip", "data-tone": stateTones[row.state] }, glyph(showPack.glyphs[row.state]), row.word),
      h("span", { class: "person-line" }, row.line),
    ),
  );

export function createMobileFloor(store: Store): MobileFloor {
  const add = cornerButton("plus", "Add a persona", "mobile-person-new");
  const head = screenHead({ title: "Floor", action: add });
  const heading = head.title;
  add.addEventListener("click", () => {
    window.location.hash = routeHref("personnew");
  });
  const pending = createPendingList(store, () => heading);
  const hires = createHireList(store, "floor", () => heading);
  const hireHead = sectionHead("People you can hire");
  const loading = skeleton(3, "Loading the team");
  const empty = emptyState({ icon: "team", title: "Nobody is on the floor yet.", body: "People you hire show up here, with what they are doing." });
  const list = h("ul", { class: "person-list" });
  const node = h("section", { class: "mobile-screen mobile-floor", "aria-labelledby": "mobile-title" }, head.node, pending.element, loading, empty, list, hireHead.head, hires.root);
  let shown = "";
  let wakeAt: number | null = null;
  let wake: number | null = null;

  const schedule = (now: number) => {
    const next = earliest([doneDue(store.doneMarks, now), activityDue(store.activityMarks, now), progressDue(store.progressFacts.lists, now)]);
    if (next === null || (wakeAt !== null && next >= wakeAt)) return;
    if (wake !== null) window.clearTimeout(wake);
    wakeAt = next;
    wake = window.setTimeout(() => {
      wakeAt = null;
      wake = null;
      render();
    }, Math.max(0, next - now));
  };

  const render = () => {
    const loaded = store.desk !== null;
    const now = store.now();
    const rows = loaded ? rowsOf(floorViewOf(store, showPack, now)) : [];
    schedule(now);
    add.disabled = !store.can("persona.add");
    pending.render();
    hires.render();
    const hirable = loaded && hireListOf(store.hirable, store.roster.length).entries.length > 0;
    hireHead.head.hidden = !hirable;
    hires.root.hidden = !hirable;
    loading.hidden = loaded;
    empty.hidden = !loaded || rows.length > 0;
    list.hidden = rows.length === 0;
    const signature = JSON.stringify(rows);
    if (signature === shown) return;
    shown = signature;
    const active = document.activeElement as HTMLElement | null;
    const focused = active !== null && list.contains(active) ? active.getAttribute("data-id") : null;
    const built = rows.map(rowOf);
    list.replaceChildren(...built);
    if (focused !== null) built.find((item) => item.querySelector("a")?.getAttribute("data-id") === focused)?.querySelector<HTMLElement>("a")?.focus({ preventScroll: true });
  };

  const stop = () => {
    if (wake !== null) window.clearTimeout(wake);
    wake = null;
    wakeAt = null;
    hires.stop();
  };

  return { node, render, stop };
}
