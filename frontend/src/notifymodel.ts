import type { Lane, Room, Task } from "./api.ts";
import { blockedRuntimeNeed } from "./runtimemodel.ts";
import { needText } from "./askmodel.ts";
import { standalone, unconfirmedCards, type Confirmation } from "./confirmmodel.ts";
import type { Store } from "./store.ts";
import { hrefOf } from "./router.ts";

export const needKinds = ["approval", "ask", "plan", "ship", "task", "room", "hire", "lane", "github", "done", "brief", "suggestion", "note"] as const;
export type NeedKind = (typeof needKinds)[number];
export type Need = { key: string; kind: NeedKind; detail: string; href: string };
export type Notice = { title: string; body: string; href: string; keys?: string[] };
export type NotifyPrefs = { disabled: NeedKind[]; quiet: string };
export type Permission = "default" | "granted" | "denied" | "unsupported";
export type NotifySnapshot = NotifyPrefs & { kinds: string[] };

export const NOTIFY_GAP_MS = 10_000;

export const kindChoices: { kind: NeedKind; label: string }[] = [
  { kind: "approval", label: "Requests to approve" },
  { kind: "ask", label: "Questions and plans" },
  { kind: "plan", label: "Plans" },
  { kind: "ship", label: "Ready to push" },
  { kind: "task", label: "Tasks that need you" },
  { kind: "room", label: "War rooms" },
  { kind: "hire", label: "People to hire" },
  { kind: "lane", label: "Work on hold" },
  { kind: "github", label: "GitHub activity" },
  { kind: "done", label: "Goal updates" },
  { kind: "brief", label: "Morning brief" },
  { kind: "suggestion", label: "Suggested goals" },
  { kind: "note", label: "Notes to accept" },
];

const titles: Record<NeedKind, string> = {
  approval: "Needs your approval",
  ask: "A question for you",
  plan: "A plan needs you",
  ship: "Ready to push",
  task: "A task needs you",
  room: "War room escalated",
  hire: "Someone needs to be hired",
  lane: "Work is on hold",
  github: "GitHub activity",
  done: "Goal update",
  brief: "Morning brief",
  suggestion: "A suggested goal",
  note: "A note to accept",
};

const counts: Record<NeedKind, [string, string]> = {
  approval: ["request", "requests"],
  ask: ["question", "questions"],
  plan: ["plan", "plans"],
  ship: ["push", "pushes"],
  task: ["task", "tasks"],
  room: ["war room", "war rooms"],
  hire: ["hire", "hires"],
  lane: ["hold", "holds"],
  github: ["update", "updates"],
  done: ["goal update", "goal updates"],
  brief: ["morning brief", "morning briefs"],
  suggestion: ["suggested goal", "suggested goals"],
  note: ["note", "notes"],
};

type Source = Pick<Store, "openCards" | "openConfirmations" | "tasksWaiting" | "goalsWaiting" | "roomsWaiting" | "hiresWaiting" | "asksWaiting" | "suggestionsWaiting" | "notesWaiting" | "personaOf"> & {
  rooms: Room[] | null;
  desk: { lane: Lane } | null;
  blockedRuntimes?: string[];
};

const directionControls = /[\u200e\u200f\u061c\u2028\u2029\u202a-\u202e\u2066-\u2069]/g;

const warRoom = "A war room could not settle and is waiting for you.";

const escalatedRoomOf = (task: Pick<Task, "id" | "attempts" | "attention" | "waiting_needs_you">, rooms: readonly Room[]): Room | undefined =>
  task.attention === "" && task.waiting_needs_you ? rooms.find((candidate) => candidate.task_id === task.id && candidate.attempt === task.attempts && candidate.state === "escalated") : undefined;

export const needKeyOf = {
  approval: (approvalId: string): string => `approval:${approvalId}`,
  confirmation: (confirmationId: string): string => `confirmation:${confirmationId}`,
  ask: (askId: string): string => `ask:${askId}`,
  goal: (goalId: string, kind: string): string => `goal:${goalId}:${kind}`,
  task: (taskId: string): string => `task:${taskId}`,
  room: (roomId: string): string => `room:${roomId}`,
  hire: (role: string): string => `hire:${role}`,
  suggestion: (suggestionId: string): string => `suggestion:${suggestionId}`,
  note: (proposalId: string): string => `note:${proposalId}`,
};

export const taskNeedKey = (task: Pick<Task, "id" | "attempts" | "attention" | "waiting_needs_you">, rooms: readonly Room[]): string => {
  const room = escalatedRoomOf(task, rooms);
  return room === undefined ? needKeyOf.task(task.id) : needKeyOf.room(room.id);
};

export function confirmationNeedKey(confirmation: Confirmation, tasks: readonly Task[], rooms: readonly Room[]): string {
  if (standalone([confirmation]).length === 1) return needKeyOf.confirmation(confirmation.id);
  if (confirmation.command === "goal.ship" && confirmation.goalId !== "") return needKeyOf.goal(confirmation.goalId, "ship");
  if (confirmation.command === "task.approve" && confirmation.taskId !== "") {
    const task = tasks.find((candidate) => candidate.id === confirmation.taskId);
    return task === undefined ? needKeyOf.task(confirmation.taskId) : taskNeedKey(task, rooms);
  }
  return needKeyOf.confirmation(confirmation.id);
}

function taskDetail(task: { attention: string; waiting_needs_you: boolean }): string {
  if (task.attention === "blocked") return "A task is blocked.";
  if (task.attention === "frozen") return "A task was stopped and frozen.";
  if (task.attention === "stalled") return "A task has stalled.";
  return task.waiting_needs_you ? "A task is waiting for you." : "A task is ready for you to approve.";
}

export function needsOf(source: Source): Need[] {
  const needs: Need[] = [];
  const nameOf = (id: string) => [...(source.personaOf(id)?.name ?? "").replace(directionControls, "").trim()].slice(0, 40).join("");
  for (const { run, approval } of unconfirmedCards(source.openCards, source.openConfirmations)) {
    const name = nameOf(run.persona_id);
    needs.push({ key: needKeyOf.approval(approval.id), kind: "approval", detail: name === "" ? "A request is waiting for your approval." : `${name} is waiting for your approval.`, href: hrefOf.inbox });
  }
  for (const confirmation of standalone(source.openConfirmations)) {
    const name = nameOf(confirmation.personaId);
    needs.push({ key: needKeyOf.confirmation(confirmation.id), kind: "approval", detail: name === "" ? "A request waits for your confirmation." : `${name}'s push waits for your confirmation.`, href: hrefOf.inbox });
  }
  for (const ask of source.asksWaiting) needs.push({ key: needKeyOf.ask(ask.id), kind: "ask", detail: needText(ask, nameOf(ask.personaId) || "Someone"), href: `#/questions/${encodeURIComponent(ask.id)}` });
  for (const { goal, need } of source.goalsWaiting) {
    const href = hrefOf.goal(goal.id);
    if (need.kind === "answered") needs.push({ key: needKeyOf.goal(goal.id, need.kind), kind: "plan", detail: "The host answered a goal instead of planning it.", href });
    else if (need.kind === "plan_failed") needs.push({ key: needKeyOf.goal(goal.id, need.kind), kind: "plan", detail: "Planning a goal failed.", href });
    else if (need.kind === "plan") needs.push({ key: needKeyOf.goal(goal.id, need.kind), kind: "plan", detail: "A plan is ready for you to read.", href });
    else if (need.kind === "amendment") needs.push({ key: needKeyOf.goal(goal.id, need.kind), kind: "plan", detail: "A change to a running goal is ready for you to read.", href });
    else if (need.kind === "ship") needs.push({ key: needKeyOf.goal(goal.id, need.kind), kind: "ship", detail: "A goal is ready to push.", href });
    else if (need.kind === "cancel_open") needs.push({ key: needKeyOf.goal(goal.id, need.kind), kind: "task", detail: "A cancelled goal still has open tasks.", href });
  }
  for (const task of source.tasksWaiting) {
    const room = escalatedRoomOf(task, source.rooms ?? []);
    if (room !== undefined) needs.push({ key: needKeyOf.room(room.id), kind: "room", detail: warRoom, href: hrefOf.room(room.id) });
    else needs.push({ key: needKeyOf.task(task.id), kind: "task", detail: taskDetail(task), href: hrefOf.task(task.id) });
  }
  for (const room of source.roomsWaiting) needs.push({ key: needKeyOf.room(room.id), kind: "room", detail: warRoom, href: hrefOf.room(room.id) });
  for (const hire of source.hiresWaiting) needs.push({ key: needKeyOf.hire(hire.role), kind: "hire", detail: "Waiting tasks need someone to be hired.", href: hrefOf.inbox });
  for (const kind of source.blockedRuntimes ?? []) needs.push({ key: `runtime:${kind}`, kind: "lane", detail: blockedRuntimeNeed(kind), href: hrefOf.settings });
  const lane = source.desk?.lane;
  if (lane?.paused && lane.reason === "usage_limit") needs.push({ key: "lane:usage_limit", kind: "lane", detail: "Work is paused at the usage limit.", href: hrefOf.usage });
  if (lane?.paused && lane.reason === "login" && (source.blockedRuntimes ?? []).length === 0) needs.push({ key: "lane:login", kind: "lane", detail: "A run reported a failed sign-in.", href: hrefOf.settings });
  for (const { suggestion } of source.suggestionsWaiting) needs.push({ key: needKeyOf.suggestion(suggestion.id), kind: "suggestion", detail: "The host suggests a goal.", href: hrefOf.inbox });
  for (const proposal of source.notesWaiting) {
    const name = nameOf(proposal.persona_id);
    needs.push({ key: needKeyOf.note(proposal.id), kind: "note", detail: name === "" ? "A note waits for you to accept." : `${name} has a note for you to accept.`, href: hrefOf.inbox });
  }
  return needs;
}

export function noticeOf(needs: Need[]): Notice {
  if (needs.length === 1) return { title: titles[needs[0].kind], body: needs[0].detail, href: needs[0].href };
  const parts = needKinds.flatMap((kind) => {
    const count = needs.filter((need) => need.kind === kind).length;
    return count === 0 ? [] : [`${count} ${counts[kind][count === 1 ? 0 : 1]}`];
  });
  return { title: `${needs.length} things need you`, body: `${parts.join(", ")} waiting.`, href: hrefOf.inbox };
}

export type Quiet = { from: number; to: number };

export function parseQuiet(raw: string): Quiet | null {
  const match = /^(\d\d):(\d\d)-(\d\d):(\d\d)$/.exec(raw);
  if (match === null) return null;
  const [fromHour, fromMinute, toHour, toMinute] = match.slice(1).map(Number);
  const valid = fromHour < 24 && toHour < 24 && fromMinute < 60 && toMinute < 60;
  const [from, to] = [fromHour * 60 + fromMinute, toHour * 60 + toMinute];
  return valid && from !== to ? { from, to } : null;
}

export function inQuiet(raw: string, minutes: number): boolean {
  const quiet = parseQuiet(raw);
  if (quiet === null) return false;
  return quiet.from < quiet.to ? minutes >= quiet.from && minutes < quiet.to : minutes >= quiet.from || minutes < quiet.to;
}

export const minutesOfDay = (date: Date): number => date.getHours() * 60 + date.getMinutes();

export const timeText = (minutes: number): string => `${String(Math.floor(minutes / 60)).padStart(2, "0")}:${String(minutes % 60).padStart(2, "0")}`;

export class Notifier {
  private primed = false;
  private known = new Set<string>();
  private held: Need[] = [];
  private lastPost: number | null = null;

  step(now: number, minutes: number, needs: Need[], prefs: NotifyPrefs): Notice | null {
    const wants = (kind: NeedKind) => !prefs.disabled.includes(kind);
    const present = new Set(needs.map((need) => need.key));
    for (const key of this.known) if (!present.has(key)) this.known.delete(key);
    this.held = this.held.filter((need) => present.has(need.key) && wants(need.kind));
    for (const need of needs) {
      if (this.known.has(need.key)) continue;
      this.known.add(need.key);
      if (this.primed && wants(need.kind)) this.held.push(need);
    }
    this.primed = true;
    if (this.held.length === 0 || inQuiet(prefs.quiet, minutes) || (this.lastPost !== null && now - this.lastPost < NOTIFY_GAP_MS)) return null;
    const notice = { ...noticeOf(this.held), keys: this.held.map((need) => need.key).sort() };
    this.held = [];
    this.lastPost = now;
    return notice;
  }
}

export function deliveryLine(inShell: boolean, permission: Permission): string {
  if (inShell) return "The app posts these itself. macOS asks you the first time one is due, and System Settings, under Notifications and Focus, decides how they show. A build that does not run from an app bundle, such as a development build, posts nothing.";
  switch (permission) {
    case "granted":
      return "This browser allows notifications from this app.";
    case "denied":
      return "This browser blocks notifications from this app. Allow them in the site settings of the browser, then reload this page.";
    case "unsupported":
      return "This browser cannot show notifications.";
    default:
      return "This browser has not been asked yet. The button asks once.";
  }
}

export const quietTimes = (raw: string): { from: string; to: string } => {
  const quiet = parseQuiet(raw);
  return quiet === null ? { from: "22:00", to: "07:00" } : { from: timeText(quiet.from), to: timeText(quiet.to) };
};

export const quietValue = (from: string, to: string): string | null => {
  const raw = `${from}-${to}`;
  return parseQuiet(raw) === null ? null : raw;
};
