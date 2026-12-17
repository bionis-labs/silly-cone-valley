import { pageClock, type AgeClock } from "../age.ts";
import { reviewLevels } from "../reviewmodel.ts";
import { createTask, inputMessage, recheckTask, startTask, type Board, type Task, type TaskLabels } from "../api.ts";
import { capped, moreLabel, newestFirst, overLimit, RECENT_SHOWN } from "../boardcap.ts";
import { applyFilters, checkFact, filterCount, goalsOnTasks, groupByProject, groupByStage, isFiltering, needsYouCount, noFilters, offBoardOf, offersFor, offGroup, ownersOnTasks, personasOnTasks, reviewFacts, sizeFact, stageOf, stages, taskSizes, workTypeFact, workTypes, type BoardFilters, type Fact, type Offer } from "../board.ts";
import { claimsEmpty, claimsOf, claimsSummary, claimsToggleLabelOf, markLabel, morePatternsText, pairsShownPerGroup, partnersOf, partnersText, patternsText, tooManyText, type Claims } from "../claimsmodel.ts";
import { commandOf, edgeFrom, headingKey, landingAfter, needStep, shiftOutcome, stepFrom, stopsOf, whereIs, type Column, type Where } from "../boardnav.ts";
import { personaBust } from "../bust.ts";
import { announce, chip, fillSelect, h, iconChip, keepFocus } from "../dom.ts";
import { attentionLabel, lines } from "../format.ts";
import { onceKey } from "../idempotency.ts";
import { countText, dependencyTitles, tasksNeedingYou, goalStateLabel, goalTitle, goalTitleFull, goalStateTone, goalTaskStateLabel, partitionTasks, progressOf, progressText, sentence, taskButton, waitingNote, type TaskGroup } from "../goalmodel.ts";
import { sitePrefs, type PrefStore } from "../prefs.ts";
import { hrefOf, replaceHash } from "../router.ts";
import type { Store } from "../store.ts";
import { offerLabels } from "../boarddrag.ts";
import { createAges } from "./boardage.ts";
import { createBoardDrag, pageEnv, type DragColumn, type DragEnv } from "./boarddrag.ts";
import { createMoveMenu } from "./boardmenu.ts";
import { createHologram } from "./hologram.ts";
import { browserMotion } from "./motion.ts";
import { createPersonaStrip } from "./personastrip.ts";
import { startedText } from "../personadrop.ts";
import { kindChip, taskFailure } from "./shared.ts";
import { emptyState, pageHead, sectionHead, showHeadNumbers, titleWithCount, toast } from "./ui.ts";

const factChips = (facts: (Fact | null)[]): HTMLElement[] => facts.flatMap((fact) => (fact === null ? [] : [chip(fact.text, fact.tone)]));

type CardNodes = { item: HTMLElement; link: HTMLAnchorElement; move: HTMLButtonElement; off: boolean };

type CardHooks = { shortcuts: boolean; claim: (task: Task) => HTMLElement | null; age: (since: string) => HTMLElement | null; nodes: Map<string, CardNodes>; focus: (id: string) => void; key: (event: KeyboardEvent, id: string) => void; move: (id: string) => void; press: (event: PointerEvent, id: string, item: HTMLElement, move: HTMLButtonElement) => void; block: (event: Event) => void };

const who = (personaId: string, store: Store, state: "working" | "idle"): HTMLElement => h("span", { class: "task-who" }, personaBust(store.bustOf(personaId), "sm", state), h("span", { class: "row-meta", "data-persona-id": personaId }, store.nameOf(personaId)));

function card(task: Task, store: Store, hooks: CardHooks, off = false): HTMLElement {
  const chips: HTMLElement[] = [];
  if (off && task.state !== "frozen") chips.push(chip(task.state === "cancelled" ? "Cancelled" : "Deferred", "idle"));
  const kind = kindChip(task.kind);
  if (kind) chips.push(kind);
  if (task.attention) chips.push(chip(attentionLabel(task.attention), task.attention === "approve" ? "signal" : "interrupted"));
  if (task.attempts > 1) chips.push(chip(`Attempt ${task.attempts}`, "idle"));
  chips.push(...factChips([workTypeFact(task), sizeFact(task), ...reviewFacts(task), checkFact(task)]));
  const overlap = hooks.claim(task);
  if (overlap) chips.push(overlap);
  const link = h(
    "a",
    { class: "task-card", id: `card-${task.id}`, href: hrefOf.task(task.id), tabindex: -1, draggable: "false" },
    h("strong", {}, task.title),
    h("span", { class: "row-meta" }, store.projectNameOf(task.project_id)),
    task.persona_id ? who(task.persona_id, store, task.state === "active" ? "working" : "idle") : null,
    task.owner ? h("span", { class: "row-meta" }, `Owner: ${store.nameOf(task.owner)}`) : null,
    off && task.state === "frozen" && task.frozen ? h("span", { class: "row-meta" }, sentence(task.frozen)) : null,
    chips.length > 0 ? h("span", { class: "chips" }, ...chips) : null,
    hooks.age(task.state_since),
  );
  const move = h("button", { type: "button", class: "card-move quiet", id: `move-${task.id}`, tabindex: -1, "aria-label": `Move to… ${task.title}`, "aria-keyshortcuts": hooks.shortcuts ? "M" : undefined }, "Move to…");
  const item = h("li", { class: "board-card" }, link, move);
  hooks.nodes.set(task.id, { item, link, move, off });
  for (const node of [link, move]) node.addEventListener("focus", () => hooks.focus(task.id));
  move.addEventListener("click", () => hooks.move(task.id));
  item.addEventListener("keydown", (event) => hooks.key(event as KeyboardEvent, task.id));
  item.addEventListener("pointerdown", (event) => hooks.press(event as PointerEvent, task.id, item, move));
  for (const type of ["touchmove", "contextmenu", "dragstart"]) item.addEventListener(type, hooks.block);
  return item;
}

function goalTaskItem(task: Task, store: Store, check: (task: Task) => void, claim: (task: Task) => HTMLElement | null): HTMLElement {
  const chips: HTMLElement[] = [chip(goalTaskStateLabel(task), task.state === "done" ? "ok" : task.state === "active" ? "live" : "idle")];
  const kind = kindChip(task.kind);
  if (kind) chips.unshift(kind);
  if (task.attention && task.attention !== "approve") chips.push(chip(attentionLabel(task.attention), "interrupted"));
  if (task.attempts > 1) chips.push(chip(`Attempt ${task.attempts}`, "idle"));
  chips.push(...factChips([sizeFact(task), ...reviewFacts(task), checkFact(task)]));
  const overlap = claim(task);
  if (overlap) chips.push(overlap);
  const deps = dependencyTitles(task, store.tasks);
  const waiting = waitingNote(task);
  const names = taskButton("Check again", task);
  const again = h("button", { type: "button", id: names.id, "aria-label": names.aria }, "Check again");
  again.addEventListener("click", () => check(task));
  return h(
    "li",
    { class: "goal-task" },
    h("div", { class: "goal-task-head" }, h("a", { class: "row-title", href: hrefOf.task(task.id) }, task.title), h("span", { class: "chips" }, ...chips)),
    task.persona_id ? who(task.persona_id, store, task.state === "active" ? "working" : "idle") : null,
    deps.length > 0 ? h("p", { class: "deps" }, h("span", { class: "row-meta" }, "Waits for "), ...deps.map((title) => chip(title, "idle"))) : null,
    waiting ? h("p", { class: task.waiting_needs_you ? "waiting need" : "waiting" }, sentence(waiting)) : null,
    task.attention === "stalled" ? again : null,
  );
}

function goalBoardCard(task: Task, store: Store, claim: (task: Task) => HTMLElement | null): HTMLElement {
  const chips: HTMLElement[] = [];
  const kind = kindChip(task.kind);
  if (kind) chips.push(kind);
  if (task.attention) chips.push(chip(attentionLabel(task.attention), task.attention === "approve" ? "signal" : "interrupted"));
  if (task.attempts > 1) chips.push(chip(`Attempt ${task.attempts}`, "idle"));
  chips.push(...factChips([sizeFact(task), ...reviewFacts(task), checkFact(task)]));
  const overlap = claim(task);
  if (overlap) chips.push(overlap);
  const deps = dependencyTitles(task, store.tasks);
  const waiting = waitingNote(task);
  return h(
    "li",
    { class: "board-card" },
    h(
      "a",
      { class: "task-card", href: hrefOf.task(task.id), draggable: "false" },
      h("strong", {}, task.title),
      task.persona_id ? who(task.persona_id, store, task.state === "active" ? "working" : "idle") : null,
      deps.length > 0 && task.state === "ready" ? h("span", { class: "row-meta" }, `Waits for ${deps.join(", ")}`) : null,
      waiting ? h("span", { class: task.waiting_needs_you ? "waiting need" : "waiting" }, sentence(waiting)) : null,
      chips.length > 0 ? h("span", { class: "chips" }, ...chips) : null,
    ),
  );
}

function goalGroup(group: TaskGroup, store: Store, check: (task: Task) => void, claim: (task: Task) => HTMLElement | null): HTMLElement {
  const goal = group.goal;
  const title = goal ? goalTitle(goal.brief) : "Unknown goal";
  const progress = goal ? progressOf(goal, store.tasks, store.rootsOf(goal.project_id)) : null;
  return h(
    "section",
    { class: "panel goal-group", "aria-label": title },
    h(
      "div",
      { class: "goal-task-head" },
      h("h3", {}, h("a", { class: "row-title", href: hrefOf.goal(group.goalId), title: goal && goalTitleFull(goal.brief) !== title ? goalTitleFull(goal.brief) : undefined }, title)),
      goal ? h("span", { class: "chips" }, chip(goalStateLabel(goal), goalStateTone(goal)), progress ? chip(progressText(progress), "idle") : null) : null,
    ),
    h("ul", { class: "goal-tasks", "data-arrivals": "goal-tasks" }, ...group.tasks.map((task) => goalTaskItem(task, store, check, claim))),
  );
}

export function mountTasks(host: HTMLElement, store: Store, prefs: PrefStore = sitePrefs, dragEnv: DragEnv = pageEnv(), clock: AgeClock = pageClock(), start: { filters: BoardFilters; create: boolean } = { filters: noFilters, create: false }): () => void {
  let creating = false;
  let showClaims = false;
  const noClaims: Claims = claimsOf([], []);
  let claims: Claims = noClaims;
  let claimsOfBoard: Board | null = null;
  let claimsShownFor: Board | null = null;
  let claimsRefShown: Board | null = null;
  let shown = "";
  let filters: BoardFilters = start.filters;
  let rover = "";
  let layout: Column[] = [];
  let boardLayout: Column[] = [];
  let offIds: string[] = [];
  let anchor: Where | null = null;
  let moved: { id: string; state: Task["state"] } | null = null;
  let dragColumns: DragColumn[] = [];
  const expandedDone = new Set<string>();
  const goalBoardKey = "goal-board";
  const nodes = new Map<string, CardNodes>();
  const ages = createAges(clock);
  const headings = new Map<string, HTMLElement>();
  const problemLine = h("p", { class: "field-error", id: "board-problem", hidden: true });
  const noticeLine = h("p", { class: "hint", id: "board-notice", hidden: true });
  const attempt = onceKey();
  const project = h("select", { id: "task-project", name: "project" });
  const title = h("input", { id: "task-title", name: "title", autocomplete: "off", required: true, maxlength: 120, placeholder: "Add rate limiting to the API" });
  const objective = h("textarea", { id: "task-objective", name: "objective", rows: 3, required: true, placeholder: "Requests over the limit get a 429 with a Retry-After header." });
  const criteria = h("textarea", { id: "task-criteria", name: "criteria", rows: 3, required: true, placeholder: "Returns 429 over the limit\nThe limit is configurable" });
  const constraints = h("textarea", { id: "task-constraints", name: "constraints", rows: 2, placeholder: "Keep the public function signatures" });
  const scope = h("textarea", { id: "task-scope", name: "scope", rows: 2, placeholder: "internal/**\ncmd/**", spellcheck: false });
  const workType = h("select", { id: "task-work-type", name: "work_type" });
  const owner = h("select", { id: "task-owner", name: "owner" });
  const size = h("select", { id: "task-size", name: "size" });
  const review = h("select", { id: "task-review", name: "review" });
  const submit = h("button", { type: "submit", class: "primary" }, "Create task");
  const cancelForm = h("button", { type: "button", class: "quiet", id: "task-form-cancel" }, "Cancel");
  const toggle = h("button", { type: "button", class: "primary", id: "task-new", "aria-expanded": "false", "aria-controls": "task-form" }, "New task");
  const head = pageHead({ title: "Tasks", actions: [toggle] });
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const noProjects = h("p", { class: "hint", hidden: true }, "Add a project first, then give it tasks. ", h("a", { href: hrefOf.projects }, "Go to Projects"));
  const board = h("div", { class: "board" });
  const goalViewChoices = (["list", "board"] as const).map((value) => ({ value, input: h("input", { type: "radio", name: "goal-view", id: `goal-view-${value}` }) }));
  const goalView = h(
    "fieldset",
    { class: "choices seg goal-view" },
    h("legend", { class: "visually-hidden" }, "Show the tasks of goals as"),
    ...goalViewChoices.map(({ value, input }) => h("label", { class: "choice", for: input.id }, input, value === "list" ? "List" : "Board")),
  );
  const goalsSection = sectionHead("Tasks of goals", { actions: [goalView] });
  const goalsBox = h("div", { class: "goal-groups" });
  const standaloneSection = sectionHead("Single tasks");
  const checkProblem = h("p", { class: "field-error", role: "alert", hidden: true });
  const drawerSummary = h("summary", {});
  const drawerList = h("ul", { class: "task-list", "aria-label": "Off the board", "data-arrivals": "board" });
  const drawer = h("details", { class: "off-board" }, drawerSummary, drawerList);
  const offerNodes: Record<Offer, HTMLElement> = {
    deferred: h("div", { class: "drop-target", "data-offer": "deferred" }, h("strong", {}, offerLabels.deferred), h("span", { class: "row-meta" }, "Set aside for later")),
    cancelled: h("div", { class: "drop-target", "data-offer": "cancelled" }, h("strong", {}, offerLabels.cancelled), h("span", { class: "row-meta" }, "Can't be undone")),
  };
  const strip = h("div", { class: "drop-strip", "aria-hidden": "true", hidden: true }, offerNodes.deferred, offerNodes.cancelled);
  const filterProject = h("select", { id: "board-project", name: "project" });
  const filterGoal = h("select", { id: "board-goal", name: "goal" });
  const filterPersona = h("select", { id: "board-persona", name: "persona" });
  const filterKind = h("select", { id: "board-kind", name: "kind" });
  const filterType = h("select", { id: "board-work-type", name: "work_type" });
  const filterOwner = h("select", { id: "board-owner", name: "owner" });
  const filterSize = h("select", { id: "board-size", name: "size" });
  const claimsToggle = h("input", { type: "checkbox", role: "switch", id: "board-claims", "aria-controls": "board-claims-panel" });
  const claimsText = h("span", {}, "Show claims");
  const claimsLabel = h("label", { class: "choice", for: "board-claims" }, claimsToggle, claimsText);
  const claimsPanel = h("section", { class: "panel claims-panel", id: "board-claims-panel", "aria-labelledby": "claims-heading", hidden: true });
  const filterGroup = h("select", { id: "board-group", name: "group" });
  const filterNeeds = h("input", { type: "checkbox", role: "switch", id: "board-needs-you" });
  const needsCount = h("span", { class: "count-quiet" });
  const summary = h("p", { class: "hint", id: "board-summary" });
  const clearAll = h("button", { type: "button", class: "quiet", id: "board-clear-all", hidden: true }, "Clear filters");
  const noMatch = emptyState({ icon: "tasks", title: "No tasks match these filters", body: "Try other filters, or clear them to see every task.", action: h("button", { type: "button", id: "board-clear" }, "Clear filters") });
  noMatch.hidden = true;
  const noTasks = emptyState({ icon: "tasks", title: "No tasks yet", body: "Tasks come from a goal's plan, or you can write one yourself.", action: h("button", { type: "button", class: "primary", id: "task-empty-new" }, "New task") });
  noTasks.hidden = true;
  const filterBar = h(
    "div",
    { class: "records-filters board-filters", role: "search", "aria-label": "Filter tasks" },
    h("div", { class: "filter" }, h("label", { class: "field-label", for: "board-project" }, "Project"), filterProject),
    h("div", { class: "filter" }, h("label", { class: "field-label", for: "board-goal" }, "Goal"), filterGoal),
    h("div", { class: "filter" }, h("label", { class: "field-label", for: "board-persona" }, "Person"), filterPersona),
    h("div", { class: "filter" }, h("label", { class: "field-label", for: "board-kind" }, "Kind"), filterKind),
    h("div", { class: "filter" }, h("label", { class: "field-label", for: "board-work-type" }, "Work type"), filterType),
    h("div", { class: "filter" }, h("label", { class: "field-label", for: "board-owner" }, "Owner"), filterOwner),
    h("div", { class: "filter" }, h("label", { class: "field-label", for: "board-size" }, "Size"), filterSize),
    h("div", { class: "filter" }, h("label", { class: "field-label", for: "board-group" }, "Group by"), filterGroup),
    h("div", { class: "filter-switches" }, h("label", { class: "choice", for: "board-needs-you" }, filterNeeds, "Needs you only ", needsCount), claimsLabel, clearAll),
  );

  const field = (label: string, control: HTMLElement) => h("div", { class: "field" }, h("label", { class: "field-label", for: control.id }, label), control);
  const form = h(
    "form",
    { class: "panel task-form", id: "task-form", hidden: true },
    field("Project", project),
    field("Title", title),
    field("What should be true when it is done", objective),
    field("Acceptance criteria, one per line", criteria),
    field("Constraints, one per line (optional)", constraints),
    field("Files it may change, one pattern per line (optional)", scope),
    h("div", { class: "field-grid" }, field("Work type (optional)", workType), field("Owner (optional, builders)", owner), field("Size (optional)", size), field("Review", review)),
    problem,
    h("div", { class: "actions" }, submit, cancelForm),
  );

  function openForm(open: boolean) {
    form.hidden = !open;
    toggle.setAttribute("aria-expanded", String(open));
    if (open) title.focus();
    else toggle.focus();
  }
  toggle.addEventListener("click", () => openForm(Boolean(form.hidden)));
  noTasks.querySelector("button")?.addEventListener("click", () => openForm(true));
  cancelForm.addEventListener("click", () => openForm(false));
  form.addEventListener("keydown", (event) => {
    if ((event as KeyboardEvent).key === "Escape") openForm(false);
  });

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    creating = true;
    render();
    problem.hidden = true;
    try {
      const contract = { title: title.value.trim(), objective: objective.value.trim(), criteria: lines(criteria.value), constraints: lines(constraints.value), scope: lines(scope.value) };
      const labels: Partial<TaskLabels> = { work_type: workType.value as TaskLabels["work_type"], owner: owner.value, size: size.value as TaskLabels["size"], review: review.value as TaskLabels["review"] };
      const created = await createTask(project.value, contract, attempt.for(JSON.stringify([project.value, contract, labels])), labels);
      attempt.done();
      toast(`Created ${created.title}.`);
      location.hash = hrefOf.task(created.id);
    } catch (error) {
      problem.textContent = inputMessage(error);
      problem.hidden = false;
      creating = false;
      render();
    }
  });

  function setFilters(next: BoardFilters) {
    filters = next;
    replaceHash(hrefOf.tasksWhere(filters));
  }

  function changeFilters() {
    setFilters({
      project: filterProject.value,
      goal: filterGoal.value,
      persona: filterPersona.value,
      kind: filterKind.value as BoardFilters["kind"],
      workType: filterType.value as BoardFilters["workType"],
      owner: filterOwner.value,
      size: filterSize.value as BoardFilters["size"],
      needsYou: filterNeeds.checked,
      group: filterGroup.value as BoardFilters["group"],
      goals: filters.goals,
    });
    render();
    announce(summary.textContent ?? "");
  }
  for (const control of [filterProject, filterGoal, filterPersona, filterKind, filterType, filterOwner, filterSize, filterGroup, filterNeeds]) control.addEventListener("change", changeFilters);
  for (const { value, input } of goalViewChoices) {
    input.addEventListener("change", () => {
      if (!input.checked) return;
      setFilters({ ...filters, goals: value });
      render();
      announce(value === "board" ? "Tasks of goals shown as a board." : "Tasks of goals shown as a list.");
    });
  }
  claimsToggle.addEventListener("change", () => {
    showClaims = claimsToggle.checked;
    render();
    announce(showClaims ? claimsSummary(claims) : "Claims hidden.");
  });
  noMatch.querySelector("button")?.addEventListener("click", () => {
    clearFilters();
    filterProject.focus({ preventScroll: true });
  });
  clearAll.addEventListener("click", () => {
    clearFilters();
    filterProject.focus({ preventScroll: true });
  });

  function clearFilters() {
    setFilters({ ...noFilters, group: filters.group, goals: filters.goals });
    render();
    announce(summary.textContent ?? "");
  }

  function applyLayout() {
    layout = drawer.open && offIds.length > 0 ? [...boardLayout, { group: offGroup, stage: "off", ids: offIds }] : boardLayout;
  }

  function syncRover() {
    const stops = new Set(stopsOf(layout, rover));
    for (const [id, node] of nodes) {
      const value = stops.has(id) ? "0" : "-1";
      node.link.setAttribute("tabindex", value);
      node.move.setAttribute("tabindex", value);
    }
  }

  function setRover(id: string) {
    rover = id;
    syncRover();
  }

  function showProblem(text: string, notice = "") {
    problemLine.textContent = text;
    problemLine.hidden = text === "";
    noticeLine.textContent = notice;
    noticeLine.hidden = notice === "";
  }

  function land(was: Where | null) {
    const landing = landingAfter(was, layout);
    const target = landing.kind === "card" ? nodes.get(landing.id)?.link : landing.kind === "heading" ? headings.get(headingKey(landing.group, landing.stage)) : undefined;
    (target ?? (filterBar.hidden ? host.querySelector("h1") : filterProject))?.focus();
  }

  function focusCard(id: string | null) {
    if (id !== null) nodes.get(id)?.link.focus();
  }

  const menu = createMoveMenu(store, {
    opened: (id) => void (anchor = whereIs(layout, id)),
    settled: (id) => {
      const node = nodes.get(id);
      if (node && (!node.off || anchor?.group === offGroup)) node.link.focus();
      else land(anchor);
    },
    moved: (task) => void (moved = { id: task.id, state: task.state }),
    problem: showProblem,
  });

  const settling = (id: string): boolean => moved?.id === id;

  const drag = createBoardDrag(dragEnv, {
    taskOf: (id) => store.taskById(id),
    itemOf: (id) => {
      const node = nodes.get(id);
      return node !== undefined && !node.off ? node.item : undefined;
    },
    columns: () => dragColumns,
    offers: (task) => {
      const wanted = task === null ? [] : offersFor(task);
      for (const offer of Object.keys(offerNodes) as Offer[]) offerNodes[offer].hidden = !wanted.includes(offer);
      strip.hidden = wanted.length === 0;
      return { zones: wanted.map((offer) => ({ group: "", stage: offer, node: offerNodes[offer] })), bar: wanted.length === 0 ? null : strip };
    },
    busy: settling,
    settle: (id) => nodes.get(id)?.link.focus({ preventScroll: true }),
    drop: (task, target) => {
      showProblem("");
      menu.choose(task, target);
    },
    say: (text) => {
      showProblem(text);
      announce(text);
    },
  });

  const people = createPersonaStrip(store, {
    active: () => filters.persona,
    pick: (id) => {
      setFilters({ ...filters, persona: filters.persona === id ? "" : id });
      render();
      announce(summary.textContent ?? "");
    },
    say: (text) => {
      showProblem(text);
      announce(text);
    },
    start: async (task, persona) => {
      showProblem("");
      try {
        await startTask(task.id, persona.id);
        toast(startedText(persona, task), { tone: "done" });
      } catch (error) {
        const text = `${persona.name} did not start ${task.title}. ${taskFailure(error)}`;
        showProblem(text);
        announce(text);
      }
    },
  });

  function openMenu(id: string) {
    const task = store.taskById(id);
    if (task !== undefined && !settling(id)) menu.open(task);
  }

  function pressCard(event: PointerEvent, id: string, item: HTMLElement, move: HTMLButtonElement) {
    if (event.target === move || move.contains(event.target as HTMLElement | null)) return;
    const group = whereIs(layout, id)?.group ?? "";
    if (group !== offGroup) drag.press(event, id, group, item);
  }

  function onKey(event: KeyboardEvent, id: string) {
    const command = event.defaultPrevented ? null : commandOf(event.key, { ctrl: event.ctrlKey, meta: event.metaKey, alt: event.altKey, shift: event.shiftKey }, prefs.get().shortcuts);
    const task = store.taskById(id);
    if (command === null || task === undefined) return;
    event.preventDefault();
    showProblem("");
    switch (command.kind) {
      case "step":
        return focusCard(stepFrom(layout, id, command.dir));
      case "edge":
        return focusCard(edgeFrom(layout, id, command.end));
      case "filter":
        return filterProject.focus();
      case "menu":
        return openMenu(id);
      case "need": {
        const needing = new Set(tasksNeedingYou(store.tasks).map((candidate) => candidate.id));
        const next = needStep(layout.flatMap((column) => column.ids), needing, id, command.way);
        if (next === null || next === id) {
          const hidden = drawer.open ? 0 : offIds.filter((offId) => needing.has(offId)).length;
          const text = `${next === null ? "No card on the board needs you." : "No other card on the board needs you."}${hidden === 0 ? "" : ` ${hidden} in Off the board ${hidden === 1 ? "does" : "do"}.`}`;
          showProblem("", text);
          return announce(text);
        }
        return focusCard(next);
      }
      case "shift": {
        if (settling(id)) return;
        const outcome = shiftOutcome(task, command.way);
        if (outcome.kind === "move") return menu.choose(task, outcome.target);
        showProblem(outcome.text);
        return announce(outcome.text);
      }
    }
  }

  function overlapChip(task: Task): HTMLElement | null {
    const mark = showClaims ? claims.markOf.get(task.id) : undefined;
    if (mark === undefined) return null;
    const node = iconChip("swap", markLabel(mark), "signal");
    node.setAttribute("title", `Overlaps with ${partnersText(partnersOf(claims.groups[mark - 1], task.id))}`);
    return node;
  }

  function currentClaims(): Claims {
    if (!showClaims) {
      claimsOfBoard = null;
      return noClaims;
    }
    if (store.board !== claimsOfBoard) {
      claimsOfBoard = store.board;
      claims = claimsOf(store.board?.claims ?? [], store.tasks, store.board?.claims_too_many ?? false);
      claimsShownFor = null;
    }
    return claims;
  }

  function renderClaims() {
    claimsPanel.hidden = !showClaims || store.tasks.length === 0;
    if (claimsPanel.hidden || claimsShownFor === store.board) return;
    claimsShownFor = store.board;
    const link = (task: Task) => h("a", { href: hrefOf.task(task.id) }, task.title);
    claimsPanel.replaceChildren(
      h("h2", { id: "claims-heading" }, "Claims"),
      claims.tooMany
        ? h("p", { class: "hint", id: "claims-too-many" }, tooManyText)
        : claims.overlaps === 0
          ? h("p", { class: "hint", id: "claims-empty" }, claimsEmpty(claims))
          : h(
            "div",
            {},
            h("p", { class: "hint", id: "claims-summary" }, claimsSummary(claims)),
            h(
              "ol",
              { class: "claim-groups" },
              ...claims.groups.map((group) =>
                h(
                  "li",
                  { class: "claim-group" },
                  h("h3", {}, iconChip("swap", markLabel(group.mark), "signal")),
                  h(
                    "ul",
                    { class: "claim-pairs", "aria-label": `${markLabel(group.mark)}, pairs of tasks` },
                    ...group.pairs.slice(0, pairsShownPerGroup).map((pair) =>
                      h(
                        "li",
                        {},
                        link(pair.first),
                        " and ",
                        link(pair.second),
                        h("span", { class: "row-meta" }, " both claim "),
                        h("span", { class: "mono" }, pair.patterns.map(patternsText).join("; ")),
                        morePatternsText(pair.more) === "" ? null : h("span", { class: "row-meta" }, morePatternsText(pair.more)),
                      ),
                    ),
                    group.pairs.length > pairsShownPerGroup ? h("li", { class: "row-meta" }, `and ${group.pairs.length - pairsShownPerGroup} more pairs`) : null,
                  ),
                ),
              ),
            ),
          ),
    );
  }

  const cardHooks = (): CardHooks => ({ shortcuts: prefs.get().shortcuts, claim: overlapChip, age: ages.node, nodes, focus: setRover, key: onKey, move: openMenu, press: pressCard, block: drag.block });

  function doneToggle(key: string, count: number): HTMLElement | null {
    if (!overLimit(count)) return null;
    const toggleDone = h("button", { type: "button", class: "quiet board-more", id: `done-more-${key === "" ? "all" : key}` }, moreLabel(count - RECENT_SHOWN, expandedDone.has(key)));
    toggleDone.addEventListener("click", () => {
      if (expandedDone.has(key)) expandedDone.delete(key);
      else expandedDone.add(key);
      render();
    });
    return toggleDone;
  }

  function columnsOf(tasks: Task[], level: "h2" | "h4", label: string, group: string): HTMLElement[] {
    const groups = groupByStage(tasks);
    return stages.map((stage) => {
      const all = stage.id === "done" ? newestFirst(groups.done) : groups[stage.id];
      const { shown } = stage.id === "done" ? capped(all, expandedDone.has(group)) : { shown: all };
      boardLayout.push({ group, stage: stage.id, ids: shown.map((task) => task.id) });
      const heading = h(level, { tabindex: -1 }, stage.title, " ", h("span", { class: "count-quiet" }, String(all.length)));
      headings.set(headingKey(group, stage.id), heading);
      const column = h(
        "section",
        { class: "column", "data-stage": stage.id, "aria-label": `${label}${stage.title}` },
        heading,
        shown.length > 0 ? h("ul", { class: "task-list", "data-arrivals": "board" }, ...shown.map((task) => card(task, store, cardHooks()))) : h("p", { class: "hint" }, isFiltering(filters) ? "No matching tasks." : stage.empty),
        stage.id === "done" ? doneToggle(group, all.length) : null,
      );
      dragColumns.push({ group, stage: stage.id, node: column });
      return column;
    });
  }

  function goalColumnsOf(tasks: Task[]): HTMLElement[] {
    const groups = groupByStage(tasks);
    const parked = groups.off.length;
    const columns = stages.map((stage) => {
      const all = stage.id === "done" ? newestFirst(groups.done) : groups[stage.id];
      const { shown } = stage.id === "done" ? capped(all, expandedDone.has(goalBoardKey)) : { shown: all };
      return h(
        "section",
        { class: "column", "data-stage": stage.id, "aria-label": stage.title },
        h("h3", {}, stage.title, " ", h("span", { class: "count-quiet" }, String(all.length))),
        shown.length > 0 ? h("ul", { class: "task-list", "data-arrivals": "goal-board" }, ...shown.map((task) => goalBoardCard(task, store, overlapChip))) : h("p", { class: "hint" }, isFiltering(filters) ? "No matching tasks." : stage.empty),
        stage.id === "done" ? doneToggle(goalBoardKey, all.length) : null,
      );
    });
    return parked === 0 ? columns : [...columns, h("p", { class: "hint goal-board-parked" }, `${countText(parked, "task is", "tasks are")} deferred, frozen or cancelled.`)];
  }

  function render() {
    people.update();
    if (moved !== null && store.taskById(moved.id)?.state !== moved.state) moved = null;
    const projects = store.board?.projects ?? [];
    claims = currentClaims();
    claimsToggle.checked = showClaims;
    claimsText.textContent = claimsToggleLabelOf(store.board?.claims?.length ?? 0, store.board?.claims_too_many ?? false);
    renderClaims();
    const staged = groupByStage(store.tasks);
    showHeadNumbers(head, [
      { label: "Needs you", value: tasksNeedingYou(store.tasks).length },
      { label: "Working", value: staged.working.length },
      { label: "Checking", value: staged.checking.length },
      { label: "Ready", value: staged.ready.length },
    ]);
    toggle.disabled = !store.can("task.create");
    submit.disabled = creating || projects.length === 0 || !store.can("task.create");
    noProjects.hidden = projects.length > 0 || store.board === null;
    fillSelect(project, projects.map((p) => ({ value: p.id, label: p.name })));
    fillSelect(filterProject, [{ value: "", label: "Any project" }, ...projects.map((p) => ({ value: p.id, label: p.name }))]);
    fillSelect(filterGoal, [{ value: "", label: "Any goal" }, ...goalsOnTasks(store.tasks, filters.goal).map((id) => ({ value: id, label: goalTitle(store.goalById(id)?.brief ?? "") }))]);
    fillSelect(filterPersona, [{ value: "", label: "Anyone" }, ...personasOnTasks(store.tasks, filters.persona).map((id) => ({ value: id, label: store.nameOf(id) }))]);
    fillSelect(filterKind, [{ value: "", label: "Any kind" }, { value: "code", label: "Code" }, { value: "document", label: "Document" }, { value: "research", label: "Research" }]);
    const typeOptions = [{ value: "", label: "Any type" }, ...workTypes.map((type) => ({ value: type.id, label: type.label }))];
    fillSelect(filterType, typeOptions);
    fillSelect(filterOwner, [{ value: "", label: "Any owner" }, ...ownersOnTasks(store.tasks, filters.owner).map((id) => ({ value: id, label: store.nameOf(id) }))]);
    fillSelect(filterSize, [{ value: "", label: "Any size" }, ...taskSizes.map((id) => ({ value: id, label: id }))]);
    fillSelect(workType, [{ value: "", label: "No type" }, ...workTypes.map((type) => ({ value: type.id, label: type.label }))]);
    fillSelect(owner, [{ value: "", label: "No owner" }, ...store.roster.filter((persona) => persona.role === "builder").map((persona) => ({ value: persona.id, label: `${persona.name} (${sentence(persona.role)})` }))]);
    fillSelect(review, [{ value: "", label: "Full (default)" }, ...reviewLevels.filter((entry) => entry.id !== "full").map((entry) => ({ value: entry.id, label: entry.label }))]);
    fillSelect(size, [{ value: "", label: "No size" }, ...taskSizes.map((id) => ({ value: id, label: id }))]);
    fillSelect(filterGroup, [{ value: "none", label: "None" }, { value: "project", label: "Project" }]);
    filterProject.value = filters.project;
    filterGoal.value = filters.goal;
    filterPersona.value = filters.persona;
    filterKind.value = filters.kind;
    filterType.value = filters.workType;
    filterOwner.value = filters.owner;
    filterSize.value = filters.size;
    filterGroup.value = filters.group;
    filterNeeds.checked = filters.needsYou;
    needsCount.textContent = `(${needsYouCount(store.tasks, filters)})`;
    const visible = applyFilters(store.tasks, filters);
    const { standalone, groups: goalGroups } = partitionTasks(visible, store.goals ?? []);
    const off = offBoardOf(standalone);
    const onBoard = standalone.filter((task) => stageOf(task) !== "off");
    clearAll.hidden = !isFiltering(filters);
    summary.textContent = isFiltering(filters) ? `${countText(filterCount(filters), "filter", "filters")} on. Showing ${visible.length} of ${countText(store.tasks.length, "task", "tasks")}.` : countText(store.tasks.length, "task", "tasks") + ".";
    const shortcuts = prefs.get().shortcuts;
    const signature = JSON.stringify([visible, store.goals, store.roster.map((p) => p.name), filters, shortcuts, showClaims, [...expandedDone]]);
    const claimsRef = showClaims ? store.board : null;
    if (signature === shown && claimsRef === claimsRefShown) return;
    shown = signature;
    claimsRefShown = claimsRef;
    const projectGroups = groupByProject(onBoard, projects.map((p) => p.id));
    const nothing = isFiltering(filters) && visible.length === 0 && store.tasks.length > 0;
    const active = document.activeElement as HTMLElement | null;
    const onCard = active !== null && /^(card|move)-/.test(active.id) && host.contains(active);
    const was = onCard ? whereIs(layout, active.id.replace(/^(card|move)-/, "")) : null;
    const onHeading = [...headings].find(([, node]) => node === active)?.[0] ?? null;
    keepFocus(host, () => {
      boardLayout = [];
      dragColumns = [];
      nodes.clear();
      ages.forget();
      headings.clear();
      headings.set(headingKey(offGroup, "off"), drawerSummary);
      goalsBox.replaceChildren(...(filters.goals === "board" ? goalColumnsOf(goalGroups.flatMap((group) => group.tasks)) : goalGroups.map((group) => goalGroup(group, store, check, overlapChip))));
      board.replaceChildren(
        ...(filters.group === "project"
          ? projectGroups.length > 0
            ? projectGroups.flatMap((column) => {
                const groupBoard = h("div", { class: "board" }, ...columnsOf(column.tasks, "h4", `${store.projectNameOf(column.projectId)}, `, column.projectId));
                return [h("h3", { class: "project-title" }, store.projectNameOf(column.projectId)), groupBoard];
              })
            : [h("p", { class: "hint" }, "No single tasks to group by project.")]
          : columnsOf(onBoard, "h2", "", "")),
      );
      drawerList.replaceChildren(...off.all.map((task) => card(task, store, cardHooks(), true)));
      offIds = off.all.map((task) => task.id);
      const waiting = tasksNeedingYou(off.all).length;
      drawerSummary.replaceChildren(
        "Off the board",
        ...factChips([
          off.deferred.length > 0 ? { text: `${off.deferred.length} deferred`, tone: "idle" } : null,
          off.frozen.length > 0 ? { text: `${off.frozen.length} frozen`, tone: "interrupted" } : null,
          off.cancelled.length > 0 ? { text: `${off.cancelled.length} cancelled`, tone: "idle" } : null,
          waiting > 0 ? { text: `${waiting} ${waiting === 1 ? "needs" : "need"} you`, tone: "signal" } : null,
        ]).flatMap((node) => [" ", node]),
      );
    });
    applyLayout();
    syncRover();
    drag.rebind();
    const bare = store.tasks.length === 0 && store.board !== null;
    noMatch.hidden = !nothing;
    noTasks.hidden = !bare;
    board.className = filters.group === "project" ? "board-groups" : "board";
    goalsBox.className = filters.goals === "board" ? "board goal-board" : "goal-groups";
    for (const { value, input } of goalViewChoices) input.checked = value === filters.goals;
    board.hidden = nothing || bare;
    filterBar.hidden = summary.hidden = store.tasks.length === 0;
    goalsSection.head.hidden = goalsSection.heading.hidden = goalsBox.hidden = goalGroups.length === 0;
    titleWithCount(goalsSection.heading, "Tasks of goals", goalGroups.reduce((total, group) => total + group.tasks.length, 0));
    standaloneSection.head.hidden = standaloneSection.heading.hidden = nothing || (goalGroups.length === 0 && filters.group !== "project");
    titleWithCount(standaloneSection.heading, "Single tasks", onBoard.length);
    drawer.hidden = nothing || off.all.length === 0;
    const after = document.activeElement as HTMLElement | null;
    const stranded = !host.contains(after) || (drawer.contains(after) && (!drawer.open || (was !== null && was.group !== offGroup)));
    if ((onCard || onHeading !== null) && stranded) {
      const heading = onHeading === null ? undefined : headings.get(onHeading);
      if (heading === undefined) land(was);
      else heading.focus();
    }
  }

  async function check(task: Task) {
    checkProblem.hidden = true;
    try {
      await recheckTask(task.id);
      toast("Checking again.");
    } catch (error) {
      checkProblem.textContent = inputMessage(error);
      checkProblem.hidden = false;
    }
  }

  host.append(head, noProjects, form, checkProblem, filterBar, summary, problemLine, noticeLine, claimsPanel, people.node, noMatch, noTasks, goalsSection.head, goalsBox, standaloneSection.head, board, drawer, menu.dialog, strip);
  board.addEventListener("click", drag.click);
  drawer.addEventListener("toggle", () => {
    applyLayout();
    syncRover();
  });
  host.setAttribute("data-page", "board");
  render();
  if (start.create) openForm(true);
  const stopStore = store.subscribe(render);
  const stopPrefs = prefs.subscribe(render);
  const stopClock = ages.start();
  const stopHologram = createHologram([board, goalsBox], store, browserMotion(prefs));
  return () => {
    host.removeAttribute("data-page");
    stopHologram();
    stopClock();
    stopStore();
    stopPrefs();
    drag.destroy();
  };
}
