import type { AlwaysBlueBoard, AlwaysBlueStanding, Room, Task } from "./api.ts";

export type Fact = { label: string; value: string };
export type Back = { facts: Fact[] };

export const NOT_LOADED = "Not loaded yet";
export const FLIP_TO_BACK = "Show record";
export const FLIP_TO_FRONT = "Back to front";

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
    { label: "Got sent back", value: own === undefined ? NOT_LOADED : String(own.filter(bounced).length) },
    { label: "War rooms had", value: rooms === null ? NOT_LOADED : String(rooms.filter((room) => sat(room, personaId)).length) },
  ];
  if (standing !== null) facts.push({ label: "Always Blue PB", value: String(standing.best) });
  return { facts };
}
