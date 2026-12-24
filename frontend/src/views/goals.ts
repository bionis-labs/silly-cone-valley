import type { Goal } from "../api.ts";
import { chip, h, keepFocus } from "../dom.ts";
import { capped, moreLabel, overLimit } from "../boardcap.ts";
import { goalStateLabel, goalTitle, goalTitleFull, goalStateTone, needOf, progressOf, progressText } from "../goalmodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { createGoalForm } from "./goalform.ts";
import { pageHead } from "./pagehead.ts";
import { emptyState, sectionHead, titleWithCount } from "./ui.ts";

const SEGMENTS_MAX = 16;

function bar(done: number, total: number): HTMLElement | null {
  if (total === 0) return null;
  const shown = Math.min(total, SEGMENTS_MAX);
  const filled = Math.round((done / total) * shown);
  return h("span", { class: "goal-bar", "aria-hidden": "true" }, ...Array.from({ length: shown }, (_, index) => h("span", { "data-done": index < filled ? "true" : undefined })));
}

type Section = { readonly title: string; readonly goals: Goal[] };

function sectionsOf(goals: Goal[], store: Store): Section[] {
  const waiting: Goal[] = [];
  const open: Goal[] = [];
  const finished: Goal[] = [];
  for (const goal of goals) {
    if (needOf(goal, store.tasks) !== null) waiting.push(goal);
    else if (goal.state === "shipped" || goal.state === "cancelled") finished.push(goal);
    else open.push(goal);
  }
  return [
    { title: "Waiting for you", goals: waiting },
    { title: "In progress", goals: open },
    { title: "Finished", goals: finished },
  ];
}

function row(goal: Goal, store: Store): HTMLElement {
  const need = needOf(goal, store.tasks);
  const progress = progressOf(goal, store.tasks, store.rootsOf(goal.project_id));
  return h(
    "li",
    { class: "goal-row" },
    h("a", { class: "row-title", href: hrefOf.goal(goal.id), title: goalTitleFull(goal.brief) === goalTitle(goal.brief) ? undefined : goalTitleFull(goal.brief) }, goalTitle(goal.brief)),
    h("span", { class: "chips" }, chip(goalStateLabel(goal), goalStateTone(goal))),
    h("span", { class: "row-meta" }, store.projectNameOf(goal.project_id), progress.total > 0 ? ` · ${progressText(progress)}` : ""),
    need ? h("span", { class: "need" }, need.text) : null,
    bar(progress.done, progress.total),
  );
}

export function mountGoals(host: HTMLElement, store: Store): () => void {
  let shown = "";
  let allFinished = false;
  const noProjects = h("p", { class: "hint", hidden: true }, "Add a project first, then give it a goal. ", h("a", { href: hrefOf.projects }, "Go to Projects"));
  const toggle = h("button", { type: "button", class: "primary", id: "goal-new", "aria-expanded": "false", "aria-controls": "goal-form" }, "New goal");
  const head = pageHead({ title: "Goals", numbers: ["Waiting for you", "Running", "Pushed"], actions: [toggle] });
  const sections = [0, 1, 2].map((index) => ({ ...sectionHead(["Waiting for you", "In progress", "Finished"][index]!, { level: "h2" }), list: h("ul", { class: "rows goal-rows", "aria-label": ["Goals waiting for you", "Goals in progress", "Finished goals"][index], "data-arrivals": "goals" }) }));
  const moreFinished = h("button", { type: "button", class: "quiet list-more", id: "goals-finished-more", hidden: true });
  moreFinished.addEventListener("click", () => {
    allFinished = !allFinished;
    render();
  });
  const emptyAction = h("button", { type: "button", class: "primary" }, "New goal");
  const empty = emptyState({ icon: "goals", title: "No goals yet", body: "Write one and the host proposes a plan for you to approve.", action: emptyAction });
  empty.hidden = true;

  const goalForm = createGoalForm(store, {
    prefix: "goal",
    onSubmitted(created) {
      location.hash = hrefOf.goal(created.id);
    },
    onCancel: () => openForm(false),
  });
  const { form } = goalForm;
  form.hidden = true;

  function openForm(open: boolean) {
    form.hidden = !open;
    toggle.setAttribute("aria-expanded", String(open));
    if (open) {
      goalForm.refresh();
      goalForm.brief.focus();
    } else toggle.focus();
  }
  toggle.addEventListener("click", () => openForm(Boolean(form.hidden)));
  emptyAction.addEventListener("click", () => openForm(true));

  function render() {
    const projects = store.board?.projects ?? [];
    goalForm.refresh();
    toggle.disabled = !store.can("goal.submit");
    noProjects.hidden = projects.length > 0 || store.board === null;
    const goals = [...(store.goals ?? [])].reverse();
    empty.hidden = goals.length > 0 || store.goals === null;
    const signature = JSON.stringify([goals, allFinished, store.tasks.map((t) => [t.id, t.state, t.goal_id, t.attention, t.waiting, t.waiting_needs_you])]);
    if (signature === shown) return;
    shown = signature;
    const grouped = sectionsOf(goals, store);
    if (store.goals !== null) head.showNumbers([
      { label: "Waiting for you", value: grouped[0]!.goals.length },
      { label: "Running", value: goals.filter((goal) => goal.state === "running").length },
      { label: "Pushed", value: goals.filter((goal) => goal.state === "shipped").length },
    ]);
    keepFocus(host, () =>
      sections.forEach((section, index) => {
        const { goals: inSection, title } = grouped[index]!;
        section.head.hidden = section.heading.hidden = section.list.hidden = inSection.length === 0;
        titleWithCount(section.heading, title, inSection.length);
        const { shown: visible, hidden } = index === 2 ? capped(inSection, allFinished) : { shown: inSection, hidden: 0 };
        section.list.replaceChildren(...visible.map((goal) => row(goal, store)));
        if (index === 2) {
          moreFinished.hidden = !overLimit(inSection.length);
          moreFinished.textContent = moreLabel(hidden, allFinished);
        }
      }),
    );
  }

  host.append(...head.nodes, noProjects, form, ...sections.flatMap((section, index) => (index === 2 ? [section.head, section.list, moreFinished] : [section.head, section.list])), empty);
  render();
  return store.subscribe(render);
}
