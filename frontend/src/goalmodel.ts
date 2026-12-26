import type { Delivered, Goal, GoalTask, Receipt, RootKind, Severity, Task, TaskKind } from "./api.ts";
import type { AnyEvent } from "./events.ts";
import { attentionLabel, taskStateLabels } from "./format.ts";
import type { PixelIcon } from "./pixelart.ts";
import { changedRoots, inPlaceRoots, inPlaceText, isFolder } from "./rootsmodel.ts";

export type Need = { kind: "plan" | "plan_failed" | "answered" | "ship" | "tasks" | "cancel_open" | "amendment"; text: string };

export const sentence = (text: string) => (text === "" ? "" : text[0].toUpperCase() + text.slice(1));

export function cancelQuestion(goal: Goal): string {
  if (goal.state === "running") return "Cancel this goal? Every task that is not done is cancelled and its run stops. Nothing is pushed.";
  if (goal.state === "ready_to_ship") return "Cancel this goal? The merged work is not pushed.";
  return "Cancel this goal? Nothing has run yet and nothing is pushed.";
}

export const kindLabel = (kind: TaskKind | undefined): string => (kind === "document" || kind === "research" ? sentence(kind) : "");

export function firstLine(text: string): string {
  return text.trim().split("\n", 1)[0].trim();
}

export const TITLE_LIMIT = 90;

export function clampTitle(text: string, limit: number = TITLE_LIMIT): string {
  const letters = [...text];
  if (letters.length <= limit) return text;
  const head = letters.slice(0, limit).join("");
  const space = letters[limit] === " " ? limit : head.lastIndexOf(" ");
  const cut = space >= limit / 2 ? head.slice(0, space) : head;
  return `${cut.replace(/[\s,;:.\-–—]+$/u, "")}…`;
}

export const goalTitle = (brief: string): string => clampTitle(firstLine(brief)) || "Untitled goal";

export const goalTitleFull = (brief: string): string => firstLine(brief) || "Untitled goal";

export const briefBeyondTitle = (brief: string): boolean => brief.trim() !== "" && brief.trim() !== goalTitle(brief);

function goalTasksOf(goal: Goal, tasks: Task[]): Task[] {
  const mine = tasks.filter((task) => task.goal_id === goal.id);
  const order = new Map(goal.tasks.map((task, index) => [task.task_id, index]));
  return mine.sort((a, b) => (order.get(a.id) ?? Infinity) - (order.get(b.id) ?? Infinity));
}

function ofThePlan(goal: Goal, tasks: Task[]): Task[] {
  const approved = new Set(goal.tasks.map((task) => task.task_id));
  return tasks.filter((task) => task.goal_id === goal.id && approved.has(task.id));
}

export function openTasksOf(goal: Goal, tasks: Task[]): Task[] {
  return ofThePlan(goal, tasks).filter((task) => task.state !== "done" && task.state !== "cancelled");
}

export type Progress = { done: number; merged: number; published: number; inPlace: number; research: number; total: number; cancelled: number; folders: boolean };

type Counted = { state: string; kind?: TaskKind; delivery?: Delivered[] };

type Kinded = { kind?: TaskKind; state?: string };

export const onlyInPlace = (item: { delivery?: Delivered[] }): boolean => item.delivery !== undefined && changedRoots({ delivery: item.delivery }).length === 0 && inPlaceRoots({ delivery: item.delivery }).length > 0;

function counted(items: Counted[], folders: boolean): Progress {
  const done = items.filter((item) => item.state === "done");
  const published = done.filter((item) => item.kind === "research").length;
  const inPlace = folders ? done.length - published : done.filter((item) => item.kind !== "research" && onlyInPlace(item)).length;
  const research = items.filter((item) => item.kind === "research" && item.state !== "cancelled").length;
  return { done: done.length, merged: done.length - published - inPlace, published, inPlace, research, total: items.length, cancelled: items.filter((item) => item.state === "cancelled").length, folders };
}

export function progressOf(goal: Goal, tasks: Task[], roots: readonly { kind: RootKind }[] = []): Progress {
  const folders = roots.length > 0 && roots.every(isFolder);
  const mine = ofThePlan(goal, tasks);
  if (mine.length > 0) return counted(mine, folders);
  const kinds = counted(goal.tasks, folders);
  const published = Math.min(goal.merged, kinds.published);
  const inPlace = folders ? goal.merged - published : 0;
  return { done: goal.merged, merged: goal.merged - published - inPlace, published, inPlace, research: kinds.research, total: Math.max(goal.total, goal.tasks.length), cancelled: goal.cancelled, folders };
}

export function progressText(progress: Progress): string {
  const { done, merged, published, inPlace, research, total } = progress;
  const parts = [`${merged} merged`, ...(inPlace > 0 ? [`${inPlace} changed in place`] : []), ...(research > 0 ? [`${published} published`] : [])];
  let base = `${done} of ${total} merged`;
  if (research > 0 && research === total - progress.cancelled) base = `${done} of ${total} published`;
  else if (progress.folders || (research > 0 && done === 0) || (inPlace > 0 && merged === 0 && research === 0)) base = `${done} of ${total} done`;
  else if (research > 0 || inPlace > 0) base = `${done} of ${total} done: ${parts.join(", ")}`;
  return progress.cancelled > 0 ? `${base}, ${progress.cancelled} cancelled` : base;
}

export function progressMeterLabel(progress: Progress): string {
  if (progress.research > 0 && progress.research === progress.total - progress.cancelled) return "Tasks published";
  return progress.research === 0 && progress.inPlace === 0 && !progress.folders ? "Tasks merged" : "Tasks done";
}

export const countText = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`;

export function readyText(tasks: Kinded[]): string {
  return hasResearch(tasks) ? "Every task is done. The research is in Records. The goal is ready to push." : "Every task is merged. The goal is ready to push.";
}

export const shipIntro = (tasks: Kinded[]): string => (hasResearch(tasks) ? "Every code and document task is merged into" : "Every task is merged into");

export type PublishedTask = { task_id: string; title: string; record: string };

export function publishedTasks(tasks: { task_id: string; title: string; kind?: TaskKind; record?: string }[]): PublishedTask[] {
  return tasks.filter((task) => task.kind === "research" && task.record !== undefined && task.record !== "").map((task) => ({ task_id: task.task_id, title: task.title, record: task.record ?? "" }));
}

export const publishedDoneText = (folders: readonly string[], research: boolean): string =>
  folders.length === 0 ? "Done. The research is in Records. Nothing was pushed." : `Done. ${research ? "The research is in Records. " : ""}${inPlaceText(folders)}`;

export const hasResearch = (tasks: Kinded[]): boolean => tasks.some((task) => task.kind === "research" && task.state !== "cancelled");

export const hasRepositoryWork = (tasks: Kinded[]): boolean => tasks.some((task) => task.kind !== "research" && task.state !== "cancelled");

export function taskNeedsYou(task: Task): boolean {
  return task.attention === "blocked" || task.attention === "frozen" || task.attention === "stalled" || task.waiting_needs_you;
}

export function tasksNeedingYou(tasks: Task[]): Task[] {
  return tasks.filter((task) => (task.state === "verified" && task.goal_id === "") || taskNeedsYou(task));
}

export function taskNeedText(task: Task): string {
  if (task.attention !== "") return attentionLabel(task.attention);
  if (task.waiting_needs_you) return sentence(task.waiting);
  return "";
}

export function needOf(goal: Goal, tasks: Task[]): Need | null {
  switch (goal.state) {
    case "planning":
      if (goal.answered) return { kind: "answered", text: "The host answered instead of planning. Close the goal or ask for a plan." };
      return goal.problem !== "" ? { kind: "plan_failed", text: "Planning failed. Retry it or cancel the goal." } : null;
    case "proposed":
      return goal.auto_approval?.held_until ? null : { kind: "plan", text: "Read the plan and approve it." };
    case "ready_to_ship":
      if (goal.amendment && !goal.auto_approval?.held_until) return { kind: "amendment", text: "Read the change to the plan and approve it." };
      return { kind: "ship", text: "Approve the push." };
    case "running": {
      if (goal.amendment && !goal.auto_approval?.held_until) return { kind: "amendment", text: "Read the change to the plan and approve it." };
      const count = ofThePlan(goal, tasks).filter(taskNeedsYou).length;
      if (count === 0) return null;
      return { kind: "tasks", text: count === 1 ? "1 task needs you." : `${count} tasks need you.` };
    }
    case "cancelled": {
      const open = openTasksOf(goal, tasks).length;
      if (open === 0) return null;
      return { kind: "cancel_open", text: `The goal is cancelled but ${open === 1 ? "1 task is" : `${open} tasks are`} still open. Cancel it again.` };
    }
    default:
      return null;
  }
}

export function goalsNeedingYou(goals: Goal[], tasks: Task[]): { goal: Goal; need: Need }[] {
  const out: { goal: Goal; need: Need }[] = [];
  for (const goal of goals) {
    const need = needOf(goal, tasks);
    if (need && need.kind !== "tasks") out.push({ goal, need });
  }
  return out;
}

const goalStateLabels: Record<string, string> = {
  planning: "Planning",
  proposed: "Plan ready",
  running: "Running",
  ready_to_ship: "Ready to push",
  shipped: "Pushed",
  cancelled: "Cancelled",
};

export function goalStateLabel(goal: Goal): string {
  if (goal.state === "planning" && goal.answered) return "Answered";
  if (goal.state === "cancelled" && goal.answered) return "Closed";
  if (goal.state === "planning" && goal.problem !== "") return "Planning failed";
  if (goal.state === "proposed" && goal.auto_approval?.held_until) return "Approved automatically";
  if (goal.state === "shipped" && goal.published) return goal.folder_roots?.length ? "Done" : "Published";
  return goalStateLabels[goal.state] ?? goal.state;
}

export function goalStateTone(goal: Goal): string {
  if (goal.state === "planning" && goal.answered) return "signal";
  if (goal.state === "planning") return goal.problem !== "" ? "danger" : "live";
  if (goal.state === "proposed" && goal.auto_approval?.held_until) return "live";
  return { proposed: "signal", running: "live", ready_to_ship: "signal", shipped: "ok", cancelled: "idle" }[goal.state] ?? "idle";
}

const goalTaskStateLabels: Record<string, string> = { ...taskStateLabels, verified: "Merging", done: "Merged" };

export function goalTaskStateLabel(task: Pick<Task, "state"> & { kind?: TaskKind; delivery?: Delivered[] }): string {
  if (task.kind === "research" && task.state === "done") return "Published";
  if (task.kind === "research" && task.state === "verified") return "Publishing";
  if (task.state === "done" && onlyInPlace(task)) return "Done";
  return goalTaskStateLabels[task.state] ?? task.state;
}

export type TaskGroup = { goalId: string; goal: Goal | undefined; tasks: Task[] };

export function partitionTasks(tasks: Task[], goals: Goal[]): { standalone: Task[]; groups: TaskGroup[] } {
  const standalone = tasks.filter((task) => task.goal_id === "");
  const groups: TaskGroup[] = [];
  for (const goal of [...goals].reverse()) {
    const mine = goalTasksOf(goal, tasks);
    if (mine.length > 0) groups.push({ goalId: goal.id, goal, tasks: mine });
  }
  const known = new Set(goals.map((goal) => goal.id));
  for (const orphan of new Set(tasks.filter((task) => task.goal_id !== "" && !known.has(task.goal_id)).map((task) => task.goal_id))) {
    groups.push({ goalId: orphan, goal: undefined, tasks: tasks.filter((task) => task.goal_id === orphan) });
  }
  return { standalone, groups };
}

export function dependencyTitles(task: Task, tasks: Task[]): string[] {
  const byId = new Map(tasks.map((other) => [other.id, other.title]));
  return task.deps.map((id) => byId.get(id) ?? "another task");
}

export function waitingNote(task: Pick<Task, "deps" | "waiting" | "waiting_needs_you">): string | null {
  if (task.waiting === "") return null;
  const repeatsDependencies = task.deps.length > 0 && !task.waiting_needs_you && task.waiting.startsWith("waiting for ");
  return repeatsDependencies ? null : task.waiting;
}

const severityOf: Record<Severity, { label: string; tone: string; icon: PixelIcon }> = {
  blocker: { label: "Blocker", tone: "danger", icon: "alert" },
  major: { label: "Major", tone: "interrupted", icon: "diamond" },
  minor: { label: "Minor", tone: "idle", icon: "dot" },
};

export function severityInfo(severity: string): { label: string; tone: string; icon: PixelIcon } {
  return severityOf[severity as Severity] ?? { label: sentence(severity), tone: "idle", icon: "dot" };
}

export const findingPlace = (finding: { path: string; line: number }) => `${finding.path}:${finding.line}`;

export function reviewVerdictLabel(verdict: string): { label: string; tone: string; icon: PixelIcon } {
  if (verdict === "approved") return { label: "Approved", tone: "ok", icon: "check" };
  if (verdict === "changes_requested") return { label: "Changes requested", tone: "danger", icon: "close" };
  return { label: sentence(verdict), tone: "idle", icon: "dot" };
}

export function categoryResultLabel(result: string): { label: string; tone: string; icon: PixelIcon } {
  return result === "pass" ? { label: "Passed", tone: "ok", icon: "check" } : { label: "Failed", tone: "danger", icon: "close" };
}

export function droppedNote(count: number): string {
  if (count === 0) return "";
  return count === 1 ? "1 finding was dropped because it named no file and line that exist." : `${count} findings were dropped because they named no file and line that exist.`;
}

const rootOf = (receipt: Receipt): string => receipt.root ?? "";

function latestPerGate(receipts: Receipt[]): Receipt[] {
  const byGate = new Map<string, Receipt>();
  for (const receipt of receipts) byGate.set(`${rootOf(receipt)}\u0000${receipt.gate}`, receipt);
  return [...byGate.values()];
}

export type SplitReceipts = { own: Receipt[]; review: Receipt | undefined; reviewIsCurrent: boolean; earlierReviews: Receipt[]; consults: Receipt[] };

export function guardNotes(receipts: Receipt[]): string[] {
  return [...new Set(receipts.flatMap((r) => r.evidence.flatMap((e) => e.notes)))];
}

export function splitReceipts(receipts: Receipt[], commit: string, delivery: readonly Delivered[] = []): SplitReceipts {
  const delivered = (r: Receipt): string => {
    const found = delivery.find((d) => d.root === r.root);
    return found === undefined ? commit : (found.commit ?? "");
  };
  const own = latestPerGate(receipts.filter((r) => r.review === null && r.commit === delivered(r)));
  const reviews = receipts.filter((r) => r.review !== null && r.gate === "review");
  const current = reviews.filter((r) => r.commit === commit).at(-1);
  const shown = current ?? reviews.at(-1);
  const consults = receipts.filter((r) => r.review !== null && r.gate !== "review");
  return { own, review: shown, reviewIsCurrent: current !== undefined, earlierReviews: reviews.filter((r) => r !== shown).reverse(), consults };
}

export type GoalChange = { goals: Goal[]; refresh: boolean };

function blank(id: string, projectId: string, brief: string): Goal {
  return {
    id, project_id: projectId, brief, state: "planning", branch: "", problem: "", note: "", answer: "", answered: false, plan: { rationale: "", items: [] }, tasks: [],
    total: 0, merged: 0, cancelled: 0, landings: [], published: false, folder_roots: [], plan_wait: "", auto_approval: noAutoApproval,
  };
}

export const noAutoApproval: Goal["auto_approval"] = { checked: false, reason: "", held_until: null, approved_by: "", note: "" };

function withGoal(goals: Goal[], id: string, change: (goal: Goal) => Goal): GoalChange {
  const index = goals.findIndex((goal) => goal.id === id);
  if (index < 0) return { goals, refresh: true };
  return { goals: goals.map((goal, i) => (i === index ? change(goal) : goal)), refresh: false };
}

function kindOf(text: string | undefined): TaskKind {
  return text === "document" || text === "research" ? text : "code";
}

export function applyGoalEvent(goals: Goal[], event: AnyEvent): GoalChange {
  switch (event.type) {
    case "goal.submitted":
      if (goals.some((goal) => goal.id === event.data.goal_id)) return { goals, refresh: false };
      return { goals: [...goals, blank(event.data.goal_id, event.data.project_id, event.data.brief)], refresh: false };
    case "goal.plan_proposed": {
      const titles = new Map(event.data.plan.items.map((item) => [item.key, item.contract.title]));
      const items = event.data.plan.items.map((item) => ({
        key: item.key, title: item.contract.title, objective: item.contract.objective, criteria: item.contract.criteria, constraints: item.contract.constraints,
        scope: item.contract.scope, size: item.size, role: item.role, kind: kindOf(item.kind), depends_on: item.depends_on.map((key) => titles.get(key) ?? key), depends_on_keys: item.depends_on, task_id: "", review: item.review,
      }));
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, state: "proposed", problem: "", note: "", plan: { rationale: event.data.plan.rationale, items }, auto_approval: noAutoApproval }));
    }
    case "goal.auto_approval_held": {
      const until = event.data.until;
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, auto_approval: { ...(goal.auto_approval ?? noAutoApproval), checked: true, reason: "", held_until: until } }));
    }
    case "goal.auto_approval_stopped":
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, auto_approval: { ...(goal.auto_approval ?? noAutoApproval), held_until: null } }));
    case "goal.amendment_proposed": {
      const a = event.data.amendment;
      return withGoal(goals, event.data.goal_id, (goal) => ({
        ...goal,
        amendment: {
          reason: a.reason, brief: a.brief,
          added: a.add.map((item) => ({
            key: item.key, title: item.contract.title, objective: item.contract.objective, criteria: item.contract.criteria, constraints: item.contract.constraints,
            scope: item.contract.scope, size: item.size, role: item.role, kind: kindOf(item.kind), depends_on: item.depends_on, depends_on_keys: item.depends_on, task_id: "", review: item.review,
          })),
          dropped: a.drop.map((key) => {
            const item = goal.plan.items.find((candidate) => candidate.key === key);
            return { key, title: item?.title ?? key, task_id: item?.task_id ?? "" };
          }),
        },
        auto_approval: { ...(goal.auto_approval ?? noAutoApproval), held_until: null },
      }));
    }
    case "goal.amendment_rejected":
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, amendment: null, auto_approval: { ...(goal.auto_approval ?? noAutoApproval), held_until: null } }));
    case "goal.amended": {
      const applied = (event.data.amendment.add ?? []).map((item) => item.key).join();
      const change = withGoal(goals, event.data.goal_id, (goal) =>
        goal.amendment?.reason === event.data.amendment.reason && goal.amendment.added.map((item) => item.key).join() === applied ? { ...goal, amendment: null, auto_approval: { ...(goal.auto_approval ?? noAutoApproval), held_until: null } } : goal,
      );
      return { goals: change.goals, refresh: true };
    }
    case "goal.plan_failed":
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, problem: event.data.problem }));
    case "goal.replied":
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, answer: event.data.answer, answered: true }));
    case "goal.replanning":
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, problem: "", answered: false }));
    case "goal.plan_sent_back":
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, state: "planning", problem: "", note: event.data.note }));
    case "goal.approved":
      return withGoal(goals, event.data.goal_id, (goal) => {
        const ids = event.data.task_ids;
        const tasks: GoalTask[] = goal.plan.items.map((item, i) => ({ task_id: ids[i] ?? "", key: item.key, title: item.title, state: "ready", persona_id: "", kind: item.kind, attempts: 0, attention: "" }));
        const by = event.data.approved_by === "engine" ? "engine" : "owner";
        const auto = { ...(goal.auto_approval ?? noAutoApproval), held_until: null, approved_by: by, note: event.data.note } as const;
        return { ...goal, state: "running", tasks, total: tasks.length, plan: { ...goal.plan, items: goal.plan.items.map((item, i) => ({ ...item, task_id: ids[i] ?? "" })) }, auto_approval: auto };
      });
    case "goal.ready":
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, state: "ready_to_ship" }));
    case "goal.shipped":
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, state: "shipped", landings: event.data.landings }));
    case "goal.delivered":
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, landings: event.data.landings }));
    case "goal.published":
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, state: "shipped", published: true }));
    case "goal.cancelled":
      return withGoal(goals, event.data.goal_id, (goal) => ({ ...goal, state: "cancelled" }));
    default:
      return { goals, refresh: false };
  }
}

export function goalIdOf(event: AnyEvent, taskGoal: (taskId: string) => string): string {
  if (event.type.startsWith("goal.")) return (event.data as { goal_id: string }).goal_id;
  if (event.type === "task.goal_created" || event.type === "task.merged" || event.type === "task.published") return (event.data as { goal_id: string }).goal_id;
  if (event.type.startsWith("task.") || event.type === "receipt.recorded") return taskGoal((event.data as { task_id: string }).task_id);
  return "";
}

export function taskButton(verb: string, task: { id: string; title: string }): { id: string; aria: string } {
  const slug = verb.toLowerCase().replace(/[^a-z0-9]+/g, "-");
  return { id: `${slug}-${task.id}`, aria: `${verb}: ${task.title}` };
}

export const hasEarlierAnswer = (goal: Pick<Goal, "state" | "answer" | "answered">): boolean => goal.answer !== "" && !goal.answered && goal.state !== "cancelled";
