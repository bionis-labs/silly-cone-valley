import { amendGoal, approveGoal, cancelGoal, fetchGoal, fetchGoalPullRequests, isGone, messageOf, replanGoal, sendBackGoal, shipGoal, stopAutoApproval, type Goal, type GoalDetail, type PullRequestInfo } from "../api.ts";
import { chip, h, swapChildren, type Child } from "../dom.ts";
import { cancelQuestion, countText, goalStateLabel, goalStateTone, goalTaskStateLabel, goalTitle, shipIntro } from "../goalmodel.ts";
import { heldUntil } from "../holdmodel.ts";
import { newestPairs } from "../sharemodel.ts";
import { briefInput, briefProblem, canDropTask, canEditBrief, dropInput } from "../amendmentmodel.ts";
import { amendmentPanel } from "./amendmentpanel.ts";
import { addTaskPanel } from "./addtask.ts";
import { markdownBody } from "../markdown.ts";
import { routeHref } from "../mobilemodel.ts";
import { planStartText, pushedLinesOf, pushLines, shipPushText } from "../rootsmodel.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { keepCardPairs } from "./beforeafter.ts";
import { confirmed } from "./confirmdialog.ts";
import { deliverySteps } from "./deliverysteps.ts";
import { defaultDeliveryTarget, hasStepsLeft, stageOfLanding, stageOfLandings, stageStatus } from "../deliverymodel.ts";
import { createActions, holdCountdown, notDone, pushList, startHoldTicker } from "./shared.ts";
import { toast } from "./ui.ts";
import { webLinks } from "./weblink.ts";

export type MobileGoal = { node: HTMLElement; render: () => void; stop: () => void };

const PLAN_POLL_MS = 3000;

export function createMobileGoal(store: Store, id: string): MobileGoal {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Goal");
  const back = h("a", { class: "mobile-back", href: routeHref("work", "", "goals") }, "Back to Work");
  const problem = h("p", { class: "banner", role: "alert", hidden: true });
  const body = h("div", { class: "mobile-goal-body" });
  const node = h("section", { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), problem, body);
  const loads = new Latest();
  const cardPairs = keepCardPairs("h2");
  let detail: GoalDetail | null = null;
  let pulls: PullRequestInfo[] = [];
  let missing = false;
  let note = "";
  let sending = false;
  let cancelling = false;
  let editingBrief = false;
  let briefDraft = "";
  let planPoll: number | undefined;
  let lastKey = "";
  let shownPairs = "";

  const showProblem = (text: string) => {
    problem.textContent = text;
    problem.hidden = text === "";
  };

  async function load(): Promise<void> {
    const ticket = loads.begin();
    try {
      const fresh = await fetchGoal(id);
      if (!loads.accept(ticket)) return;
      detail = fresh;
      missing = false;
    } catch (error) {
      if (!loads.accept(ticket)) return;
      if (isGone(error)) missing = true;
      else showProblem(messageOf(error));
    }
    window.clearTimeout(planPoll);
    const goal = detail?.goal;
    if (goal !== undefined && goal.state === "shipped" && !goal.published && goal.landings.some((landing) => landing.pull_request !== "")) {
      const fresh = await fetchGoalPullRequests(id).catch(() => null);
      if (fresh !== null) pulls = fresh;
    } else pulls = [];
    if (goal !== undefined && goal.state === "planning" && goal.problem === "" && !goal.answered) planPoll = window.setTimeout(() => void load(), PLAN_POLL_MS);
    render();
  }

  const actions = createActions({
    render: () => render(),
    reload: load,
    fail: (error) => {
      const text = messageOf(error);
      showProblem(text);
      return text;
    },
    focus: () => heading.focus({ preventScroll: true }),
    onSuccess: () => {
      sending = false;
      cancelling = false;
      editingBrief = false;
      note = "";
      showProblem("");
    },
  });

  const act = (label: string, work: () => Promise<unknown>, done: string, classes = ""): HTMLButtonElement => actions.button(label, work, done, { id: "", classes });

  const cancelControl = (goal: Goal): HTMLElement => {
    if (!cancelling) {
      const ask = h("button", { type: "button", class: "quiet-danger" }, "Cancel goal");
      ask.disabled = actions.state.busy;
      ask.addEventListener("click", () => {
        cancelling = true;
        render();
      });
      return ask;
    }
    const keep = h("button", { type: "button", class: "quiet" }, "Keep goal");
    keep.addEventListener("click", () => {
      cancelling = false;
      render();
    });
    return h("div", { class: "confirm", role: "group" }, h("p", {}, cancelQuestion(goal)), h("div", { class: "actions" }, keep, act("Yes, cancel goal", () => cancelGoal(goal.id), "The goal was cancelled.", "danger")));
  };

  const planItems = (goal: Goal): HTMLElement =>
    h(
      "ul",
      { class: "work-list" },
      ...goal.plan.items.map((item) =>
        h("li", {}, h("div", { class: "work-row" }, h("span", { class: "work-title" }, item.title), chip(item.size === "" ? "No size" : `Size ${item.size}`, "idle"), h("span", { class: "work-line" }, item.depends_on.length > 0 ? `Waits for ${item.depends_on.join(", ")}` : "Starts right away"))),
      ),
    );

  const sendBackForm = (goal: Goal): HTMLElement => {
    const field = h("textarea", { rows: 3, required: true, "aria-label": "What should change in the plan?" }, note);
    field.addEventListener("input", () => {
      note = field.value;
    });
    const form = h(
      "form",
      { class: "panel" },
      h("p", { class: "field-label" }, "What should change in the plan?"),
      field,
      h("div", { class: "actions" }, h("button", { type: "submit", class: "primary", disabled: actions.state.busy }, "Send back plan"), h("button", { type: "button", class: "quiet", id: "mobile-keep-plan" }, "Keep this plan")),
    );
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      if (note.trim() === "") {
        showProblem("Write what should change, so the host knows what to fix.");
        field.setAttribute("aria-invalid", "true");
        return;
      }
      void actions.run(() => sendBackGoal(goal.id, note.trim()), "The plan was sent back. The host is planning again.");
    });
    form.querySelector("#mobile-keep-plan")?.addEventListener("click", () => {
      sending = false;
      render();
    });
    return form;
  };

  const planPanel = (goal: Goal): HTMLElement[] => {
    const until = heldUntil(goal);
    const stop = until === null ? null : act("Stop", () => stopAutoApproval(goal.id), "Stopped. The plan waits for you.");
    const sendBack = h("button", { type: "button" }, "Send back with a note");
    sendBack.disabled = actions.state.busy;
    sendBack.addEventListener("click", () => {
      sending = true;
      render();
    });
    return [
      until === null ? null : h("p", { class: "mobile-note" }, "This plan fits the auto-approval limits and starts in ", holdCountdown(until), "."),
      goal.plan.rationale === "" ? null : h("p", {}, h("strong", {}, "Why this plan: "), goal.plan.rationale),
      planItems(goal),
      h("p", { class: "mobile-note" }, planStartText(store.rootsOf(goal.project_id))),
      sending ? sendBackForm(goal) : h("div", { class: "actions mobile-decide" }, act(until === null ? "Approve plan" : "Approve now", () => approveGoal(goal.id), "The plan was approved. The tasks are starting.", "primary"), stop, sendBack, cancelControl(goal)),
    ].filter((child): child is HTMLElement => child !== null);
  };

  const deliveryButtons = (goal: Goal, current: ReturnType<typeof stageOfLandings>) =>
    deliverySteps({
      current,
      preferred: store.github?.delivery ?? defaultDeliveryTarget,
      act: (label, work, done, names) => act(label, work, done, names.classes ?? ""),
      idPrefix: "mobile-ship",
      run: async (stage) => {
        const shipped = await confirmed(shipGoal(goal.id, stage), store, () => heading);
        if (shipped === null) return notDone;
        if (shipped.note !== "") toast(shipped.note);
        return null;
      },
    });

  const shippedPanel = (goal: Goal): HTMLElement[] => {
    const current = stageOfLandings(goal.landings, pulls);
    const phases = new Map(pulls.map((info) => [info.root, info.phase]));
    const lines: HTMLElement[] = pushedLinesOf(goal.landings).flatMap((line, i) => {
      const landing = goal.landings[i]!;
      const stage = stageOfLanding(landing, phases.get(landing.root));
      const text: HTMLElement = h("p", { class: "mobile-note" }, line.text);
      if (line.pullRequest === "") return [text];
      const status: HTMLElement = h("p", { class: "chips" }, chip(stageStatus[stage], stage === "merged" ? "ok" : "live"), h("a", { href: line.pullRequest, target: "_blank", rel: "noreferrer" }, line.pullLabel));
      return [text, status];
    });
    return hasStepsLeft(current) ? [...lines, h("div", { class: "actions mobile-decide" }, deliveryButtons(goal, current))] : lines;
  };

  const shipPanel = (goal: Goal, d: GoalDetail): HTMLElement[] => {
    const card = d.ship;
    const files = card?.diff;
    return [
      h("p", {}, shipIntro(d.tasks), " ", h("code", { class: "mono branch-name" }, goal.branch), ". ", shipPushText(card?.roots ?? [])),
      goal.pull_request ? h("p", {}, `The work is pushed to the pull request ${goal.pull_request}.`) : null,
      goal.ship_failure ? h("p", { class: "banner", role: "alert" }, `The engine could not push this by itself: ${goal.ship_failure}`) : null,
      pushList(pushLines(store.rootsOf(goal.project_id), card?.roots ?? [], goal.branch)),
      files ? h("dl", { class: "mobile-facts" }, h("dt", {}, "Files changed"), h("dd", {}, String(files.total)), h("dt", {}, "Added"), h("dd", {}, `+${files.added}`), h("dt", {}, "Removed"), h("dd", {}, `−${files.removed}`)) : null,
      cardPairs(store.shares, (card?.tasks ?? []).map((task) => ({ id: task.task_id, link: { title: task.title, href: routeHref("task", task.task_id) } }))),
      h(
        "div",
        { class: "actions mobile-decide" },
        deliveryButtons(goal, null),
        cancelControl(goal),
      ),
    ].filter((child): child is HTMLElement => child !== null);
  };

  const answerPanel = (goal: Goal): HTMLElement[] => {
    const open = goal.state === "planning";
    return [
      h("h2", {}, `${store.hostName()}'s answer`),
      markdownBody(goal.answer, "answer md", { link: webLinks }),
      open ? h("div", { class: "actions mobile-decide" }, act("Close the goal", () => cancelGoal(goal.id), "The goal was closed.", "primary"), act("Plan it", () => replanGoal(goal.id), `${store.hostName()} is planning the goal.`)) : null,
    ].filter((child): child is HTMLElement => child !== null);
  };

  const tasksList = (d: GoalDetail): HTMLElement =>
    h(
      "ul",
      { class: "work-list" },
      ...d.tasks.map((task) =>
        h(
          "li",
          {},
          h("a", { class: "work-row", "data-id": task.task_id, href: routeHref("task", task.task_id) }, h("span", { class: "work-title" }, task.title), chip(goalTaskStateLabel(task), task.state === "done" || task.state === "verified" ? "ok" : task.state === "active" || task.state === "verifying" ? "live" : "idle"), h("span", { class: "work-line" }, task.persona_id === "" ? "" : store.nameOf(task.persona_id))),
          canDropTask(d.goal, task) ? h("div", { class: "actions" }, act("Drop task", () => amendGoal(d.goal.id, dropInput(task)), "The task was dropped.", "quiet-danger")) : null,
        ),
      ),
    );

  const briefForm = (goal: Goal): HTMLElement => {
    const field = h("textarea", { rows: 5, required: true, "aria-label": "Brief" }, briefDraft);
    field.addEventListener("input", () => {
      briefDraft = field.value;
    });
    const form = h("form", { class: "panel" }, field, h("div", { class: "actions" }, h("button", { type: "submit", class: "primary", disabled: actions.state.busy }, "Save brief"), h("button", { type: "button", class: "quiet", id: "mobile-keep-brief" }, "Keep brief")));
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      const problem = briefProblem(goal, briefDraft);
      if (problem !== "") {
        showProblem(problem);
        field.setAttribute("aria-invalid", "true");
        return;
      }
      void actions.run(() => amendGoal(goal.id, briefInput(briefDraft)), "The brief was updated.");
    });
    form.querySelector("#mobile-keep-brief")?.addEventListener("click", () => {
      editingBrief = false;
      render();
    });
    return form;
  };

  const editBrief = (goal: Goal): HTMLElement | null => {
    if (!canEditBrief(goal)) return null;
    if (editingBrief) return briefForm(goal);
    const edit = h("button", { type: "button", class: "quiet" }, "Edit brief");
    edit.disabled = actions.state.busy;
    edit.addEventListener("click", () => {
      editingBrief = true;
      briefDraft = goal.brief;
      render();
    });
    return edit;
  };

  const panelsOf = (d: GoalDetail): Child[] => {
    const goal = d.goal;
    const parts: Child[] = [];
    if (goal.answer !== "" && (goal.answered || goal.state === "cancelled")) parts.push(...answerPanel(goal));
    else if (goal.state === "planning") {
      parts.push(h("p", { class: "mobile-note" }, goal.problem === "" ? `${store.hostName()} is planning this goal.` : `Planning failed: ${goal.problem}`));
      if (goal.problem !== "") parts.push(act("Plan it again", () => replanGoal(goal.id), `${store.hostName()} is planning the goal.`, "primary"));
      parts.push(cancelControl(goal));
    } else if (goal.state === "proposed") parts.push(...planPanel(goal));
    else if (goal.state === "ready_to_ship") parts.push(...shipPanel(goal, d));
    else if (goal.state === "shipped" && !goal.published) parts.push(...shippedPanel(goal));
    if (goal.state === "running" || goal.state === "ready_to_ship") parts.push(amendmentPanel(goal, { act: (label, work, done, classes) => act(label, work, done, classes), panelClass: "panel", noteClass: "mobile-note" }));
    if (goal.state === "running" || goal.state === "ready_to_ship" || goal.state === "shipped") parts.push(h("h2", {}, countText(d.tasks.length, "task", "tasks")), tasksList(d));
    parts.push(addTaskPanel(goal, store.roster.map((persona) => persona.role), { act: (label, work, done, classes) => act(label, work, done, classes), panelClass: "panel" }));
    if (goal.state === "running") parts.push(editBrief(goal), cancelControl(goal));
    return parts;
  };

  function render() {
    if (missing) {
      heading.textContent = "Goal not found";
      body.replaceChildren(h("p", { class: "mobile-gone" }, "That goal does not exist any more."));
      return;
    }
    if (detail === null) {
      body.replaceChildren(h("p", { class: "mobile-note" }, "Loading the goal…"));
      return;
    }
    const goal = detail.goal;
    shownPairs = pairsKey();
    heading.textContent = goalTitle(goal.brief);
    swapChildren(body, [
      h("p", { class: "chips" }, chip(goalStateLabel(goal), goalStateTone(goal)), h("span", { class: "work-line" }, store.projectNameOf(goal.project_id))),
      ...(goal.brief.trim() === goalTitle(goal.brief) ? [] : [h("p", { class: "mobile-brief" }, goal.brief)]),
      ...panelsOf(detail).filter((part): part is HTMLElement => typeof part === "object" && part !== null),
    ]);
  }

  const stopTicker = startHoldTicker(node);
  const unfollow = store.onGoalActivity((goalId) => {
    if (goalId === id) void load();
  });
  const pairsKey = () => (detail?.goal.state === "ready_to_ship" ? newestPairs(store.shares, detail.goal.tasks.map((task) => task.task_id)).map(({ pair }) => pair.before.url).join() : "");
  const unsubscribe = store.subscribe(() => {
    if (detail !== null && pairsKey() !== shownPairs) render();
    const current = store.goalById(id);
    const key = current === undefined ? "" : `${current.state}:${current.answered}:${current.total}:${current.merged}`;
    if (key !== lastKey) {
      lastKey = key;
      if (detail !== null) void load();
    }
  });
  void load();

  return {
    node,
    render,
    stop() {
      stopTicker();
      unfollow();
      unsubscribe();
      window.clearTimeout(planPoll);
    },
  };
}
