import type { Goal, Room, Task } from "./api.ts";
import type { Ask } from "./askmodel.ts";
import { duration, visible } from "./format.ts";
import { hrefOf } from "./router.ts";

export const AWAY_GAP_MS = 2 * 60 * 60 * 1000;
export const AWAY_LINES = 5;

export type AwayInput = {
  since: number;
  until: number;
  tasks: readonly Pick<Task, "id" | "state" | "state_since" | "persona_id">[];
  asks: readonly Pick<Ask, "id" | "personaId" | "askedAt">[];
  rooms: readonly Pick<Room, "id" | "state" | "opened_at" | "ended_at">[];
  goals: readonly Pick<Goal, "id" | "state" | "tasks">[];
  nameOf: (personaId: string) => string;
};

export type AwayLine = { key: string; kind: "person" | "room" | "goal"; personaId: string; name: string; rest: string; text: string; href: string; rank: number };

export type Away = { lines: AwayLine[]; more: number; text: string; lead: string };

type Clause = { rank: number; text: string; href: string };
type Fact = Clause & { kind: "room" | "goal" };

const after = (iso: string | null, since: number): boolean => {
  const at = iso === null ? Number.NaN : Date.parse(iso);
  return Number.isFinite(at) && at > since;
};

export const returned = (lastSeen: number, now: number): boolean => lastSeen > 0 && now - lastSeen >= AWAY_GAP_MS;

const countOf = (n: number, one: string, many: string): string => (n === 1 ? one : `${n} ${many}`);

const groupBy = <T>(items: readonly T[], key: (item: T) => string): Map<string, T[]> => {
  const groups = new Map<string, T[]>();
  for (const item of items) groups.set(key(item), [...(groups.get(key(item)) ?? []), item]);
  return groups;
};

function roomLines(rooms: AwayInput["rooms"], since: number): Fact[] {
  const touched = rooms.filter((room) => after(room.opened_at, since) || after(room.ended_at, since));
  const asking = touched.filter((room) => room.state === "escalated");
  const rest = touched.filter((room) => room.state !== "escalated");
  const opened = rest.filter((room) => after(room.opened_at, since));
  const ended = rest.filter((room) => after(room.ended_at, since));
  const cycled = opened.filter((room) => after(room.ended_at, since));
  const clauses: Fact[] = [];
  if (asking.length > 0) clauses.push({ kind: "room", rank: 2, text: asking.length === 1 ? "A war room needs you." : `${asking.length} war rooms need you.`, href: asking.length === 1 ? hrefOf.room(asking[0]!.id) : hrefOf.inbox });
  if (rest.length === 0) return clauses;
  const href = rest.length === 1 ? hrefOf.room(rest[0]!.id) : hrefOf.inbox;
  const both = cycled.length === opened.length && cycled.length === ended.length;
  const text = both
    ? `${countOf(cycled.length, "A war room", "war rooms")} opened and closed.`
    : `${[opened.length > 0 ? `${countOf(opened.length, "1 war room", "war rooms")} opened` : "", ended.length > 0 ? `${opened.length > 0 ? ended.length : countOf(ended.length, "1 war room", "war rooms")} closed` : ""].filter((part) => part !== "").join(", ")}.`;
  clauses.push({ kind: "room", rank: 5, text, href });
  return clauses;
}

function goalLine(goals: AwayInput["goals"], tasks: AwayInput["tasks"], since: number): Fact[] {
  const stamp = new Map(tasks.map((task) => [task.id, Date.parse(task.state_since)]));
  const pushed = goals.filter((goal) => {
    const times = goal.tasks.map((task) => stamp.get(task.task_id)).filter((at): at is number => at !== undefined && Number.isFinite(at));
    return goal.state === "shipped" && times.length > 0 && Math.max(...times) > since;
  });
  if (pushed.length === 0) return [];
  return [{ kind: "goal", rank: 4, text: pushed.length === 1 ? "A goal was pushed." : `${pushed.length} goals were pushed.`, href: pushed.length === 1 ? hrefOf.goal(pushed[0]!.id) : hrefOf.goals }];
}

function personClauses(personaId: string, tasks: readonly AwayInput["tasks"][number][], asks: readonly AwayInput["asks"][number][]): Clause[] {
  const clauses: Clause[] = [];
  const look = tasks.filter((task) => task.state === "changes_requested" || task.state === "frozen");
  const finished = tasks.filter((task) => task.state === "verified" || task.state === "done");
  if (asks.length > 0) clauses.push({ rank: 0, text: asks.length === 1 ? "has a question" : `has ${asks.length} questions`, href: asks.length === 1 ? hrefOf.question(asks[0]!.id) : hrefOf.questions });
  if (look.length > 0) clauses.push({ rank: 1, text: look.length === 1 ? "has a task that needs a look" : `has ${look.length} tasks that need a look`, href: look.length === 1 ? hrefOf.task(look[0]!.id) : hrefOf.tasks });
  if (finished.length > 0) clauses.push({ rank: 3, text: finished.length === 1 ? "finished a task" : `finished ${finished.length} tasks`, href: finished.length === 1 ? hrefOf.task(finished[0]!.id) : hrefOf.persona(personaId) });
  return clauses;
}

const joined = (parts: readonly string[]): string => (parts.length < 2 ? (parts[0] ?? "") : `${parts.slice(0, -1).join(", ")} and ${parts.at(-1)}`);

export function awayOf(input: AwayInput): Away {
  const { since } = input;
  const moved = input.tasks.filter((task) => task.persona_id !== "" && after(task.state_since, since));
  const asked = input.asks.filter((ask) => after(ask.askedAt, since));
  const byPerson = groupBy(moved, (task) => task.persona_id);
  const askedBy = groupBy(asked, (ask) => ask.personaId);
  const found: AwayLine[] = [];
  for (const personaId of new Set([...byPerson.keys(), ...askedBy.keys()])) {
    const clauses = personClauses(personaId, byPerson.get(personaId) ?? [], askedBy.get(personaId) ?? []);
    if (clauses.length === 0) continue;
    const name = visible(input.nameOf(personaId));
    const rest = `${joined(clauses.map((clause) => clause.text))}.`;
    found.push({ key: `person:${personaId}`, kind: "person", personaId, name, rest, text: `${name} ${rest}`, href: clauses[0]!.href, rank: clauses[0]!.rank });
  }
  const extras = [...roomLines(input.rooms, since), ...goalLine(input.goals, input.tasks, since)];
  extras.forEach((clause, index) => found.push({ key: `fact:${index}`, kind: clause.kind, personaId: "", name: "", rest: clause.text, text: clause.text, href: clause.href, rank: clause.rank }));
  const weight = (line: AwayLine): number => (byPerson.get(line.personaId)?.length ?? 0) + (askedBy.get(line.personaId)?.length ?? 0);
  found.sort((a, b) => a.rank - b.rank || weight(b) - weight(a) || a.name.localeCompare(b.name) || a.key.localeCompare(b.key));
  const lines = found.slice(0, AWAY_LINES);
  const more = found.length - lines.length;
  const lead = `You were away for ${duration(Math.round(Math.max(0, input.until - since) / 1000))}.`;
  return { lines, more, lead, text: [...lines.map((line) => line.text), more > 0 ? `and ${more} more.` : ""].filter((part) => part !== "").join(" ") };
}
