import { h } from "../dom.ts";
import { routeHref, type MobileScreen } from "../mobilemodel.ts";
import { metersOf } from "../usagemodel.ts";
import type { Store } from "../store.ts";
import { screenHead } from "./pagehead.ts";
import { emptyState, sectionHead } from "./ui.ts";

export type MobileMore = { node: HTMLElement; render: () => void; stop: () => void };

const places: { screen: MobileScreen; label: string }[] = [
  { screen: "brief", label: "Morning brief" },
  { screen: "search", label: "Search chats" },
  { screen: "projects", label: "Projects" },
  { screen: "runs", label: "Runs" },
  { screen: "schedules", label: "Schedules" },
  { screen: "records", label: "Records" },
  { screen: "knowledge", label: "Knowledge" },
  { screen: "skills", label: "Skills" },
  { screen: "rooms", label: "War rooms" },
  { screen: "footprint", label: "Footprint" },
  { screen: "settings", label: "Settings" },
];

export function createMobileMore(store: Store): MobileMore {
  const menu = h("ul", { class: "work-list" }, ...places.map((place) => h("li", {}, h("a", { class: "work-row", href: routeHref(place.screen) }, h("span", { class: "work-title" }, place.label)))));
  const usageHead = sectionHead("Usage");
  const none = emptyState({ icon: "usage", title: "No usage reported yet.", body: "Claude Code reports it while someone works." });
  const facts = h("dl", { class: "mobile-facts" });
  const node = h("section", { class: "mobile-screen mobile-more", "aria-labelledby": "mobile-title" }, screenHead({ title: "More" }).node, menu, usageHead.head, none, facts);

  const render = () => {
    const meters = metersOf(store.usage, store.now());
    none.hidden = meters.length > 0;
    facts.hidden = meters.length === 0;
    facts.replaceChildren(...meters.flatMap((meter) => [h("dt", {}, meter.label), h("dd", {}, meter.share, meter.reset === "" ? "" : ` · ${meter.reset}`)]));
  };

  return { node, render, stop: () => {} };
}
