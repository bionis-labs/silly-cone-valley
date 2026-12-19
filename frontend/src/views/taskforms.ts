import { ApiError, createTask, editTask, inputMessage, type ContractInput, type Task, type TaskLabels } from "../api.ts";
import { taskSizes, workTypes } from "../board.ts";
import { fillSelect, h } from "../dom.ts";
import { lines } from "../format.ts";
import { sentence } from "../goalmodel.ts";
import { onceKey } from "../idempotency.ts";
import { reviewLevels } from "../reviewmodel.ts";
import type { Store } from "../store.ts";
import { canMoveRole, roleChoices, roleOf, roleToSend } from "../taskrolemodel.ts";
import { taskFailure } from "./shared.ts";
import { toast } from "./ui.ts";

const field = (label: string, control: HTMLElement) => h("div", { class: "field" }, h("label", { class: "field-label", for: control.id }, label), control);

type ContractFields = { nodes: HTMLElement[]; title: HTMLInputElement; read: () => ContractInput };

function contractFields(prefix: string, task: Task | null): ContractFields {
  const optional = task === null ? " (optional)" : "";
  const title = h("input", { id: `${prefix}-title`, name: "title", autocomplete: "off", required: true, maxlength: 120, placeholder: "Add rate limiting to the API" });
  const objective = h("textarea", { id: `${prefix}-objective`, name: "objective", rows: 3, required: true, placeholder: "Requests over the limit get a 429 with a Retry-After header." });
  const criteria = h("textarea", { id: `${prefix}-criteria`, name: "criteria", rows: 3, required: true, placeholder: "Returns 429 over the limit\nThe limit is configurable" });
  const constraints = h("textarea", { id: `${prefix}-constraints`, name: "constraints", rows: 2, placeholder: "Keep the public function signatures" });
  const scope = h("textarea", { id: `${prefix}-scope`, name: "scope", rows: 2, placeholder: "internal/**\ncmd/**", spellcheck: false });
  if (task !== null) {
    title.value = task.title;
    objective.value = task.objective;
    criteria.value = task.criteria.map((criterion) => criterion.text).join("\n");
    constraints.value = task.constraints.join("\n");
    scope.value = task.scope.join("\n");
  }
  return {
    title,
    nodes: [
      field("Title", title),
      field("What should be true when it is done", objective),
      field("Acceptance criteria, one per line", criteria),
      field(`Constraints, one per line${optional}`, constraints),
      field(`Files it may change, one pattern per line${optional}`, scope),
    ],
    read: () => ({ title: title.value.trim(), objective: objective.value.trim(), criteria: lines(criteria.value), constraints: lines(constraints.value), scope: lines(scope.value) }),
  };
}

export type TaskForm = { form: HTMLFormElement; refresh: () => void; focus: () => void };

export type TaskFormOptions = { onCreated: (task: Task) => void; onCancel: () => void };

export function createTaskForm(store: Store, options: TaskFormOptions): TaskForm {
  const attempt = onceKey();
  let submitting = false;
  const project = h("select", { id: "task-project", name: "project" });
  const fields = contractFields("task", null);
  const workType = h("select", { id: "task-work-type", name: "work_type" });
  const owner = h("select", { id: "task-owner", name: "owner" });
  const size = h("select", { id: "task-size", name: "size" });
  const review = h("select", { id: "task-review", name: "review" });
  const submit = h("button", { type: "submit", class: "primary" }, "Create task");
  const cancel = h("button", { type: "button", class: "quiet", id: "task-form-cancel" }, "Cancel");
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const form = h(
    "form",
    { class: "panel task-form", id: "task-form" },
    field("Project", project),
    ...fields.nodes,
    h("div", { class: "field-grid" }, field("Work type (optional)", workType), field("Owner (optional, builders)", owner), field("Size (optional)", size), field("Review", review)),
    problem,
    h("div", { class: "actions" }, submit, cancel),
  );

  function refresh() {
    const projects = store.board?.projects ?? [];
    submit.disabled = submitting || projects.length === 0 || !store.can("task.create");
    fillSelect(project, projects.map((entry) => ({ value: entry.id, label: entry.name })));
    fillSelect(workType, [{ value: "", label: "No type" }, ...workTypes.map((type) => ({ value: type.id, label: type.label }))]);
    fillSelect(owner, [{ value: "", label: "No owner" }, ...store.roster.filter((persona) => persona.role === "builder").map((persona) => ({ value: persona.id, label: `${persona.name} (${sentence(persona.role)})` }))]);
    fillSelect(review, [{ value: "", label: "Full (default)" }, ...reviewLevels.filter((entry) => entry.id !== "full").map((entry) => ({ value: entry.id, label: entry.label }))]);
    fillSelect(size, [{ value: "", label: "No size" }, ...taskSizes.map((id) => ({ value: id, label: id }))]);
  }

  cancel.addEventListener("click", options.onCancel);
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    submitting = true;
    refresh();
    problem.hidden = true;
    try {
      const contract = fields.read();
      const labels: Partial<TaskLabels> = { work_type: workType.value as TaskLabels["work_type"], owner: owner.value, size: size.value as TaskLabels["size"], review: review.value as TaskLabels["review"] };
      const created = await createTask(project.value, contract, attempt.for(JSON.stringify([project.value, contract, labels])), labels);
      attempt.done();
      toast(`Created ${created.title}.`);
      options.onCreated(created);
    } catch (error) {
      problem.textContent = inputMessage(error);
      problem.hidden = false;
    }
    submitting = false;
    refresh();
  });

  refresh();
  return { form, refresh, focus: () => fields.title.focus() };
}

export type EditTaskFormOptions = { onSaved: () => void; onCancel: () => void };

export function createEditTaskForm(task: Task, options: EditTaskFormOptions): HTMLFormElement {
  const fields = contractFields("edit", task);
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const roleProblem = h("p", { class: "field-error", id: "edit-role-problem", role: "alert", hidden: true });
  const roleSelect = h("select", { id: "edit-role", "aria-describedby": "edit-role-problem" }, ...roleChoices(task).map((role) => h("option", { value: role }, role)));
  roleSelect.value = roleOf(task);
  const roleField = canMoveRole(task) ? [h("div", { class: "field" }, h("label", { class: "field-label", for: "edit-role" }, "Who does it"), roleSelect, roleProblem)] : [];
  const cancel = h("button", { type: "button", class: "quiet", id: "edit-cancel" }, "Discard changes");
  const form = h(
    "form",
    { class: "panel task-form", "aria-labelledby": "edit-contract-title" },
    h("h2", { id: "edit-contract-title" }, "Edit contract"),
    ...fields.nodes,
    roleField.length > 0 ? h("div", { class: "field-grid" }, ...roleField) : null,
    problem,
    h("div", { class: "actions" }, h("button", { type: "submit", class: "primary" }, "Save contract"), cancel),
  );
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    problem.hidden = roleProblem.hidden = true;
    try {
      await editTask(task.id, fields.read(), roleField.length > 0 ? roleToSend(task, roleSelect.value).role : undefined);
      toast("Contract saved.");
      options.onSaved();
    } catch (error) {
      const shown = error instanceof ApiError && error.field === "role" ? roleProblem : problem;
      shown.textContent = taskFailure(error);
      shown.hidden = false;
    }
  });
  cancel.addEventListener("click", options.onCancel);
  return form;
}
