import { approveTask, fetchReview, fetchTask, messageOf, moveTask, recheckTask, startTask, taskImageUrl, type Receipt, type Review, type Task } from "../api.ts";
import { legalMoves, stageOf, stageTitle, startChoices } from "../board.ts";
import { chip, h, swapChildren } from "../dom.ts";
import { createCardPairs, holdBelow, keepSliders } from "./beforeafter.ts";
import { splitReceipts, taskNeedText } from "../goalmodel.ts";
import { routeHref } from "../mobilemodel.ts";
import { defaultDiffMode, type DiffMode } from "../redlinemodel.ts";
import type { Store } from "../store.ts";
import { confirmed } from "./confirmdialog.ts";
import { deliverySteps } from "./deliverysteps.ts";
import { defaultDeliveryTarget } from "../deliverymodel.ts";
import { checksList, needsReading } from "./checks.ts";
import { diffPanel } from "./diffpanel.ts";
import { createLineComments } from "./linecomments.ts";
import { reviewSection } from "./review.ts";
import { startPlaceText } from "../rootsmodel.ts";
import { checkWord } from "../reviewmodel.ts";
import { createActions, notDone, personaBusy, taskFailure } from "./shared.ts";
import { screenHead } from "./pagehead.ts";
import { longText } from "./longtext.ts";
import { emptyState, sectionHead, toast } from "./ui.ts";

export type MobileTask = { node: HTMLElement; render: () => void; stop: () => void };

const toneOf = (task: Task): string => (task.waiting_needs_you || task.attention === "approve" || task.state === "verified" ? "signal" : task.state === "active" || task.state === "verifying" ? "live" : "idle");

export function createMobileTask(store: Store, id: string): MobileTask {
  const head = screenHead({ title: "Task", back: { to: "Work", href: routeHref("work", "", "tasks") } });
  const heading = head.title;
  const problem = h("p", { class: "banner", role: "alert", hidden: true });
  const body = h("div", { class: "mobile-goal-body" });
  const node = h("section", { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" }, head.node, problem, body);

  let arriving = false;
  const sliders = keepSliders(() => {
    const opening = !arriving;
    return { around: (change) => holdBelow(cards.node, change, opening) };
  });
  const compared = h("div", { class: "ba-shares" });
  const comparison = h("section", { class: "panel", "aria-label": "Before and after" }, sectionHead("Before and after").head, compared);

  const cards = createCardPairs(store, true, (onCard, arrived) => {
    arriving = arrived;
    const sets = store.sharesOfTask(id).map((share) => sliders.set(share, onCard)).filter((set) => set.children.length > 0);
    swapChildren(compared, sets);
    comparison.hidden = sets.length === 0;
  });

  const lineComments = createLineComments({
    taskId: id,
    touch: true,
    builderName: (task) => (task.persona_id || task.owner ? store.nameOf(task.persona_id || task.owner!) : ""),
    links: { task: (taskId) => routeHref("task", taskId), goal: (goalId) => routeHref("goal", goalId) },
  });

  let receipts: Receipt[] = [];
  let review: Review | null = null;
  let reviewProblem = "";
  let loadedKey = "";
  let loadTicket = 0;
  let chosenMode: DiffMode | null = null;
  let checksOpen: boolean | null = null;
  let chosenPersona = "";

  const showProblem = (text: string) => {
    problem.textContent = text;
    problem.hidden = text === "";
  };

  const actions = createActions({
    render: () => render(),
    reload: async () => {},
    fail: (error) => {
      const text = taskFailure(error);
      showProblem(text);
      return text;
    },
    focus: () => heading.focus({ preventScroll: true }),
    onSuccess: () => showProblem(""),
  });

  const act = (label: string, work: () => Promise<unknown>, done: string, classes = "", id = ""): HTMLButtonElement => actions.button(label, work, done, { id, classes });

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
    if (review === null || review.commit !== nextReview?.commit || review.text !== nextReview.text) review = nextReview;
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

  const starterOf = (task: Task): { controls: HTMLElement[]; intro: string } => {
    const again = task.state === "changes_requested";
    const choices = startChoices(task, store.roster, (personaId) => personaBusy(store, personaId));
    const free = choices.filter((choice) => !choice.busy);
    const fallback = free.find((choice) => choice.persona.id === task.persona_id) ?? free.find((choice) => choice.persona.id === task.owner) ?? free[0];
    const current = free.find((choice) => choice.persona.id === chosenPersona) ?? fallback;
    const select = h("select", { id: "mobile-start-persona", "aria-label": "Who works on it" }, ...choices.map((choice) => h("option", { value: choice.persona.id, disabled: choice.busy }, choice.busy ? `${choice.persona.name} (busy)` : choice.persona.name))) as HTMLSelectElement;
    if (current !== undefined) select.value = current.persona.id;
    select.addEventListener("change", () => void (chosenPersona = select.value));
    const start = act(again ? "Start again" : "Start task", () => startTask(task.id, select.value), "The task started.", "primary", "mobile-task-start");
    const place = startPlaceText(store.rootsOf(task.project_id));
    if (current === undefined) {
      start.disabled = true;
      return { controls: [select, start], intro: choices.length === 0 ? `Nobody on the team has the ${task.role || "builder"} role.` : `Every ${task.role || "builder"} is busy. Try again when one finishes.` };
    }
    const sentBack = `The checks failed. ${store.nameOf(task.persona_id) || "The persona"} is sent back automatically up to three attempts, and you can start it by hand here.`;
    return { controls: [select, start], intro: again ? sentBack : place };
  };

  const controlsOf = (task: Task): { buttons: HTMLElement[]; intro: string } => {
    const can = legalMoves(task);
    const buttons: HTMLElement[] = [];
    let intro = "";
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
    if (task.attention === "stalled") buttons.push(act("Check again", () => recheckTask(task.id), "Checking again.", "primary"));
    if (can.has("ready")) buttons.push(act("Make ready", () => moveTask("ready", task.id), "The task is ready.", "primary"));
    if (can.has("edit")) {
      const primary = task.state === "draft" && !can.has("ready");
      if (primary) intro = "Add what should be true and at least one acceptance criterion with Edit contract, then make it ready.";
      buttons.push(h("button", { type: "button", id: "mobile-task-edit", class: primary ? "primary" : "", onclick: () => void (window.location.hash = routeHref("taskedit", task.id)) }, "Edit contract"));
    }
    if (can.has("start")) {
      const starter = starterOf(task);
      intro = starter.intro;
      buttons.push(h("div", { class: "mobile-start" }, ...starter.controls));
    }
    if (can.has("undefer")) buttons.push(act("Bring back", () => moveTask("undefer", task.id), "The task is back.", "primary"));
    if (can.has("unfreeze")) buttons.push(act("Unfreeze", () => moveTask("unfreeze", task.id), "The task is unfrozen.", "primary"));
    if (task.state === "active") {
      const runState = store.runById(task.run_id)?.state;
      if (runState === "hibernated" || runState === "interrupted") buttons.push(act("Resume", () => moveTask("resume", task.id), "The run was resumed.", "primary"));
      buttons.push(act("Stop", () => moveTask("stop", task.id), "The run was stopped.", "quiet-danger"));
    }
    if (can.has("defer")) buttons.push(act("Defer", () => moveTask("defer", task.id), "The task is deferred.", "quiet"));
    if (can.has("cancel")) buttons.push(act("Cancel task", () => moveTask("cancel", task.id), "The task was cancelled.", "quiet-danger"));
    return { buttons, intro };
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
    const { buttons, intro } = controlsOf(task);
    const key = `${task.commit}|${task.state}|${task.attempts}`;
    if (key !== loadedKey) {
      loadedKey = key;
      receipts = [];
      if (review !== null && review.commit !== task.commit) review = null;
      reviewProblem = "";
      if (task.commit !== "") void loadEvidence(task);
    }
    const split = splitReceipts(receipts, task.commit, task.delivery);
    const approving = task.goal_id === "" && (task.attention === "approve" || task.state === "verified");
    cards.show(approving ? [{ id: task.id }] : []);
    const parts: (HTMLElement | null)[] = [
      h("p", { class: "chips" }, chip(stageTitle(stageOf(task)), toneOf(task)), h("span", { class: "work-line" }, [store.projectNameOf(task.project_id), who].filter((part) => part !== "").join(" · "))),
      need === "" ? null : h("p", { class: "mobile-note" }, need),
      task.attention === "stalled" ? h("p", { class: "mobile-note" }, `The ${checkWord(task.stalled)} check stopped before it gave an answer.`) : null,
      task.blocker === "" ? null : h("p", { class: "mobile-note" }, task.blocker),
      task.merge === "" ? null : h("section", { class: "panel", "aria-label": "Merge" }, sectionHead("Sent back by the merge").head, h("p", {}, "The checks passed, but the engine could not merge this task into the goal branch."), h("pre", { class: "command", tabindex: 0, "aria-label": "The merge report" }, task.merge)),
      task.objective === "" ? null : longText("mobile-brief", task.objective),
      task.checklist.length === 0
        ? null
        : h("ul", { class: "work-list" }, ...task.checklist.map((item) => h("li", {}, h("div", { class: "work-row" }, h("span", { class: "work-title" }, task.criteria.find((criterion) => criterion.id === item.criterion)?.text ?? item.criterion), chip(item.met ? "Met" : "Open", item.met ? "ok" : "idle"))))),
      comparison,
      task.commit === "" ? null : reviewSection(split),
      task.commit === "" ? null : checksSection(task, split.own),
      cards.node,
      intro === "" ? null : h("p", { class: "mobile-note" }, intro),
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
            comments: lineComments.show(task),
          }),
    ];
    swapChildren(body, parts.filter((child): child is HTMLElement => child !== null));
  }

  let seen: Store["shares"] | null = null;
  const follow = () => {
    const onlyShares = seen !== null && seen !== store.shares;
    seen = store.shares;
    if (!onlyShares) render();
  };
  return {
    node,
    render: follow,
    stop: () => {
      cards.stop();
      lineComments.stop();
    },
  };
}
