import { bdi, h } from "../dom.ts";
import type { Consult, ReviewChoice } from "../events.ts";
import { choiceLine, consultTitle, levelOf, reviewLevels, type ReviewLevel } from "../reviewmodel.ts";

export function reviewSelect(id: string, level: ReviewLevel, describedBy: string): HTMLSelectElement {
  const select = h("select", { id, "aria-describedby": describedBy }, ...reviewLevels.map((entry) => h("option", { value: entry.id }, entry.label)));
  select.value = level;
  return select;
}

export function choiceNote(choice: ReviewChoice | undefined): HTMLElement {
  const line = choiceLine(choice);
  return h("p", { class: "row-meta" }, `${line.summary}.`, line.reason === "" ? null : " ", line.reason === "" ? null : bdi(line.reason));
}

export function consultList(consults: readonly Consult[] | undefined): HTMLElement | null {
  if (consults === undefined || consults.length === 0) return null;
  return h("ul", { class: "plain-list consults", "aria-label": "Consults after the review" }, ...consults.map(({ role, ask }) => h("li", { class: "row-meta" }, `${consultTitle(role)}: `, bdi(ask))));
}

export const legendId = "plan-review-legend";

export function reviewLegend(): HTMLElement {
  return h(
    "div",
    { class: "review-legend", id: legendId },
    h("p", { class: "field-label" }, "Review levels"),
    h("ul", { class: "plain-list" }, ...reviewLevels.map((entry) => h("li", { class: "row-meta" }, h("strong", {}, `${entry.label}: `), entry.meaning))),
  );
}

export type PlanReview = { select: HTMLSelectElement; node: HTMLElement; show: (level: ReviewLevel) => void };

export function planReview(key: string, index: number, choice: ReviewChoice | undefined, level: ReviewLevel): PlanReview {
  const selectId = `plan-review-${index}`;
  const meaningId = `${selectId}-meaning`;
  const select = reviewSelect(selectId, level, `${meaningId} ${legendId}`);
  const meaning = h("p", { class: "row-meta", id: meaningId });
  const planned = levelOf(choice);
  const show = (next: ReviewLevel) => {
    meaning.textContent = next === planned ? "" : "You changed this from the host's choice. It is sent when you approve.";
    meaning.hidden = next === planned;
  };
  show(level);
  const node = h("div", { class: "review-pick", "data-key": key }, h("label", { class: "field-label", for: selectId }, "Review"), select, choiceNote(choice), meaning, consultList(choice?.consults));
  return { select, node, show };
}
