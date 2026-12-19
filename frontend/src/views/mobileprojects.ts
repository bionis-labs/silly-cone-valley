import { messageOf, setAutoApproval, type Project } from "../api.ts";
import { h } from "../dom.ts";
import { projectRowsOf, routeHref, type ProjectRow } from "../mobilemodel.ts";
import { homeLabel } from "../rootsmodel.ts";
import type { Store } from "../store.ts";
import { confirmed } from "./confirmdialog.ts";
import { emptyState, skeleton, toast } from "./ui.ts";

export type MobileProjects = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileProjects(store: Store): MobileProjects {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Projects");
  const back = h("a", { class: "mobile-back", href: routeHref("more") }, "Back to More");
  const problem = h("p", { class: "banner", role: "alert", hidden: true });
  const loading = skeleton(3, "Loading the projects");
  const empty = emptyState({ icon: "projects", title: "No projects yet.", body: "Add a repository or a folder on the Remote." });
  const list = h("ul", { class: "work-list" });
  const node = h("section", { class: "mobile-screen mobile-work", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), problem, loading, empty, list);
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
  };

  const rowOf = (row: ProjectRow): HTMLLIElement => {
    const button = h("button", { type: "button", class: "quiet" }, row.auto ? "Turn auto-approval off" : "Turn auto-approval on");
    button.disabled = saving !== "" || !store.can("project.set_auto_approval");
    button.addEventListener("click", () => {
      const project = store.board?.projects.find((candidate) => candidate.id === row.id);
      if (project !== undefined) void toggle(project, button);
    });
    return h(
      "li",
      { "data-id": row.id },
      h(
        "div",
        { class: "work-row", "aria-label": `${row.name}, auto-approval ${row.auto ? "on" : "off"}, ${row.open} open` },
        h("span", { class: "work-title" }, row.name),
        h("span", { class: "chip", "data-tone": row.auto ? "ok" : "idle" }, row.auto ? "Auto on" : "Auto off"),
        h("span", { class: "work-line" }, [row.home, `${row.open} open ${row.open === 1 ? "task" : "tasks"}`].filter((part) => part !== "").join(" · ")),
      ),
      button,
    );
  };

  function render() {
    const loaded = store.board !== null;
    const rows = projectRowsOf(store.board?.projects ?? [], store.tasks, homeLabel);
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
