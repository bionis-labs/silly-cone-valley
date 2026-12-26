import type { Project } from "../api.ts";
import { tabTitle } from "../format.ts";
import { bdi, chip, h } from "../dom.ts";
import { hrefOf } from "../router.ts";
import { headingOf, homeOf, isFolder } from "../rootsmodel.ts";
import type { Store } from "../store.ts";
import { createAutoApproval } from "./autoapproval.ts";
import { createProjectKnowledge } from "./projectknowledge.ts";
import { createRootsSection } from "./projectroots.ts";
import { pageHead } from "./pagehead.ts";

export function mountProject(host: HTMLElement, store: Store, id: string): () => void {
  const head = pageHead({ title: "Project", kind: "name", crumb: [h("a", { href: hrefOf.projects }, "Projects")], actions: [h("a", { class: "link-button", href: hrefOf.tasksWhere({ project: id }) }, "Tasks"), h("a", { class: "link-button quiet", href: hrefOf.city(id) }, "City view")] });
  const heading = head.title;
  const homePath = h("dd", { class: "mono", id: "project-home" });
  const branchValue = h("dd", { class: "mono", id: "project-branch" });
  const branchFact = h("div", {}, h("dt", {}, "Branch"), branchValue);
  const countTerm = h("dt", {});
  const countValue = h("dd", { id: "project-roots-count" });
  const autoValue = h("dd", { id: "project-auto-status" });
  const rail = h(
    "aside",
    { class: "record-side", "aria-label": "About this project" },
    h("dl", { class: "record-facts" }, h("div", {}, h("dt", {}, "Home"), homePath), branchFact, h("div", {}, countTerm, countValue), h("div", {}, h("dt", {}, "Plan auto-approval"), autoValue)),
  );
  const missing = h("p", { class: "lede", hidden: true }, "This project is not on the board. ", h("a", { href: hrefOf.projects }, "Back to Projects"));
  const auto = createAutoApproval(store, id, hrefOf.goal);
  const roots = createRootsSection(store, id);
  const knowledge = createProjectKnowledge(store, id);
  const content = h("div", { class: "record project-page" }, h("div", { class: "record-main" }, roots.node, auto.form, knowledge.node), rail);
  host.append(...head.nodes, missing, content);

  function projectOf(): Project | undefined {
    return store.board?.projects.find((project) => project.id === id);
  }

  function render() {
    const project = projectOf();
    content.hidden = project === undefined;
    missing.hidden = project !== undefined || store.board === null;
    if (!project) return;
    roots.render(project);
    heading.replaceChildren(bdi(project.name));
    heading.setAttribute("title", project.name);
    document.title = tabTitle(project.name);
    const home = homeOf(project);
    homePath.textContent = home === undefined ? "" : home.path;
    homePath.setAttribute("title", homePath.textContent);
    branchFact.hidden = home === undefined || isFolder(home);
    branchValue.textContent = home?.branch ?? "";
    countTerm.textContent = headingOf(project.roots);
    countValue.textContent = String(project.roots.length);
    autoValue.replaceChildren(chip(project.auto_approval.on ? "On" : "Off", project.auto_approval.on ? "ok" : "idle"));
    auto.render(project);
  }

  render();
  const stop = store.subscribe(render);
  return () => {
    stop();
    knowledge.close();
  };
}
