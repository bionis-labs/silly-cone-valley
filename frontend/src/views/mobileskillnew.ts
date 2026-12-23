import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { createSkillInstall } from "./skillinstall.ts";
import { screenHead } from "./pagehead.ts";
import { toast } from "./ui.ts";

export type MobileSkillNew = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileSkillNew(store: Store): MobileSkillNew {
  const head = screenHead({ title: "Install a skill", back: { to: "Skills", href: routeHref("skills") } });
  const install = createSkillInstall(store, {
    onInstalled(installed) {
      toast(`Installed ${installed.id}. It is off for every persona until you switch it on.`);
      window.location.hash = routeHref("skills");
    },
  });
  const node = h(
    "section",
    { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" },
    head.node,
    h("div", { class: "mobile-goal-body" }, install.form, install.problem, install.status, install.panel.node),
  );
  return { node, render: install.paint, stop: install.close };
}
