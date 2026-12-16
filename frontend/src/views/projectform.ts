import { addProject, addRoot, ApiError, inputMessage, type Project, type RootKind } from "../api.ts";
import { h } from "../dom.ts";
import { visible } from "../format.ts";
import { onceKey, type AttemptKey } from "../idempotency.ts";
import { hrefOf } from "../router.ts";
import { folderName, legendOf, projectAddedText, removeLabel, rootMissedText, rootWords } from "../rootsmodel.ts";
import type { Store } from "../store.ts";
import { createRootFields, type RootFields, type RootInput } from "./rootfields.ts";
import { toast } from "./ui.ts";

function projectFailure(error: unknown, kind: RootKind): string {
  if (error instanceof ApiError && error.code === "conflict" && kind === "repository") return "This repository and branch are already a project.";
  return inputMessage(error);
}

const emptyFolder = (kind: RootKind): string => (kind === "folder" ? "Enter the folder, or remove this folder." : "Enter the repository folder, or remove this repository.");

export type ProjectForm = { form: HTMLFormElement; render: () => void; focus: () => void };

type Block = { fields: RootFields; remove: HTMLButtonElement | null; attempt: AttemptKey };

export function createProjectForm(store: Store, onAdded: (project: Project, missed: string) => void, heading: boolean): ProjectForm {
  let adding = false;
  const attempt = onceKey();
  const name = h("input", { id: "project-name", name: "name", autocomplete: "off", "aria-describedby": "project-name-hint", placeholder: rootWords.projectNameEmpty });
  const submit = h("button", { type: "submit", class: "primary" }, "Add project");
  const another = h("button", { type: "button", id: "project-root-another", class: "quiet" }, rootWords.addAnother);
  const problem = h("p", { id: "project-problem", class: "field-error", role: "alert", hidden: true });
  const added = h("p", { id: "project-added-note", class: "hint", role: "status", hidden: true });
  const list = h("div", { class: "root-list" });
  let blocks: Block[] = [];

  const form = h(
    "form",
    { class: heading ? "panel start project-form" : "start project-form", novalidate: true },
    heading ? h("h2", {}, "Add a project") : null,
    h("p", { class: "hint" }, rootWords.formHint),
    list,
    h("div", { class: "actions" }, another),
    h("div", { class: "form-group" }, h("label", { class: "field-label", for: "project-name" }, rootWords.projectName), name, h("p", { class: "hint", id: "project-name-hint" }, rootWords.projectNameHint)),
    problem,
    h("div", { class: "actions form-actions" }, submit),
    added,
  );

  function newBlock(extra: boolean): Block {
    const remove = extra ? h("button", { type: "button", class: "root-remove" }, "Remove") : null;
    const block: Block = { fields: createRootFields(relabel, ...(remove ? [h("div", { class: "actions" }, remove)] : [])), remove, attempt: onceKey() };
    remove?.addEventListener("click", () => {
      blocks = blocks.filter((other) => other !== block);
      block.fields.node.remove();
      relabel();
      another.focus();
    });
    return block;
  }

  function relabel() {
    blocks.forEach((block, i) => {
      block.fields.setLegend(legendOf(i, blocks.length, block.fields.kind()));
      block.fields.showName(blocks.length > 1);
      block.remove?.setAttribute("aria-label", removeLabel(i, block.fields.kind()));
    });
    render();
  }

  function reset() {
    for (const block of blocks.slice(1)) block.fields.node.remove();
    if (blocks.length === 0) {
      blocks = [newBlock(false)];
      list.append(blocks[0].fields.node);
    }
    blocks = blocks.slice(0, 1);
    relabel();
  }

  another.addEventListener("click", () => {
    const block = newBlock(true);
    blocks.push(block);
    list.append(block.fields.node);
    relabel();
    block.fields.focus();
  });

  function inputs(): RootInput[] | null {
    const ready: RootInput[] = [];
    for (const [i, block] of blocks.entries()) {
      const input = block.fields.prepare();
      if (i > 0 && input.repository === "") {
        block.fields.setProblem(emptyFolder(input.kind));
        block.fields.focus();
        return null;
      }
      ready.push(input);
    }
    return ready;
  }

  async function addRest(project: Project, rest: RootInput[]): Promise<{ project: Project; missed: string[] }> {
    let current = project;
    const missed: string[] = [];
    for (const [i, input] of rest.entries()) {
      const block = blocks[i + 1];
      try {
        current = await addRoot(project.id, input.repository, input.branch, block.attempt.for(JSON.stringify([project.id, input])), input.root, input.kind);
        block.attempt.done();
      } catch (error) {
        missed.push(rootMissedText(visible(input.repository), inputMessage(error), input.kind));
      }
    }
    return { project: current, missed };
  }

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (adding) return;
    adding = true;
    added.hidden = true;
    problem.hidden = true;
    render();
    try {
      const ready = inputs();
      if (ready === null) return;
      const [home, ...rest] = ready;
      const title = name.value.trim() || folderName(home.repository);
      const project = await addProject(title, home.repository, home.branch, attempt.for(JSON.stringify([title, home])), home.root, home.kind);
      attempt.done();
      const done = await addRest(project, rest);
      const missed = done.missed.join(" ");
      toast(missed === "" ? projectAddedText(project) : `${projectAddedText(project)} ${missed}`, { tone: missed === "" ? "done" : "info" });
      name.value = "";
      blocks[0].fields.clear();
      reset();
      added.replaceChildren(missed, ...(missed === "" ? [] : [" ", h("a", { href: hrefOf.project(project.id) }, "Add it on the project's page")]));
      added.hidden = missed === "";
      await store.refreshBoard();
      onAdded(done.project, missed);
    } catch (error) {
      problem.textContent = projectFailure(error, blocks[0].fields.kind());
      problem.hidden = false;
    } finally {
      adding = false;
      render();
    }
  });

  function render() {
    name.placeholder = folderName(blocks[0]?.fields.path() ?? "") || rootWords.projectNameEmpty;
    submit.disabled = !store.can("project.add");
    another.disabled = !store.can("project.root_add");
    if (adding) submit.setAttribute("aria-disabled", "true");
    else submit.removeAttribute("aria-disabled");
    if (problem.hidden) submit.removeAttribute("aria-describedby");
    else submit.setAttribute("aria-describedby", problem.id);
  }

  reset();
  return { form, render, focus: () => blocks[0].fields.focus() };
}
