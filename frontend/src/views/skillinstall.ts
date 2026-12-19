import { isSessionEnded, messageOf, previewSkill } from "../api.ts";
import { announce, h } from "../dom.ts";
import { noCapabilityNote, requestOf, skillProblem, sourceOptions, type SkillInfo, type SourceKind } from "../skillsmodel.ts";
import type { Store } from "../store.ts";
import { createReviewPanel, type ReviewPanel } from "./skillreview.ts";

export type SkillInstall = {
  form: HTMLElement;
  problem: HTMLElement;
  status: HTMLElement;
  panel: ReviewPanel;
  focus(): void;
  reset(): void;
  paint(): void;
  close(): void;
};

export function createSkillInstall(store: Store, options: { onInstalled(installed: SkillInfo): void }): SkillInstall {
  let kind: SourceKind = "folder";
  let reviewing = false;
  let closed = false;

  const radios = sourceOptions.map((option) => h("input", { type: "radio", name: "skill-source", id: `skill-source-${option.value}`, value: option.value, checked: option.value === kind })) as HTMLInputElement[];
  const fieldLabel = h("label", { class: "field-label", for: "skill-value" });
  const single = h("input", { id: "skill-value", autocomplete: "off", spellcheck: "false", "aria-describedby": "skill-form-problem" }) as HTMLInputElement;
  const multi = h("textarea", { id: "skill-value-text", rows: 10, spellcheck: "false", "aria-describedby": "skill-form-problem" }) as HTMLTextAreaElement;
  const githubPath = h("input", { id: "skill-github-path", autocomplete: "off", spellcheck: "false" }) as HTMLInputElement;
  const githubRef = h("input", { id: "skill-github-ref", autocomplete: "off", spellcheck: "false" }) as HTMLInputElement;
  const githubFields = h(
    "div",
    { class: "skill-github", hidden: true },
    h("div", { class: "field" }, h("label", { for: "skill-github-path" }, "Folder in the repository (optional)"), githubPath),
    h("div", { class: "field" }, h("label", { for: "skill-github-ref" }, "Branch, tag or commit (optional)"), githubRef),
  );
  const problem = h("p", { class: "field-error", id: "skill-form-problem", role: "alert", hidden: true });
  const reviewButton = h("button", { type: "submit", class: "primary", id: "skill-review" }, "Review the skill") as HTMLButtonElement;
  const status = h("p", { class: "hint", id: "skill-form-status", role: "status" });

  const valueNode = (): HTMLInputElement | HTMLTextAreaElement => (kind === "text" ? multi : single);
  const option = () => sourceOptions.find((candidate) => candidate.value === kind)!;

  const panel = createReviewPanel(store, {
    prefix: "skill",
    onInstalled: (installed) => {
      dropReview();
      options.onInstalled(installed);
    },
    onProblem: (message) => flagField(message, false),
    onCancel: () => valueNode().focus({ preventScroll: true }),
    onChoose: (folder) => {
      githubPath.value = folder;
      void startReview();
    },
    onChange: () => paint(),
  });

  const form = h(
    "form",
    { class: "rule-form skill-form", id: "skill-install-form", novalidate: true, "aria-labelledby": "skill-dialog-title" },
    h("fieldset", { class: "skill-sources" }, h("legend", {}, "Where is the skill?"), ...sourceOptions.map((candidate, i) => h("div", { class: "switch-row" }, radios[i], h("label", { for: `skill-source-${candidate.value}` }, candidate.label)))),
    h("div", { class: "field" }, fieldLabel, single, multi),
    githubFields,
    h("div", { class: "actions" }, reviewButton),
  );

  function paint() {
    const chosen = option();
    fieldLabel.textContent = chosen.fieldLabel;
    fieldLabel.setAttribute("for", kind === "text" ? "skill-value-text" : "skill-value");
    single.hidden = kind === "text";
    multi.hidden = kind !== "text";
    githubFields.hidden = kind !== "github";
    single.setAttribute("type", kind === "address" ? "url" : "text");
    for (const [i, radio] of radios.entries()) radio.checked = sourceOptions[i].value === kind;
    const allowed = store.can("skill.preview");
    reviewButton.disabled = reviewing || panel.busy() || !allowed;
    if (!allowed) problem.textContent = noCapabilityNote;
    problem.hidden = allowed && problem.textContent === "";
  }

  function flagField(message: string, focus = true) {
    problem.textContent = message;
    problem.hidden = false;
    valueNode().setAttribute("aria-invalid", "true");
    if (focus) valueNode().focus({ preventScroll: true });
  }

  function clearField() {
    problem.textContent = "";
    problem.hidden = true;
    single.removeAttribute("aria-invalid");
    multi.removeAttribute("aria-invalid");
  }

  function dropReview() {
    panel.hide();
    status.textContent = "";
  }

  async function startReview() {
    if (reviewing || panel.busy()) return;
    const request = requestOf(kind, { value: valueNode().value, path: githubPath.value, ref: githubRef.value });
    if (typeof request === "string") {
      flagField(request);
      return;
    }
    reviewing = true;
    clearField();
    dropReview();
    status.textContent = "Reading it.";
    paint();
    try {
      const reviewed = await previewSkill(request);
      if (closed) return;
      status.textContent = "";
      panel.show(request, reviewed);
      announce(reviewed.skill === null ? "This repository holds several skills. Pick one to review." : `Review ${reviewed.skill.id} before you install it. Nothing is installed yet.`);
      panel.node.scrollIntoView({ block: "start" });
      panel.focusHeading();
    } catch (error) {
      if (closed) return;
      if (isSessionEnded(error)) return;
      status.textContent = "";
      flagField(skillProblem(error, messageOf));
    }
    reviewing = false;
    paint();
  }

  for (const [i, radio] of radios.entries()) {
    radio.addEventListener("change", () => {
      if (!radio.checked) return;
      kind = sourceOptions[i].value;
      clearField();
      dropReview();
      paint();
    });
  }
  for (const input of [single, multi, githubPath, githubRef]) {
    input.addEventListener("input", () => {
      clearField();
      if (panel.shown()) dropReview();
    });
  }
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    void startReview();
  });
  paint();

  return {
    form,
    problem,
    status,
    panel,
    focus: () => valueNode().focus({ preventScroll: true }),
    reset() {
      dropReview();
      valueNode().value = "";
    },
    paint,
    close() {
      closed = true;
      panel.close();
    },
  };
}
