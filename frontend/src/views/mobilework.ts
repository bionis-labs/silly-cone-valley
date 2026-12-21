import { h } from "../dom.ts";
import { goalRowsOf, routeHref, taskRowsOf, type WorkPart, type WorkRow } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { cornerButton } from "./mobilecorner.ts";
import { emptyState, skeleton } from "./ui.ts";

export type MobileWork = { node: HTMLElement; render: () => void; stop: () => void };

const parts: { id: WorkPart; label: string }[] = [
  { id: "goals", label: "Goals" },
  { id: "tasks", label: "Tasks" },
];

const rowOf = (row: WorkRow): HTMLLIElement =>
  h(
    "li",
    {},
    h(
      row.href === null ? "div" : "a",
      { class: "work-row", "data-id": row.id, ...(row.href === null ? {} : { href: row.href }), "aria-label": [row.title, row.word, row.project, row.line].filter((text) => text !== "").join(", ") },
      h("span", { class: "work-title" }, row.title),
      h("span", { class: "chip", "data-tone": row.tone }, row.word),
      h("span", { class: "work-line" }, [row.project, row.line].filter((text) => text !== "").join(" · ")),
    ),
  );

export function createMobileWork(store: Store, part: WorkPart): MobileWork {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Work");
  const switcher = h(
    "nav",
    { class: "seg mobile-seg", "aria-label": "Work" },
    ...parts.map((item) => h("a", { class: "choice", href: routeHref("work", "", item.id), ...(item.id === part ? { "aria-current": "page" } : {}) }, item.label)),
  );
  const create = cornerButton("plus", part === "goals" ? "New goal" : "New task", "mobile-work-new");
  create.addEventListener("click", () => {
    window.location.hash = routeHref(part === "goals" ? "goalnew" : "tasknew");
  });
  const loading = skeleton(3, "Loading the work");
  const empty = emptyState({ icon: part === "goals" ? "goals" : "tasks", title: part === "goals" ? "No open goals." : "No open tasks.", body: part === "goals" ? "Goals you give the host show up here." : "Tasks the team is working on show up here." });
  const list = h("ul", { class: "work-list" });
  const node = h("section", { class: "mobile-screen mobile-work", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-head-row" }, heading, create), switcher, loading, empty, list);
  let shown = "";

  const render = () => {
    const loaded = store.desk !== null && store.goals !== null;
    const rows = !loaded
      ? []
      : part === "goals"
        ? goalRowsOf(store.goals ?? [], store.tasks, (id) => store.projectNameOf(id))
        : taskRowsOf(store.tasks, (id) => store.projectNameOf(id), (id) => store.nameOf(id));
    create.disabled = !store.can(part === "goals" ? "goal.submit" : "task.create");
    loading.hidden = loaded;
    empty.hidden = !loaded || rows.length > 0;
    list.hidden = rows.length === 0;
    const signature = JSON.stringify(rows);
    if (signature === shown) return;
    shown = signature;
    list.replaceChildren(...rows.map(rowOf));
  };

  return { node, render, stop: () => {} };
}
