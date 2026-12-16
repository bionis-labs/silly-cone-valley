import { submitGoal, type Goal } from "../api.ts";
import { fillSelect, h, sendsOnEnter } from "../dom.ts";
import { onceKey } from "../idempotency.ts";
import type { Store } from "../store.ts";
import { goalFailure } from "./shared.ts";
import { toast } from "./ui.ts";

export type GoalFormOptions = {
  prefix: string;
  brief?: string;
  onSubmitted: (goal: Goal) => void;
  onCancel: () => void;
};

export type GoalForm = { form: HTMLFormElement; brief: HTMLTextAreaElement; refresh: () => void };

export function createGoalForm(store: Store, options: GoalFormOptions): GoalForm {
  const { prefix } = options;
  let submitting = false;
  const attempt = onceKey();
  const project = h("select", { id: `${prefix}-project`, name: "project" });
  const brief = h("textarea", {
    id: `${prefix}-brief`, name: "brief", rows: 4, required: true, "aria-describedby": `${prefix}-brief-help ${prefix}-brief-error`,
    placeholder: "Add a /version endpoint with a test and a README line.",
  });
  brief.value = options.brief ?? "";
  const submit = h("button", { type: "submit", class: "primary" }, "Submit goal");
  const cancel = h("button", { type: "button", class: "quiet", id: `${prefix}-form-cancel` }, "Cancel");
  const problem = h("p", { class: "field-error", id: `${prefix}-brief-error`, role: "alert", hidden: true });
  const form = h(
    "form",
    { class: "panel start", id: `${prefix}-form` },
    h("label", { class: "field-label", for: `${prefix}-project` }, "Project"),
    project,
    h("label", { class: "field-label", for: `${prefix}-brief` }, "Goal"),
    brief,
    h("p", { class: "hint", id: `${prefix}-brief-help` }, "Say what you want and how you will know it works. Nothing runs until you approve the plan."),
    problem,
    h("div", { class: "actions" }, submit, cancel),
  );

  cancel.addEventListener("click", options.onCancel);
  form.addEventListener("keydown", (event) => {
    const key = event as KeyboardEvent;
    if (key.key === "Escape") {
      options.onCancel();
    } else if (key.target === brief && sendsOnEnter(key)) {
      key.preventDefault();
      form.requestSubmit();
    }
  });

  function refresh() {
    const projects = store.board?.projects ?? [];
    submit.disabled = submitting || projects.length === 0 || !store.can("goal.submit");
    fillSelect(project, projects.map((p) => ({ value: p.id, label: p.name })));
  }

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    problem.hidden = true;
    brief.removeAttribute("aria-invalid");
    if (brief.value.trim() === "") {
      problem.textContent = "Write the goal first, so the host has something to plan.";
      problem.hidden = false;
      brief.setAttribute("aria-invalid", "true");
      brief.focus();
      return;
    }
    submitting = true;
    refresh();
    try {
      const text = brief.value.trim();
      const created = await submitGoal(project.value, text, attempt.for(JSON.stringify([project.value, text])));
      attempt.done();
      toast("Goal submitted. The host is planning it.");
      options.onSubmitted(created);
    } catch (error) {
      problem.textContent = goalFailure(error);
      problem.hidden = false;
      brief.setAttribute("aria-invalid", "true");
      submitting = false;
      refresh();
      brief.focus();
    }
  });

  refresh();
  return { form, brief, refresh };
}
