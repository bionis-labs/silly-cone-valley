import { personaBust } from "../bust.ts";
import { bdi, h } from "../dom.ts";
import { andList } from "../rootsmodel.ts";
import type { Card } from "../runsummary.ts";
import type { Store } from "../store.ts";
import { sectionHead } from "./ui.ts";

export function runSummaryCard(store: Pick<Store, "bustOf" | "nameOf">, card: Card, title: string, id: string, extra: HTMLElement | null = null): HTMLElement {
  const heading = sectionHead(title, { id });
  const names = andList(card.personaIds.map((personaId) => store.nameOf(personaId)));
  return h(
    "section",
    { class: "panel run-summary", "aria-labelledby": id },
    h("div", { class: "run-summary-head" }, h("span", { class: "run-summary-busts", "aria-hidden": "true" }, ...card.personaIds.map((personaId) => personaBust(store.bustOf(personaId), "md", "done"))), heading.head),
    names === "" ? null : h("p", { class: "row-meta" }, bdi(names)),
    h("ul", { class: "run-stats" }, ...card.stats.map((stat) => h("li", {}, h("strong", {}, stat.value), " ", h("span", {}, stat.label)))),
    card.gates === "" ? null : h("p", {}, card.gates),
    card.where === "" ? null : h("p", {}, card.where),
    extra,
  );
}
