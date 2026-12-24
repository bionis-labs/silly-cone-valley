import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { screenHead } from "./pagehead.ts";
import { mountSchedules } from "./schedules.ts";

export type MobileSchedules = { node: HTMLElement; stop: () => void };

export function createMobileSchedules(store: Store): MobileSchedules {
  const head = screenHead({ title: "Schedules", back: { to: "More", href: routeHref("more") } });
  const node = h("section", { class: "mobile-screen mobile-work mobile-schedules", "aria-labelledby": "mobile-title" }, head.node);
  return { node, stop: mountSchedules(node, store, head.title) };
}
