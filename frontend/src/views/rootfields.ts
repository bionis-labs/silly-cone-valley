import type { RootKind } from "../api.ts";
import { h } from "../dom.ts";
import { rootWords } from "../rootsmodel.ts";
import { folderField } from "./folderpicker.ts";

export type RootInput = { kind: RootKind; repository: string; branch: string; root: string };

export type RootFields = {
  node: HTMLFieldSetElement;
  setLegend: (text: string) => void;
  kind: () => RootKind;
  showName: (shown: boolean) => void;
  prepare: () => RootInput;
  path: () => string;
  setProblem: (text: string) => void;
  clear: () => void;
  focus: () => void;
};

let sequence = 0;

export function createRootFields(onChange: () => void, ...extra: HTMLElement[]): RootFields {
  const scope = `root-${++sequence}`;
  let kind: RootKind = "repository";
  const legend = h("legend", {});
  const kinds = (["repository", "folder"] as const).map((value) => {
    const input = h("input", { type: "radio", id: `${scope}-${value}-kind`, name: `${scope}-kind`, value, checked: value === kind });
    return { value, input, label: h("label", { class: "choice", for: input.id }, input, rootWords[value]) };
  });
  const kindField = h("fieldset", { class: "choices seg" }, h("legend", { class: "field-label" }, rootWords.kind), ...kinds.map((choice) => choice.label));
  const repository = h("input", { id: `${scope}-repository`, autocomplete: "off", required: true, placeholder: "/Users/you/code/silly-cone-valley", spellcheck: false });
  const pathLabel = h("label", { class: "field-label", for: repository.id }, "Repository folder");
  const folderHint = h("p", { class: "hint", hidden: true }, rootWords.folderHint);
  const branch = h("input", { id: `${scope}-branch`, autocomplete: "off", required: true, value: "main", spellcheck: false });
  const branchField = h("div", {}, h("label", { class: "field-label", for: branch.id }, rootWords.branch), branch);
  const name = h("input", { id: `${scope}-root`, autocomplete: "off", spellcheck: false, "aria-describedby": `${scope}-root-hint` });
  const nameField = h("div", { hidden: true }, h("label", { class: "field-label", for: name.id }, rootWords.name), name, h("p", { class: "hint", id: `${scope}-root-hint` }, rootWords.nameHint));
  const problem = h("p", { class: "field-error", id: `${scope}-problem`, role: "alert", hidden: true });
  const node = h("fieldset", { class: "root-block" }, legend, kindField, pathLabel, folderField(repository, () => kind, branch), folderHint, branchField, nameField, problem, ...extra);

  function choose(next: RootKind) {
    kind = next;
    const folder = kind === "folder";
    for (const choice of kinds) choice.input.checked = choice.value === kind;
    pathLabel.textContent = folder ? "Folder" : "Repository folder";
    repository.placeholder = folder ? "/Users/you/notes" : "/Users/you/code/silly-cone-valley";
    branchField.hidden = folder;
    branch.required = !folder;
    folderHint.hidden = !folder;
    onChange();
  }

  for (const choice of kinds) choice.input.addEventListener("change", () => void (choice.input.checked && choose(choice.value)));
  repository.addEventListener("input", onChange);
  repository.addEventListener("change", onChange);

  function setProblem(text: string) {
    problem.textContent = text;
    problem.hidden = text === "";
  }

  return {
    node,
    setLegend(text) {
      legend.textContent = text;
    },
    kind: () => kind,
    showName(shown) {
      nameField.hidden = !shown;
    },
    prepare() {
      setProblem("");
      const root = nameField.hidden ? "" : name.value.trim();
      if (kind === "folder") return { kind, repository: repository.value.trim(), branch: "", root };
      return { kind, repository: repository.value.trim(), branch: branch.value.trim(), root };
    },
    path: () => repository.value.trim(),
    setProblem,
    clear() {
      repository.value = name.value = "";
      setProblem("");
      choose("repository");
    },
    focus: () => repository.focus(),
  };
}
