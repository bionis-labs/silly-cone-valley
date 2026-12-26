import { inputMessage, setAutoApproval, type Project } from "../api.ts";
import { h } from "../dom.ts";
import { kinds, kindsFor, lastCheckText, longestHold, parseSettings, savedText, settingsSummary, sizes } from "../holdmodel.ts";
import { onceKey } from "../idempotency.ts";
import { homeOf, isFolder } from "../rootsmodel.ts";
import type { Store } from "../store.ts";
import { confirmed } from "./confirmdialog.ts";
import { toast } from "./ui.ts";

const sizeNames: Record<string, string> = { S: "S, small", M: "M, medium", L: "L, large" };
const kindNames: Record<string, string> = { code: "Code", document: "Document", research: "Research" };

export type AutoApprovalForm = { form: HTMLFormElement; render: (project: Project) => void };

export function createAutoApproval(store: Store, id: string, goalHref: (goalId: string) => string): AutoApprovalForm {
  const attempt = onceKey();
  let saving = false;
  let filled = "";
  let shown: Project | null = null;
  const summary = h("p", { class: "lede", id: "auto-summary" });
  const lastCheck = h("p", { class: "hint", id: "auto-last", hidden: true });
  const on = h("input", { type: "checkbox", id: "auto-on", role: "switch" });
  const maxItems = h("input", { type: "number", id: "auto-max-items", min: 1, max: 30, step: 1, inputmode: "numeric", required: true });
  const hold = h("input", { type: "number", id: "auto-hold", min: 0, max: longestHold, step: 1, inputmode: "numeric", required: true });
  const maxSize = h("select", { id: "auto-max-size" }, ...sizes.map((size) => h("option", { value: size }, sizeNames[size])));
  const boxes = kinds.map((kind) => h("input", { type: "checkbox", id: `auto-kind-${kind}`, value: kind }));
  const kindLabels = boxes.map((box) => h("label", { class: "choice", for: box.id }, box, kindNames[box.value]));
  const kindSet = h("fieldset", { class: "choices", id: "auto-kinds" }, h("legend", { class: "field-label" }, "Kinds of task it may approve"), ...kindLabels);
  let research = true;
  const problem = h("p", { class: "field-error", id: "auto-problem", role: "alert", hidden: true });
  const save = h("button", { type: "submit", class: "primary" }, "Save auto-approval");
  const form = h(
    "form",
    { class: "panel start auto-approval", novalidate: true, "aria-labelledby": "auto-title" },
    h("h2", { id: "auto-title" }, "Plan auto-approval"),
    summary,
    h("div", { class: "field" }, h("label", { class: "choice", for: on.id }, on, "Approve plans that fit these limits automatically")),
    h(
      "div",
      { class: "field-grid" },
      h("div", { class: "field" }, h("label", { class: "field-label", for: maxItems.id }, "Most tasks in a plan"), maxItems),
      h("div", { class: "field" }, h("label", { class: "field-label", for: maxSize.id }, "Largest task size"), maxSize),
      h("div", { class: "field" }, h("label", { class: "field-label", for: hold.id }, "Seconds before a plan starts"), hold),
    ),
    kindSet,
    problem,
    h("div", { class: "actions" }, save),
    lastCheck,
  );

  function fill(project: Project) {
    const a = project.auto_approval;
    on.checked = a.on;
    maxItems.value = String(a.max_items);
    maxSize.value = a.max_size;
    hold.value = String(a.hold_seconds);
    for (const box of boxes) box.checked = a.kinds.includes(box.value as (typeof kinds)[number]);
  }

  function showProblem(text: string, field: string) {
    problem.textContent = text;
    problem.hidden = text === "";
    for (const node of [maxItems, maxSize, kindSet, hold]) node.removeAttribute("aria-invalid");
    save.removeAttribute("aria-describedby");
    if (text === "") return;
    save.setAttribute("aria-describedby", problem.id);
    const target = { "max-items": maxItems, "max-size": maxSize, kinds: kindSet, hold }[field];
    target?.setAttribute("aria-invalid", "true");
    (target === kindSet ? boxes[0] : target)?.focus();
  }

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (saving) return;
    const offered = kindsFor(research) as string[];
    const parsed = parseSettings({ on: on.checked, maxItems: maxItems.value, maxSize: maxSize.value, kinds: boxes.filter((box) => box.checked && offered.includes(box.value)).map((box) => box.value), hold: hold.value });
    if ("problem" in parsed) return showProblem(parsed.problem, parsed.field);
    showProblem("", "");
    saving = true;
    paint();
    try {
      const saved = await confirmed(setAutoApproval(id, parsed.settings, attempt.for(JSON.stringify(parsed.settings))), store, save, attempt);
      if (saved !== null) {
        attempt.done();
        filled = "";
        toast(savedText(saved.auto_approval, saved.ended_holds, research));
        await store.refreshBoard();
      }
    } catch (error) {
      showProblem(inputMessage(error), "");
    }
    saving = false;
    paint();
  });

  function paint() {
    save.disabled = !store.can("project.set_auto_approval");
    if (saving) save.setAttribute("aria-disabled", "true");
    else save.removeAttribute("aria-disabled");
    if (shown === null) return;
    const home = homeOf(shown);
    research = home === undefined || !isFolder(home);
    kindLabels.forEach((label, i) => {
      label.hidden = !kindsFor(research).includes(kinds[i]);
    });
    summary.textContent = settingsSummary(shown.auto_approval, research);
    const check = lastCheckText(shown.last_check);
    lastCheck.hidden = check === null;
    if (check !== null && shown.last_check) lastCheck.replaceChildren(check, " ", h("a", { href: goalHref(shown.last_check.goal_id) }, "Open the goal"));
    const key = JSON.stringify(shown.auto_approval);
    if (key !== filled && !saving) {
      filled = key;
      fill(shown);
    }
  }

  return {
    form,
    render(project) {
      shown = project;
      paint();
    },
  };
}
