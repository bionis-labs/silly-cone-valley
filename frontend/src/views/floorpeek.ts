import { bdi, h, partNode } from "../dom.ts";
import type { Details } from "../floornav.ts";
import { placePopup, type Box } from "../floorpopover.ts";

const PEEK_GAP = 6;

export type Peek = { element: HTMLElement; show: (details: Details | null, anchor: Box | null, stage: { width: number; height: number }) => void };

export function createPeek(): Peek {
  const element = h("div", { class: "floor-peek", "aria-hidden": "true", hidden: true });
  return {
    element,
    show(details, anchor, stage) {
      if (details === null || anchor === null || stage.width <= 0 || stage.height <= 0) {
        element.hidden = true;
        return;
      }
      const sub = details.title === "" ? details.role : `${details.role}, ${details.title}`;
      element.replaceChildren(
        h("strong", {}, bdi(details.name)),
        h("span", { class: "row-meta" }, bdi(sub)),
        h("span", {}, details.word, ...(details.parts.length === 0 ? [] : [" ", ...details.parts.map(partNode)])),
        ...(details.activity.length === 0 ? [] : [h("span", { class: "floor-peek-doing" }, "Now: ", ...details.activity.map(partNode))]),
      );
      element.hidden = false;
      const placed = placePopup(anchor, { w: element.offsetWidth, h: element.offsetHeight }, { w: stage.width, h: stage.height }, PEEK_GAP);
      element.style.transform = `translate(${placed.x.toFixed(1)}px, ${placed.y.toFixed(1)}px)`;
    },
  };
}
