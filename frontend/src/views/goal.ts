import {
  amendGoal, approveGoal, cancelGoal, fetchGoal, fetchGoalPullRequests, fetchSchedules, fetchTask, hirePersona, isGone, messageOf, openGoalLink, recheckTask, replanGoal, sendBackGoal, shipGoal, stopAutoApproval,
  type Goal, type GoalDetail, type GoalTaskDetail, type Persona, type PlanItem, type PullRequestInfo, type Receipt,
} from "../api.ts";
import { reviewFacts } from "../board.ts";
import { defaultDeliveryTarget, hasStepsLeft, stageOfLandings, type DeliveryStage } from "../deliverymodel.ts";
import { announce, bdi, chip, clippedChip, h, type Child, iconChip, keepFocus, persistentAlert, swapChildren } from "../dom.ts";
import { dungeonOf, endsPublished, type RoomView } from "../dungeonstate.ts";
import { decodeEvents } from "../events.ts";
import { approvedLine, approveAndHire, articled, canApproveAndHire, hireButtonLabel, hirePlanOf, hirePreview, needsOf, roleNoun, type HirePlan } from "../hiremodel.ts";
import { attentionLabel, shortHash, tabTitle, visible } from "../format.ts";
import { markdownBody } from "../markdown.ts";
import { briefBeyondTitle, cancelQuestion, countText, goalStateLabel, goalTitle, goalTitleFull, goalStateTone, goalTaskStateLabel, hasEarlierAnswer, hasResearch, progressMeterLabel, progressOf, progressText, publishedDoneText, publishedTasks, readyText, reviewVerdictLabel, sentence, shipIntro, taskButton, waitingNote } from "../goalmodel.ts";
import { hrefOf } from "../router.ts";
import { inPlaceText, planStartText, pushLines, shipPushText } from "../rootsmodel.ts";
import { cardOf, taskRunOf, type TaskRun } from "../runsummary.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { goalViewKey } from "../viewkeys.ts";
import { approvedAutomatically, heldUntil, holdTransitions } from "../holdmodel.ts";
import { briefInput, briefProblem, canDropTask, canEditBrief, dropInput } from "../amendmentmodel.ts";
import { amendmentPanel } from "./amendmentpanel.ts";
import { addTaskPanel } from "./addtask.ts";
import { levelOf, noPicks, pickedLevel, reviewsToSend, stopsHold, withPick, type Picks, type ReviewLevel } from "../reviewmodel.ts";
import { planningNote } from "../threadmodel.ts";
import { guardNotesBlock, receiptChip } from "./review.ts";
import { planReview } from "./reviewpick.ts";
import { runSummaryCard } from "./runsummary.ts";
import { createCardPairs } from "./beforeafter.ts";
import { confirmed } from "./confirmdialog.ts";
import { createDungeon } from "./dungeon.ts";
import { deliverySteps } from "./deliverysteps.ts";
import { createActions, fileList, goalFailure, holdCountdown, kindChip, notDone, publishedPanel, pushedPanel, pushList, startHoldTicker } from "./shared.ts";
import { issueFact } from "./issuepicker.ts";
import { pageHead } from "./pagehead.ts";
import { longText } from "./longtext.ts";
import { sectionHead, skeleton, toast } from "./ui.ts";
import { pullRequestActions } from "./pullrequests.ts";
import { webLinks } from "./weblink.ts";
import { factList } from "./schedulecard.ts";

const PLAN_POLL_MS = 3000;

function metaOf(task: GoalTaskDetail, store: Store): Child[] {
  const who = task.persona_id ? store.nameOf(task.persona_id) : "";
  const parts: Child[] = [];
  if (who !== "") parts.push(h("span", { "data-persona-id": task.persona_id }, who));
  if (task.size) parts.push(`${who !== "" ? ", " : ""}Size ${task.size}`);
  return parts;
}

const branchName = (branch: string): HTMLElement => h("code", { class: "mono branch-name" }, branch);

function sizeChip(size: string): HTMLElement | null {
  return size ? h("span", { class: "chip", "data-tone": "idle", title: "Size of the task" }, `Size ${size}`) : null;
}

function planItem(item: PlanItem, index: number, roster: Pick<Persona, "role">[], review: HTMLElement): HTMLElement {
  const unstaffed = !roster.some((person) => person.role === item.role);
  const waitsForHire = `Waits for ${articled(roleNoun(item.role, 1))} to be hired.`;
  return h(
    "li",
    { class: "plan-item" },
    h("div", { class: "plan-head" }, h("span", { class: "plan-num", "aria-hidden": "true" }, String(index + 1)), h("h3", {}, item.title), h("span", { class: "chips" }, sizeChip(item.size), kindChip(item.kind), chip(sentence(item.role), "idle"))),
    longText("objective", item.objective),
    h("p", { class: "field-label" }, "Acceptance criteria"),
    h("ul", { class: "plain-list" }, ...item.criteria.map((criterion) => h("li", {}, criterion))),
    h(
      "p",
      { class: "deps" },
      h("span", { class: "row-meta" }, item.depends_on.length > 0 ? "Waits for " : unstaffed ? waitsForHire : "Starts right away."),
      ...item.depends_on.map((title) => chip(title, "idle")),
      item.depends_on.length > 0 && unstaffed ? h("span", { class: "row-meta" }, `. No ${roleNoun(item.role, 1)} is on the floor yet.`) : null,
    ),
    review,
    item.constraints.length > 0 ? h("p", { class: "row-meta" }, `Constraints: ${item.constraints.join("; ")}`) : null,
    item.scope.length > 0 ? h("p", { class: "row-meta mono" }, `May change: ${item.scope.join(", ")}`) : null,
  );
}

export function mountGoal(host: HTMLElement, store: Store, id: string): () => void {
  let detail: GoalDetail | null = null;
  let missing = false;
  let loadProblem = "";
  let note = "";
  let sending = false;
  let picks: Picks = noPicks;
  let confirming = false;
  let editingBrief = false;
  let briefDraft = "";
  let shipNote = "";
  let hiring = false;
  let planKey = "";
  let gone = false;
  let lastState = "";
  let lastAnswered = false;
  let reloadTimer: number | undefined;
  let planPoll: number | undefined;
  let shownKey = "";
  let shippedRuns: TaskRun[] | null = null;
  let shippedFor = "";
  let pulls: PullRequestInfo[] = [];
  const loads = new Latest();
  const dungeon = createDungeon({
    personOf: (personId) => store.bustOf(personId),
    open(room: RoomView) {
      if (room.taskId !== "") window.location.hash = hrefOf.task(room.taskId);
      else if (room.kind === "exit") root.querySelector<HTMLElement>(".delivery-steps .primary")?.focus();
    },
  });
  const root = h("div", { class: "goal" });
  const setAlert = persistentAlert(host);
  host.append(root);
  const ship = h("section", { class: "request ship", "aria-label": "Approve the push" });
  const cards = createCardPairs(store, false);

  const stateAnnouncements: Record<string, string> = {
    proposed: "The plan is ready for your approval.",
    shipped: "The goal was pushed.",
    cancelled: "The goal was cancelled.",
  };

  const publishedAnnouncement = "The goal was published to Records.";

  async function load(quiet = false) {
    const ticket = loads.begin();
    try {
      const fresh = await fetchGoal(id);
      if (!loads.accept(ticket)) return;
      const freshPlan = JSON.stringify(fresh.goal.plan);
      if (planKey !== "" && freshPlan !== planKey) {
        state.problem = "";
        picks = noPicks;
      }
      planKey = freshPlan;
      const unchanged = quiet && !missing && loadProblem === "" && JSON.stringify(fresh) === JSON.stringify(detail);
      const holds = holdTransitions(detail ? [detail.goal] : null, [fresh.goal]);
      detail = fresh;
      missing = false;
      loadProblem = "";
      if (lastState !== "" && lastState !== detail.goal.state && heldUntil(detail.goal) === null && (stateAnnouncements[detail.goal.state] || detail.goal.state === "ready_to_ship")) announce(detail.goal.published ? (detail.goal.folder_roots.length > 0 ? "The goal is done. Nothing was pushed." : publishedAnnouncement) : detail.goal.state === "ready_to_ship" ? readyText(detail.tasks) : stateAnnouncements[detail.goal.state]);
      if (!state.busy) for (const line of holds) announce(line);
      if (lastState !== "" && !lastAnswered && detail.goal.answered && detail.goal.state === "planning") announce(`${store.hostName()} answered the goal instead of planning it.`);
      lastState = detail.goal.state;
      lastAnswered = detail.goal.answered;
      window.clearTimeout(planPoll);
      if (!gone && detail.goal.state === "planning" && detail.goal.problem === "" && !detail.goal.answered) planPoll = window.setTimeout(() => void load(true), PLAN_POLL_MS);
      if (detail.goal.state === "shipped" && shippedFor !== detail.goal.id) void loadShippedRuns(detail);
      if (detail.goal.state === "shipped" && !detail.goal.published) void loadPullRequests(detail.goal.id);
      if (unchanged) return;
    } catch (error) {
      if (!loads.isCurrent(ticket)) return;
      missing = isGone(error);
      if (!missing) {
        loadProblem = goalFailure(error);
        if (!detail) render();
        return;
      }
    }
    if (!gone) render();
  }

  async function loadPullRequests(goalId: string) {
    const fresh = await fetchGoalPullRequests(goalId).catch(() => null);
    if (gone || fresh === null || JSON.stringify(fresh) === JSON.stringify(pulls)) return;
    pulls = fresh;
    render();
  }

  async function loadShippedRuns(fresh: GoalDetail) {
    shippedFor = fresh.goal.id;
    const settled = await Promise.allSettled(fresh.tasks.slice(0, 30).map((task) => fetchTask(task.task_id)));
    if (gone) return;
    shippedRuns = settled.flatMap((result) => {
      if (result.status !== "fulfilled") return [];
      const { task, receipts, events } = result.value;
      const run = taskRunOf({ task, receipts, events: decodeEvents(events), review: null });
      return run === null ? [] : [run];
    });
    render();
  }

  const stopGoal = store.onGoalActivity((goalId) => {
    if (goalId !== id) return;
    window.clearTimeout(reloadTimer);
    reloadTimer = window.setTimeout(() => void load(), 150);
  });
  const stopStore = store.subscribe(() => {
    if (detail && goalViewKey(store, detail.goal) !== shownKey) render();
  });

  function focusHeading() {
    root.querySelector("h1")?.focus({ preventScroll: true });
  }

  const actions = createActions({
    render,
    reload: load,
    fail: goalFailure,
    focus: focusHeading,
    onSuccess() {
      confirming = false;
      editingBrief = false;
      sending = false;
      note = "";
    },
  });
  const act = actions.button;

  const pullControls = (goalId: string) => ({
    openInBrowser: (info: PullRequestInfo) => void openGoalLink(goalId, info.root, "pull_request").catch(() => window.open(info.address, "_blank", "noopener")),
  });
  const { state } = actions;

  function cancelControl(goal: Goal): HTMLElement {
    if (!confirming) {
      const ask = h("button", { type: "button", id: "goal-cancel", class: "quiet-danger" }, "Cancel goal");
      ask.disabled = state.busy;
      ask.addEventListener("click", () => {
        confirming = true;
        render();
        root.querySelector<HTMLElement>("#goal-keep")?.focus();
      });
      return ask;
    }
    const keep = h("button", { type: "button", class: "quiet", id: "goal-keep" }, "Keep goal");
    keep.addEventListener("click", () => {
      confirming = false;
      render();
      root.querySelector<HTMLElement>("#goal-cancel")?.focus();
    });
    return h(
      "div",
      { class: "confirm", role: "group", "aria-labelledby": "goal-confirm-text" },
      h("p", { id: "goal-confirm-text" }, cancelQuestion(goal)),
      h("div", { class: "actions" }, keep, act("Yes, cancel goal", () => cancelGoal(goal.id), "The goal was cancelled.", { id: "goal-cancel-yes", classes: "danger" })),
    );
  }

  function answerPanel(goal: Goal): HTMLElement {
    const host = store.hostName();
    const open = goal.state === "planning";
    return h(
      "section",
      { class: open ? "request goal-answer" : "panel goal-answer", "aria-labelledby": "goal-answer-title" },
      h("h2", { id: "goal-answer-title" }, `${host}'s answer`),
      markdownBody(goal.answer, "answer md", { link: webLinks }),
      open
        ? h(
          "div",
          { class: "actions" },
          act("Close the goal", () => cancelGoal(goal.id), "The goal was closed.", { id: "goal-close", classes: "primary" }),
          act("Plan it", () => replanGoal(goal.id), `${host} is planning the goal.`, { id: "goal-plan-it" }),
        )
        : null,
    );
  }

  let earlierOpen = false;

  function earlierAnswer(goal: Goal): HTMLElement {
    const details = h(
      "details",
      { class: "panel goal-earlier", open: earlierOpen, "aria-label": `${store.hostName()}'s earlier answer` },
      h("summary", {}, `${store.hostName()}'s earlier answer`),
      markdownBody(goal.answer, "answer md", { link: webLinks }),
    );
    details.addEventListener("toggle", () => {
      earlierOpen = details.open;
    });
    return details;
  }

  function planningPanel(goal: Goal): HTMLElement {
    if (goal.answered) return answerPanel(goal);
    const host = store.hostName();
    const planning = planningNote(goal, host);
    if (planning === null) {
      return h(
        "section",
        { class: "request", "aria-label": "Planning failed" },
        h("h2", {}, "Planning failed"),
        h("p", {}, goal.problem),
        h("p", { class: "hint" }, "Retry planning, or cancel the goal and write it again with more detail."),
        h("div", { class: "actions" }, act("Retry planning", () => replanGoal(goal.id), "The host is planning again.", { id: "goal-retry", classes: "primary" }), cancelControl(goal)),
      );
    }
    return h(
      "section",
      { class: "panel planning", "aria-label": "Planning" },
      h("h2", {}, planning.title),
      h("p", {}, planning.text),
      goal.plan_wait === "persona_busy" ? h("p", { class: "row-meta" }, h("a", { href: hrefOf.persona(store.hostId()) }, `Open ${host}'s conversation`)) : null,
      goal.note ? h("p", { class: "row-meta" }, `Your note for this plan: ${goal.note}`) : null,
      h("div", { class: "actions" }, cancelControl(goal)),
    );
  }

  function holdPanel(goal: Goal, until: string): HTMLElement {
    return h(
      "section",
      { class: "request hold", "aria-labelledby": "goal-hold-title" },
      h("h2", { id: "goal-hold-title" }, "Approved automatically"),
      h("p", { class: "hold-time" }, holdCountdown(until)),
      h("p", {}, "This plan fits the project's auto-approval limits, so it starts by itself when the hold ends. Stop keeps it here for you to approve, send back or cancel."),
      h("div", { class: "actions" }, act("Stop", () => stopAutoApproval(goal.id), "Auto-approval stopped. The plan waits for you.", { id: "goal-stop-hold", classes: "primary", aria: "Stop the automatic approval" })),
    );
  }

  async function approveWithHires(goal: Goal, plan: HirePlan) {
    if (hiring || state.busy) return;
    hiring = true;
    state.busy = true;
    state.problem = "";
    render();
    const outcome = await approveAndHire(plan, {
      hire: async (personaId) => void store.hired(await hirePersona(personaId)),
      onFloor: (personaId) => store.personaOf(personaId) !== undefined,
      approve: () => approveGoal(goal.id, reviewsToSend(goal.plan.items, picks)),
      hireRefusal: messageOf,
      approveRefusal: goalFailure,
    });
    hiring = false;
    state.busy = false;
    if (outcome.kind === "stopped") {
      state.problem = outcome.sentence;
      render();
      (root.querySelector<HTMLElement>("#goal-approve-hire") ?? root.querySelector<HTMLElement>("#goal-approve"))?.focus({ preventScroll: true });
      return;
    }
    toast(approvedLine(outcome));
    confirming = false;
    sending = false;
    note = "";
    await load();
    render();
    focusHeading();
  }

  function needsBlock(goal: Goal, plan: HirePlan): HTMLElement | null {
    const needs = needsOf(goal.plan.team_needs ?? [], store.roster, store.hostName());
    if (needs.length === 0) return null;
    const preview = plan.missing > 0 ? hirePreview(plan) : "";
    return h(
      "div",
      { class: "team-needs", id: "goal-team-needs" },
      h("h3", {}, "People this plan asks for"),
      h("ul", { class: "plain-list" }, ...needs.map((need) => h("li", { "data-role": need.role }, h("p", {}, need.ask, " ", bdi(need.reason)), h("p", { class: "row-meta" }, need.status)))),
      preview === "" ? null : h("p", { class: "hint", id: "goal-hire-preview" }, preview),
    );
  }

  function reviewControl(goal: Goal, item: PlanItem, index: number, until: string | null): HTMLElement {
    const review = planReview(item.key, index, item.review, pickedLevel(item, picks));
    review.select.disabled = state.busy;
    review.select.addEventListener("change", () => {
      const level = review.select.value as ReviewLevel;
      const before = picks;
      picks = withPick(picks, item.key, level, levelOf(item.review));
      review.show(level);
      if (until !== null && stopsHold(before, picks)) void stopHoldForEdit(goal, review.select.id);
    });
    return review.node;
  }

  async function stopHoldForEdit(goal: Goal, selectId: string) {
    await actions.run(() => stopAutoApproval(goal.id), "Auto-approval stopped. The plan waits for you.");
    root.querySelector<HTMLElement>(`#${selectId}`)?.focus({ preventScroll: true });
  }

  function planCard(goal: Goal): HTMLElement[] {
    const sendBack = h("button", { type: "button", id: "goal-send-back" }, "Send back with a note");
    sendBack.disabled = state.busy;
    sendBack.addEventListener("click", () => {
      sending = true;
      render();
      root.querySelector<HTMLElement>("#goal-note")?.focus();
    });
    const noteField = h("textarea", { id: "goal-note", rows: 3, required: true, }, note);
    noteField.addEventListener("input", () => {
      note = noteField.value;
    });
    const sendForm = h(
      "form",
      { class: "panel" },
      h("label", { class: "field-label", for: "goal-note" }, "What should change in the plan?"),
      noteField,
      h("div", { class: "actions" }, h("button", { type: "submit", class: "primary", disabled: state.busy }, "Send back plan"), h("button", { type: "button", class: "quiet", id: "goal-keep-plan" }, "Keep this plan")),
    );
    sendForm.addEventListener("submit", async (event) => {
      event.preventDefault();
      if (note.trim() === "") {
        setAlert("Write what should change, so the host knows what to fix.");
        noteField.setAttribute("aria-invalid", "true");
        noteField.focus();
        return;
      }
      await actions.run(() => sendBackGoal(goal.id, note.trim()), "The plan was sent back. The host is planning again.");
    });
    sendForm.querySelector("#goal-keep-plan")?.addEventListener("click", () => {
      sending = false;
      render();
      root.querySelector<HTMLElement>("#goal-send-back")?.focus();
    });
    const until = heldUntil(goal);
    const hirePlan = hirePlanOf(goal.plan.team_needs ?? [], store.roster, store.hirable);
    const needs = needsBlock(goal, hirePlan);
    const approveHire = canApproveAndHire(hirePlan) && !until ? h("button", { type: "button", id: "goal-approve-hire", class: "primary", "aria-describedby": "goal-hire-preview" }, hireButtonLabel(hirePlan)) : null;
    if (approveHire !== null) {
      approveHire.disabled = state.busy;
      approveHire.addEventListener("click", () => void approveWithHires(goal, hirePlan));
    }
    const approve = act(until ? "Approve now" : "Approve plan", () => approveGoal(goal.id, reviewsToSend(goal.plan.items, picks)), "The plan was approved. The tasks are starting.", { id: "goal-approve", classes: until || approveHire !== null ? "" : "primary" });
    return [
      until ? holdPanel(goal, until) : null,
      h(
        "section",
        { class: "plan-card", "aria-label": "The plan" },
        sectionHead("The plan", { count: goal.plan.items.length }).head,
        goal.plan.rationale ? h("p", { class: "objective" }, h("strong", {}, "Why this plan: "), goal.plan.rationale) : null,
        h("ol", { class: "plan-items" }, ...goal.plan.items.map((item, index) => planItem(item, index, store.roster, reviewControl(goal, item, index, until)))),
      ),
      h(
        "section",
        { class: "request", "aria-label": "Decide on the plan" },
        h("h2", {}, until ? "Or decide now" : "Does this plan look right?"),
        h("p", {}, planStartText(store.rootsOf(goal.project_id))),
        !until && goal.auto_approval?.reason ? h("p", { class: "hint" }, `${goal.auto_approval.reason}.`) : null,
        needs,
      ),
      sending ? sendForm : h("span", { hidden: true }),
      h("div", { class: "actions decision-bar", role: "group", "aria-label": "Plan decision" }, approve, approveHire, sendBack, cancelControl(goal)),
    ].filter((node): node is HTMLElement => node !== null);
  }

  function briefPanel(goal: Goal): HTMLElement | null {
    if (!editingBrief || !canEditBrief(goal)) return null;
    const field = h("textarea", { id: "goal-brief", rows: 5, required: true }, briefDraft);
    field.addEventListener("input", () => {
      briefDraft = field.value;
    });
    const form = h(
      "form",
      { class: "panel", "aria-label": "Edit the brief" },
      h("label", { class: "field-label", for: "goal-brief" }, "Brief"),
      field,
      h("div", { class: "actions" }, h("button", { type: "submit", class: "primary", disabled: state.busy }, "Save brief"), h("button", { type: "button", class: "quiet", id: "goal-brief-keep" }, "Keep brief")),
    );
    form.addEventListener("submit", async (event) => {
      event.preventDefault();
      const problem = briefProblem(goal, briefDraft);
      if (problem !== "") {
        setAlert(problem);
        field.setAttribute("aria-invalid", "true");
        field.focus();
        return;
      }
      await actions.run(() => amendGoal(goal.id, briefInput(briefDraft)), "The brief was updated.");
    });
    form.querySelector("#goal-brief-keep")?.addEventListener("click", () => {
      editingBrief = false;
      render();
      root.querySelector<HTMLElement>("#goal-edit-brief")?.focus();
    });
    return form;
  }

  function editBriefControl(goal: Goal): HTMLElement | null {
    if (!canEditBrief(goal) || editingBrief) return null;
    const edit = h("button", { type: "button", id: "goal-edit-brief", class: "quiet" }, "Edit brief");
    edit.disabled = state.busy;
    edit.addEventListener("click", () => {
      editingBrief = true;
      briefDraft = goal.brief;
      render();
      root.querySelector<HTMLElement>("#goal-brief")?.focus();
    });
    return edit;
  }

  function taskRow(goal: Goal, task: GoalTaskDetail, all: GoalTaskDetail[]): HTMLElement {
    const titles = new Map(all.map((t) => [t.task_id, t.title]));
    const chips: (HTMLElement | null)[] = [kindChip(task.kind), chip(goalTaskStateLabel({ ...task, delivery: store.taskById(task.task_id)?.delivery }), task.state === "done" ? "ok" : task.state === "active" ? "live" : "idle")];
    if (task.attention !== "" && task.attention !== "approve") chips.push(chip(attentionLabel(task.attention), "interrupted"));
    if (task.attempts > 1) chips.push(chip(`Attempt ${task.attempts}`, "idle"));
    for (const fact of reviewFacts({ review: store.taskById(task.task_id)?.review })) chips.push(chip(fact.text, fact.tone));
    if (task.review) {
      const verdict = reviewVerdictLabel(task.review.verdict);
      chips.push(iconChip(verdict.icon, `Review: ${verdict.label}`, verdict.tone));
    }
    const waiting = waitingNote(task);
    const recheck = task.attention === "stalled" ? act("Check again", () => recheckTask(task.task_id), "Checking again.", taskButton("Check again", { id: task.task_id, title: task.title })) : null;
    return h(
      "li",
      { class: "goal-task" },
      h("div", { class: "goal-task-head" }, h("a", { class: "row-title", href: hrefOf.task(task.task_id) }, task.title), h("span", { class: "chips" }, ...chips)),
      h("p", { class: "row-meta" }, ...metaOf(task, store)),
      task.deps.length > 0 ? h("p", { class: "deps" }, h("span", { class: "row-meta" }, "Waits for "), ...task.deps.map((dep) => clippedChip(titles.get(dep) ?? "another task", "idle"))) : null,
      waiting ? h("p", { class: task.waiting_needs_you ? "waiting need" : "waiting" }, sentence(waiting)) : null,
      task.merge ? h("p", { class: "row-meta" }, "Sent back because it did not merge cleanly. ", h("a", { href: hrefOf.task(task.task_id), "aria-label": `Read the merge report: ${task.title}` }, "Read the report")) : null,
      recheck,
      canDropTask(goal, task) ? act("Drop task", () => amendGoal(goal.id, dropInput(task)), "The task was dropped.", { id: `goal-drop-${task.task_id}`, classes: "quiet-danger", aria: `Drop task: ${task.title}` }) : null,
    );
  }

  function recordLinks(tasks: GoalTaskDetail[]): HTMLElement | null {
    const published = publishedTasks(tasks);
    if (published.length === 0) return null;
    return h("ul", { class: "plain-list published-records", "aria-label": "Research published to Records" }, ...published.map((item) => h("li", {}, h("a", { href: hrefOf.record(item.record) }, item.title))));
  }

  function pushedSummary(d: GoalDetail, summarised: boolean): HTMLElement | null {
    if (!d.ship) return null;
    const published = publishedTasks(d.tasks).length;
    const merged = d.ship.tasks.length - published;
    return h(
      "div",
      {},
      summarised ? null : h("p", { class: "row-meta" }, `${countText(merged, "task was", "tasks were")} merged and pushed together.`),
      published === 0 ? null : h("p", { class: "row-meta" }, `${countText(published, "research task was", "research tasks were")} published to Records and ${published === 1 ? "is" : "are"} not on the branch:`),
      recordLinks(d.tasks),
      d.goal.folder_roots.length === 0 ? null : h("p", { class: "row-meta" }, inPlaceText(d.goal.folder_roots)),
    );
  }

  function tasksPanel(goal: Goal, tasks: GoalTaskDetail[]): HTMLElement | null {
    if (tasks.length === 0) return null;
    const progress = progressOf(goal, store.tasks, store.rootsOf(goal.project_id));
    return h(
      "section",
      { class: "goal-tasks-section", "aria-label": "Tasks" },
      sectionHead("Tasks", { count: tasks.length, actions: [h("a", { class: "link-button", href: hrefOf.tasksOf(goal.id) }, "Open on the Tasks page")] }).head,
      h("p", { class: "progress-line" }, h("span", {}, progressText(progress)), " ", h("progress", { max: Math.max(progress.total, 1), value: progress.done, "aria-label": progressMeterLabel(progress) })),
      h("ul", { class: "goal-tasks" }, ...tasks.map((task) => taskRow(goal, task, tasks))),
      goal.state === "running" ? h("div", { class: "actions" }, editBriefControl(goal), cancelControl(goal)) : null,
    );
  }

  function mapPanel(goal: Goal, d: GoalDetail): HTMLElement | null {
    if (goal.answered || (goal.plan.items.length === 0 && goal.state !== "planning")) return null;
    const kinds = d.tasks.length > 0 ? d.tasks : goal.plan.items.map((item) => ({ kind: item.kind, state: "draft" }));
    const taskOf = (taskId: string) => store.taskById(taskId) ?? d.tasks.find((task) => task.task_id === taskId);
    const publishes = endsPublished(kinds, store.rootsOf(goal.project_id));
    const live = dungeonOf(goal, taskOf, (personId) => store.nameOf(personId), publishes);
    dungeon.update(live);
    return dungeon.element;
  }

  function shipSteps(goal: Goal, current: DeliveryStage | null): HTMLElement {
    return deliverySteps({
      current,
      preferred: store.github?.delivery ?? defaultDeliveryTarget,
      act,
      idPrefix: "goal-ship",
      run: async (stage) => {
        const shipped = await confirmed(shipGoal(goal.id, stage), store, () => document.getElementById(`goal-ship-${stage}`));
        if (shipped === null) return notDone;
        shipNote = shipped.note;
        return null;
      },
    });
  }

  function shippedSteps(goal: Goal): HTMLElement | null {
    const current = stageOfLandings(goal.landings, pulls);
    return hasStepsLeft(current) ? shipSteps(goal, current) : null;
  }

  function shipParts(goal: Goal, d: GoalDetail): HTMLElement[] {
    const card = d.ship;
    const files = card?.diff;
    const reviews = new Map(d.tasks.map((t) => [t.task_id, t.review]));
    const published = new Map(publishedTasks(d.tasks).map((t) => [t.task_id, t.record]));
    cards.show((card?.tasks ?? []).map((t) => ({ id: t.task_id, link: { title: t.title, href: hrefOf.task(t.task_id) } })));
    const roots = store.rootsOf(goal.project_id);
    const several = roots.length > 1;
    const chipOf = (receipt: Receipt) => receiptChip(receipt, several);
    const parts: (HTMLElement | null)[] = [
      h("h2", {}, "Ready to push"),
      h("p", {}, shipIntro(d.tasks), " ", branchName(goal.branch), ". ", hasResearch(d.tasks) ? "Research tasks are published to Records and are not on the branch. " : "", shipPushText(card?.roots ?? []), card && card.folder_roots.length > 0 ? ` ${inPlaceText(card.folder_roots)}` : ""),
      goal.pull_request ? h("p", {}, `The work is pushed to the pull request ${goal.pull_request}.`) : null,
      goal.ship_failure ? h("p", { class: "banner", role: "alert" }, `The engine could not push this by itself: ${goal.ship_failure}`) : null,
      pushList(pushLines(roots, card?.roots ?? [], goal.branch)),
      h("h3", {}, "What changes"),
      files
        ? h(
            "div",
            {},
            h("p", {}, `${files.total} ${files.total === 1 ? "file" : "files"} changed, +${files.added} −${files.removed}`),
            h("details", {}, h("summary", {}, "Show the files"), fileList(files.files), files.truncated ? h("p", { class: "hint" }, `Showing the first ${files.files.length} of ${files.total} files.`) : null),
          )
        : h("p", { class: "hint" }, card?.diff_problem ? `The file list could not be read: ${card.diff_problem}` : "The file list is not available."),
      h("h3", {}, "Checks of each task"),
      h(
        "ol",
        { class: "ship-tasks" },
        ...(card?.tasks ?? []).map((t) => {
          const review = reviews.get(t.task_id);
          const verdict = review ? reviewVerdictLabel(review.verdict) : null;
          const record = published.get(t.task_id);
          if (record !== undefined) {
            return h(
              "li",
              {},
              h("div", { class: "goal-task-head" }, h("a", { class: "row-title", href: hrefOf.task(t.task_id) }, t.title), kindChip("research")),
              h("p", { class: "row-meta" }, "Published to Records. ", h("a", { href: hrefOf.record(record), "aria-label": `Read the record: ${t.title}` }, "Read the record")),
              h("p", { class: "chips" }, ...t.own.filter((r) => r.review === null).map(chipOf), verdict ? iconChip(verdict.icon, `Review: ${verdict.label}`, verdict.tone) : null),
            );
          }
          return h(
            "li",
            {},
            h("div", { class: "goal-task-head" }, h("a", { class: "row-title", href: hrefOf.task(t.task_id) }, t.title), h("span", { class: "row-meta mono" }, shortHash(t.commit))),
            h("p", { class: "chips" }, ...t.own.filter((r) => r.review === null).map(chipOf), verdict ? iconChip(verdict.icon, `Review: ${verdict.label}`, verdict.tone) : null),
            guardNotesBlock(t.own),
          );
        }),
      ),
      cards.node,
      h("div", { class: "actions" }, shipSteps(goal, null), cancelControl(goal)),
    ];
    return parts.filter((part): part is HTMLElement => part !== null);
  }

  const waitingHead = (title: string | null) => pageHead({ title, kind: "record", crumb: [h("a", { href: hrefOf.goals }, "Goals")] });

  let scheduleName: string | null = null;
  let scheduleAsked = false;

  async function nameSchedule(scheduleId: string) {
    scheduleAsked = true;
    try {
      const found = (await fetchSchedules()).schedules.find((schedule) => schedule.id === scheduleId);
      scheduleName = found ? visible(found.name) : "";
    } catch {
      scheduleAsked = false;
      return;
    }
    if (!gone) render();
  }

  function scheduleLine(goal: Goal): HTMLElement | null {
    const scheduleId = goal.schedule_id;
    if (!scheduleId) return null;
    if (!scheduleAsked) void nameSchedule(scheduleId);
    const value = scheduleName === "" ? "Removed" : h("a", { id: "goal-schedule", href: hrefOf.schedule(scheduleId) }, bdi(scheduleName ?? "Open schedule"));
    return factList([["Schedule", value]], "schedule-times");
  }

  function headOf(goal: Goal) {
    const title = goalTitle(goal.brief);
    const progress = progressOf(goal, store.tasks, store.rootsOf(goal.project_id));
    const head = pageHead({
      title,
      kind: "record",
      crumb: [h("a", { href: hrefOf.goals }, "Goals"), ` / ${store.projectNameOf(goal.project_id)}`],
      numbers: progress.total > 0 ? [{ label: "Tasks", value: progress.total }, { label: progressMeterLabel(progress).replace("Tasks ", "").replace(/^./, (letter) => letter.toUpperCase()), value: progress.done }] : [],
    });
    if (goalTitleFull(goal.brief) !== title) head.title.setAttribute("title", goalTitleFull(goal.brief));
    return head;
  }

  function render() {
    if (missing) {
      setAlert("");
      root.replaceChildren(...waitingHead("Goal not found").nodes, h("p", { class: "lede" }, "That goal does not exist. ", h("a", { href: hrefOf.goals }, "Open Goals"), "."));
      return;
    }
    if (!detail) {
      setAlert(loadProblem);
      const known = store.goalById(id);
      const head = loadProblem ? waitingHead("Could not load the goal") : known ? headOf(known) : waitingHead(null);
      root.replaceChildren(...head.nodes, ...(loadProblem ? [] : [skeleton(4, "Loading the goal")]));
      return;
    }
    shownKey = goalViewKey(store, detail.goal);
    setAlert(state.problem);
    const { goal } = detail;
    document.title = tabTitle(goalTitle(goal.brief));
    const progress = progressOf(goal, store.tasks, store.rootsOf(goal.project_id));
    const wasFocused = document.activeElement?.tagName === "H1";
    const head = headOf(goal);
    const heading = head.title;
    const panels: (HTMLElement | null)[] = [];
    const summary = goal.state === "shipped" && shippedRuns !== null && shippedFor === goal.id ? cardOf(shippedRuns, store.rootsOf(goal.project_id).length) : null;
    if (summary !== null) panels.push(runSummaryCard(store, summary, "How the goal went", "goal-summary-title"));
    if (hasEarlierAnswer(goal)) panels.push(earlierAnswer(goal));
    const map = mapPanel(goal, detail);
    if (goal.state === "planning") panels.push(planningPanel(goal), map);
    if (goal.state === "proposed") panels.push(map, ...planCard(goal));
    const toShip = goal.state === "ready_to_ship" ? shipParts(goal, detail) : [];
    if (toShip.length > 0) panels.push(ship);
    if (goal.state === "shipped" && goal.published) panels.push(publishedPanel(recordLinks(detail.tasks), publishedDoneText(goal.folder_roots, publishedTasks(detail.tasks).length > 0), goal.folder_roots.length > 0 ? "Done" : "Published"));
    if (goal.state === "shipped" && !goal.published) panels.push(pushedPanel(goal.landings, shipNote, (root, link) => openGoalLink(goal.id, root, link), new Set(pulls.map((info) => info.root)), pullRequestActions(pulls, pullControls(goal.id)), shippedSteps(goal), pushedSummary(detail, summary !== null)));
    if (goal.state === "running" || goal.state === "ready_to_ship") panels.push(amendmentPanel(goal, { act: (label, work, done, classes, buttonId) => act(label, work, done, { id: buttonId, classes }), panelClass: "request hold", noteClass: "objective" }), briefPanel(goal));
    if (goal.state === "running") panels.push(map, tasksPanel(goal, detail.tasks));
    if (goal.state === "cancelled" && goal.answered) panels.push(answerPanel(goal));
    if (goal.state === "ready_to_ship" || goal.state === "shipped" || goal.state === "cancelled") panels.push(map, tasksPanel(goal, detail.tasks));
    panels.push(addTaskPanel(goal, store.roster.map((persona) => persona.role), { act: (label, work, done, classes, buttonId) => act(label, work, done, { id: buttonId, classes }), panelClass: "panel" }));
    keepFocus(root, () => {
      swapChildren(ship, toShip);
      swapChildren(root, [
        ...head.nodes,
        h("p", { class: "chips" }, chip(goalStateLabel(goal), goalStateTone(goal)), approvedAutomatically(goal) && goal.state !== "proposed" ? chip("Approved automatically", "idle") : null, progress.total > 0 ? chip(progressText(progress), "idle") : null),
        goal.issue ? issueFact(goal.issue, false) : null,
        approvedAutomatically(goal) ? h("p", { class: "row-meta approval-note" }, goal.auto_approval.note) : null,
        scheduleLine(goal),
        goal.state === "cancelled" ? h("p", { class: "banner", role: "status" }, goal.problem !== "" ? goal.problem : goal.answered ? "You closed this goal after the answer. It is read-only." : "This goal was cancelled. It is read-only.") : null,
        goal.state === "cancelled" && goal.problem !== "" ? h("div", { class: "actions" }, act("Cancel again", () => cancelGoal(goal.id), "Cancelling again.", { id: "goal-cancel-again", classes: "danger" })) : null,
        briefBeyondTitle(goal.brief) ? h("section", { "aria-label": "The goal" }, sectionHead("The goal").head, longText("brief", goal.brief.trim())) : null,
        ...panels,
      ].filter((node): node is HTMLElement => node !== null));
    });
    if (wasFocused) heading.focus({ preventScroll: true });
  }

  render();
  void load();
  const stopTicker = startHoldTicker(root);
  return () => {
    gone = true;
    stopTicker();
    window.clearTimeout(reloadTimer);
    window.clearTimeout(planPoll);
    stopGoal();
    stopStore();
    dungeon.destroy();
    cards.stop();
  };
}
