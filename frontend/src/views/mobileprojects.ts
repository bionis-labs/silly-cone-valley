import { messageOf, setAutoApproval, type Project } from "../api.ts";
import { h } from "../dom.ts";
import { projectRowsOf, routeHref, type ProjectRow } from "../mobilemodel.ts";
import { homeLabel } from "../rootsmodel.ts";
import type { Store } from "../store.ts";
import { confirmed } from "./confirmdialog.ts";
import { screenHead } from "./pagehead.ts";
import { emptyState, pixelIcon, skeleton, toast } from "./ui.ts";

export type MobileProjects = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileProjects(store: Store): MobileProjects {
  const head = screenHead({ title: "Projects", back: { to: "More", href: routeHref("more") } });
  const create = h("button", { type: "button", class: "primary", id: "mobile-project-new" }, "Add a project");
  create.addEventListener("click", () => {
    window.location.hash = routeHref("projectnew");
  });
  const problem = h("p", { class: "banner", role: "alert", hidden: true });
  const loading = skeleton(3, "Loading the projects");
  const empty = emptyState({ icon: "projects", title: "No projects yet.", body: "Add a repository or a folder, and personas can work on tasks in it." });
  const list = h("ul", { class: "work-list" });
  const node = h("section", { class: "mobile-screen mobile-work", "aria-labelledby": "mobile-title" }, head.node, create, problem, loading, empty, list);
  let shown = "";
  let saving = "";

  const toggle = async (project: Project, button: HTMLButtonElement) => {
    saving = project.id;
    problem.hidden = true;
    render();
    try {
      const saved = await confirmed(setAutoApproval(project.id, { ...project.auto_approval, on: !project.auto_approval.on }), store, () => button);
      if (saved !== null) {
        toast(`Auto-approval is ${saved.auto_approval.on ? "on" : "off"} for ${saved.name}.`);
        await store.refreshBoard();
      }
    } catch (error) {
      problem.textContent = messageOf(error);
      problem.hidden = false;
    }
    saving = "";
    render();
    document.getElementById(`auto-toggle-${project.id}`)?.focus();
  };

  const rowOf = (row: ProjectRow): HTMLLIElement => {
    const word = `Auto ${row.auto ? "on" : "off"}`;
    const button = h("button", { type: "button", id: `auto-toggle-${row.id}`, class: "auto-toggle has-icon", role: "switch", "aria-checked": String(row.auto), "aria-label": `${word}, ${row.name}` }, pixelIcon(row.auto ? "check" : "close"), word);
    button.disabled = saving !== "" || !store.can("project.set_auto_approval");
    button.addEventListener("click", () => {
      const project = store.board?.projects.find((candidate) => candidate.id === row.id);
      if (project !== undefined) void toggle(project, button);
    });
    return h(
      "li",
      { class: "project-card", "data-id": row.id },
      h(
        "a",
        { class: "work-row", href: routeHref("project", row.id), "aria-label": `${row.name}, ${row.open} open` },
        h("span", { class: "work-title" }, row.name),
        h("span", { class: "work-line" }, [row.home, `${row.open} open ${row.open === 1 ? "task" : "tasks"}`].filter((part) => part !== "").join(" · ")),
      ),
      button,
    );
  };

  function render() {
    const loaded = store.board !== null;
    const rows = projectRowsOf(store.board?.projects ?? [], store.tasks, homeLabel);
    create.disabled = !store.can("project.add");
    loading.hidden = loaded;
    empty.hidden = !loaded || rows.length > 0;
    list.hidden = rows.length === 0;
    const signature = JSON.stringify([rows, saving, store.can("project.set_auto_approval")]);
    if (signature === shown) return;
    shown = signature;
    list.replaceChildren(...rows.map(rowOf));
  }

  return { node, render, stop: () => {} };
}
