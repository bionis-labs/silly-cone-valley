import { approveTask, moveTask, startTask, type Task } from "../api.ts";
import { blockedTargets, moveTargets, startChoices, type MoveTarget } from "../board.ts";
import { roveIndex } from "../boardnav.ts";
import { announce, focusedElement, h } from "../dom.ts";
import type { Store } from "../store.ts";
import { confirmed } from "./confirmdialog.ts";
import { personaBusy, taskFailure } from "./shared.ts";
import { toast } from "./ui.ts";

export type MenuHooks = { opened: (taskId: string) => void; settled: (taskId: string) => void; moved: (task: Task) => void; problem: (text: string) => void };

export const moveVerb = (task: Task, target: MoveTarget): string => {
  switch (target.move) {
    case "ready":
      return "Make ready";
    case "undefer":
      return "Bring back";
    case "unfreeze":
      return "Unfreeze";
    case "start":
      return task.state === "changes_requested" ? "Pick who starts it again" : "Pick who works on it";
    case "approve":
      return "Approve and push";
    case "defer":
      return "Set aside for later";
    case "cancel":
      return "Can't be undone";
  }
};

export function createMoveMenu(store: Store, hooks: MenuHooks) {
  const dialog = h("dialog", { class: "move-dialog", "aria-labelledby": "move-title move-for" });
  let task: Task | null = null;
  let busy = false;
  let choices: HTMLButtonElement[] = [];
  let controls: HTMLElement[] = [];
  let invoker: HTMLElement | null = null;

  dialog.addEventListener("close", () => {
    const id = task?.id;
    task = null;
    choices = [];
    if (id !== undefined) hooks.settled(id);
  });

  dialog.addEventListener("keydown", (event) => {
    const next = roveIndex(event.key, choices.findIndex((choice) => choice === document.activeElement), choices.length);
    if (next === null) return;
    event.preventDefault();
    choices[next].focus();
  });

  const close = h("button", { type: "button", class: "quiet", id: "move-close" }, "Close");
  close.addEventListener("click", () => dialog.close());

  function button(label: string, onClick: () => void, className = "", id = ""): HTMLButtonElement {
    const node = h("button", { type: "button", class: className, id }, label);
    node.addEventListener("click", onClick);
    controls.push(node);
    return node;
  }

  function show(heading: string, current: Task, body: (HTMLElement | null)[], first: HTMLElement | undefined) {
    dialog.replaceChildren(h("h2", { id: "move-title" }, heading), h("p", { id: "move-for", class: "row-meta" }, current.title), ...body.filter((node) => node !== null));
    if (!dialog.open) dialog.showModal();
    first?.focus();
  }

  function listStep(current: Task) {
    controls = [];
    close.removeAttribute("disabled");
    const targets = moveTargets(current);
    const blocked = blockedTargets(current);
    choices = targets.map((target) => {
      const node = h("button", { type: "button", class: "move-choice", "data-move": target.move }, h("strong", {}, target.label), h("span", { class: "row-meta" }, moveVerb(current, target)));
      node.addEventListener("click", () => choose(current, target, false));
      controls.push(node);
      return node;
    });
    controls.push(close);
    show(
      "Move to…",
      current,
      [
        targets.length > 0 ? h("ul", { class: "move-targets" }, ...choices.map((node) => h("li", {}, node))) : h("p", { class: "hint" }, "Nothing can move this task right now."),
        blocked.length > 0 ? h("h3", {}, "Can't move to") : null,
        blocked.length > 0 ? h("ul", { class: "move-blocked" }, ...blocked.map((entry) => h("li", {}, h("strong", {}, `${entry.label}: `), entry.reason))) : null,
        h("div", { class: "actions" }, close),
      ],
      choices[0] ?? close,
    );
  }

  function personaStep(current: Task, target: MoveTarget, direct: boolean) {
    controls = [];
    choices = [];
    const available = startChoices(current, store.roster, (personaId) => personaBusy(store, personaId));
    const free = available.filter((choice) => !choice.busy);
    const select = h("select", { id: "move-persona" }, ...available.map((choice) => h("option", { value: choice.persona.id, disabled: choice.busy }, choice.busy ? `${choice.persona.name} (busy)` : choice.persona.name)));
    const chosen = free.find((choice) => choice.persona.id === current.persona_id) ?? free[0];
    if (chosen !== undefined) select.value = chosen.persona.id;
    const go = button(current.state === "changes_requested" ? "Start again" : "Start task", () => void perform(current, target, select.value), "primary", "move-start");
    go.disabled = chosen === undefined;
    controls.push(select);
    const back = button("Back", () => (direct ? dialog.close() : listStep(current)), "quiet", "move-back");
    show(
      "Who works on it?",
      current,
      [
        h("label", { class: "field-label", for: "move-persona" }, "Person"),
        select,
        chosen === undefined ? h("p", { class: "hint" }, available.length === 0 ? `Nobody on the team has the ${current.role || "builder"} role.` : `Every ${current.role || "builder"} is busy. Try again when one finishes.`) : h("p", { class: "hint" }, "The persona works in its own git worktree of the project, on its own branch, so its work stays off your current branch."),
        h("div", { class: "actions" }, go, back),
      ],
      chosen === undefined ? back : select,
    );
  }

  function confirmStep(current: Task, target: MoveTarget, direct: boolean) {
    controls = [];
    choices = [];
    const go = button("Cancel task", () => void perform(current, target), "danger", "move-confirm");
    const back = button("Keep task", () => (direct ? dialog.close() : listStep(current)), "", "move-back");
    show("Cancel this task?", current, [h("p", {}, "A cancelled task can't be brought back."), h("div", { class: "actions" }, back, go)], back);
  }

  async function send(current: Task, target: MoveTarget, personaId: string): Promise<string | null> {
    switch (target.move) {
      case "start":
        await startTask(current.id, personaId);
        return "";
      case "approve": {
        if (dialog.open) dialog.close();
        const approved = await confirmed(approveTask(current.id), store, () => invoker);
        return approved === null ? null : approved.note;
      }
      default:
        await moveTask(target.move, current.id);
        return "";
    }
  }

  async function perform(current: Task, target: MoveTarget, personaId = "") {
    if (busy) return;
    busy = true;
    if (dialog.open && target.move !== "approve") for (const control of controls) control.setAttribute("disabled", "");
    try {
      const note = await send(current, target, personaId);
      if (note !== null) {
        hooks.problem("");
        hooks.moved(current);
        toast(`Moved ${current.title} to ${target.label}.${note === "" ? "" : " The branch is pushed, but no pull request was opened. Open the task to see why."}`, { tone: note === "" ? "done" : "info" });
      }
    } catch (error) {
      const text = `${current.title} did not move to ${target.label}. ${taskFailure(error)}`;
      hooks.problem(text);
      announce(text);
    }
    busy = false;
    if (dialog.open) dialog.close();
  }

  function choose(current: Task, target: MoveTarget, direct: boolean) {
    if (direct) invoker = focusedElement();
    if (target.move === "approve" || (target.move !== "start" && target.move !== "cancel")) return void perform(current, target);
    task = current;
    hooks.opened(current.id);
    if (target.move === "start") personaStep(current, target, direct);
    else confirmStep(current, target, direct);
  }

  return {
    dialog,
    choose: (current: Task, target: MoveTarget) => choose(current, target, true),
    open(current: Task) {
      if (busy) return;
      invoker = focusedElement();
      task = current;
      hooks.opened(current.id);
      hooks.problem("");
      listStep(current);
    },
  };
}
