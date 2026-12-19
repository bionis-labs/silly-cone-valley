import { approveTask, messageOf, moveTask, type Task } from "../api.ts";
import { legalMoves, stageOf, stageTitle } from "../board.ts";
import { chip, h } from "../dom.ts";
import { taskNeedText } from "../goalmodel.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { confirmed } from "./confirmdialog.ts";
import { deliverySteps } from "./deliverysteps.ts";
import { defaultDeliveryTarget } from "../deliverymodel.ts";
import { createActions, notDone } from "./shared.ts";
import { emptyState, toast } from "./ui.ts";

export type MobileTask = { node: HTMLElement; render: () => void; stop: () => void };

const toneOf = (task: Task): string => (task.waiting_needs_you || task.attention === "approve" || task.state === "verified" ? "signal" : task.state === "active" || task.state === "verifying" ? "live" : "idle");

export function createMobileTask(store: Store, id: string): MobileTask {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Task");
  const back = h("a", { class: "mobile-back", href: routeHref("work", "", "tasks") }, "Back to Work");
  const problem = h("p", { class: "banner", role: "alert", hidden: true });
  const body = h("div", { class: "mobile-goal-body" });
  const node = h("section", { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), problem, body);

  const showProblem = (text: string) => {
    problem.textContent = text;
    problem.hidden = text === "";
  };

  const actions = createActions({
    render: () => render(),
    reload: async () => {},
    fail: (error) => {
      const text = messageOf(error);
      showProblem(text);
      return text;
    },
    focus: () => heading.focus({ preventScroll: true }),
    onSuccess: () => showProblem(""),
  });

  const act = (label: string, work: () => Promise<unknown>, done: string, classes = ""): HTMLButtonElement => actions.button(label, work, done, { id: "", classes });

  const buttonsOf = (task: Task): HTMLElement[] => {
    const buttons: HTMLElement[] = [];
    if (task.attention === "approve" || (task.state === "verified" && task.goal_id === "")) {
      buttons.push(
        deliverySteps({
          current: null,
          preferred: store.github?.delivery ?? defaultDeliveryTarget,
          act: (label, work, done, names) => act(label, work, done, names.classes ?? ""),
          idPrefix: "mobile-deliver",
          run: async (stage) => {
            const approved = await confirmed(approveTask(task.id, stage), store, () => heading);
            if (approved === null) return notDone;
            if (approved.note !== "") toast(approved.note);
            return null;
          },
        }),
      );
    }
    if (legalMoves(task).has("edit")) buttons.push(h("button", { type: "button", id: "mobile-task-edit", onclick: () => void (window.location.hash = routeHref("taskedit", task.id)) }, "Edit contract"));
    if (task.attention === "frozen") buttons.push(act("Unfreeze", () => moveTask("unfreeze", task.id), "The task is unfrozen.", "primary"));
    if (task.state === "active") buttons.push(act("Stop", () => moveTask("stop", task.id), "The run was stopped.", "quiet-danger"));
    return buttons;
  };

  function render() {
    const task = store.tasks.find((candidate) => candidate.id === id);
    if (task === undefined) {
      heading.textContent = "Task not found";
      body.replaceChildren(emptyState({ icon: "tasks", title: "This task is gone.", body: "It may have been merged or cancelled." }));
      return;
    }
    heading.textContent = task.title;
    const need = taskNeedText(task);
    const who = task.persona_id === "" ? "" : store.nameOf(task.persona_id);
    const buttons = buttonsOf(task);
    const parts: (HTMLElement | null)[] = [
      h("p", { class: "chips" }, chip(stageTitle(stageOf(task)), toneOf(task)), h("span", { class: "work-line" }, [store.projectNameOf(task.project_id), who].filter((part) => part !== "").join(" · "))),
      need === "" ? null : h("p", { class: "mobile-note" }, need),
      task.blocker === "" ? null : h("p", { class: "mobile-note" }, task.blocker),
      task.objective === "" ? null : h("p", { class: "mobile-brief" }, task.objective),
      task.checklist.length === 0
        ? null
        : h("ul", { class: "work-list" }, ...task.checklist.map((item) => h("li", {}, h("div", { class: "work-row" }, h("span", { class: "work-title" }, task.criteria.find((criterion) => criterion.id === item.criterion)?.text ?? item.criterion), chip(item.met ? "Met" : "Open", item.met ? "ok" : "idle"))))),
      buttons.length === 0 ? null : h("div", { class: "mobile-decide" }, ...buttons),
    ];
    body.replaceChildren(...parts.filter((child): child is HTMLElement => child !== null));
  }

  return { node, render, stop: () => {} };
}
