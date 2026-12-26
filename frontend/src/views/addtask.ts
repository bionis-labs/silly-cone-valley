import { amendGoal, type Goal } from "../api.ts";
import { addTaskInput, addTaskProblem, afterChoices, canAddTask, type AddTaskDraft } from "../addtaskmodel.ts";
import { h } from "../dom.ts";
import type { TaskKindName } from "../kindroles.ts";
import type { AmendmentControls } from "./amendmentpanel.ts";
import { notDone } from "./shared.ts";

type Entry = { draft: AddTaskDraft; tried: boolean };

const kinds: { value: TaskKindName; label: string }[] = [
  { value: "code", label: "Code" },
  { value: "document", label: "Document" },
  { value: "research", label: "Research" },
];

const drafts = new Map<string, Entry>();

export function addTaskPanel(goal: Goal, onFloor: string[], controls: { act: AmendmentControls["act"]; panelClass: string }): HTMLElement | null {
  if (!canAddTask(goal)) return null;
  const entry = drafts.get(goal.id) ?? { draft: { title: "", objective: "", kind: "code" as const, after: "" }, tried: false };
  drafts.set(goal.id, entry);
  const { draft } = entry;
  if (!afterChoices(goal).some((item) => item.key === draft.after)) draft.after = "";

  const title = h("input", { type: "text", id: "goal-add-title", maxlength: 120, autocomplete: "off", "aria-describedby": "goal-add-problem" });
  const objective = h("textarea", { id: "goal-add-objective", rows: 3, maxlength: 50000, "aria-describedby": "goal-add-problem" });
  const kind = h("select", { id: "goal-add-kind" }, ...kinds.map((option) => h("option", { value: option.value }, option.label)));
  const after = h("select", { id: "goal-add-after" }, h("option", { value: "" }, "None"), ...afterChoices(goal).map((item) => h("option", { value: item.key }, item.title)));
  const problem = h("p", { class: "field-error", id: "goal-add-problem", role: "alert", hidden: true });
  title.value = draft.title;
  objective.value = draft.objective;
  kind.value = draft.kind;
  after.value = draft.after;

  function culprit(): HTMLElement | null {
    if (draft.title.trim() === "") return title;
    if (draft.objective.trim() === "") return objective;
    return addTaskProblem(goal, draft) === "" ? null : after;
  }

  function refresh() {
    const text = entry.tried ? addTaskProblem(goal, draft) : "";
    problem.textContent = text;
    problem.hidden = text === "";
    for (const field of [title, objective, after]) field.removeAttribute("aria-invalid");
    if (text !== "") culprit()?.setAttribute("aria-invalid", "true");
  }

  const send = controls.act(
    "Add task",
    async () => {
      entry.tried = true;
      if (addTaskProblem(goal, draft) !== "") {
        refresh();
        return notDone;
      }
      const amended = await amendGoal(goal.id, addTaskInput(goal, draft, onFloor));
      drafts.delete(goal.id);
      return amended;
    },
    "The task was added.",
    "primary",
    "goal-add-send",
  );

  title.addEventListener("input", () => {
    draft.title = title.value;
    refresh();
  });
  objective.addEventListener("input", () => {
    draft.objective = objective.value;
    refresh();
  });
  kind.addEventListener("change", () => {
    draft.kind = kind.value as TaskKindName;
  });
  after.addEventListener("change", () => {
    draft.after = after.value;
    refresh();
  });

  const form = h(
    "form",
    { class: controls.panelClass, "aria-label": "Add a task" },
    h("label", { class: "field-label", for: "goal-add-title" }, "Title"),
    title,
    h("label", { class: "field-label", for: "goal-add-objective" }, "What to do"),
    objective,
    h("label", { class: "field-label", for: "goal-add-kind" }, "Kind"),
    kind,
    h("label", { class: "field-label", for: "goal-add-after" }, "After"),
    after,
    problem,
    h("div", { class: "actions" }, send),
  );
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    send.click();
  });
  refresh();
  return form;
}
