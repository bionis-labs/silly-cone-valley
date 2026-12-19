import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { createSkillInstall } from "./skillinstall.ts";
import { toast } from "./ui.ts";

export type MobileSkillNew = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileSkillNew(store: Store): MobileSkillNew {
  const back = h("a", { class: "mobile-back", href: routeHref("skills") }, "Back to Skills");
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Install a skill");
  const install = createSkillInstall(store, {
    onInstalled(installed) {
      toast(`Installed ${installed.id}. It is off for every persona until you switch it on.`);
      window.location.hash = routeHref("skills");
    },
  });
  const node = h(
    "section",
    { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" },
    h("div", { class: "mobile-talk-head" }, back, heading),
    h("div", { class: "mobile-goal-body" }, install.form, install.problem, install.status, install.panel.node),
  );
  return { node, render: install.paint, stop: install.close };
}
