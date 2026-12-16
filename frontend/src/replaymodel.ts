import type { Goal, Receipt, Task, TaskState } from "./api.ts";
import { EXIT_ID } from "./dungeonlayout.ts";
import { dungeonOf, type DungeonInput, type RoomTask } from "./dungeonstate.ts";
import type { AnyEvent } from "./events.ts";

export const MAX_STEPS = 300;

export type TaskFacts = { room: string; taskId: string; events: readonly AnyEvent[]; receipts: readonly Receipt[] };
export type WarFacts = { taskId: string; otherTaskId: string; openedAt: string; endedAt: string | null };

export type Verb =
  | "ready" | "started" | "handed_in" | "checked_pass" | "checked_fail" | "sent_back" | "blocked" | "released" | "frozen" | "unfrozen"
  | "verified" | "merged" | "published" | "merge_failed" | "cancelled" | "war_on" | "war_off" | "door_open" | "door_done";

export type Part = {
  room: string;
  taskId: string;
  verb: Verb;
  personaId: string;
  state?: TaskState;
  attention?: Task["attention"];
  persona?: string;
  war?: boolean;
  door?: "open" | "done";
};

export type Step = { at: number; parts: Part[] };

export type ReplayFacts = {
  tasks: readonly TaskFacts[];
  wars: readonly WarFacts[];
  goalState: Goal["state"];
  now: number;
};

export type World = {
  goal: Pick<Goal, "plan" | "published" | "folder_roots" | "tasks">;
  nameOf: (personaId: string) => string;
  publishes: boolean;
};

type Dated = { at: number; order: number; part: Part };

const stampOf = (iso: string): number => {
  const stamp = Date.parse(iso);
  return Number.isNaN(stamp) ? Number.NaN : stamp;
};

function filled(stamps: number[], fallback: number): number[] {
  const out = [...stamps];
  let last = Number.NaN;
  for (let at = 0; at < out.length; at++) {
    if (Number.isNaN(out[at])) out[at] = last;
    else last = out[at];
  }
  let next = fallback;
  for (let at = out.length - 1; at >= 0; at--) {
    if (Number.isNaN(out[at])) out[at] = next;
    else next = out[at];
  }
  return out;
}

function partsOfEvent(event: AnyEvent, room: string, taskId: string, personaId: string): { part: Part; personaId: string } | null {
  const base = { room, taskId, personaId };
  switch (event.type) {
    case "task.ready":
      return { part: { ...base, verb: "ready", state: "ready", attention: "", persona: "" }, personaId };
    case "task.started":
      return { part: { ...base, verb: "started", personaId: event.data.persona_id, state: "active", attention: "", persona: event.data.persona_id }, personaId: event.data.persona_id };
    case "task.submitted":
      return { part: { ...base, verb: "handed_in", state: "verifying", attention: "", persona: "" }, personaId };
    case "task.changes_requested":
      return { part: { ...base, verb: "sent_back", state: "changes_requested", attention: "" }, personaId };
    case "task.blocked":
    case "task.check_stalled":
      return { part: { ...base, verb: "blocked", attention: event.type === "task.blocked" ? "blocked" : "stalled" }, personaId };
    case "task.released":
      return { part: { ...base, verb: "released", state: "ready", attention: "", persona: "" }, personaId };
    case "task.frozen":
      return { part: { ...base, verb: "frozen", state: "frozen", persona: "" }, personaId };
    case "task.unfrozen":
      return { part: { ...base, verb: "unfrozen", state: "ready", attention: "" }, personaId };
    case "task.verified":
      return { part: { ...base, verb: "verified", state: "verified", attention: "", persona: "" }, personaId };
    case "task.merged":
      return { part: { ...base, verb: "merged", state: "done", attention: "" }, personaId };
    case "task.published":
      return { part: { ...base, verb: "published", state: "done", attention: "" }, personaId };
    case "task.merge_failed":
      return { part: { ...base, verb: "merge_failed", state: "changes_requested", attention: "" }, personaId };
    case "task.cancelled":
      return { part: { ...base, verb: "cancelled", state: "cancelled", attention: "", persona: "" }, personaId };
    default:
      return null;
  }
}

function taskParts(facts: TaskFacts, now: number): { dated: Dated[]; landed: number[] } {
  const stamps = filled([...facts.events.map((event) => stampOf(event.at)), ...facts.receipts.map((receipt) => stampOf(receipt.ended_at || receipt.started_at))], now);
  const dated: Dated[] = [];
  const landed: number[] = [];
  let personaId = "";
  facts.events.forEach((event, index) => {
    if (event.type === "task.landed") landed.push(stamps[index]);
    const made = partsOfEvent(event, facts.room, facts.taskId, personaId);
    if (made === null) return;
    personaId = made.personaId;
    dated.push({ at: stamps[index], order: dated.length, part: made.part });
  });
  const byCommit = new Map<string, { at: number; pass: boolean }>();
  facts.receipts.forEach((receipt, index) => {
    const at = stamps[facts.events.length + index];
    const known = byCommit.get(receipt.commit);
    byCommit.set(receipt.commit, { at: Math.max(known?.at ?? at, at), pass: (known?.pass ?? true) && receipt.verdict === "pass" });
  });
  for (const group of byCommit.values()) {
    dated.push({ at: group.at, order: dated.length, part: { room: facts.room, taskId: facts.taskId, verb: group.pass ? "checked_pass" : "checked_fail", personaId: "" } });
  }
  return { dated, landed };
}

function warParts(wars: readonly WarFacts[], roomOf: ReadonlyMap<string, string>, now: number): Dated[] {
  const out: Dated[] = [];
  for (const war of wars) {
    const rooms = [...new Set([war.taskId, war.otherTaskId].flatMap((id) => (roomOf.has(id) ? [roomOf.get(id)!] : [])))];
    const [opened, ended] = filled([stampOf(war.openedAt), war.endedAt === null ? now : stampOf(war.endedAt)], now);
    for (const room of rooms) {
      const taskId = [...roomOf].find(([, key]) => key === room)?.[0] ?? "";
      out.push({ at: opened, order: out.length, part: { room, taskId, verb: "war_on", personaId: "", war: true } });
      if (war.endedAt !== null) out.push({ at: Math.max(opened, ended), order: out.length, part: { room, taskId, verb: "war_off", personaId: "", war: false } });
    }
  }
  return out;
}

function ordered(list: Dated[]): Dated[] {
  return list.map((item, index) => ({ item, index })).sort((a, b) => a.item.at - b.item.at || a.item.order - b.item.order || a.index - b.index).map(({ item }) => item);
}

function doorParts(timeline: readonly Dated[], rooms: readonly string[], goalState: Goal["state"], landed: readonly number[]): Dated[] {
  if (goalState !== "ready_to_ship" && goalState !== "shipped") return [];
  const finished = new Set<string>();
  let openedAt: number | null = null;
  for (const { at, part } of timeline) {
    if (part.state === "done" || part.state === "cancelled") finished.add(part.room);
    else if (part.state !== undefined) finished.delete(part.room);
    if (openedAt === null && rooms.length > 0 && rooms.every((room) => finished.has(room))) openedAt = at;
  }
  const last = timeline.length === 0 ? 0 : timeline[timeline.length - 1].at;
  const opened = openedAt ?? last;
  const out: Dated[] = [{ at: opened, order: Number.MAX_SAFE_INTEGER - 1, part: { room: EXIT_ID, taskId: "", verb: "door_open", personaId: "", door: "open" } }];
  if (goalState === "shipped") {
    const shippedAt = landed.length === 0 ? Math.max(opened, last) : Math.max(opened, ...landed);
    out.push({ at: shippedAt, order: Number.MAX_SAFE_INTEGER, part: { room: EXIT_ID, taskId: "", verb: "door_done", personaId: "", door: "done" } });
  }
  return out;
}

function merged(list: readonly Dated[], gap: number): Step[] {
  const steps: Step[] = [];
  let first = 0;
  for (const { at, part } of list) {
    const open = steps[steps.length - 1];
    if (open !== undefined && at - first <= gap) {
      open.parts.push(part);
      open.at = Math.max(open.at, at);
    } else {
      steps.push({ at, parts: [part] });
      first = at;
    }
  }
  return steps;
}

export function stepsOf(facts: ReplayFacts): Step[] {
  const roomOf = new Map(facts.tasks.map((task) => [task.taskId, task.room]));
  const made = facts.tasks.map((task) => taskParts(task, facts.now));
  const timeline = ordered([...made.flatMap((item) => item.dated), ...warParts(facts.wars, roomOf, facts.now)]);
  const door = doorParts(timeline, [...new Set(facts.tasks.map((task) => task.room))], facts.goalState, made.flatMap((item) => item.landed));
  const all = ordered([...timeline, ...door]);
  let gap = 0;
  let steps = merged(all, gap);
  while (steps.length > MAX_STEPS) {
    gap = gap === 0 ? 1000 : gap * 2;
    steps = merged(all, gap);
  }
  return steps;
}

export function stateAt(steps: readonly Step[], cursor: number, world: World): DungeonInput {
  const upTo = Number.isFinite(cursor) ? Math.max(0, Math.min(steps.length, Math.floor(cursor))) : 0;
  const tasks = new Map<string, RoomTask>();
  const wars = new Set<string>();
  let door: "closed" | "open" | "done" = "closed";
  for (const step of steps.slice(0, upTo)) {
    for (const part of step.parts) {
      if (part.war !== undefined) {
        if (part.war) wars.add(part.room);
        else wars.delete(part.room);
      }
      if (part.door !== undefined) door = part.door;
      if (part.taskId === "") continue;
      const known = tasks.get(part.taskId) ?? { state: "draft" as TaskState, persona_id: "", attention: "", waiting_needs_you: false };
      tasks.set(part.taskId, {
        ...known,
        state: part.state ?? known.state,
        attention: part.attention ?? known.attention,
        persona_id: part.persona ?? known.persona_id,
      });
    }
  }
  const idle: RoomTask = { state: "draft", persona_id: "", attention: "", waiting_needs_you: false };
  const input = dungeonOf(
    { ...world.goal, state: door === "done" ? "shipped" : door === "open" ? "ready_to_ship" : "running" },
    (taskId) => tasks.get(taskId) ?? (taskId === "" ? undefined : idle),
    world.nameOf,
    world.publishes,
  );
  const views = input.views.map((view) => (wars.has(view.id) ? { ...view, warRoom: true } : view));
  return { ...input, views, replay: true, summary: `Replay. ${input.summary}` };
}

const pad = (value: number) => String(value).padStart(2, "0");

export function timeText(at: number, withDay: boolean): string {
  const date = new Date(at);
  if (Number.isNaN(date.getTime())) return "";
  const clock = `${pad(date.getHours())}:${pad(date.getMinutes())}`;
  return withDay ? `${date.toLocaleDateString("en-GB", { day: "numeric", month: "short" })} ${clock}` : clock;
}

export const spansDays = (steps: readonly Step[]): boolean =>
  steps.length > 1 && new Date(steps[0].at).toDateString() !== new Date(steps[steps.length - 1].at).toDateString();

export type Words = { titleOf: (room: string) => string; nameOf: (personaId: string) => string; publishes: boolean };

function partText(part: Part, words: Words): string {
  const title = words.titleOf(part.room);
  const who = part.personaId === "" ? "" : words.nameOf(part.personaId);
  switch (part.verb) {
    case "ready": return `${title} is ready to start`;
    case "started": return who === "" ? `${title} was started` : `${who} started ${title}`;
    case "handed_in": return who === "" ? `${title} was handed in` : `${who} handed in ${title}`;
    case "checked_pass": return `${title} passed its checks`;
    case "checked_fail": return `${title} did not pass a check`;
    case "sent_back": return `${title} was sent back for changes`;
    case "blocked": return `${title} needs you`;
    case "released": return `${title} went back to ready`;
    case "frozen": return `${title} was frozen`;
    case "unfrozen": return `${title} was unfrozen`;
    case "verified": return `${title} was verified`;
    case "merged": return `${title} was merged`;
    case "published": return `${title} was published`;
    case "merge_failed": return `${title} did not merge cleanly`;
    case "cancelled": return `${title} was cancelled`;
    case "war_on": return `A war room opened in ${title}`;
    case "war_off": return `The war room in ${title} ended`;
    case "door_open": return words.publishes ? "The publish door opened" : "The push door opened";
    case "door_done": return words.publishes ? "The goal was published" : "The goal was pushed";
  }
}

export function stepText(step: Step, words: Words): string {
  const [first, ...rest] = step.parts;
  if (first === undefined) return "";
  const head = partText(first, words);
  return rest.length === 0 ? head : `${head}, and ${rest.length} more`;
}

export function valueText(steps: readonly Step[], cursor: number, words: Words): string {
  const total = steps.length;
  const at = Math.max(0, Math.min(total, Math.floor(Number.isFinite(cursor) ? cursor : 0)));
  if (at === 0) return `Start: nothing has happened yet, ${total} steps`;
  const step = steps[at - 1];
  return `Step ${at} of ${total}: ${stepText(step, words)}, ${timeText(step.at, spansDays(steps))}`;
}
