import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import { parseSearch } from "../router.ts";
import type { Store } from "../store.ts";
import { screenHead } from "./pagehead.ts";
import { createSearchPanel } from "./search.ts";

export type MobileSearch = { node: HTMLElement; render: () => void; stop: () => void; focus?: () => void };

export function createMobileSearch(store: Store): MobileSearch {
  const asked = parseSearch(window.location.hash) ?? { q: "", persona: "" };
  const panel = createSearchPanel(store, { ...asked, hitHref: (hit) => (hit.kind === "room" ? routeHref("room", hit.room) : `${routeHref("talk", hit.persona)}?at=${hit.seq}`) });
  const head = screenHead({ title: "Search", back: { to: "More", href: routeHref("more") } });
  const node = h("section", { class: "mobile-screen mobile-work mobile-search", "aria-labelledby": "mobile-title" }, head.node, ...panel.nodes);
  return { node, render: panel.render, stop: panel.stop, focus: asked.q === "" ? panel.focus : undefined };
}
