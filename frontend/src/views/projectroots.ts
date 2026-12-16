import { addRoot, inputMessage, removeRoot, setRoot, type Project, type Root } from "../api.ts";
import { h, keepFocus } from "../dom.ts";
import { visible } from "../format.ts";
import { onceKey } from "../idempotency.ts";
import { branchSetText, headingOf, isFolder, legendOf, rootAddedText, rootRemovedText, rootWords } from "../rootsmodel.ts";
import type { Store } from "../store.ts";
import { createRootFields } from "./rootfields.ts";
import { toast } from "./ui.ts";

type Item = { node: HTMLElement; render: (root: Root, home: boolean) => void };

function busyWhile(button: HTMLButtonElement, busy: boolean) {
  if (busy) button.setAttribute("aria-disabled", "true");
  else button.removeAttribute("aria-disabled");
}

function createItem(store: Store, projectId: string, rootId: string, heading: () => HTMLElement): Item {
  const scope = `root-${rootId}`;
  const branchAttempt = onceKey();
  const removeAttempt = onceKey();
  let busy = false;
  let filled = "";
  const title = h("h3", { id: `${scope}-title`, tabindex: -1 }, rootId);
  const homeChip = h("span", { class: "chip", "data-tone": "idle" }, rootWords.home);
  const folderChip = h("span", { class: "chip", "data-tone": "idle", hidden: true }, "Folder");
  const inPlace = h("p", { class: "hint", hidden: true }, "No branch: tasks change its files in place, and nothing in it is pushed.");
  const path = h("p", { class: "row-meta mono" });
  const branch = h("input", { id: `${scope}-branch`, autocomplete: "off", spellcheck: false, required: true, "aria-describedby": `${scope}-branch-problem` });
  const change = h("button", { type: "submit" }, rootWords.changeBranch);
  const branchProblem = h("p", { class: "field-error", id: `${scope}-branch-problem`, role: "alert", hidden: true });
  const branchForm = h("form", { class: "root-branch", novalidate: true }, h("label", { class: "field-label", for: branch.id }, rootWords.branch), h("div", { class: "root-branch-row" }, branch, change), branchProblem);
  const remove = h("button", { type: "button", class: "quiet-danger", id: `${scope}-remove`, "aria-label": `Remove the repository ${rootId}`, "aria-describedby": `${scope}-remove-problem` }, "Remove");
  const removeProblem = h("p", { class: "field-error", id: `${scope}-remove-problem`, role: "alert", hidden: true });
  const stays = h("p", { class: "hint" }, rootWords.homeStays);
  const node = h(
    "li",
    { class: "root-item" },
    h("section", { "aria-labelledby": title.id }, h("div", { class: "root-head" }, title, homeChip, folderChip), path, inPlace, branchForm, stays, h("div", { class: "actions" }, remove), removeProblem),
  );

  const say = (target: HTMLElement, text: string) => {
    target.textContent = text;
    target.hidden = text === "";
  };

  branchForm.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (busy) return;
    busy = true;
    say(branchProblem, "");
    render();
    const value = branch.value.trim();
    try {
      await setRoot(projectId, rootId, value, branchAttempt.for(value));
      branchAttempt.done();
      filled = "";
      toast(branchSetText(rootId, value));
      await store.refreshBoard();
    } catch (error) {
      say(branchProblem, inputMessage(error));
    }
    busy = false;
    render();
  });

  remove.addEventListener("click", async () => {
    if (busy) return;
    busy = true;
    say(removeProblem, "");
    render();
    try {
      await removeRoot(projectId, rootId, removeAttempt.for(rootId));
      removeAttempt.done();
      toast(rootRemovedText(rootId, last?.root.kind));
      busy = false;
      await store.refreshBoard();
      heading().focus();
      return;
    } catch (error) {
      say(removeProblem, inputMessage(error));
    }
    busy = false;
    render();
  });

  let last: { root: Root; home: boolean } | null = null;

  function render() {
    if (last === null) return;
    const { root, home } = last;
    const folder = isFolder(root);
    homeChip.hidden = !home;
    folderChip.hidden = inPlace.hidden = !folder;
    branchForm.hidden = folder;
    remove.setAttribute("aria-label", `Remove the ${folder ? "folder" : "repository"} ${rootId}`);
    stays.textContent = folder ? "The home folder stays. Runs start in it." : rootWords.homeStays;
    stays.hidden = !home;
    remove.hidden = home;
    removeProblem.hidden = home || removeProblem.textContent === "";
    path.textContent = visible(root.path);
    if (root.branch !== filled && document.activeElement !== branch) {
      filled = root.branch;
      branch.value = root.branch;
    }
    change.disabled = !store.can("project.root_set");
    remove.disabled = !store.can("project.root_remove");
    busyWhile(change, busy);
    busyWhile(remove, busy);
  }

  return {
    node,
    render(root, home) {
      last = { root, home };
      render();
    },
  };
}

export type RootsSection = { node: HTMLElement; render: (project: Project) => void };

export function createRootsSection(store: Store, projectId: string): RootsSection {
  const heading = h("h2", { id: "roots-title", tabindex: -1 }, rootWords.heading);
  const list = h("ul", { class: "root-items" });
  const items = new Map<string, Item>();
  let placed = "";
  const attempt = onceKey();
  let adding = false;
  const submit = h("button", { type: "submit", class: "primary" }, rootWords.add);
  const fields = createRootFields(() => paintAdd());
  fields.setLegend("Repository");
  fields.showName(true);
  const addForm = h("form", { class: "root-add", novalidate: true, "aria-labelledby": "root-add-title" }, h("h3", { id: "root-add-title" }, "Add a repository or a folder"), fields.node, h("div", { class: "actions" }, submit));
  const node = h("section", { class: "panel project-roots", "aria-labelledby": heading.id }, heading, h("p", { class: "hint" }, rootWords.intro), list, addForm);

  function paintAdd() {
    const folder = fields.kind() === "folder";
    fields.setLegend(legendOf(0, 1, fields.kind()));
    submit.textContent = folder ? "Add folder" : rootWords.add;
    submit.disabled = !store.can("project.root_add");
    if (adding) submit.setAttribute("aria-disabled", "true");
    else submit.removeAttribute("aria-disabled");
  }

  addForm.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (adding) return;
    adding = true;
    paintAdd();
    try {
      const input = fields.prepare();
      const project = await addRoot(projectId, input.repository, input.branch, attempt.for(JSON.stringify(input)), input.root, input.kind);
      attempt.done();
      const added = project.roots.at(-1);
      if (added !== undefined) toast(rootAddedText(added));
      fields.clear();
      await store.refreshBoard();
    } catch (error) {
      fields.setProblem(inputMessage(error));
    } finally {
      adding = false;
      paintAdd();
    }
  });

  return {
    node,
    render(project) {
      heading.textContent = headingOf(project.roots);
      const ids = project.roots.map((root) => root.id);
      for (const id of items.keys()) if (!ids.includes(id)) items.delete(id);
      const shown = project.roots.map((root) => {
        let item = items.get(root.id);
        if (item === undefined) {
          item = createItem(store, projectId, root.id, () => heading);
          items.set(root.id, item);
        }
        return item;
      });
      const order = ids.join("\n");
      if (order !== placed) {
        placed = order;
        keepFocus(list, () => list.replaceChildren(...shown.map((item) => item.node)));
      }
      shown.forEach((item, i) => item.render(project.roots[i], i === 0));
      paintAdd();
    },
  };
}
