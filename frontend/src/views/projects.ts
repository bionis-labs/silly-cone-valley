import type { Project } from "../api.ts";
import { h, keepFocus, type Child } from "../dom.ts";
import { hrefOf } from "../router.ts";
import { folderParts, homeLabel } from "../rootsmodel.ts";
import { autoApprovalText } from "../settingsmodel.ts";
import type { Store } from "../store.ts";
import { formDialog } from "./formdialog.ts";
import { createProjectForm } from "./projectform.ts";
import { pageHead } from "./pagehead.ts";
import { emptyState, skeleton } from "./ui.ts";

function projectFacts(project: Project, open: number): Child[] {
  const { path, more } = folderParts(project);
  return [h("code", { class: "mono", title: path }, path), more === "" ? "" : ` and ${more}`, ", ", h("span", { class: "mono" }, String(open)), ` open ${open === 1 ? "task" : "tasks"}`];
}

export function mountProjects(host: HTMLElement, store: Store): () => void {
  let shown = "";
  const addButton = h("button", { type: "button", class: "primary", id: "projects-add", "aria-haspopup": "dialog" }, "Add a project");
  const head = pageHead({ title: "Projects", numbers: ["Projects"], actions: [addButton] });
  const list = h("ul", { class: "rows", "aria-label": "Projects", "data-arrivals": "projects" });
  const loading = skeleton(3, "Loading the projects");
  const emptyAdd = h("button", { type: "button", class: "primary", id: "projects-add-empty", "aria-haspopup": "dialog" }, "Add a project");
  const empty = emptyState({ icon: "projects", title: "No projects yet", body: "Add a repository or a folder, and personas can work on tasks in it.", action: emptyAdd });
  empty.hidden = true;
  const adding = createProjectForm(store, (_project, missed) => {
    if (missed !== "") return;
    modal.close();
    window.setTimeout(() => (emptyAdd.hidden ? addButton : emptyAdd).focus(), 1);
  }, false);
  const modal = formDialog("project-dialog", "Add a project", true, adding.form);

  function open(opener: HTMLElement) {
    modal.open(opener, () => adding.focus());
  }
  addButton.addEventListener("click", () => open(addButton));
  emptyAdd.addEventListener("click", () => open(emptyAdd));

  function render() {
    adding.render();
    addButton.disabled = emptyAdd.disabled = !store.can("project.add");
    const projects = store.board?.projects ?? [];
    head.showNumbers([{ label: "Projects", value: store.board === null ? null : projects.length }]);
    const signature = JSON.stringify([projects, store.tasks.map((task) => [task.project_id, task.state])]);
    if (signature !== shown) {
      shown = signature;
      keepFocus(list, () => list.replaceChildren(
        ...projects.map((project) => {
          const mine = store.tasks.filter((task) => task.project_id === project.id);
          const open = mine.filter((task) => !["done", "frozen", "cancelled"].includes(task.state)).length;
          return h(
            "li",
            { class: "row project-row" },
            h("a", { class: "row-title", href: hrefOf.project(project.id) }, project.name),
            h("span", { class: "row-meta" }, `${homeLabel(project)}. ${autoApprovalText(project)}`),
            h("span", { class: "row-meta" }, ...projectFacts(project, open)),
            h("a", { class: "link-button quiet project-city", href: hrefOf.city(project.id) }, "City view"),
          );
        }),
      ));
    }
    loading.hidden = store.board !== null;
    empty.hidden = projects.length > 0 || store.board === null;
    list.hidden = projects.length === 0;
  }

  host.append(...head.nodes, loading, empty, list, modal.dialog);
  render();
  return store.subscribe(render);
}
