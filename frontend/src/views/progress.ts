import { h, partNode } from "../dom.ts";
import { clockTime, visible } from "../format.ts";
import { pixelIcon } from "../pixelsvg.ts";
import { countText, progressIcons, stateWordOf, summaryParts, type Progress } from "../progressmodel.ts";

export const setAtText = (list: Progress): string => `Set at ${clockTime(list.at)}.`;

export function handedInText(at: string, attempt: number | null): string {
  return `Handed in at ${clockTime(at)}${attempt === null ? "" : `, attempt ${attempt}`}.`;
}

export function progressItems(list: Progress): HTMLUListElement {
  return h(
    "ul",
    { class: "progress-list", "aria-label": `Progress, ${countText(list)}` },
    ...list.items.map((item) =>
      h(
        "li",
        { class: "progress-item", "data-state": item.state },
        pixelIcon(progressIcons[item.state]),
        h("span", { class: "progress-state" }, stateWordOf(item.state)),
        h("span", { class: "visually-hidden" }, ", "),
        h("bdi", { class: "progress-text" }, visible(item.text)),
      ),
    ),
  );
}

export type ProgressLine = { element: HTMLDetailsElement; render: (list: Progress | null) => void };

export function createProgressLine(id: string): ProgressLine {
  const summary = h("summary", { class: "progress-summary" });
  const body = h("div", { class: "progress-body" });
  const element = h("details", { class: "progress-details", id, hidden: true }, summary, body);
  let shown = "";
  return {
    element,
    render(list) {
      const key = JSON.stringify(list);
      if (key === shown) return;
      shown = key;
      element.hidden = list === null;
      if (list === null) return;
      summary.replaceChildren(...summaryParts(list).map(partNode));
      body.replaceChildren(progressItems(list), h("p", { class: "hint progress-meta" }, setAtText(list)));
    },
  };
}
