import { h } from "../dom.ts";
import { routeHref, runRowsOf, type RunRow } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { emptyState, skeleton } from "./ui.ts";

export type MobileRuns = { node: HTMLElement; render: () => void; stop: () => void };

const rowOf = (row: RunRow): HTMLLIElement =>
  h(
    "li",
    {},
    h(
      "a",
      { class: "work-row", "data-id": row.id, href: row.href, "aria-label": [row.name, row.word, row.needsYou ? "needs you" : "", row.line].filter((part) => part !== "").join(", ") },
      h("span", { class: "work-title" }, row.name),
      h("span", { class: "chip", "data-tone": row.needsYou ? "signal" : row.tone }, row.needsYou ? "Needs you" : row.word),
      h("span", { class: "work-line" }, row.line),
    ),
  );

export function createMobileRuns(store: Store): MobileRuns {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Runs");
  const back = h("a", { class: "mobile-back", href: routeHref("more") }, "Back to More");
  const loading = skeleton(4, "Loading runs");
  const empty = emptyState({ icon: "activity", title: "No runs yet.", body: "When someone answers a message or works on a task, the run appears here." });
  const list = h("ul", { class: "work-list" });
  const older = h("button", { type: "button", class: "quiet", hidden: true }, "Show older runs");
  older.addEventListener("click", () => void store.loadRunHistory(true));
  const node = h("section", { class: "mobile-screen mobile-work", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), loading, empty, list, older);
  let shown = "";
  let asked = false;

  function render() {
    if (!asked && store.desk !== null) {
      asked = true;
      void store.loadRunHistory();
    }
    const loaded = store.desk !== null && store.runHistory !== null;
    const rows = loaded ? runRowsOf(store.runs, store.runHistory?.runs ?? [], (id) => store.nameOf(id)) : [];
    loading.hidden = loaded;
    empty.hidden = !loaded || rows.length > 0;
    list.hidden = rows.length === 0;
    older.hidden = !(store.runHistory?.more ?? false);
    const signature = JSON.stringify(rows);
    if (signature === shown) return;
    shown = signature;
    list.replaceChildren(...rows.map(rowOf));
  }

  return { node, render, stop: () => {} };
}
