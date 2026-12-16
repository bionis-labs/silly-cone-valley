import type { Goal, TaskKind, TaskState } from "./api.ts";
import { EXIT_ID, type Item } from "./dungeonlayout.ts";
import { countText, goalTaskStateLabel, hasRepositoryWork } from "./goalmodel.ts";

export type RoomState =
  | "undiscovered" | "waiting" | "ready" | "working" | "checking" | "sent_back" | "needs_you" | "frozen" | "cleared" | "cancelled"
  | "closed" | "open" | "done";

export type RoomView = { id: string; title: string; kind: TaskKind | "exit"; state: RoomState; label: string; personId: string; person: string; taskId: string; warRoom?: boolean };
export type DungeonInput = { items: Item[]; views: RoomView[]; publishes: boolean; planned: boolean; summary: string; replay?: boolean };
export type RoomTask = { state: TaskState; persona_id: string; attention: string; waiting_needs_you: boolean };

const wordsOf: Record<RoomState, string> = {
  undiscovered: "Not started",
  waiting: "Waiting for another task",
  ready: "Ready to start",
  working: "Working",
  checking: "Being checked",
  sent_back: "Sent back for changes",
  needs_you: "Needs you",
  frozen: "Frozen",
  cleared: "Done",
  cancelled: "Cancelled",
  closed: "Closed",
  open: "Open, waiting for you",
  done: "Done",
};

const kindWords: Record<TaskKind | "exit", string> = { code: "Code task", document: "Document task", research: "Research task", exit: "" };

export const endsPublished = (tasks: { kind?: TaskKind; state: string }[], roots: readonly { kind: string }[]): boolean =>
  (roots.length > 0 && roots.every((root) => root.kind === "folder")) || (tasks.length > 0 && !hasRepositoryWork(tasks));

const isCleared = (state: RoomState): boolean => state === "cleared";

function taskStateOf(task: RoomTask | undefined): RoomState {
  if (task === undefined) return "undiscovered";
  if (task.state === "cancelled") return "cancelled";
  if (task.state === "verified" || task.state === "done") return "cleared";
  if (task.state === "frozen" || task.attention === "frozen") return "frozen";
  if (task.attention === "blocked" || task.attention === "stalled" || task.waiting_needs_you) return "needs_you";
  if (task.state === "changes_requested") return "sent_back";
  if (task.state === "verifying") return "checking";
  if (task.state === "active") return "working";
  return task.state === "ready" ? "ready" : "waiting";
}

function exitStateOf(goal: Pick<Goal, "state">): RoomState {
  if (goal.state === "ready_to_ship") return "open";
  if (goal.state === "shipped") return "done";
  return goal.state === "running" || goal.state === "cancelled" ? "closed" : "undiscovered";
}

export function dungeonOf(
  goal: Pick<Goal, "state" | "plan" | "published" | "folder_roots" | "tasks">,
  taskOf: (taskId: string) => RoomTask | undefined,
  nameOf: (personaId: string) => string,
  publishes: boolean,
): DungeonInput {
  const items = goal.plan.items.map((item) => ({ id: item.key, deps: item.depends_on_keys }));
  const planned = goal.plan.items.length > 0;
  const settled = new Map<string, RoomState>();
  const views = goal.plan.items.map((item): RoomView => {
    const taskId = item.task_id || (goal.tasks.find((task) => task.key === item.key)?.task_id ?? "");
    const task = taskId === "" ? undefined : taskOf(taskId);
    const state = taskStateOf(task);
    settled.set(item.key, state);
    return { id: item.key, title: item.title, kind: item.kind, state, label: task !== undefined && isCleared(state) ? goalTaskStateLabel({ state: task.state, kind: item.kind }) : wordsOf[state], personId: state === "working" && task ? task.persona_id : "", person: "", taskId };
  });
  for (const view of views) {
    const item = goal.plan.items.find((candidate) => candidate.key === view.id)!;
    if (view.state === "ready" && item.depends_on_keys.some((key) => !isCleared(settled.get(key) ?? "cleared"))) {
      view.state = "waiting";
      view.label = wordsOf.waiting;
    }
    if (view.personId !== "") view.person = nameOf(view.personId);
  }
  const exit = exitStateOf(goal);
  const verb = publishes ? "Publish" : "Push";
  const doneWord = !publishes ? "Pushed" : goal.folder_roots.length > 0 ? "Done" : "Published";
  const exitView: RoomView = {
    id: EXIT_ID,
    title: exit === "done" ? doneWord : verb,
    kind: "exit",
    state: exit,
    label: exit === "closed" ? "Closed while the goal runs" : exit === "open" ? `Open, waiting for you to ${publishes ? "publish" : "push"}` : exit === "done" ? doneWord : "The plan is not made yet",
    personId: "",
    person: "",
    taskId: "",
  };
  const input = (list: RoomView[], structure: Item[]): DungeonInput => {
    const shown = { items: structure, views: list, publishes, planned };
    return { ...shown, summary: summaryOf(shown, goal.state) };
  };
  if (planned) return input([...views, exitView], items);
  const stand: RoomView[] = [1, 2, 3].map((n) => ({ id: `plan-${n}`, title: "Not planned yet", kind: "code", state: "undiscovered", label: wordsOf.undiscovered, personId: "", person: "", taskId: "" }));
  return input([...stand, exitView], stand.map((view, at) => ({ id: view.id, deps: at === 0 ? [] : [stand[at - 1].id] })));
}

export const kindOf = (view: RoomView): string => kindWords[view.kind];

export function roomLabel(view: RoomView): string {
  const parts = [view.title, kindOf(view), view.label, view.person === "" ? "" : `${view.person} is working on it`, view.warRoom === true ? "A war room is open" : ""];
  return parts.filter((part) => part !== "").join(", ");
}

export function summaryOf(input: Pick<DungeonInput, "views" | "publishes" | "planned">, goalState: Goal["state"]): string {
  const tasks = input.views.filter((view) => view.kind !== "exit");
  const exit = input.views.find((view) => view.kind === "exit")!;
  const count = (...states: RoomState[]) => tasks.filter((view) => states.includes(view.state)).length;
  const parts: [number, string][] = [
    [count("cleared"), "cleared"],
    [count("working"), "working"],
    [count("checking"), "being checked"],
    [count("needs_you"), "needing you"],
    [count("sent_back"), "sent back"],
    [count("frozen"), "frozen"],
    [count("ready"), "ready to start"],
    [count("waiting"), "waiting"],
    [count("cancelled"), "cancelled"],
  ];
  const noun = input.publishes ? "publish" : "push";
  const end = exit.state === "open" ? `${noun} open, waiting for you` : exit.state === "done" ? exit.title.toLowerCase() : exit.state === "undiscovered" ? "" : `${noun} closed`;
  if (!input.planned || goalState === "planning") return "Map of the plan: the host is still planning, so the rooms are not drawn yet.";
  const states = parts.filter(([n]) => n > 0).map(([n, word]) => `${n} ${word}`);
  if (goalState === "proposed") return `Map of ${countText(tasks.length, "task", "tasks")}: the plan is not approved yet, nothing has started.`;
  return `Map of ${countText(tasks.length, "task", "tasks")}: ${[...states, end].filter((part) => part !== "").join(", ")}`;
}
