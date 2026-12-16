import type { Persona, Task, TaskKind, TaskSize, WorkType } from "./api.ts";
import { tasksNeedingYou } from "./goalmodel.ts";
import { consultTitle, levelOf, levelWord } from "./reviewmodel.ts";

export type Stage = "plan" | "ready" | "working" | "checking" | "changes" | "push" | "done" | "off";

export const stages: { id: Stage; title: string; empty: string }[] = [
  { id: "plan", title: "Planning", empty: "Drafts wait here until you make them ready." },
  { id: "ready", title: "Ready", empty: "Tasks ready to hand to a persona." },
  { id: "working", title: "Working", empty: "No task here is being worked on." },
  { id: "checking", title: "Checking", empty: "No task here is being checked." },
  { id: "changes", title: "Needs changes", empty: "No task here failed its checks." },
  { id: "push", title: "Ready to push", empty: "No task here is waiting for your approval." },
  { id: "done", title: "Done", empty: "Pushed tasks appear here." },
];

export function stageOf(task: Task): Stage {
  switch (task.state) {
    case "draft":
      return "plan";
    case "ready":
      return "ready";
    case "active":
      return "working";
    case "verifying":
      return "checking";
    case "changes_requested":
      return "changes";
    case "verified":
      return "push";
    case "done":
      return "done";
    default:
      return "off";
  }
}

export function groupByStage(tasks: Task[]): Record<Stage, Task[]> {
  const groups: Record<Stage, Task[]> = { plan: [], ready: [], working: [], checking: [], changes: [], push: [], done: [], off: [] };
  for (const task of tasks) groups[stageOf(task)].push(task);
  return groups;
}

export type Move = "ready" | "edit" | "start" | "defer" | "undefer" | "unfreeze" | "cancel" | "approve";

const cancellable = new Set<Task["state"]>(["draft", "ready", "verifying", "changes_requested", "verified", "frozen", "deferred"]);

export function legalMoves(task: Task): ReadonlySet<Move> {
  const moves = new Set<Move>();
  if (task.state === "draft" && task.objective.trim() !== "" && task.criteria.length > 0) moves.add("ready");
  if (task.state === "draft" || task.state === "ready") moves.add("edit");
  if (task.state === "ready" || task.state === "changes_requested") moves.add("start");
  if (task.state === "ready") moves.add("defer");
  if (task.state === "deferred") moves.add("undefer");
  if (task.state === "frozen") moves.add("unfreeze");
  if (cancellable.has(task.state)) moves.add("cancel");
  if (task.state === "verified" && task.goal_id === "") moves.add("approve");
  return moves;
}

export type Destination = Exclude<Stage, "off" | "plan"> | "deferred" | "cancelled";

export type Moving = Exclude<Move, "edit">;

export type MoveTarget = { to: Destination; label: string; move: Moving };

export const offGroup = "off-board";

export type Offer = "deferred" | "cancelled";

export const isOffer = (stage: string): stage is Offer => stage === "deferred" || stage === "cancelled";

export const offersFor = (task: Task): Offer[] => moveTargets(task).flatMap((target) => (isOffer(target.to) ? [target.to] : []));

export type BlockedTarget = { stage: Stage; label: string; reason: string };

const destinations: Record<Moving, Destination> = { ready: "ready", undefer: "ready", unfreeze: "ready", start: "working", approve: "done", defer: "deferred", cancel: "cancelled" };

const destinationOrder: Destination[] = ["ready", "working", "done", "deferred", "cancelled"];

export const stageTitle = (stage: Stage): string => stages.find((candidate) => candidate.id === stage)?.title ?? "Off the board";

export const destinationLabel = (to: Destination): string => (to === "deferred" ? "Deferred" : to === "cancelled" ? "Cancelled" : stageTitle(to));

export function moveTargets(task: Task): MoveTarget[] {
  const targets: MoveTarget[] = [];
  for (const move of legalMoves(task)) {
    if (move === "edit") continue;
    const to = destinations[move];
    targets.push({ to, label: destinationLabel(to), move });
  }
  return targets.sort((a, b) => destinationOrder.indexOf(a.to) - destinationOrder.indexOf(b.to));
}

function reasonFor(task: Task, stage: Stage): string {
  if (task.state === "done") return "It is pushed. A done task stays done.";
  switch (stage) {
    case "plan":
      return "A task can't go back to a draft.";
    case "ready":
      if (task.state === "draft") return "Add what should be true and a criterion first.";
      if (task.state === "active") return "Stop it on its page to make it ready again.";
      if (task.state === "cancelled") return "A cancelled task can't be brought back.";
      return "Ready is for tasks nobody has started.";
    case "working":
      if (task.state === "draft") return "Make it ready first.";
      if (task.state === "deferred") return "Bring it back first.";
      if (task.state === "frozen") return "Unfreeze it first.";
      if (task.state === "cancelled") return "A cancelled task can't be brought back.";
      return "Its work is already handed in.";
    case "checking":
      return "Checks start when a persona hands in work.";
    case "changes":
      return "Only a failed check or review sends a task back.";
    case "push":
      return "A task gets here when every check passes.";
    case "done":
      if (task.state === "cancelled") return "A cancelled task can't be brought back.";
      return task.goal_id === "" ? "It needs your approval to push, after every check passes." : "It needs a merge into the goal.";
    default:
      return "";
  }
}

export function blockedTargets(task: Task): BlockedTarget[] {
  const open = new Set<string>(moveTargets(task).map((target) => target.to));
  return stages.filter((stage) => stage.id !== stageOf(task) && !open.has(stage.id)).map((stage) => ({ stage: stage.id, label: stage.title, reason: reasonFor(task, stage.id) }));
}

export type StartChoice = { persona: Persona; busy: boolean };

export function startChoices(task: Task, roster: Persona[], busy: (personaId: string) => boolean): StartChoice[] {
  const role = task.role === "" ? "builder" : task.role;
  return roster.filter((persona) => persona.role === role).map((persona) => ({ persona, busy: busy(persona.id) }));
}

export const workTypes: { id: WorkType; label: string }[] = [
  { id: "feature", label: "Feature" },
  { id: "fix", label: "Fix" },
  { id: "refactor", label: "Refactor" },
  { id: "tests", label: "Tests" },
  { id: "chore", label: "Chore" },
  { id: "spike", label: "Spike" },
];

export const taskSizes: TaskSize[] = ["S", "M", "L", "XL"];

export const workTypeLabel = (id: string): string => workTypes.find((type) => type.id === id)?.label ?? "";

export type BoardFilters = { project: string; goal: string; persona: string; kind: "" | TaskKind; workType: "" | WorkType; owner: string; size: "" | TaskSize; needsYou: boolean; group: "none" | "project"; goals: "list" | "board" };

export const noFilters: BoardFilters = { project: "", goal: "", persona: "", kind: "", workType: "", owner: "", size: "", needsYou: false, group: "none", goals: "list" };

const filterKinds: TaskKind[] = ["code", "document", "research"];

export function filtersToQuery(filters: BoardFilters): string {
  const params = new URLSearchParams();
  for (const [key, value] of [["project", filters.project], ["goal", filters.goal], ["persona", filters.persona], ["kind", filters.kind], ["type", filters.workType], ["owner", filters.owner], ["size", filters.size]] as const) {
    if (value !== "") params.set(key, value);
  }
  if (filters.needsYou) params.set("needs", "1");
  if (filters.group === "project") params.set("group", "project");
  if (filters.goals === "board") params.set("goals", "board");
  return params.toString();
}

export function filtersFromQuery(params: URLSearchParams): BoardFilters {
  const kind = params.get("kind") ?? "";
  const workType = params.get("type") ?? "";
  const size = params.get("size") ?? "";
  return {
    project: params.get("project") ?? "",
    goal: params.get("goal") ?? "",
    persona: params.get("persona") ?? "",
    kind: filterKinds.find((known) => known === kind) ?? "",
    workType: workTypes.find((known) => known.id === workType)?.id ?? "",
    owner: params.get("owner") ?? "",
    size: taskSizes.find((known) => known === size) ?? "",
    needsYou: params.get("needs") === "1",
    group: params.get("group") === "project" ? "project" : "none",
    goals: params.get("goals") === "board" ? "board" : "list",
  };
}

export const filterCount = (filters: BoardFilters): number =>
  [filters.project, filters.goal, filters.persona, filters.kind, filters.workType, filters.owner, filters.size].filter((value) => value !== "").length + (filters.needsYou ? 1 : 0);

export const isFiltering = (filters: BoardFilters): boolean =>
  filters.project !== "" || filters.goal !== "" || filters.persona !== "" || filters.kind !== "" || filters.workType !== "" || filters.owner !== "" || filters.size !== "" || filters.needsYou;

export function matches(task: Task, filters: BoardFilters): boolean {
  if (filters.project !== "" && task.project_id !== filters.project) return false;
  if (filters.goal !== "" && task.goal_id !== filters.goal) return false;
  if (filters.persona !== "" && task.persona_id !== filters.persona) return false;
  if (filters.kind !== "" && (task.kind || "code") !== filters.kind) return false;
  if (filters.workType !== "" && task.work_type !== filters.workType) return false;
  if (filters.owner !== "" && task.owner !== filters.owner) return false;
  if (filters.size !== "" && task.size !== filters.size) return false;
  return !filters.needsYou || tasksNeedingYou([task]).length === 1;
}

export const applyFilters = (tasks: Task[], filters: BoardFilters): Task[] => tasks.filter((task) => matches(task, filters));

export const needsYouCount = (tasks: Task[], filters: BoardFilters): number => applyFilters(tasks, { ...filters, needsYou: true }).length;

export function goalsOnTasks(tasks: Task[], chosen: string): string[] {
  return [...new Set([...tasks.map((task) => task.goal_id), chosen])].filter((id) => id !== "");
}

export function personasOnTasks(tasks: Task[], chosen: string): string[] {
  return [...new Set([...tasks.map((task) => task.persona_id), chosen])].filter((id) => id !== "");
}

export function ownersOnTasks(tasks: Task[], chosen: string): string[] {
  return [...new Set([...tasks.map((task) => task.owner ?? ""), chosen])].filter((id) => id !== "");
}

export type ProjectColumn = { projectId: string; tasks: Task[] };

export function groupByProject(tasks: Task[], projectIds: string[]): ProjectColumn[] {
  const order = [...new Set([...projectIds, ...tasks.map((task) => task.project_id)])];
  return order.map((projectId) => ({ projectId, tasks: tasks.filter((task) => task.project_id === projectId) })).filter((column) => column.tasks.length > 0);
}

export type OffBoard = { deferred: Task[]; frozen: Task[]; cancelled: Task[]; all: Task[] };

export function offBoardOf(tasks: Task[]): OffBoard {
  const deferred = tasks.filter((task) => task.state === "deferred");
  const frozen = tasks.filter((task) => task.state === "frozen");
  const cancelled = tasks.filter((task) => task.state === "cancelled");
  return { deferred, frozen, cancelled, all: [...deferred, ...frozen, ...cancelled] };
}

export type Fact = { text: string; tone: string };

const checked = new Set<Task["state"]>(["verifying", "changes_requested", "verified", "done"]);

export function checkFact(task: Task): Fact | null {
  if (!checked.has(task.state) || task.criteria.length === 0 || task.checklist.length === 0) return null;
  const met = task.checklist.filter((entry) => entry.met).length;
  const settled = task.state === "verified" || task.state === "done";
  return { text: `${met} of ${task.criteria.length} criteria met`, tone: met < task.checklist.length ? "danger" : settled ? "ok" : "idle" };
}

export const sizeFact = (task: Task): Fact | null => (task.size === "" ? null : { text: `Size ${task.size}`, tone: "idle" });

export function reviewFacts(task: Pick<Task, "review">): Fact[] {
  const level = levelOf(task.review);
  const facts: Fact[] = level === "full" ? [] : [{ text: levelWord(level), tone: "idle" }];
  return [...facts, ...(task.review?.consults ?? []).map((consult) => ({ text: consultTitle(consult.role), tone: "idle" }))];
}

export const workTypeFact = (task: Task): Fact | null => {
  const label = workTypeLabel(task.work_type ?? "");
  return label === "" ? null : { text: `Type: ${label}`, tone: "idle" };
};

