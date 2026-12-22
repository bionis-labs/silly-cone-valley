import type { Approval, Goal, GoalSuggestion, HireNeed, NoteProposal, Room, Run, SuggestionWaiting, Task } from "./api.ts";
import { askLabel, type Ask } from "./askmodel.ts";
import type { Confirmation } from "./confirmmodel.ts";
import { visible, askTitle } from "./format.ts";
import { goalTitle } from "./goalmodel.ts";
import { hireTitle } from "./hiremodel.ts";
import { needKeyOf, taskNeedKey } from "./notifymodel.ts";
import { titleOf } from "./proposalsmodel.ts";

export const goalLabel = (goal: Pick<Goal, "brief">): string => goalTitle(goal.brief);

export const roomLabel = (room: Pick<Room, "topic">): string => room.topic;

export function taskLabel(task: Pick<Task, "id" | "title" | "attempts" | "attention" | "waiting_needs_you">, rooms: readonly Room[]): string {
  const key = taskNeedKey(task, rooms);
  const room = rooms.find((candidate) => needKeyOf.room(candidate.id) === key);
  return room === undefined ? task.title : `${task.title}, war room: ${room.topic}`;
}

export const hireLabel = hireTitle;

export const suggestionLabel = (suggestion: Pick<GoalSuggestion, "brief">): string => goalTitle(suggestion.brief);

export const noteLabel = titleOf;

export const approvalLabel = (name: string, approval: Pick<Approval, "tool" | "input">): string => askTitle(name, approval.tool, approval.input);

export const confirmationLabel = (confirmation: Pick<Confirmation, "text">): string => visible(confirmation.text).split("\n")[0];

export type LabelLists = {
  cards: { run: Run; approval: Approval }[];
  confirmations: Confirmation[];
  asks: Ask[];
  goals: { goal: Goal }[];
  tasks: Task[];
  rooms: Room[];
  hires: HireNeed[];
  suggestions: SuggestionWaiting[];
  notes: NoteProposal[];
  nameOf: (personaId: string) => string;
  taskById: (taskId: string) => Task | undefined;
};

export function labelOfKey(key: string, lists: LabelLists): string | undefined {
  const colon = key.indexOf(":");
  const kind = key.slice(0, colon);
  const rest = key.slice(colon + 1);
  const id = kind === "goal" ? rest.slice(0, rest.lastIndexOf(":")) : rest;
  if (kind === "approval") {
    const card = lists.cards.find(({ approval }) => approval.id === id);
    return card === undefined ? undefined : approvalLabel(lists.nameOf(card.run.persona_id), card.approval);
  }
  if (kind === "confirmation") {
    const confirmation = lists.confirmations.find((candidate) => candidate.id === id);
    return confirmation === undefined ? undefined : confirmationLabel(confirmation);
  }
  if (kind === "ask") {
    const ask = lists.asks.find((candidate) => candidate.id === id);
    return ask === undefined ? undefined : askLabel(ask, lists.nameOf(ask.personaId), lists.taskById(ask.taskId)?.title ?? "");
  }
  if (kind === "goal") {
    const entry = lists.goals.find(({ goal }) => goal.id === id);
    return entry === undefined ? undefined : goalLabel(entry.goal);
  }
  if (kind === "task") {
    const task = lists.tasks.find((candidate) => candidate.id === id);
    return task === undefined ? undefined : taskLabel(task, lists.rooms);
  }
  if (kind === "room") {
    const room = lists.rooms.find((candidate) => candidate.id === id);
    if (room === undefined) return undefined;
    const task = lists.taskById(room.task_id);
    return task !== undefined && taskNeedKey(task, lists.rooms) === key ? taskLabel(task, lists.rooms) : roomLabel(room);
  }
  if (kind === "hire") return hireLabel(id);
  if (kind === "suggestion") {
    const entry = lists.suggestions.find(({ suggestion }) => suggestion.id === id);
    return entry === undefined ? undefined : suggestionLabel(entry.suggestion);
  }
  if (kind === "note") {
    const proposal = lists.notes.find((candidate) => candidate.id === id);
    return proposal === undefined ? undefined : noteLabel(proposal);
  }
  return undefined;
}
