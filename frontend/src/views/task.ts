import { ApiError, approveTask, editTask, fetchTaskPullRequests, isGone, setTaskReview, setTaskConsults, openLink, fetchReview, fetchTask, moveTask, recheckTask, startTask, taskImageUrl, type Goal, type PullRequestInfo, type Receipt, type Review, type Task, type TaskPage } from "../api.ts";
import { legalMoves, startChoices, workTypeFact } from "../board.ts";
import { defaultDeliveryTarget, hasStepsLeft, stageOfLandings, type DeliveryStage } from "../deliverymodel.ts";
import { announce, bdi, chip, h, type Child, keepFocus, persistentAlert } from "../dom.ts";
import { decodeEvents } from "../events.ts";
import { attentionLabel, dateTime, gateLabel, lines, tabTitle, taskStateLabel, timeOfDay, verdictLabel } from "../format.ts";
import { goalTitle, goalTaskStateLabel, sentence, taskButton, splitReceipts } from "../goalmodel.ts";
import { placeLine, planPlaceOf, type TaskLink } from "../taskplanmodel.ts";
import { countText, parseProgress } from "../progressmodel.ts";
import { factsOfRole } from "../profilemodel.ts";
import { holdOf, partiesLine, roomsOfTask, roomStateLabel, roomStateTone } from "../roommodel.ts";
import { hrefOf } from "../router.ts";
import { baseText, changedRoots, deliveryText, headingOf, inPlaceRoots, inPlaceText, inRoot, pushIntro, rootLinesOf, startPlaceText, taskPushLines } from "../rootsmodel.ts";
import { cardOf, taskRunOf } from "../runsummary.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { blockBanner, historyOf, type TaskLine } from "../taskfeed.ts";
import { askCountText, askLength, askProblem, canSetReview, checkWord, consultAddedLine, consultChoices, consultLines, consultRemovedLine, consultsWith, consultsWithout, levelOf, maxConsultAsk, savedLine, takesConsults, type ReviewLevel } from "../reviewmodel.ts";
import { taskViewKey } from "../viewkeys.ts";
import { defaultDiffMode, type DiffMode } from "../redlinemodel.ts";
import { diffPanel } from "./diffpanel.ts";
import { progressItems, setAtText } from "./progress.ts";
import { guardNotesBlock, reviewBody, reviewSection } from "./review.ts";
import { choiceNote, reviewSelect } from "./reviewpick.ts";
import { deliverySteps } from "./deliverysteps.ts";
import { confirmed } from "./confirmdialog.ts";
import { createActions, folderFileList, kindChip, notDone, personaBusy, pushedPanel, pushList, taskFailure } from "./shared.ts";
import { canMoveRole, roleChoices, roleOf, roleToSend } from "../taskrolemodel.ts";
import { createRunBarcode } from "./runbarcode.ts";
import { runSummaryCard } from "./runsummary.ts";
import { createTaskKnowledge } from "./taskknowledge.ts";
import { createTaskShares } from "./taskshares.ts";
import { moreActions, pageHead, sectionHead, toast } from "./ui.ts";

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

function receiptRow(receipt: Receipt, several: boolean): HTMLElement {
  const summary = receipt.evidence.map((e) => e.summary).filter((text) => text !== "").join("\n");
  const notes = receipt.evidence.flatMap((e) => e.notes);
  const title = inRoot(gateLabel(receipt.gate), receipt.root, several);
  return h(
    "li",
    { class: "check" },
    h("strong", {}, title),
    chip(verdictLabel(receipt.verdict), receipt.verdict === "pass" ? "ok" : "danger"),
    summary ? h("pre", { class: "command small", tabindex: 0, "aria-label": `Output of ${title}` }, summary) : null,
    notes.length > 0 ? h("ul", { class: "plain-list", "aria-label": "Notes for the reviewer" }, ...notes.map((note) => h("li", {}, note))) : null,
  );
}

type Fold = (key: string, summary: string, open: boolean, ...body: HTMLElement[]) => HTMLElement;

const needsReading = (receipts: Receipt[]): boolean => receipts.some((receipt) => receipt.verdict !== "pass" || receipt.evidence.some((e) => e.notes.length > 0));

function checksPanel(title: string, label: string, receipts: Receipt[], empty: string, several: boolean, running: boolean, fold: Fold): HTMLElement {
  if (receipts.length === 0) return h("section", { class: "panel", "aria-label": label }, sectionHead(title).head, h("p", { class: "hint" }, empty));
  const list = h("ul", { class: "checks" }, ...receipts.map((receipt) => receiptRow(receipt, several)));
  const summary = needsReading(receipts) ? `${receipts.length} ${receipts.length === 1 ? "check" : "checks"}` : `All ${receipts.length} ${receipts.length === 1 ? "check" : "checks"} passed`;
  return h("section", { class: "panel", "aria-label": label }, sectionHead(title).head, fold(`checks:${label}`, summary, running || needsReading(receipts), list));
}

function progressPanel(task: Task): HTMLElement | null {
  const list = parseProgress(task.progress);
  if (list === null) return null;
  return h(
    "section",
    { class: "panel", "aria-labelledby": "task-progress-title" },
    sectionHead("Progress", { id: "task-progress-title" }).head,
    h("p", { class: "row-meta" }, `${countText(list)}. ${setAtText(list)}`),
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
  const knowledge = createTaskKnowledge(store, id);
  const shared = createTaskShares(store, id);
  const barcode = createRunBarcode(store);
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
      const reason = h("input", { id: "task-review-reason", name: "reason", autocomplete: "off", maxlength: 200, value: draftReason });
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
      h("p", { class: "objective" }, task.objective),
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
    const title = h("input", { id: "edit-title", value: task.title, required: true, maxlength: 120 });
    const objective = h("textarea", { id: "edit-objective", rows: 3, required: true }, task.objective);
    const criteria = h("textarea", { id: "edit-criteria", rows: 3, required: true }, task.criteria.map((c) => c.text).join("\n"));
    const constraints = h("textarea", { id: "edit-constraints", rows: 2 }, task.constraints.join("\n"));
    const scope = h("textarea", { id: "edit-scope", rows: 2, spellcheck: false }, task.scope.join("\n"));
    const problem = h("p", { class: "field-error", role: "alert", hidden: true });
    const roleProblem = h("p", { class: "field-error", id: "edit-role-problem", role: "alert", hidden: true });
    const roleSelect = h("select", { id: "edit-role", "aria-describedby": "edit-role-problem" }, ...roleChoices(task).map((role) => h("option", { value: role }, role)));
    roleSelect.value = roleOf(task);
    const roleField = canMoveRole(task)
      ? [h("div", { class: "field" }, h("label", { class: "field-label", for: "edit-role" }, "Who does it"), roleSelect, roleProblem)]
      : [];
    const field = (label: string, control: HTMLElement) => h("div", { class: "field" }, h("label", { class: "field-label", for: control.id }, label), control);
    const form = h(
      "form",
      { class: "panel task-form", "aria-labelledby": "edit-contract-title" },
      h("h2", { id: "edit-contract-title" }, "Edit contract"),
      field("Title", title),
      field("What should be true when it is done", objective),
      field("Acceptance criteria, one per line", criteria),
      field("Constraints, one per line", constraints),
      field("Files it may change, one pattern per line", scope),
      roleField.length > 0 ? h("div", { class: "field-grid" }, ...roleField) : null,
      problem,
      h("div", { class: "actions" }, h("button", { type: "submit", class: "primary" }, "Save contract"), h("button", { type: "button", class: "quiet", id: "edit-cancel" }, "Discard changes")),
    );
    form.addEventListener("submit", async (event) => {
      event.preventDefault();
      problem.hidden = roleProblem.hidden = true;
      try {
        await editTask(task.id, { title: title.value.trim(), objective: objective.value.trim(), criteria: lines(criteria.value), constraints: lines(constraints.value), scope: lines(scope.value) }, roleField.length > 0 ? roleToSend(task, roleSelect.value).role : undefined);
        toast("Contract saved.");
        editing = false;
        await load();
        focusHeading();
      } catch (error) {
        const shown = error instanceof ApiError && error.field === "role" ? roleProblem : problem;
        shown.textContent = taskFailure(error);
        shown.hidden = false;
      }
    });
    form.querySelector("#edit-cancel")?.addEventListener("click", () => {
      editing = false;
      render();
      focusHeading();
    });
    return form;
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
    return h(
      "section",
      { class: "request", "aria-label": "Approve the push" },
      sectionHead("Ready to push").head,
      h("p", {}, pushIntro(task)),
      pushList(taskPushLines(task, store.rootsOf(task.project_id))),
      guardNotesBlock(own),
    );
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
    const list = h("ol", { class: "history" }, ...lines.map((line) => h("li", {}, h("time", { datetime: line.at }, timeOfDay(line.at)), " ", ...lineText(line))));
    if (!folded) return h("section", { class: "panel", "aria-label": "History" }, sectionHead("History").head, list);
    const fold = h("details", { class: "note-detail", open: historyOpen }, h("summary", {}, `Full history (${lines.length})`), list);
    fold.addEventListener("toggle", () => {
      historyOpen = fold.open;
    });
    return h("section", { class: "panel", "aria-label": "History" }, fold);
  }

  function render() {
    if (editing) return;
    if (missing) {
      setAlert("");
      root.replaceChildren(h("h1", { tabindex: -1 }, "Task not found"), h("p", { class: "lede" }, "That task does not exist. ", h("a", { href: hrefOf.tasks }, "Open Tasks"), "."));
      return;
    }
    if (!page) {
      setAlert(loadProblem);
      root.replaceChildren(h("h1", { tabindex: -1 }, loadProblem ? "Could not load the task" : "Loading task…"));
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
    const run = taskRunOf({ task, receipts: page.receipts, events: decodeEvents(page.events), review });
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
    const head = pageHead({
      title: task.title,
      actions: [...step.lead, step.more.length > 0 ? moreActions("More", step.more) : null],
    });
    head.className = "page-head record-head";
    const heading = head.querySelector<HTMLElement>("h1")!;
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
    const main = h(
      "div",
      { class: "record-main" },
      ...visible([
        notices.some((notice) => notice !== null) ? h("div", { class: "record-notices" }, ...visible(notices)) : null,
        contractPanel(task),
        pushPanel(task, split.own, card !== null),
        card === null ? barcode.node : runSummaryCard(store, card, "How it went", "task-summary-title", barcode.node),
        progressPanel(task),
        task.commit
          ? diffPanel({
              review,
              problem: reviewProblem,
              kind: task.kind,
              mode: chosenMode ?? defaultDiffMode(task.kind),
              choose: chooseMode,
              imageOf: (path) => taskImageUrl(task.id, path),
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
      ]),
    );
    const side = h("aside", { class: "record-side", "aria-label": "About this task" }, ...visible([factsPanel(task, goal), planPanel(task, goal)]));
    keepFocus(root, () => root.replaceChildren(
      inGoal
        ? h("p", { class: "crumb" }, h("a", { href: hrefOf.goals }, "Goals"), " / ", h("a", { href: hrefOf.goal(task.goal_id) }, goal ? goalTitle(goal.brief) : "Goal"))
        : h("p", { class: "crumb" }, h("a", { href: hrefOf.tasks }, "Tasks"), ` / ${store.projectNameOf(task.project_id)}`),
      head,
      h("p", { class: "chips" }, ...chips),
      h("div", { class: "record" }, main, side),
    ));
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
  };
}
