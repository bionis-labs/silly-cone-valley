import { bdi, h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { createAutoApproval } from "./autoapproval.ts";
import { screenHead } from "./pagehead.ts";
import { createRootsSection } from "./projectroots.ts";
import { emptyState, skeleton } from "./ui.ts";

export type MobileProject = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileProject(store: Store, id: string): MobileProject {
  const head = screenHead({ title: "Project", back: { to: "Projects", href: routeHref("projects") } });
  const loading = skeleton(3, "Loading the project");
  const missing = emptyState({ icon: "projects", title: "This project is gone.", body: "Go back and choose another one." });
  const roots = createRootsSection(store, id, true);
  const auto = createAutoApproval(store, id, (goalId) => routeHref("goal", goalId));
  const content = h("div", { class: "mobile-project" }, roots.node, auto.form);
  const node = h("section", { class: "mobile-screen mobile-work", "aria-labelledby": "mobile-title" }, head.node, loading, missing, content);

  function render() {
    const project = store.board?.projects.find((candidate) => candidate.id === id);
    loading.hidden = store.board !== null;
    missing.hidden = store.board === null || project !== undefined;
    content.hidden = project === undefined;
    if (project === undefined) return;
    head.title.replaceChildren(bdi(project.name));
    roots.render(project);
    auto.render(project);
  }

  return { node, render, stop: () => {} };
}
