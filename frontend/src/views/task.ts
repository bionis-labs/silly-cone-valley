import { approveTask, fetchTaskPullRequests, isGone, setTaskReview, setTaskConsults, openLink, fetchReview, fetchTask, moveTask, recheckTask, startTask, taskImageUrl, type Goal, type PullRequestInfo, type Receipt, type Review, type Task, type TaskPage } from "../api.ts";
import { legalMoves, startChoices, workTypeFact } from "../board.ts";
import { defaultDeliveryTarget, hasStepsLeft, stageOfLandings, type DeliveryStage } from "../deliverymodel.ts";
import { announce, bdi, chip, h, type Child, keepFocus, persistentAlert, swapChildren } from "../dom.ts";
import { decodeEvents, type AnyEvent } from "../events.ts";
import { attentionLabel, dateTime, lines, tabTitle, taskStateLabel, timeOfDay } from "../format.ts";
import { goalTitle, goalTaskStateLabel, sentence, taskButton, splitReceipts } from "../goalmodel.ts";
import { placeLine, planPlaceOf, type TaskLink } from "../taskplanmodel.ts";
import { closed, countText, parseProgress } from "../progressmodel.ts";
import { factsOfRole } from "../profilemodel.ts";
import { holdOf, partiesLine, roomsOfTask, roomStateLabel, roomStateTone } from "../roommodel.ts";
import { hrefOf } from "../router.ts";
import { baseText, changedRoots, deliveryText, headingOf, inPlaceRoots, inPlaceText, pushIntro, rootLinesOf, startPlaceText, taskPushLines } from "../rootsmodel.ts";
import { cardOf, taskRunOf } from "../runsummary.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { blockBanner, historyOf, type TaskLine } from "../taskfeed.ts";
import { askCountText, askLength, askProblem, canSetReview, checkWord, consultAddedLine, consultChoices, consultLines, consultRemovedLine, consultsWith, consultsWithout, levelOf, maxConsultAsk, savedLine, takesConsults, type ReviewLevel } from "../reviewmodel.ts";
import { taskViewKey } from "../viewkeys.ts";
import { defaultDiffMode, type DiffMode } from "../redlinemodel.ts";
import { diffPanel } from "./diffpanel.ts";
import { commentList, createLineComments } from "./linecomments.ts";
import { handedInText, progressItems, setAtText } from "./progress.ts";
import { guardNotesBlock, reviewBody, reviewSection } from "./review.ts";
import { checksList, needsReading } from "./checks.ts";
import { choiceNote, reviewSelect } from "./reviewpick.ts";
import { deliverySteps } from "./deliverysteps.ts";
import { createCardPairs } from "./beforeafter.ts";
import { confirmed } from "./confirmdialog.ts";
import { createActions, folderFileList, kindChip, notDone, personaBusy, pushedPanel, pushList, taskFailure } from "./shared.ts";
import { createRunBarcode } from "./runbarcode.ts";
import { runSummaryCard } from "./runsummary.ts";
import { createEditTaskForm } from "./taskforms.ts";
import { createTaskKnowledge } from "./taskknowledge.ts";
import { createTaskShares } from "./taskshares.ts";
import { pageHead } from "./pagehead.ts";
import { longText } from "./longtext.ts";
import { moreActions, sectionHead, skeleton, toast } from "./ui.ts";

function visible(children: (HTMLElement | null)[]): HTMLElement[] {
  return children.filter((child): child is HTMLElement => child !== null);
}

function lineText(line: TaskLine): Child[] {
  const { who } = line;
  if (who === undefined || who.name === "" || !line.text.startsWith(who.name)) return [line.text];
  return [h("span", { "data-persona-id": who.personaId }, who.name), line.text.slice(who.name.length)];
}

function criterionState(task: Task, id: string): { label: string; tone: string; evidence: string } {
  const entry = task.checklist.find((candidate) => candidate.criterion === id);
  if (!entry) return { label: "Not reported yet", tone: "idle", evidence: "" };
  return entry.met ? { label: "Met", tone: "ok", evidence: entry.evidence } : { label: "Not met", tone: "danger", evidence: entry.evidence };
}

type Fold = (key: string, summary: string, open: boolean, ...body: HTMLElement[]) => HTMLElement;

function checksPanel(title: string, label: string, receipts: Receipt[], empty: string, several: boolean, running: boolean, fold: Fold): HTMLElement {
  if (receipts.length === 0) return h("section", { class: "panel", "aria-label": label }, sectionHead(title).head, h("p", { class: "hint" }, empty));
  const list = checksList(receipts, several);
  const summary = needsReading(receipts) ? `${receipts.length} ${receipts.length === 1 ? "check" : "checks"}` : `All ${receipts.length} ${receipts.length === 1 ? "check" : "checks"} passed`;
  return h("section", { class: "panel", "aria-label": label }, sectionHead(title).head, fold(`checks:${label}`, summary, running || needsReading(receipts), list));
}

function progressPanel(task: Task, events: AnyEvent[]): HTMLElement | null {
  const kept = parseProgress(task.progress);
  if (kept === null) return null;
  const handedIn = events.findLast((event) => event.type === "task.submitted" && event.data.run_id === kept.runId);
  const attempt = events.flatMap((event) => (event.type === "task.started" && event.data.run_id === kept.runId ? [event.data.attempt] : [])).at(-1);
  const list = handedIn === undefined ? kept : closed(kept);
  const when = handedIn === undefined ? setAtText(list) : handedInText(handedIn.at, attempt !== undefined && attempt < task.attempts ? attempt : null);
  return h(
    "section",
    { class: "panel", "aria-labelledby": "task-progress-title" },
    sectionHead("Progress", { id: "task-progress-title" }).head,
    h("p", { class: "row-meta" }, `${countText(list)}. ${when}`),
    progressItems(list),
  );
}

function publishedPanel(task: Task): HTMLElement {
  const record = task.record ?? "";
  return h(
    "section",
    { class: "panel", "aria-label": "Published" },
    sectionHead("Published to Records").head,
    h("p", {}, h("a", { href: hrefOf.goal(task.goal_id) }, "Open the goal")),
    record === "" ? null : h("p", {}, h("a", { id: "open-in-records", href: hrefOf.record(record) }, "Open in Records")),
  );
}

function mergePanel(task: Task, earlier: string): HTMLElement | null {
  if (task.merge === "" && earlier !== "") {
    return h(
      "section",
      { class: "panel", "aria-label": "Merge" },
      h("details", {}, h("summary", {}, "This task was once sent back by the merge"), h("pre", { class: "command", tabindex: 0, "aria-label": "The earlier merge report" }, earlier)),
    );
  }
  if (task.merge === "") return null;
  return h(
    "section",
    { class: "panel", "aria-label": "Merge" },
    sectionHead("Sent back by the merge").head,
    h("p", {}, "The checks passed, but the engine could not merge this task into the goal branch with the other tasks' work."),
    h("pre", { class: "command", tabindex: 0, "aria-label": "The merge report" }, task.merge),
  );
}

export function mountTask(host: HTMLElement, store: Store, id: string): () => void {
  let page: TaskPage | null = null;
  let review: Review | null = null;
  let reviewProblem = "";
  let reviewFor = "";
  let missing = false;
  let reloadTimer: number | undefined;
  let gone = false;
  let editing = false;
  let landNote = "";
  let pulls: PullRequestInfo[] = [];
  let draftLevel: ReviewLevel | null = null;
  let draftReason = "";
  let draftConsultRole = "";
  let draftConsultAsk = "";
  let consultProblem = "";
  let consultBusy = false;
  let loadProblem = "";
  let shownKey = "";
  let chosenMode: DiffMode | null = null;
  const loads = new Latest();
  const root = h("div", { class: "task" });
  const lineComments = createLineComments({ taskId: id, touch: false, builderName: (task) => (task.persona_id || task.owner ? store.nameOf(task.persona_id || task.owner!) : ""), links: hrefOf });
  const knowledge = createTaskKnowledge(store, id);
  const shared = createTaskShares(store, id);
  const barcode = createRunBarcode(store);
  const approval = h("section", { class: "request", "aria-label": "Approve the push" });
  const cards = createCardPairs(store, false);
  let approvalParts: HTMLElement[] = [];
  let historyOpen = false;
  const folds = new Map<string, boolean>();
  const setAlert = persistentAlert(host);
  host.append(root);

  async function load() {
    const ticket = loads.begin();
    knowledge.reload();
    try {
      const fresh = await fetchTask(id);
      if (!loads.accept(ticket)) return;
      page = fresh;
      missing = false;
      loadProblem = "";
    } catch (error) {
      if (!loads.isCurrent(ticket)) return;
      missing = isGone(error);
      if (!missing) {
        loadProblem = taskFailure(error);
        if (!page) render();
        return;
      }
    }
    if (gone) return;
    const task = page?.task;
    if (task && task.state === "done" && task.landings.some((landing) => landing.pull_request !== "")) pulls = await fetchTaskPullRequests(id).catch(() => pulls);
    else pulls = [];
    if (task && task.commit && task.commit !== reviewFor && task.state !== "cancelled") {
      try {
        const fresh = await fetchReview(id);
        if (!loads.isCurrent(ticket)) return;
        review = fresh;
        reviewProblem = "";
      } catch (error) {
        if (!loads.isCurrent(ticket)) return;
        review = null;
        reviewProblem = taskFailure(error);
      }
      reviewFor = task.commit;
    }
    if (!gone) render();
  }

  const stopEvents = store.onTaskEvent((taskId) => {
    if (taskId !== id) return;
    window.clearTimeout(reloadTimer);
    reloadTimer = window.setTimeout(() => void load(), 150);
  });
  const stopStore = store.subscribe(() => {
    if (!page) return;
    if (taskViewKey(store, page.task) !== shownKey) render();
    else barcode.paint(page.task.attempts > 0 ? page.task.run_id : "");
  });

  function chooseMode(mode: DiffMode) {
    chosenMode = mode;
    announce(mode === "redline" ? "Showing the redline." : "Showing the plain diff.");
    render();
  }

  function focusHeading() {
    root.querySelector("h1")?.focus({ preventScroll: true });
  }

  const actions = createActions({ render, reload: load, fail: taskFailure, focus: focusHeading });
  const act = actions.button;

  let beginEdit: () => void = () => undefined;

  async function changeConsults(task: Task, consults: { role: string; ask: string }[], done: string, focusId: () => string, onDone: () => void) {
    consultBusy = true;
    consultProblem = "";
    render();
    try {
      await setTaskConsults(task.id, levelOf(task.review), task.review?.reason ?? "", consults);
      onDone();
      toast(done);
      await load();
    } catch (error) {
      consultProblem = taskFailure(error);
    }
    consultBusy = false;
    render();
    document.getElementById(focusId())?.focus();
  }

  function removeFocusId(task: Task, role: string): string {
    const roles = (task.review?.consults ?? []).map((consult) => consult.role);
    const next = roles[roles.indexOf(role) + 1] ?? roles[roles.indexOf(role) - 1];
    return next === undefined ? "task-consult-role" : `task-consult-remove-${next}`;
  }

  function consultsOf(task: Task, receipts: Receipt[]): HTMLElement | null {
    const lines = consultLines(task.review?.consults, receipts, task.commit);
    if (lines.length === 0) return null;
    const editable = takesConsults(task);
    return h(
      "ul",
      { class: "plain-list consults", "aria-label": "Consults after the review" },
      ...lines.map((line) =>
        h(
          "li",
          { "data-consult": line.role },
          h("p", {}, h("strong", {}, `${line.title}: `), bdi(line.ask)),
          h("p", { class: "row-meta" }, chip(line.label, line.tone)),
          line.receipt?.review ? h("details", {}, h("summary", {}, `What the ${line.title} said`), ...reviewBody(line.receipt, `The ${line.title}`)) : null,
          editable ? removeButton(task, line.role, line.title) : null,
        ),
      ),
    );
  }

  function removeButton(task: Task, role: string, title: string): HTMLButtonElement {
    const button = h("button", { type: "button", id: `task-consult-remove-${role}`, class: "quiet-danger", "aria-label": `Remove the ${title}` }, "Remove");
    button.disabled = consultBusy;
    button.addEventListener("click", () => void changeConsults(task, consultsWithout(task.review?.consults, role), consultRemovedLine(role), () => removeFocusId(task, role), () => undefined));
    return button;
  }

  function consultForm(task: Task): HTMLElement | null {
    if (!takesConsults(task)) return null;
    const choices = consultChoices(task);
    if (choices.length === 0) return null;
    if (!choices.includes(draftConsultRole)) draftConsultRole = choices[0];
    const select = h("select", { id: "task-consult-role" }, ...choices.map((role) => h("option", { value: role }, factsOfRole(role).title)));
    select.value = draftConsultRole;
    const ask = h("input", { id: "task-consult-ask", name: "ask", autocomplete: "off", maxlength: maxConsultAsk + 50, value: draftConsultAsk, "aria-describedby": "task-consult-count task-consult-problem" });
    ask.value = draftConsultAsk;
    const count = h("p", { class: "row-meta", id: "task-consult-count" }, askCountText(draftConsultAsk));
    const problem = h("p", { class: "field-error", id: "task-consult-problem", role: "alert", hidden: consultProblem === "" }, consultProblem);
    const add = h("button", { type: "submit", id: "task-consult-add" }, "Add consult");
    add.disabled = consultBusy;
    select.disabled = consultBusy;
    ask.disabled = consultBusy;
    select.addEventListener("change", () => {
      draftConsultRole = select.value;
    });
    ask.addEventListener("input", () => {
      draftConsultAsk = ask.value;
      consultProblem = askLength(draftConsultAsk) > maxConsultAsk ? askProblem(draftConsultAsk) : "";
      problem.textContent = consultProblem;
      problem.hidden = consultProblem === "";
      count.textContent = askCountText(draftConsultAsk);
    });
    const form = h(
      "form",
      { class: "review-form consult-form", "aria-label": "Add a consult" },
      h("label", { class: "field-label", for: "task-consult-role" }, "Consult"),
      select,
      h("label", { class: "field-label", for: "task-consult-ask" }, "Question for the consult"),
      ask,
      count,
      problem,
      h("div", { class: "actions" }, add),
    );
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      const text = askProblem(draftConsultAsk);
      if (text !== "") {
        consultProblem = text;
        render();
        document.getElementById("task-consult-ask")?.focus();
        return;
      }
      const role = select.value;
      void changeConsults(task, consultsWith(task.review?.consults, role, draftConsultAsk), consultAddedLine(role), () => "task-consult-role", () => {
        draftConsultAsk = "";
        draftConsultRole = "";
      });
    });
    return form;
  }

  function reviewPanel(task: Task, consults: Receipt[]): HTMLElement {
    const current = levelOf(task.review);
    const open = canSetReview(task);
    const level = draftLevel ?? current;
    const body: (HTMLElement | null)[] = [sectionHead("Review", { id: "task-review-title" }).head, choiceNote(task.review), consultsOf(task, consults)];
    if (current === "none" && !open) body.push(h("p", { class: "row-meta" }, "No reviewer read this task."));
    if (open) {
      const select = reviewSelect("task-review-level", level);
      const reason = h("input", { id: "task-review-reason", name: "reason", autocomplete: "off", maxlength: 1000, value: draftReason });
      const save = h("button", { type: "submit", class: "primary" }, "Save review");
      save.disabled = actions.state.busy || level === current;
      select.disabled = actions.state.busy;
      select.addEventListener("change", () => {
        draftLevel = select.value as ReviewLevel;
        save.disabled = draftLevel === current;
      });
      reason.addEventListener("input", () => {
        draftReason = reason.value;
      });
      const form = h(
        "form",
        { class: "review-form" },
        h("label", { class: "field-label", for: "task-review-level" }, "Review level"),
        select,
        h("label", { class: "field-label", for: "task-review-reason" }, "Reason (optional)"),
        reason,
        h("div", { class: "actions" }, save),
      );
      form.addEventListener("submit", (event) => {
        event.preventDefault();
        const next = select.value as ReviewLevel;
        const why = draftReason;
        void actions.run(async () => {
          await setTaskReview(task.id, next, why);
          draftLevel = null;
          draftReason = "";
        }, savedLine(next));
      });
      body.push(form);
    }
    body.push(consultForm(task));
    return h("section", { class: "panel", "aria-labelledby": "task-review-title" }, ...body.filter((node) => node !== null));
  }

  function contractPanel(task: Task): HTMLElement {
    const can = legalMoves(task);
    const edit = h("button", { type: "button", id: "edit-contract" }, "Edit contract");
    const body = h(
      "section",
      { class: "panel", "aria-label": "Contract" },
      sectionHead("Contract", { actions: can.has("edit") ? [edit] : [] }).head,
      longText("objective", task.objective),
      h(
        "ol",
        { class: "criteria" },
        ...task.criteria.map((criterion) => {
          const state = criterionState(task, criterion.id);
          return h("li", {}, h("span", {}, criterion.text), " ", chip(state.label, state.tone), state.evidence ? h("p", { class: "row-meta" }, state.evidence) : null);
        }),
      ),
      task.constraints.length > 0 ? h("p", { class: "row-meta" }, `Constraints: ${task.constraints.join("; ")}`) : null,
      task.kind === "research"
        ? null
        : task.scope.length > 0
          ? h("p", { class: "row-meta mono" }, `May change: ${task.scope.join(", ")}`)
          : h("p", { class: "row-meta" }, "No limit on which files it may change."),
    );
    beginEdit = () => {
      editing = true;
      const form = editForm(task);
      body.replaceWith(form);
      form.querySelector<HTMLElement>("#edit-title")?.focus();
    };
    edit.addEventListener("click", () => beginEdit());
    return body;
  }

  function editForm(task: Task): HTMLElement {
    return createEditTaskForm(task, {
      onSaved: async () => {
        editing = false;
        await load();
        focusHeading();
      },
      onCancel: () => {
        editing = false;
        render();
        focusHeading();
      },
    });
  }

  type NextStep = { lead: HTMLElement[]; more: HTMLElement[]; intro: string };

  function nextStep(task: Task, stalled: boolean): NextStep {
    const can = legalMoves(task);
    const lead: HTMLElement[] = [];
    const more: HTMLElement[] = [];
    let intro = "";
    if (stalled) lead.push(act("Check again", () => recheckTask(task.id), "Checking again.", { ...taskButton("Check again", task), classes: "primary" }));
    if (task.state === "draft") {
      if (can.has("ready")) {
        lead.push(act("Make ready", () => moveTask("ready", task.id), "The task is ready.", { id: `make-ready-${task.id}`, classes: "primary" }));
      } else {
        intro = "Add what should be true and at least one acceptance criterion with Edit contract, then make it ready.";
        const edit = h("button", { type: "button", class: "primary", id: "edit-contract-first" }, "Edit contract");
        edit.addEventListener("click", () => beginEdit());
        lead.push(edit);
      }
    }
    if (can.has("start")) {
      const run = task.state === "changes_requested";
      const persona = h("select", { id: "start-task-persona", "aria-label": "Who works on it" });
      const choices = startChoices(task, store.roster, (personaId) => personaBusy(store, personaId));
      persona.append(...choices.map((choice) => h("option", { value: choice.persona.id, disabled: choice.busy }, choice.busy ? `${choice.persona.name} (busy)` : choice.persona.name)));
      const free = choices.filter((choice) => !choice.busy);
      const chosen = free.find((choice) => choice.persona.id === task.persona_id) ?? free.find((choice) => choice.persona.id === task.owner) ?? free[0];
      if (chosen !== undefined) persona.value = chosen.persona.id;
      intro = run
        ? `The checks failed. ${store.nameOf(task.persona_id) || "The persona"} is sent back automatically up to three attempts, and you can start it by hand here.`
        : startPlaceText(store.rootsOf(task.project_id));
      const start = act(run ? "Start again" : "Start task", () => startTask(task.id, persona.value), "The task started.", { id: `start-${task.id}`, classes: "primary" });
      if (chosen === undefined) {
        start.disabled = true;
        intro = choices.length === 0 ? `Nobody on the team has the ${task.role || "builder"} role.` : `Every ${task.role || "builder"} is busy. Try again when one finishes.`;
      }
      lead.push(persona, start);
    }
    if (task.state === "active") {
      intro = `${store.nameOf(task.persona_id)} is working on attempt ${task.attempts}. ${task.goal_id ? "Stopping a task of a goal defers it, so the scheduler does not start it again. Bring it back when you want it to run." : ""}`;
      const runState = store.runById(task.run_id)?.state;
      if (runState === "hibernated" || runState === "interrupted") lead.push(act("Resume", () => moveTask("resume", task.id), "The run was resumed.", { ...taskButton("Resume", task), classes: "primary" }));
      if (task.run_id) lead.push(h("a", { class: "link-button", href: hrefOf.run(task.run_id) }, "Open the run"));
      more.push(act("Stop", () => moveTask("stop", task.id), "The run was stopped.", taskButton("Stop", task)));
    }
    if (can.has("undefer")) lead.push(act("Bring back", () => moveTask("undefer", task.id), "The task is back.", { id: `bring-back-${task.id}`, classes: "primary" }));
    if (can.has("unfreeze")) lead.push(act("Unfreeze", () => moveTask("unfreeze", task.id), "The task is unfrozen.", { id: `unfreeze-${task.id}`, classes: "primary" }));
    if (can.has("approve") && task.goal_id === "") lead.push(deliveryButtons(task, null));
    if (can.has("defer")) more.push(act("Defer", () => moveTask("defer", task.id), "The task is deferred.", { id: `defer-${task.id}` }));
    if (can.has("cancel")) more.push(act("Cancel task", () => moveTask("cancel", task.id), "The task was cancelled.", { ...taskButton("Cancel task", task), classes: "quiet-danger" }));
    return { lead, more, intro };
  }

  function deliveryButtons(task: Task, current: DeliveryStage | null): HTMLElement {
    return deliverySteps({
      current,
      preferred: store.github?.delivery ?? defaultDeliveryTarget,
      act,
      idPrefix: `deliver-${task.id}`,
      run: async (stage) => {
        const approved = await confirmed(approveTask(task.id, stage), store, () => document.getElementById(`deliver-${task.id}-${stage}`));
        if (approved === null) return notDone;
        landNote = approved.note;
        return null;
      },
    });
  }

  function pushPanel(task: Task, own: Receipt[], summarised: boolean): HTMLElement | null {
    const inPlace = inPlaceRoots(task);
    if (task.goal_id !== "") {
      if (task.state !== "done") return null;
      if (task.kind === "research") return publishedPanel(task);
      const merged = inPlace.length === 0 || changedRoots(task).length > 0;
      return h(
        "section",
        { class: "panel", "aria-label": merged ? "Merged" : "Done" },
        h("h2", {}, merged ? "Merged into the goal" : "Done"),
        h("p", {}, inPlace.length > 0 && !summarised ? `${inPlaceText(inPlace)} ` : "", h("a", { href: hrefOf.goal(task.goal_id) }, "Open the goal")),
      );
    }
    if (task.state === "done" && task.landings.length === 0 && inPlace.length > 0) return h("section", { class: "panel", "aria-label": "Done" }, h("h2", {}, "Done"), h("p", {}, inPlaceText(inPlace)));
    if (task.state === "done") {
      const current = stageOfLandings(task.landings, pulls);
      return pushedPanel(task.landings, landNote, (root, link) => openLink(task.id, root, link), new Set(), hasStepsLeft(current) ? deliveryButtons(task, current) : null);
    }
    if (!legalMoves(task).has("approve")) return null;
    cards.show([{ id: task.id }]);
    approvalParts = visible([
      sectionHead("Ready to push").head,
      h("p", {}, pushIntro(task)),
      pushList(taskPushLines(task, store.rootsOf(task.project_id))),
      guardNotesBlock(own),
      cards.node,
    ]);
    return approval;
  }

  function rootsPanel(task: Task): HTMLElement | null {
    const roots = store.rootsOf(task.project_id);
    const lines = rootLinesOf(task, roots);
    if (lines.length < 2 && !lines.some((line) => line.changes !== null)) return null;
    return h(
      "section",
      { class: "panel", "aria-labelledby": "task-roots-title" },
      h("h2", { id: "task-roots-title" }, headingOf(lines.map((line) => ({ kind: line.folder ? ("folder" as const) : ("repository" as const) })))),
      h(
        "ul",
        { class: "check-list" },
        ...lines.map((line) =>
          h(
            "li",
            { class: "check-line" },
            h("span", { class: "check-name mono" }, line.root),
            h("span", { class: "row-meta" }, `${baseText(line)} ${deliveryText(line)}${line.landing ? ` Branch ${line.landing.branch} is on origin.` : ""}`),
            line.changes === null ? null : folderFileList(line.changes),
          ),
        ),
      ),
    );
  }

  function factsPanel(task: Task, goal: Goal | undefined): HTMLElement | null {
    const rows: HTMLElement[] = [];
    const add = (label: string, value: Child, id?: string) => rows.push(h("div", {}, h("dt", {}, label), h("dd", { id }, value)));
    if (task.persona_id) add("Persona", h("span", { "data-persona-id": task.persona_id }, store.nameOf(task.persona_id)));
    if (task.owner) add("Owner", h("span", { "data-persona-id": task.owner }, store.nameOf(task.owner)), "task-owner");
    if (task.role) add("Role", task.role);
    if (task.goal_id) add("Goal", h("a", { href: hrefOf.goal(task.goal_id), title: goal ? goal.brief : undefined }, goal ? goalTitle(goal.brief) : "Open the goal"));
    add("Project", bdi(store.projectNameOf(task.project_id)));
    if (task.branch) add("Branch", h("code", { class: "mono" }, task.branch));
    if (task.commit) add("Commit", h("code", { class: "mono" }, task.commit));
    if (task.attempts > 0) add("Attempts", String(task.attempts));
    if (task.run_id && task.attempts > 0) add("Run", h("a", { href: hrefOf.run(task.run_id) }, "Open the run"));
    if (task.state_since) add("In this state since", h("time", { datetime: task.state_since }, dateTime(task.state_since)));
    return h("dl", { class: "record-facts" }, ...rows);
  }

  function planPanel(task: Task, goal: Goal | undefined): HTMLElement | null {
    const place = planPlaceOf(task, goal, store.tasks);
    if (place === null) return null;
    const list = (title: string, links: readonly TaskLink[]) =>
      links.length === 0 ? null : h("div", {}, h("h3", {}, title), h("ul", { class: "rows" }, ...links.map((link) => h("li", {}, h("a", { class: "row-title", href: hrefOf.task(link.id) }, link.title)))));
    return h(
      "section",
      { class: "panel", "aria-labelledby": "task-plan-title" },
      sectionHead("In the plan", { id: "task-plan-title" }).head,
      placeLine(place) === "" ? null : h("p", { class: "row-meta" }, placeLine(place), " ", goal ? h("a", { href: hrefOf.goal(goal.id) }, "Open the goal") : null, goal ? " " : null, goal ? h("a", { href: hrefOf.tasksOf(goal.id) }, "All tasks in this goal") : null),
      list("Waits for", place.waitsFor),
      list("Needed by", place.neededBy),
    );
  }

  function roomsPanel(task: Task): HTMLElement | null {
    const rooms = roomsOfTask(store.rooms ?? [], task.id);
    if (rooms.length === 0) return null;
    return h(
      "section",
      { class: "panel", "aria-label": "War rooms" },
      h("h2", {}, "War rooms"),
      h(
        "ul",
        { class: "rows" },
        ...rooms.map((room) => {
          const hold = holdOf(room, task);
          return h(
            "li",
            { class: "row" },
            h("a", { class: "row-title", href: hrefOf.room(room.id) }, bdi(room.topic)),
            chip(roomStateLabel(room.state), roomStateTone(room.state)),
            h("span", { class: "row-meta" }, bdi(partiesLine(room)), hold.kind === "need" ? `. ${sentence(hold.text).replace(/\.$/, "")}.` : null),
          );
        }),
      ),
    );
  }

  function stalledBanner(task: Task, reason: string): HTMLElement {
    return h(
      "section",
      { class: "panel stalled", "aria-label": "A check could not finish" },
      sectionHead("A check could not finish").head,
      h("p", {}, `The ${checkWord(task.stalled)} check stopped before it gave an answer.`),
      reason ? h("p", { class: "row-meta" }, `What the engine said: ${reason}`) : null,
    );
  }

  const fold: Fold = (key, summary, open, ...body) => {
    const node = h("details", { class: "note-detail", open: folds.get(key) ?? open }, h("summary", {}, summary), ...body);
    node.addEventListener("toggle", () => {
      folds.set(key, node.open);
    });
    return node;
  };

  function historyPanel(lines: TaskLine[], folded: boolean): HTMLElement {
    const list = h("ol", { class: "history" }, ...lines.map((line) => h("li", {}, h("time", { datetime: line.at }, timeOfDay(line.at)), " ", ...lineText(line), line.comments ? commentList(line.comments) : null)));
    if (!folded) return h("section", { class: "panel", "aria-label": "History" }, sectionHead("History").head, list);
    const fold = h("details", { class: "note-detail", open: historyOpen }, h("summary", {}, `Full history (${lines.length})`), list);
    fold.addEventListener("toggle", () => {
      historyOpen = fold.open;
    });
    return h("section", { class: "panel", "aria-label": "History" }, fold);
  }

  const record = h("div", { class: "record" });
  const main = h("div", { class: "record-main" });

  const waitingHead = (title: string | null) => pageHead({ title, kind: "record", crumb: [h("a", { href: hrefOf.tasks }, "Tasks")] });

  function headOf(task: Task, actions: Child[] = []) {
    const goal = store.goalById(task.goal_id);
    return pageHead({
      title: task.title,
      kind: "record",
      crumb: task.goal_id !== "" ? [h("a", { href: hrefOf.goals }, "Goals"), " / ", h("a", { href: hrefOf.goal(task.goal_id) }, goal ? goalTitle(goal.brief) : "Goal")] : [h("a", { href: hrefOf.tasks }, "Tasks"), ` / ${store.projectNameOf(task.project_id)}`],
      actions,
    });
  }

  function render() {
    if (editing) return;
    if (missing) {
      setAlert("");
      root.replaceChildren(...waitingHead("Task not found").nodes, h("p", { class: "lede" }, "That task does not exist. ", h("a", { href: hrefOf.tasks }, "Open Tasks"), "."));
      return;
    }
    if (!page) {
      setAlert(loadProblem);
      const known = store.taskById(id);
      const head = loadProblem ? waitingHead("Could not load the task") : known ? headOf(known) : waitingHead(null);
      root.replaceChildren(...head.nodes, ...(loadProblem ? [] : [skeleton(4, "Loading the task")]));
      return;
    }
    const { task } = page;
    setAlert(actions.state.problem);
    shownKey = taskViewKey(store, task);
    document.title = tabTitle(task.title);
    const inGoal = task.goal_id !== "";
    const goal = store.goalById(task.goal_id);
    const chips: HTMLElement[] = [chip(inGoal ? goalTaskStateLabel(task) : taskStateLabel(task.state), task.state === "verified" && !inGoal ? "signal" : task.state === "done" ? "ok" : "idle")];
    if (task.attention && task.attention !== "approve") chips.push(chip(attentionLabel(task.attention), "interrupted"));
    const events = decodeEvents(page.events);
    const run = taskRunOf({ task, receipts: page.receipts, events, review });
    const card = run === null ? null : cardOf([run], store.rootsOf(task.project_id).length);
    if (task.attempts > 0 && card === null) chips.push(chip(`Attempt ${task.attempts}`, "idle"));
    barcode.paint(task.attempts > 0 ? task.run_id : "");
    if (task.size) chips.push(chip(`Size ${task.size}`, "idle"));
    const workTypeChip = workTypeFact(task);
    if (workTypeChip) chips.push(chip(workTypeChip.text, workTypeChip.tone));
    const kind = kindChip(task.kind);
    if (kind) chips.unshift(kind);
    const split = splitReceipts(page.receipts, task.commit, task.delivery);
    const several = task.bases.length > 1;
    const history = historyOf(page.events, (personaId) => store.nameOf(personaId));
    const step = nextStep(task, task.attention === "stalled");
    const head = headOf(task, [...step.lead, step.more.length > 0 ? moreActions("More", step.more) : null]);
    const heading = head.title;
    const wasFocused = document.activeElement?.tagName === "H1";
    const mergeReport = mergePanel(task, history.earlierMerge);
    const merging = task.merge !== "";
    const notices = [
      step.intro ? h("p", { class: "hint", id: "task-next" }, step.intro) : null,
      task.waiting ? h("p", { class: task.waiting_needs_you ? "banner" : "waiting", role: "status" }, `${sentence(task.waiting).replace(/\.$/, "")}.`) : null,
      task.attention === "stalled" ? stalledBanner(task, history.stalledReason) : null,
      task.blocker ? h("p", { class: "banner", role: "status" }, blockBanner(task.blocker)) : null,
      task.frozen ? h("p", { class: "banner", role: "status" }, `Frozen: ${task.frozen}`) : null,
      merging ? mergeReport : null,
    ];
    const mainParts = visible([
        notices.some((notice) => notice !== null) ? h("div", { class: "record-notices" }, ...visible(notices)) : null,
        contractPanel(task),
        pushPanel(task, split.own, card !== null),
        card === null ? barcode.node : runSummaryCard(store, card, "How it went", "task-summary-title", barcode.node),
        progressPanel(task, events),
        task.commit
          ? diffPanel({
              review,
              problem: reviewProblem,
              kind: task.kind,
              mode: chosenMode ?? defaultDiffMode(task.kind),
              choose: chooseMode,
              imageOf: (path) => taskImageUrl(task.id, path),
              comments: lineComments.show(task),
            })
          : null,
        task.commit ? checksPanel(inGoal && inPlaceRoots(task).length === 0 ? "Checks on your commit" : "Checks", "Checks", split.own, task.state === "verifying" ? "The checks are running." : "No checks have run on this commit yet.", several, task.state === "verifying", fold) : null,
        task.commit ? reviewSection(split) : null,
        reviewPanel(task, split.consults),
        merging ? null : mergeReport,
        rootsPanel(task),
        roomsPanel(task),
        knowledge.node,
        shared.node,
        historyPanel(history.lines, card !== null),
    ]);
    const side = h("aside", { class: "record-side", "aria-label": "About this task" }, ...visible([factsPanel(task, goal), planPanel(task, goal)]));
    keepFocus(root, () => {
      swapChildren(approval, approvalParts);
      swapChildren(main, mainParts);
      swapChildren(record, [main, side]);
      swapChildren(root, [
      ...head.nodes,
      h("p", { class: "chips" }, ...chips),
      record,
      ]);
    });
    if (wasFocused) heading.focus({ preventScroll: true });
  }

  render();
  void load();
  return () => {
    gone = true;
    window.clearTimeout(reloadTimer);
    stopEvents();
    stopStore();
    knowledge.close();
    shared.close();
    cards.stop();
    lineComments.stop();
  };
}
