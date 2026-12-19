import { approveTask, fetchReview, fetchTask, messageOf, moveTask, taskImageUrl, type Receipt, type Review, type Task } from "../api.ts";
import { legalMoves, stageOf, stageTitle } from "../board.ts";
import { chip, h } from "../dom.ts";
import { splitReceipts, taskNeedText } from "../goalmodel.ts";
import { routeHref } from "../mobilemodel.ts";
import { defaultDiffMode, type DiffMode } from "../redlinemodel.ts";
import type { Store } from "../store.ts";
import { confirmed } from "./confirmdialog.ts";
import { deliverySteps } from "./deliverysteps.ts";
import { defaultDeliveryTarget } from "../deliverymodel.ts";
import { checksList, needsReading } from "./checks.ts";
import { diffPanel } from "./diffpanel.ts";
import { reviewSection } from "./review.ts";
import { createActions, notDone } from "./shared.ts";
import { emptyState, sectionHead, toast } from "./ui.ts";

export type MobileTask = { node: HTMLElement; render: () => void; stop: () => void };

const toneOf = (task: Task): string => (task.waiting_needs_you || task.attention === "approve" || task.state === "verified" ? "signal" : task.state === "active" || task.state === "verifying" ? "live" : "idle");

export function createMobileTask(store: Store, id: string): MobileTask {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Task");
  const back = h("a", { class: "mobile-back", href: routeHref("work", "", "tasks") }, "Back to Work");
  const problem = h("p", { class: "banner", role: "alert", hidden: true });
  const body = h("div", { class: "mobile-goal-body" });
  const node = h("section", { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), problem, body);

  let receipts: Receipt[] = [];
  let review: Review | null = null;
  let reviewProblem = "";
  let loadedKey = "";
  let loadTicket = 0;
  let chosenMode: DiffMode | null = null;
  let checksOpen: boolean | null = null;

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

  async function loadEvidence(task: Task) {
    const mine = ++loadTicket;
    let nextReceipts: Receipt[] = [];
    let nextReview: Review | null = null;
    let nextProblem = "";
    try {
      nextReceipts = (await fetchTask(task.id)).receipts;
      if (task.state !== "cancelled") nextReview = await fetchReview(task.id);
    } catch (error) {
      nextProblem = messageOf(error);
    }
    if (mine !== loadTicket) return;
    receipts = nextReceipts;
    review = nextReview;
    reviewProblem = nextProblem;
    render();
  }

  const checksSection = (task: Task, own: Receipt[]): HTMLElement => {
    const several = task.bases.length > 1;
    const empty = h("p", { class: "hint" }, task.state === "verifying" ? "The checks are running." : "No checks have run on this commit yet.");
    const summary = needsReading(own) ? `${own.length} ${own.length === 1 ? "check" : "checks"}` : `All ${own.length} ${own.length === 1 ? "check" : "checks"} passed`;
    const fold = h("details", { class: "note-detail", open: checksOpen ?? (needsReading(own) || task.state === "verifying") }, h("summary", {}, summary), checksList(own, several));
    fold.addEventListener("toggle", () => void (checksOpen = (fold as HTMLDetailsElement).open));
    return h("section", { class: "panel", "aria-label": "Checks" }, sectionHead("Checks").head, own.length === 0 ? empty : fold);
  };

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
    const key = `${task.commit}|${task.state}|${task.attempts}`;
    if (key !== loadedKey) {
      loadedKey = key;
      receipts = [];
      review = null;
      reviewProblem = "";
      if (task.commit !== "") void loadEvidence(task);
    }
    const split = splitReceipts(receipts, task.commit, task.delivery);
    const parts: (HTMLElement | null)[] = [
      h("p", { class: "chips" }, chip(stageTitle(stageOf(task)), toneOf(task)), h("span", { class: "work-line" }, [store.projectNameOf(task.project_id), who].filter((part) => part !== "").join(" · "))),
      need === "" ? null : h("p", { class: "mobile-note" }, need),
      task.blocker === "" ? null : h("p", { class: "mobile-note" }, task.blocker),
      task.merge === "" ? null : h("section", { class: "panel", "aria-label": "Merge" }, sectionHead("Sent back by the merge").head, h("p", {}, "The checks passed, but the engine could not merge this task into the goal branch."), h("pre", { class: "command", tabindex: 0, "aria-label": "The merge report" }, task.merge)),
      task.objective === "" ? null : h("p", { class: "mobile-brief" }, task.objective),
      task.checklist.length === 0
        ? null
        : h("ul", { class: "work-list" }, ...task.checklist.map((item) => h("li", {}, h("div", { class: "work-row" }, h("span", { class: "work-title" }, task.criteria.find((criterion) => criterion.id === item.criterion)?.text ?? item.criterion), chip(item.met ? "Met" : "Open", item.met ? "ok" : "idle"))))),
      task.commit === "" ? null : reviewSection(split),
      task.commit === "" ? null : checksSection(task, split.own),
      buttons.length === 0 ? null : h("div", { class: "mobile-decide" }, ...buttons),
      task.commit === ""
        ? null
        : diffPanel({
            review,
            problem: reviewProblem,
            kind: task.kind,
            mode: chosenMode ?? defaultDiffMode(task.kind),
            choose: (mode) => {
              chosenMode = mode;
              render();
            },
            imageOf: (path) => taskImageUrl(task.id, path),
          }),
    ];
    body.replaceChildren(...parts.filter((child): child is HTMLElement => child !== null));
  }

  return { node, render, stop: () => {} };
}
