import type { AlwaysBlueBoard, AlwaysBlueStanding, Room, Task } from "./api.ts";

export type Fact = { label: string; value: string };
export type Back = { facts: Fact[]; note: string };

export const NOT_LOADED = "Not loaded yet";
export const BACK_NOTE = "Counted from the tasks and war rooms this page holds right now. Recent and visible work, not all time.";
export const FLIP_TO_BACK = "Show record";
export const FLIP_TO_FRONT = "Back to front";

const count = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`;

const finished = (task: Task): boolean => task.state === "verified" || task.state === "done";
const bounced = (task: Task): boolean => task.attempts > 1 || task.state === "changes_requested";
const sat = (room: Room, personaId: string): boolean => room.moderator.id === personaId || room.parties.some((party) => party.id === personaId);

export function standingOf(board: AlwaysBlueBoard | null, personaId: string): AlwaysBlueStanding | null {
  return board?.ranking.find((standing) => standing.persona === personaId) ?? null;
}

export function backOf(personaId: string, tasks: readonly Task[] | null, rooms: readonly Room[] | null, standing: AlwaysBlueStanding | null): Back {
  const own = tasks?.filter((task) => task.persona_id === personaId);
  const facts: Fact[] = [
    { label: "Tasks finished", value: own === undefined ? NOT_LOADED : String(own.filter(finished).length) },
    { label: "Sent back for changes", value: own === undefined ? NOT_LOADED : String(own.filter(bounced).length) },
    { label: "War rooms sat in", value: rooms === null ? NOT_LOADED : String(rooms.filter((room) => sat(room, personaId)).length) },
  ];
  if (standing !== null) facts.push({ label: "Always Blue", value: `${count(standing.best, "blue throw", "blue throws")} in their best game, ${count(standing.games, "game", "games")}` });
  return { facts, note: BACK_NOTE };
}
