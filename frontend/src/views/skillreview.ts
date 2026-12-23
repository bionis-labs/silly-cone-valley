import { installSkill, isSessionEnded, messageOf, previewSkill } from "../api.ts";
import { announce, chip, h } from "../dom.ts";
import { visible } from "../format.ts";
import { onceKey } from "../idempotency.ts";
import { fileCountText, lineCount, reviewOriginText, reviewWarning, sizeText, skillProblem, type SkillDetail, type SkillInfo, type SkillRequest, type SkillReview, type SkillTextFile } from "../skillsmodel.ts";
import type { Store } from "../store.ts";
import { formDialog } from "./formdialog.ts";

const filesInFull = 20;

function nameOf(file: SkillTextFile): (Node | string | null)[] {
  return [
    h("code", { class: "mono" }, visible(file.path)),
    file.unshown === "" ? ` ${lineCount(file.text)} lines, ${file.size} bytes ` : ` ${file.size} bytes `,
    file.script ? chip(file.unshown === "" ? "Script: shown as text, never run" : "Script: not shown, never run", "warning") : null,
  ];
}

function textOf(file: SkillTextFile): HTMLElement {
  return file.unshown === "" ? h("pre", { class: "skill-text", tabindex: 0 }, visible(file.text)) : h("p", { class: "hint skill-unshown" }, `Kept without showing its text: it ${file.unshown}.`);
}

function fold(className: string, summary: (Node | string | null)[], fill: () => HTMLElement[]): HTMLElement {
  const node = h("details", { class: `note-detail ${className}` }, h("summary", {}, h("span", {}, ...summary))) as HTMLDetailsElement;
  node.addEventListener("toggle", () => {
    if (node.open && node.children.length === 1) node.append(...fill());
  });
  return node;
}

export function fileBlocks(contents: SkillDetail["contents"], idPrefix: string): HTMLElement[] {
  const block = (file: SkillTextFile, index: number) =>
    h("div", { class: "skill-file", role: "group", "aria-labelledby": `${idPrefix}-file-${index}` }, h("h4", { id: `${idPrefix}-file-${index}`, class: "skill-file-name" }, ...nameOf(file)), textOf(file));
  if (contents.length <= filesInFull) return contents.map(block);
  const first = contents.filter((file) => file.path === "SKILL.md");
  const rest = contents.filter((file) => file.path !== "SKILL.md");
  return [...first.map(block), fold("skill-rest", [`${rest.length} more files`], () => rest.map((file) => fold("skill-file", nameOf(file), () => [textOf(file)])))];
}

export type PanelOptions = {
  prefix: string;
  onInstalled(installed: SkillInfo, request: SkillRequest): void;
  onProblem(message: string): void;
  onCancel(): void;
  onChange(): void;
  onChoose?(path: string): void;
};

export type ReviewPanel = {
  node: HTMLElement;
  show(request: SkillRequest, reviewed: SkillReview): void;
  hide(): void;
  shown(): boolean;
  busy(): boolean;
  focusHeading(): void;
  close(): void;
};

export function createReviewPanel(store: Store, options: PanelOptions): ReviewPanel {
  const { prefix } = options;
  const node = h("section", { class: "skill-review", id: `${prefix}-review-box`, "aria-labelledby": `${prefix}-review-title`, hidden: true });
  const attempt = onceKey();
  let current: { request: SkillRequest; reviewed: SkillReview } | null = null;
  let installing = false;
  let closed = false;

  function hide() {
    current = null;
    node.hidden = true;
    node.replaceChildren();
  }

  function choose(reviewed: SkillReview) {
    const folders = reviewed.choose.map((folder) => {
      const pick = h("button", { type: "button", class: "quiet", "data-folder": folder }, `Review ${visible(folder)}`);
      pick.addEventListener("click", () => options.onChoose?.(folder));
      return h("li", {}, pick);
    });
    node.replaceChildren(
      h("h3", { id: `${prefix}-review-title`, tabindex: -1 }, "Choose a skill"),
      options.onChoose === undefined ? h("p", {}, reviewed.choose.map((folder) => visible(folder)).join(", ")) : h("ul", { class: "rows skill-choices", "aria-label": "Skills in this repository" }, ...folders),
    );
  }

  function paint() {
    if (current === null) return hide();
    const { request, reviewed } = current;
    const skill = reviewed.skill;
    if (skill === null) {
      choose(reviewed);
      node.hidden = false;
      return;
    }
    const copy = request.kind === "global";
    const installButton = h("button", { type: "button", class: "primary", id: `${prefix}-install` }, copy ? "Copy this skill" : "Install this skill");
    installButton.disabled = installing || !store.can(copy ? "skill.copy_global" : "skill.install");
    installButton.addEventListener("click", () => void install());
    const cancel = h("button", { type: "button", class: "quiet", id: `${prefix}-cancel` }, "Cancel");
    cancel.addEventListener("click", () => {
      hide();
      announce("Nothing was installed.");
      options.onCancel();
    });
    const facts = h(
      "dl",
      { class: "facts skill-facts" },
      h("dt", {}, "Name"),
      h("dd", {}, h("code", { class: "mono" }, skill.id)),
      h("dt", {}, "Description"),
      h("dd", {}, visible(skill.description)),
      h("dt", {}, "Comes from"),
      h("dd", {}, reviewOriginText(skill.origin, reviewed.asked)),
      h("dt", {}, "Fingerprint"),
      h("dd", {}, h("code", { class: "mono skill-hash", id: `${prefix}-review-hash` }, skill.hash)),
      h("dt", {}, "Size"),
      h("dd", {}, `${sizeText(skill.size)} in ${fileCountText(skill.files.length)}`),
    );
    node.replaceChildren(
      h("h3", { id: `${prefix}-review-title`, tabindex: -1 }, "Review before you install"),
      h("p", { class: "hint" }, reviewWarning),
      facts,
      ...(skill.ignored.length > 0 ? [h("p", { class: "hint", id: `${prefix}-ignored` }, `The app ignores these lines of the front matter, which Claude Code would use: ${skill.ignored.map((key) => visible(key)).join(", ")}.`)] : []),
      ...(reviewed.skipped.length > 0 ? [h("p", { class: "hint", id: `${prefix}-skipped` }, `Left out: ${reviewed.skipped.map((name) => visible(name)).join("; ")}.`)] : []),
      h("h4", {}, "Everything that will be installed"),
      ...fileBlocks(skill.contents, `${prefix}-review`),
      h("div", { class: "actions" }, installButton, cancel),
      h("p", { class: "hint", id: `${prefix}-status`, role: "status" }, installing ? "Installing." : ""),
    );
    node.hidden = false;
  }

  async function install() {
    const review = current;
    const skill = review?.reviewed.skill;
    if (installing || review === null || !skill) return;
    installing = true;
    paint();
    options.onChange();
    try {
      const installed = await installSkill(review.request, skill.hash, attempt.for(skill.hash));
      attempt.done();
      installing = false;
      if (closed) return;
      options.onInstalled(installed, review.request);
    } catch (error) {
      installing = false;
      if (closed || isSessionEnded(error)) return;
      options.onProblem(skillProblem(error, messageOf));
      paint();
    }
    options.onChange();
  }

  return {
    node,
    show(request, reviewed) {
      current = { request, reviewed };
      paint();
    },
    hide,
    shown: () => !node.hidden,
    busy: () => installing,
    focusHeading() {
      (node.querySelector(`#${prefix}-review-title`) as HTMLElement | null)?.focus({ preventScroll: true });
    },
    close() {
      closed = true;
    },
  };
}

export type Report = { busy(on: boolean): void; problem(message: string): void };

export type ReviewFlow = {
  dialog: HTMLDialogElement;
  start(request: SkillRequest, opener: HTMLElement, report: Report): Promise<void>;
  close(): void;
};

export function createReviewFlow(store: Store, options: { id: string; onInstalled(installed: SkillInfo, request: SkillRequest): void }): ReviewFlow {
  const problem = h("p", { class: "field-error", id: `${options.id}-problem`, role: "alert", hidden: true });
  const panel = createReviewPanel(store, {
    prefix: options.id,
    onInstalled(installed, request) {
      panel.hide();
      modal.close();
      options.onInstalled(installed, request);
    },
    onProblem(message) {
      problem.textContent = message;
      problem.hidden = false;
    },
    onCancel: () => modal.close(),
    onChange() {},
  });
  const modal = formDialog(options.id, "Install a skill", true, panel.node, problem);
  modal.dialog.addEventListener("close", () => {
    panel.hide();
    problem.hidden = true;
  });
  return {
    dialog: modal.dialog,
    async start(request, opener, report) {
      report.busy(true);
      try {
        const reviewed = await previewSkill(request);
        problem.hidden = true;
        panel.show(request, reviewed);
        announce(reviewed.skill === null ? "This source holds several skills." : `Review ${reviewed.skill.id} before you install it. Nothing is installed yet.`);
        modal.open(opener, () => panel.focusHeading());
      } catch (error) {
        if (!isSessionEnded(error)) report.problem(skillProblem(error, messageOf));
      }
      report.busy(false);
    },
    close() {
      panel.close();
    },
  };
}
