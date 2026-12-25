import type { Approval, Goal, HireNeed, Lane, NoteProposal, Persona, RedPullWire, Room, Run, SuggestionWaiting, Task, Usage } from "./api.ts";
import { askingText, orderAsks, tagLine, type Ask } from "./askmodel.ts";
import { standalone, unconfirmedCards, type Confirmation } from "./confirmmodel.ts";
import type { ConnectionState } from "./connection.ts";
import type { AnyEvent } from "./events.ts";
import { clockTime, isActive, targetOf, visible } from "./format.ts";
import { firstLine, taskNeedText, type Need as GoalNeed } from "./goalmodel.ts";
import type { EffectMark } from "./floorcelebrate.ts";
import { activityFor, shownName, type ActivityMark } from "./floordoing.ts";
import { stackOf, type UsageStack } from "./floorusage.ts";
import type { Outside } from "./floorweather.ts";
import { wallOf, type WallView } from "./floorwall.ts";
import { knownProps, type PropId } from "./deskmodel.ts";
import { assignDesks, lookOfPersona, type Pack, type PackDesk, type RoomId, type Seat } from "./pack.ts";
import { currentList, doingNow, NOW_LIMIT, settled, type Progress, type ProgressFacts } from "./progressmodel.ts";
import { titleOf } from "./proposalsmodel.ts";
import { hrefOf } from "./router.ts";
import type { Look } from "./voxel.js";
import { isLive, liveRoomsOf, needText, roleIn, roomsNeedingYou, withWhom, type Role } from "./roommodel.ts";

export type Source = "app" | "model";
export type NeedReason = "Permission" | "Question" | "Plan" | "Push" | "Hire" | "Stuck" | "Decision";
export type Need = { key: string; text: string; href: string; source: Source; reason: NeedReason; since: number; label?: string; about?: string; coned?: true };
export type LinePart = { kind: Source; text: string };
export type TaskRef = { id: string; title: string };
export type Doing =
  | { kind: "task"; task: TaskRef }
  | { kind: "planning"; goals: { id: string; brief: string }[] }
  | { kind: "reviewing"; inReview: number }
  | { kind: "unknown" };
export type RoomRef = { id: string; place: string; topic: string; role: Role; with: string };
export type DeskState =
  | { kind: "needs_you" }
  | { kind: "coned_off"; task: TaskRef; reason: string }
  | { kind: "working"; doing: Doing }
  | { kind: "in_war_room"; warRoom: RoomRef }
  | { kind: "done"; task: TaskRef; cause: DoneCause }
  | { kind: "in_review"; task: TaskRef; reviewer: string; more: number }
  | { kind: "away"; back: string | null }
  | { kind: "idle" };
export type StateKind = DeskState["kind"];
export type DoneCause = "verified" | "pushed";
export type DoneMark = { taskId: string; at: number; cause: DoneCause };

export const DONE_MS = 60_000;
export type Desk = { personaId: string; name: string; role: string; look: Look; title: string; props: PropId[]; room: RoomId | null; at: [number, number] | null; seat: PackDesk | null; atWarRoom: boolean; state: DeskState; activity: LinePart[]; tool: LinePart[]; doingNow: string; progress: Progress | null; needs: Need[]; warRooms: RoomRef[]; runId: string | null; workingSince: number | null; waitsOnly: boolean };
export type FloorView = { desks: Desk[]; free: [number, number][]; you: Need[]; waiting: number; wall: WallView; usage: UsageStack; effects: readonly EffectMark[]; ownerLook?: Look; outside?: Outside; needsReady: boolean };
export type FloorInput = {
  roster: Persona[];
  runs: Run[];
  tasks: Task[];
  goals: Goal[];
  cards: { run: Run; approval: Approval }[];
  tasksWaiting: Task[];
  goalsWaiting: { goal: Goal; need: GoalNeed }[];
  hiresWaiting?: HireNeed[];
  suggestionsWaiting: SuggestionWaiting[];
  notesWaiting: NoteProposal[];
  redPulls?: readonly RedPullWire[];
  rooms: Room[];
  roomsWaiting?: Room[];
  lane: Lane | null;
  blockedRuntimes?: string[];
  pack: Pack;
  now: number;
  done: DoneMark[];
  activity?: ActivityMark[];
  usage?: Usage | null;
  effects?: readonly EffectMark[];
  outside?: Outside | null;
  asks?: Ask[];
  confirmations?: Confirmation[];
  needsReady?: boolean;
  progress?: ProgressFacts;
  ownerLook?: Look | null;
  seen?: ReadonlyMap<string, number>;
};

type Cone = { task: TaskRef; reason: string };
type Pending = { need: Need; frozen: Cone | null };
type Untimed = Omit<Need, "since">;

const goalReasons: Partial<Record<GoalNeed["kind"], NeedReason>> = { plan: "Plan", ship: "Push", plan_failed: "Stuck" };
const seenIn = (input: FloorInput) => (need: Untimed, wire: string | null = null): Need => {
  const at = Date.parse(wire ?? "");
  return { ...need, since: Number.isNaN(at) ? (input.seen?.get(need.key) ?? input.now) : at };
};

export const firstSeen = (seen: ReadonlyMap<string, number>, keys: readonly string[], now: number): Map<string, number> => new Map(keys.map((key) => [key, seen.get(key) ?? now]));

const reviewerOf = <T extends { role: string }>(roster: readonly T[]): T | undefined => roster.find((persona) => persona.role === "reviewer");

const order: StateKind[] = ["needs_you", "coned_off", "working", "in_war_room", "done", "in_review", "away", "idle"];

const words: Record<StateKind, string> = {
  needs_you: "Needs you",
  coned_off: "Coned off",
  working: "Working",
  in_war_room: "In a war room",
  done: "Done",
  in_review: "In review",
  away: "Away",
  idle: "Idle",
};

const summaryWords: Record<StateKind, (count: number) => string> = {
  needs_you: (count) => (count === 1 ? "1 needs you" : `${count} need you`),
  coned_off: (count) => `${count} coned off`,
  working: (count) => `${count} working`,
  in_war_room: (count) => `${count} in a war room`,
  done: (count) => `${count} done`,
  in_review: (count) => `${count} in review`,
  away: (count) => `${count} away`,
  idle: (count) => `${count} idle`,
};

const stripPeriod = (text: string) => text.replace(/\.$/, "");

function requestWords(approval: Approval): string {
  return `${approval.tool}: ${targetOf(approval.tool, approval.input)}`;
}

function pendingOf(input: FloorInput): { byPersona: Map<string, Pending[]>; unowned: Pending[] } {
  const owned = { byPersona: new Map<string, Pending[]>(), unowned: [] as Pending[] };
  const known = new Set(input.roster.map((persona) => persona.id));
  const hostId = input.roster.find((persona) => persona.role === "host")?.id ?? "";
  const put = (personaId: string, pending: Pending) => {
    if (known.has(personaId)) owned.byPersona.set(personaId, [...(owned.byPersona.get(personaId) ?? []), pending]);
    else owned.unowned.push(pending);
  };
  const seen = seenIn(input);
  for (const ask of orderAsks(input.asks ?? [])) {
    const plan = ask.body.kind === "plan";
    put(ask.personaId, { need: seen({ key: `ask:${ask.id}`, text: tagLine(ask), href: hrefOf.question(ask.id), source: "model", reason: plan ? "Plan" : "Question", label: plan ? "Open the plan" : "Open the question" }, ask.askedAt), frozen: null });
  }
  for (const confirmation of standalone(input.confirmations ?? [])) put(confirmation.personaId, { need: seen({ key: `confirmation:${confirmation.id}`, text: "A request waits for your confirmation", href: hrefOf.inbox, source: "app", reason: confirmation.approvalId === "" ? "Decision" : "Permission", label: "Open the request" }, confirmation.requestedAt), frozen: null });
  for (const { run, approval } of unconfirmedCards(input.cards, input.confirmations ?? [])) put(run.persona_id, { need: seen({ key: `card:${approval.id}`, text: requestWords(approval), href: hrefOf.inbox, source: "model", reason: "Permission" }, approval.opened_at), frozen: null });
  for (const task of input.tasksWaiting) {
    const text = taskNeedText(task) || "Waiting for you";
    const frozen = task.attention === "frozen" ? { task: { id: task.id, title: task.title }, reason: task.frozen } : null;
    put(task.persona_id, { need: seen({ key: `task:${task.id}`, text, href: hrefOf.task(task.id), source: "model", reason: "Stuck", about: visible(task.title), ...(frozen ? { coned: true } : {}) }, task.attention === "approve" ? task.state_since : null), frozen });
  }
  for (const { goal, need } of input.goalsWaiting) put(hostId, { need: seen({ key: `goal:${goal.id}:${need.kind}`, text: need.text, href: hrefOf.goal(goal.id), source: "app", reason: goalReasons[need.kind] ?? "Decision", about: visible(firstLine(goal.brief)) }), frozen: null });
  for (const need of input.hiresWaiting ?? []) put(hostId, { need: seen({ key: `hire:${need.role}`, text: need.reason, href: hrefOf.inbox, source: "app", reason: "Hire" }), frozen: null });
  for (const room of input.roomsWaiting ?? roomsNeedingYou(input.rooms)) put(hostId, { need: seen({ key: `room:${room.id}`, text: needText(room), href: hrefOf.room(room.id), source: "model", reason: "Decision" }), frozen: null });
  for (const { suggestion } of input.suggestionsWaiting) put(hostId, { need: seen({ key: `suggestion:${suggestion.id}`, text: "Suggests a goal", href: hrefOf.inbox, source: "app", reason: "Decision", about: visible(firstLine(suggestion.brief)) }, suggestion.at), frozen: null });
  for (const proposal of input.notesWaiting) owned.unowned.push({ need: seen({ key: `note:${proposal.id}`, text: "A note waits for you to accept", href: hrefOf.inbox, source: "app", reason: "Decision", about: titleOf(proposal) }, proposal.proposed_at), frozen: null });
  return owned;
}

const openedAt = (room: Room): number => Date.parse(room.opened_at) || 0;

export function warRoomPlaces(input: FloorInput): Map<string, Seat> {
  const seated = input.rooms.filter(isLive).sort((a, b) => openedAt(a) - openedAt(b) || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0))[0];
  if (seated === undefined) return new Map();
  const known = new Set(input.roster.map((persona) => persona.id));
  const { partyA, partyB, host } = input.pack.warRoomSeats;
  const wanted: [string, Seat][] = [
    [seated.parties[0]?.id ?? "", partyA],
    [seated.parties[1]?.id ?? "", partyB],
    [seated.moderator.id, host],
  ];
  const places = new Map<string, Seat>();
  for (const [id, seat] of wanted) if (known.has(id) && !places.has(id)) places.set(id, seat);
  return places;
}

const waits = (run: Run, asks: readonly Ask[]): boolean => run.waiting || run.approvals.length > 0 || asks.some((ask) => ask.blocking && ask.runId === run.id);

const holdsActiveTask = (runId: string, tasks: Task[]) => tasks.some((task) => task.run_id === runId && task.state === "active");

function workingOn(persona: Persona, active: Run[], input: FloorInput): Doing {
  const task = input.tasks.find((candidate) => candidate.state === "active" && active.some((run) => run.id === candidate.run_id));
  if (task) return { kind: "task", task: { id: task.id, title: task.title } };
  if (persona.role === "host") {
    const goals = input.goals.filter((goal) => goal.state === "planning" && goal.plan_wait === "");
    if (goals.length > 0) return { kind: "planning", goals: goals.map((goal) => ({ id: goal.id, brief: goal.brief })) };
  }
  if (persona.role === "reviewer") {
    const inReview = input.tasks.filter((candidate) => candidate.state === "verifying").length;
    if (inReview > 0) return { kind: "reviewing", inReview };
  }
  return { kind: "unknown" };
}

function backAt(input: FloorInput): string | null {
  const lane = input.lane;
  if (!lane?.paused || lane.reason !== "usage_limit" || !lane.resumes_at) return null;
  return Date.parse(lane.resumes_at) <= input.now ? "Back soon" : `Back at ${clockTime(lane.resumes_at, input.now)}`;
}

const marked = (marks: DoneMark[], taskId: string, at: number, cause: DoneCause): DoneMark[] => [...marks.filter((mark) => mark.taskId !== taskId && mark.at + DONE_MS > at), { taskId, at, cause }];

export function noteDone(marks: DoneMark[], event: AnyEvent): DoneMark[] {
  const at = Date.parse(event.at);
  if (Number.isNaN(at)) return marks;
  switch (event.type) {
    case "task.verified":
      return marked(marks, event.data.task_id, at, "verified");
    case "task.landed":
      return event.data.landings.length === 0 ? marks : marked(marks, event.data.task_id, at, "pushed");
    default:
      return marks;
  }
}

const doneActive = (mark: DoneMark, now: number) => now - mark.at < DONE_MS;

export function doneDue(marks: DoneMark[], now: number): number | null {
  const live = marks.filter((mark) => doneActive(mark, now));
  return live.length === 0 ? null : Math.min(...live.map((mark) => mark.at + DONE_MS));
}

function finishedBy(persona: Persona, input: FloorInput): DeskState | null {
  const found = input.done
    .filter((mark) => doneActive(mark, input.now))
    .flatMap((mark) => {
      const task = input.tasks.find((candidate) => candidate.id === mark.taskId);
      return task !== undefined && task.persona_id === persona.id ? [{ mark, task }] : [];
    })
    .reduce<{ mark: DoneMark; task: Task } | null>((latest, next) => (latest === null || next.mark.at >= latest.mark.at ? next : latest), null);
  return found === null ? null : { kind: "done", task: { id: found.task.id, title: found.task.title }, cause: found.mark.cause };
}

function roomRefOf(room: Room, persona: Persona, input: FloorInput): RoomRef {
  const names = new Map(input.roster.map((member) => [member.id, member.name]));
  return { id: room.id, place: input.pack.warRoom, topic: room.topic, role: roleIn(room, persona.id) ?? "party", with: withWhom(room, persona.id, (party) => names.get(party.id) ?? party.name) };
}

function stateOf(persona: Persona, needs: Pending[], input: FloorInput): DeskState {
  const loud = needs.filter((pending) => pending.frozen === null);
  const frozen = needs.find((pending) => pending.frozen !== null)?.frozen;
  if (loud.length > 0) return { kind: "needs_you" };
  if (frozen) return { kind: "coned_off", task: frozen.task, reason: frozen.reason };
  const mine = input.runs.filter((run) => run.persona_id === persona.id);
  const active = mine.filter((run) => isActive(run) && (run.state !== "live" || run.turn_running || holdsActiveTask(run.id, input.tasks)));
  const talking = liveRoomsOf(input.rooms, persona.id);
  if (active.length > 0) {
    const turn = talking.find((room) => room.turn_run_id !== "" && active.some((run) => run.id === room.turn_run_id));
    return turn ? { kind: "in_war_room", warRoom: roomRefOf(turn, persona, input) } : { kind: "working", doing: workingOn(persona, active, input) };
  }
  if (talking.length > 0) return { kind: "in_war_room", warRoom: roomRefOf(talking[0], persona, input) };
  const reviewing = input.tasks.filter((task) => task.persona_id === persona.id && task.state === "verifying");
  if (reviewing.length > 0) {
    const reviewer = reviewerOf(input.roster)?.name ?? "";
    return { kind: "in_review", task: { id: reviewing[0].id, title: reviewing[0].title }, reviewer, more: reviewing.length - 1 };
  }
  const latest = mine.at(-1);
  const paused = latest?.state === "hibernated" || latest?.state === "interrupted";
  if (latest && paused && holdsActiveTask(latest.id, input.tasks)) return { kind: "away", back: backAt(input) };
  return finishedBy(persona, input) ?? { kind: "idle" };
}

export function taskIn(state: DeskState): string | null {
  switch (state.kind) {
    case "coned_off":
    case "done":
    case "in_review":
      return state.task.id;
    case "working":
      return state.doing.kind === "task" ? state.doing.task.id : null;
    default:
      return null;
  }
}

type Activity = { activity: LinePart[]; tool: LinePart[]; doingNow: string };

const quiet: Activity = { activity: [], tool: [], doingNow: "" };

function activityOf(state: DeskState, personaId: string, runIds: ReadonlySet<string>, input: FloorInput): Activity {
  const asking = askingText(orderAsks((input.asks ?? []).filter((ask) => ask.personaId === personaId)));
  if (state.kind === "needs_you" && asking !== "") return { ...quiet, activity: [app(asking)] };
  if (state.kind === "working") {
    const tool = activityFor(input.activity ?? [], runIds, input.now);
    const words = doingNow(input.progress?.lists ?? [], runIds, input.now);
    return words === null ? { activity: tool, tool, doingNow: "" } : { activity: [model(shownName(words, NOW_LIMIT))], tool, doingNow: visible(words) };
  }
  return state.kind === "in_review" && state.reviewer === "" ? { ...quiet, activity: [app("Waiting for a reviewer")] } : quiet;
}

const stillDoing: ReadonlySet<StateKind> = new Set(["working", "in_war_room", "away", "coned_off", "needs_you"]);

function progressOf(facts: ProgressFacts | undefined, personaId: string, runIds: ReadonlySet<string>, state: DeskState): Progress | null {
  const list = facts === undefined ? null : currentList(facts, personaId, runIds, taskIn(state));
  return list === null || stillDoing.has(state.kind) ? list : settled(list);
}

function workingSinceOf(state: DeskState, tasks: Task[]): number | null {
  if (state.kind !== "working" || state.doing.kind !== "task") return null;
  const id = state.doing.task.id;
  const since = Date.parse(tasks.find((task) => task.id === id)?.state_since ?? "");
  return Number.isNaN(since) ? null : since;
}

const redNeedOf = ({ address, repo, number, reason, tries }: RedPullWire): Untimed => ({
  key: `pull:${address}`,
  text: reason === "tries_spent" ? `${tries} fixes failed on a pull request` : reason === "not_finished" ? "Checks did not finish on a pull request" : "Checks are failing on a pull request",
  href: hrefOf.inbox,
  source: "app",
  reason: "Decision",
  about: `${repo}#${number}`,
});

export function floorOf(input: FloorInput): FloorView {
  const pending = pendingOf(input);
  const { seats, free } = assignDesks(input.pack, input.roster);
  const places = warRoomPlaces(input);
  const desks = input.roster.map((persona): Desk => {
    const mine = pending.byPersona.get(persona.id) ?? [];
    const seat = seats.get(persona.id) ?? null;
    const place = places.get(persona.id) ?? seat;
    const sorted = [...mine.filter((p) => p.frozen === null), ...mine.filter((p) => p.frozen !== null)];
    const state = stateOf(persona, mine, input);
    const runs = input.runs.filter((run) => run.persona_id === persona.id);
    const runIds = new Set(runs.map((run) => run.id));
    return {
      personaId: persona.id,
      name: persona.name,
      role: persona.role,
      look: lookOfPersona(input.pack, persona),
      title: visible(persona.title ?? ""),
      props: knownProps(persona.props),
      room: place?.room ?? null,
      at: place?.at ?? null,
      seat,
      atWarRoom: places.has(persona.id),
      state,
      ...activityOf(state, persona.id, runIds, input),
      progress: progressOf(input.progress, persona.id, runIds, state),
      needs: sorted.map((p) => p.need),
      warRooms: liveRoomsOf(input.rooms, persona.id).map((room) => roomRefOf(room, persona, input)),
      runId: input.runs.find((run) => run.persona_id === persona.id && isActive(run))?.id ?? null,
      workingSince: workingSinceOf(state, input.tasks),
      waitsOnly: !runs.some((run) => run.turn_running && !waits(run, input.asks ?? [])),
    };
  });
  return {
    desks,
    free: free.map((seat) => seat.at),
    you: [...pending.unowned.map((p) => p.need), ...(input.redPulls ?? []).map((pull) => seenIn(input)(redNeedOf(pull)))],
    wall: wallOf(input.tasks),
    usage: stackOf(input.usage, input.now),
    effects: input.effects ?? [],
    ...(input.ownerLook ? { ownerLook: input.ownerLook } : {}),
    ...(input.outside ? { outside: input.outside } : {}),
    needsReady: input.needsReady ?? true,
    waiting: (input.asks ?? []).length + standalone(input.confirmations ?? []).length + unconfirmedCards(input.cards, input.confirmations ?? []).length + input.tasksWaiting.length + input.goalsWaiting.length + (input.hiresWaiting ?? []).length + (input.roomsWaiting ?? roomsNeedingYou(input.rooms)).length + (input.blockedRuntimes ?? []).length + input.suggestionsWaiting.length + input.notesWaiting.length + (input.redPulls ?? []).length,
  };
}

export const floorSignature = (view: FloorView): string => JSON.stringify(view);

export const stateWord = (state: { kind: StateKind }): string => words[state.kind];

const app = (text: string): LinePart => ({ kind: "app", text });
const model = (text: string): LinePart => ({ kind: "model", text });
const more = (count: number): LinePart[] => (count > 0 ? [app(`, and ${count} more`)] : []);

function planningParts(goals: { brief: string }[]): LinePart[] {
  return [app("Planning: "), ...goals.flatMap((goal, i) => [...(i > 0 ? [app("; ")] : []), model(firstLine(goal.brief))])];
}

function doingParts(doing: Doing): LinePart[] {
  switch (doing.kind) {
    case "task":
      return [model(doing.task.title)];
    case "planning":
      return planningParts(doing.goals);
    case "reviewing":
      return [app(`${doing.inReview} ${doing.inReview === 1 ? "task" : "tasks"} in review`)];
    case "unknown":
      return [];
  }
}

export function deskParts(desk: Desk): LinePart[] {
  const state = desk.state;
  switch (state.kind) {
    case "needs_you": {
      const first = desk.needs[0];
      return first ? [{ kind: first.source, text: stripPeriod(first.text) }, ...more(desk.needs.length - 1)] : [];
    }
    case "coned_off":
      return state.reason === "" ? [model(state.task.title)] : [model(state.reason), app(": "), model(state.task.title)];
    case "working":
      return doingParts(state.doing);
    case "in_war_room":
      return [app(`${state.warRoom.place}: `), model(state.warRoom.topic), app(", with "), model(state.warRoom.with)];
    case "done":
      return [model(state.task.title), app(state.cause === "pushed" ? ", pushed" : ", all checks passed")];
    case "in_review":
      return [model(state.task.title), ...(state.reviewer === "" ? [] : [app(", with "), model(state.reviewer)]), ...more(state.more)];
    case "away":
      return state.back === null ? [] : [app(state.back)];
    case "idle":
      return [];
  }
}

export const deskLine = (desk: Desk): string => deskParts(desk).map((part) => part.text).join("");

export function deskHref(desk: Desk): string | null {
  const state = desk.state;
  switch (state.kind) {
    case "needs_you":
      return desk.needs[0]?.href ?? null;
    case "coned_off":
    case "done":
    case "in_review":
      return hrefOf.task(state.task.id);
    case "working":
      if (state.doing.kind === "task") return hrefOf.task(state.doing.task.id);
      return state.doing.kind === "planning" ? hrefOf.goal(state.doing.goals[0].id) : null;
    case "in_war_room":
      return hrefOf.room(state.warRoom.id);
    case "away":
    case "idle":
      return null;
  }
}

export function deskName(desk: Desk, label: string): string {
  const line = stripPeriod(deskLine(desk));
  return `${desk.name}, ${stateWord(desk.state).toLowerCase()}${line === "" ? "" : `, ${line}`}. ${desk.role}, ${label}.`;
}

export function loadingText(connection: ConnectionState): string {
  return connection === "reconnecting" || connection === "ended" ? "The team can't be shown until the engine answers." : "Loading the team…";
}

export function describeFloor(view: FloorView): string {
  if (view.desks.length === 0) return "No personas yet";
  const parts = byAttention(view).map((group) => summaryWords[group.state](group.desks.length));
  return `${view.desks.length} ${view.desks.length === 1 ? "persona" : "personas"}: ${parts.join(", ")}`;
}

export function waitingText(count: number): string {
  if (count === 0) return "Nothing is waiting for you.";
  return count === 1 ? "1 thing is waiting for you." : `${count} things are waiting for you.`;
}

export function byAttention(view: FloorView): { state: StateKind; desks: Desk[] }[] {
  return order.map((state) => ({ state, desks: view.desks.filter((desk) => desk.state.kind === state) })).filter((group) => group.desks.length > 0);
}
