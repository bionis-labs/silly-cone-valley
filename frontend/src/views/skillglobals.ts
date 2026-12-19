import { h, keepFocus } from "../dom.ts";
import { visible } from "../format.ts";
import { globalSkillState, type GlobalSkill } from "../skillsmodel.ts";
import type { Store } from "../store.ts";
import { sectionHead, titleWithCount } from "./ui.ts";
import type { ReviewFlow } from "./skillreview.ts";

export type SkillGlobals = {
  head: HTMLElement;
  heading: HTMLElement;
  box: HTMLElement;
  render(found: GlobalSkill[] | null, problem: string): void;
};

export function createSkillGlobals(store: Store, options: { root: HTMLElement; title: string; listLabel: string; start: ReviewFlow["start"] }): SkillGlobals {
  let found: GlobalSkill[] | null = null;
  let problemText = "";
  let copying = "";
  const copyProblems = new Map<string, string>();

  const computer = sectionHead(options.title, { id: "skills-computer-title" });
  const problem = h("p", { class: "field-error", id: "skills-computer-problem", role: "alert", hidden: true });
  const list = h("ul", { class: "rows skills-list", "aria-label": options.listLabel });
  const box = h("div", { class: "skills-computer", hidden: true }, problem, list);
  computer.head.hidden = computer.heading.hidden = true;

  function row(skill: GlobalSkill): HTMLElement {
    const failure = copyProblems.get(skill.name);
    const button = h("button", { type: "button", id: `skill-copy-${skill.name}`, "aria-label": `Copy ${skill.name}`, "aria-haspopup": "dialog" }, copying === skill.name ? "Reading it" : "Copy");
    button.disabled = copying !== "" || !store.can("skill.copy_global");
    button.addEventListener("click", () => {
      copyProblems.delete(skill.name);
      void options.start({ kind: "global", name: skill.name }, button, {
        busy(on) {
          copying = on ? skill.name : "";
          render(found, problemText);
        },
        problem(message) {
          copyProblems.set(skill.name, message);
          render(found, problemText);
        },
      });
    });
    const state = globalSkillState(skill);
    return h(
      "li",
      { class: "skill-row", id: `skill-global-${skill.name}` },
      h("div", { class: "skill-main" }, h("p", { class: "skill-title" }, h("code", { class: "mono" }, visible(skill.name))), ...(state === "" ? [] : [h("p", { class: "row-meta" }, state)])),
      h("div", { class: "skill-buttons" }, ...(skill.damaged === "" && !skill.in_library ? [button] : [])),
      failure === undefined ? null : h("p", { class: "field-error skill-problem", role: "alert" }, failure),
    );
  }

  function render(next: GlobalSkill[] | null, nextProblem: string) {
    found = next;
    problemText = nextProblem;
    const shown = found ?? [];
    keepFocus(options.root, () => list.replaceChildren(...shown.map(row)));
    problem.textContent = problemText;
    problem.hidden = problemText === "";
    computer.head.hidden = computer.heading.hidden = box.hidden = shown.length === 0 && problemText === "";
    list.hidden = shown.length === 0;
    titleWithCount(computer.heading, options.title, shown.length);
  }

  return { head: computer.head, heading: computer.heading, box, render };
}
