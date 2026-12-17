import { bust } from "../bust.ts";
import { h } from "../dom.ts";
import type { FloorView } from "../floormodel.ts";
import { NOTE_COLOURS, wallMore } from "../floorwall.ts";
import type { Pack } from "../pack.ts";
import { hrefOf } from "../router.ts";
import type { Look } from "../voxel.js";

export type Sign = { element: HTMLElement; render: (view: FloorView) => void };

export function createWallSign(pack: Pack, level: "h2" | "h3" = "h2"): Sign {
  const list = h("ul", { class: "floor-legend", "aria-label": "Task wall colours" });
  const extra = h("p", { class: "hint", hidden: true });
  const element = h(
    "section",
    { class: "floor-signs floor-wall-sign", "aria-label": "Task wall" },
    h(level, { tabindex: "-1" }, "Task wall"),
    list,
    extra,
    h("p", { class: "floor-popup-links" }, h("a", { class: "link-button", href: hrefOf.tasks }, "Open the Board")),
  );
  let shown = "";
  return {
    element,
    render(view) {
      const key = JSON.stringify(view.wall.counts) + view.wall.more;
      if (key === shown) return;
      shown = key;
      list.replaceChildren(
        ...view.wall.counts.map(({ stage, title, count }) => {
          const swatch = h("span", { class: "floor-swatch", "aria-hidden": "true" });
          swatch.style.background = NOTE_COLOURS[stage];
          return h("li", {}, swatch, h("span", { class: "floor-legend-name" }, title), h("span", { class: "floor-legend-count" }, String(count)));
        }),
      );
      const more = wallMore(view.wall);
      extra.hidden = more === "";
      extra.textContent = more;
    },
  };
}

export function createUsageSign(pack: Pack, level: "h2" | "h3" = "h2"): Sign {
  const list = h("ul", { class: "floor-usage", "aria-label": "Usage windows" });
  const element = h(
    "section",
    { class: "floor-signs floor-usage-sign", "aria-label": "Usage windows" },
    h(level, { tabindex: "-1" }, "Usage windows"),
    list,
    h("p", { class: "floor-popup-links" }, h("a", { class: "link-button", href: hrefOf.usage }, "Open the Usage page")),
  );
  let shown = "";
  return {
    element,
    render(view) {
      const lines = view.usage.listed.map((reading) => reading.words);
      const key = JSON.stringify(lines);
      if (key === shown) return;
      shown = key;
      list.replaceChildren(...lines.map((line) => h("li", {}, line)));
    },
  };
}

export function createYouCard(): { element: HTMLElement; render: (look: Look, now?: boolean) => void; doing: (text: string | null) => void } {
  const face = h("div", { class: "floor-you-bust" });
  const now = h("p", { class: "hint floor-you-now", hidden: true });
  const element = h(
    "section",
    { class: "floor-signs floor-you", "aria-label": "You" },
    h("h2", { tabindex: "-1" }, "You"),
    face,
    now,
    h("p", { class: "floor-popup-links" }, h("a", { class: "link-button", href: hrefOf.figure }, "Edit your look")),
  );
  let shown = "";
  return {
    element,
    render(look, now = !element.hidden) {
      if (!now) return;
      const key = JSON.stringify(look);
      if (key === shown) return;
      shown = key;
      face.replaceChildren(bust(look, "xl", "idle"));
    },
    doing(text) {
      now.hidden = text === null;
      now.textContent = text ?? "";
    },
  };
}
