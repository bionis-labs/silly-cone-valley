import type { Goal, GoalSuggestion, Project, Sent, Thread, ThreadItem } from "./api.ts";
import { kindsOfRole } from "./kindroles.ts";
import type { AnyEvent, EventType } from "./events.ts";
import { goalIdOf } from "./goalmodel.ts";

export type Planning = { title: string; text: string } | null;

export function planningNote(goal: Goal, host: string): Planning {
  if (goal.state !== "planning" || goal.problem !== "") return null;
  if (goal.plan_wait === "answer") return { title: `${host} is waiting for your answer`, text: `${host} asked you a question about this goal. Planning starts again when you answer it.` };
  const waits: Record<string, string> = {
    persona_busy: `${host} is busy with another run. Planning starts when that run ends.`,
    slots_full: "Every run slot is in use. Planning starts when one frees up.",
    lane_paused: "Runs are paused, so planning has not started. It starts when runs resume.",
    runtime_unusable: "Claude Code cannot be used, so planning has not started. Fix it on the Floor and planning starts by itself.",
  };
  const waiting = waits[goal.plan_wait];
  if (waiting) return { title: `${host} has not started planning`, text: waiting };
  return { title: `${host} is planning`, text: "Reading your goal and a summary of the repository, then proposing tasks. This usually takes a minute." };
}

export function newConversationWarning(role: string): string {
  if (role === "host") return "A new conversation forgets this talk and starts fresh. Every goal and its tasks stay.";
  return "A new conversation forgets what this persona remembers and starts fresh. Finished work and its records stay.";
}

export function sendHint(thread: Thread, runtimeBlocked = false): string {
  if (runtimeBlocked && !thread.live) return "Claude Code cannot be used right now. Your message waits and is sent once it works again. Fix it on the Floor.";
  if (thread.live && !thread.takes_messages) return "It cannot take a message right now. Your message waits and is delivered as soon as it can take one.";
  if (thread.live && !thread.chat) return "It is working on a task. Your message goes into that run, and it reads it at its next step, unless it hands its work in first.";
  if (thread.live && thread.turn_running) return "It is answering now. Your message goes into that turn, and it reads it at its next step.";
  return "";
}

export function sentText(sent: Sent, who: string, intoTask = false): string {
  if (sent.queued) return `Queued. ${who} gets your message as soon as they can take it.`;
  if (sent.during_turn && intoTask) return `Sent to ${who} while it works on its task. It reads your message at its next step, unless it hands its work in first.`;
  if (sent.during_turn) return `Sent to ${who} while it works. It reads your message at its next step.`;
  return `Sent to ${who}.`;
}

export function threadSignature(thread: Thread, who: string, hostName: string): string {
  return JSON.stringify([thread.items, who, hostName]);
}

export function controlsKey(thread: Pick<Thread, "role"> | null, confirming: boolean): string {
  return thread === null ? "" : `${confirming}|${thread.role}`;
}

export function suggestionsKey(suggestions: GoalSuggestion[], projects: Project[], answering: string, who: string, allowed: { accept: boolean; dismiss: boolean }): string {
  return JSON.stringify([suggestions, projects, answering, who, allowed]);
}

export function contextParts(thread: Pick<Thread, "context_tokens" | "context_window">, format: (n: number) => string): { count: string; rest: string } {
  if (thread.context_tokens === 0) return { count: "", rest: "No turns yet" };
  if (thread.context_window > 0) return { count: `${format(thread.context_tokens)} of ${format(thread.context_window)}`, rest: " before it compacts" };
  return { count: format(thread.context_tokens), rest: " so far, compacted by the CLI when it gets long" };
}

export function contextText(thread: Pick<Thread, "context_tokens" | "context_window">, format: (n: number) => string): string {
  const { count, rest } = contextParts(thread, format);
  return count + rest;
}

export function compactionText(result: string): string {
  return result === "done" ? "The conversation was compacted to keep going." : "Compacting did not work this time. The conversation goes on as it was.";
}

export type ThreadScope = {
  personaId: string;
  role: string;
  personaOfRun: (runId: string) => string;
  personaOfTask: (taskId: string) => string;
  goalOfTask: (taskId: string) => string;
  inRoom: (roomId: string) => boolean;
};

const runEventsOfAThread = new Set<EventType>([
  "run.started", "run.init.validated", "run.message", "run.turn.completed", "run.compacted", "run.turn.interrupted", "run.interrupted", "run.hibernated", "run.resumed", "run.ended",
]);

function aboutTasks(type: EventType): boolean {
  return type.startsWith("task.") || type === "receipt.recorded";
}

const roomEventsOfAThread = new Set<EventType>(["room.decided", "room.escalated", "room.closed"]);

export function eventTouchesOwnTalk(event: AnyEvent, scope: ThreadScope): boolean {
  const { data } = event;
  if (event.type.startsWith("persona.")) return "persona_id" in data && data.persona_id === scope.personaId;
  if (runEventsOfAThread.has(event.type)) return ("persona_id" in data ? data.persona_id : "run_id" in data ? scope.personaOfRun(data.run_id) : "") === scope.personaId;
  return false;
}

export function eventTouchesThread(event: AnyEvent, scope: ThreadScope): boolean {
  const { data } = event;
  if (event.type === "share.added") return event.data.persona_id === scope.personaId;
  if (event.type === "share.removed") return true;
  if (event.type === "room.opened") return event.data.parties.includes(scope.personaId) || event.data.moderator === scope.personaId;
  if (roomEventsOfAThread.has(event.type)) return scope.inRoom((data as { room_id: string }).room_id);
  if (event.type.startsWith("persona.") || runEventsOfAThread.has(event.type)) return eventTouchesOwnTalk(event, scope);
  switch (scope.role) {
    case "host":
      return goalIdOf(event, scope.goalOfTask) !== "";
    case "reviewer":
      return aboutTasks(event.type);
    default:
      return kindsOfRole(scope.role).length > 0 && aboutTasks(event.type) && (("persona_id" in data && data.persona_id === scope.personaId) || ("task_id" in data && scope.personaOfTask(data.task_id) === scope.personaId));
  }
}

export function replyTextOf(item: ThreadItem): string | null {
  return item.kind === "persona" && item.text.trim() !== "" ? item.text : null;
}

export const showOlderLabel = "Show older conversation";

export type ConversationHistory = Map<string, ThreadItem>;

export function itemKey(item: ThreadItem): string {
  if (item.kind === "goal") return `goal:${item.goal.id}`;
  if (item.kind === "task") return `task:${item.task.id}`;
  if (item.kind === "room") return `room:${item.room.id}`;
  if (item.kind === "ask") return `ask:${item.ask.id}`;
  if (item.kind === "share") return `share:${(item.share as { id?: string } | null)?.id ?? item.seq}`;
  if (item.kind === "queued") return `queued:${item.message_id}`;
  return `${item.kind}:${item.run_id}:${item.seq}`;
}

export function remember(history: ConversationHistory, items: ThreadItem[]): number {
  let added = 0;
  for (const item of items) {
    if (item.kind === "queued") continue;
    if (!history.has(itemKey(item))) added++;
    history.set(itemKey(item), item);
  }
  return added;
}

export function forgetGone(history: ConversationHistory, newest: ThreadItem[], from?: number) {
  const shown = newest.filter((item) => item.kind !== "queued");
  if (from === undefined && shown.length === 0) return;
  const floor = from ?? Math.min(...shown.map((item) => item.seq));
  const keys = new Set(shown.map(itemKey));
  for (const [key, item] of history) {
    if ((item.kind === "goal" || item.kind === "task" || item.kind === "room" || item.kind === "ask" || item.kind === "share") && item.seq >= floor && !keys.has(key)) history.delete(key);
  }
}

export function conversationOf(history: ConversationHistory, newest: ThreadItem[], from = 0): ThreadItem[] {
  const told = [...history.values()].filter((item) => item.seq > from).sort((a, b) => a.seq - b.seq);
  return [...told, ...newest.filter((item) => item.kind === "queued")];
}

export function olderText(count: number): string {
  return count === 0 ? "There is nothing older." : count === 1 ? "Showed 1 older item." : `Showed ${count} older items.`;
}
