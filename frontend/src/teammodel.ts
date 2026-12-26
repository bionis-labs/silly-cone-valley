import { ApiError, type GoalSuggestion, type Persona } from "./api.ts";
import type { AnyEvent } from "./events.ts";
import { deskSpots, showPack } from "./pack.ts";
import { roleFacts } from "./profilemodel.ts";
import type { Look } from "./voxel.js";

export const maxBrief = 20000;
export const maxIdLength = 32;
export const deskCount = deskSpots(showPack).length;
export const reservedIds = ["owner", "engine", "none"];
export const reservedIdText = "That id is reserved.";
export const noFreeDeskText = "The office has no free desk.";

export const isCustom = (persona: Pick<Persona, "custom">): boolean => persona.custom === true;

export function withLook(persona: Persona, look: Look | null): Persona {
  const { look: _previous, ...rest } = persona;
  return look === null ? rest : { ...rest, look };
}

export function withTitle(persona: Persona, title: string | null): Persona {
  const { title: _previous, ...rest } = persona;
  return title === null || title === "" ? rest : { ...rest, title };
}

export function withProps(persona: Persona, props: readonly string[] | null): Persona {
  const { props: _previous, ...rest } = persona;
  return props === null || props.length === 0 ? rest : { ...rest, props: [...props] };
}

export type RoleChoice = { value: string; label: string };

export const addableRoles: RoleChoice[] = Object.entries(roleFacts)
  .filter(([role]) => role !== "host")
  .map(([value, facts]) => ({ value, label: facts.title }));

export const oldHostRoleFor = (incomingRole: string): string => (addableRoles.some((choice) => choice.value === incomingRole) ? incomingRole : "pm");

export const roleTitle = (role: string): string => roleFacts[role]?.title ?? role;

export function deriveId(name: string): string {
  return name
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, maxIdLength)
    .replace(/-+$/, "");
}

export const hasFreeDesk = (roster: Persona[]): boolean => roster.length < deskCount;

export function idProblem(id: string, roster: Persona[]): string {
  if (id === "") return "Enter an id, or type a name and one is filled in.";
  if (id.length > maxIdLength) return `The id is ${id.length} characters. The limit is ${maxIdLength}.`;
  if (!/^[a-z0-9-]+$/.test(id)) return "The id may only contain lowercase letters, digits and hyphens.";
  if (reservedIds.includes(id)) return reservedIdText;
  if (roster.some((persona) => persona.id === id)) return "There is already a persona with that id.";
  return "";
}

export type AddFields = { name: string; id: string; role: string; brief: string };
export type AddProblem = { field: "name" | "id" | "role" | "brief" | "desk"; text: string };

export function addProblem(fields: AddFields, roster: Persona[]): AddProblem | null {
  if (!hasFreeDesk(roster)) return { field: "desk", text: noFreeDeskText };
  if (fields.name.trim() === "") return { field: "name", text: "Enter a name." };
  const id = idProblem(fields.id, roster);
  if (id !== "") return { field: "id", text: id };
  if (!addableRoles.some((choice) => choice.value === fields.role)) return { field: "role", text: "Choose a role." };
  const brief = briefStatus(fields.brief, "");
  if (brief.over) return { field: "brief", text: brief.problem };
  return null;
}

const fieldLabels: Record<string, string> = { name: "Name", persona_id: "Id", role: "Role", brief: "Brief", old_host_role: "The old host's role", tier: "The tier", tool: "The tool", command: "The command", path: "The path" };

export function planFailure(error: unknown, fallback: (error: unknown) => string): string {
  if (!(error instanceof ApiError) || error.code !== "invalid") return fallback(error);
  const reason = error.message.replace(/^[a-z_]+: /, "");
  const label = fieldLabels[error.field ?? ""];
  const sentence = label !== undefined && /^[a-z]/.test(reason) ? `${label} ${reason}` : reason;
  return /[.!?]$/.test(sentence) ? sentence : `${sentence}.`;
}

export const madeHostText = (next: Pick<Persona, "name">, old: Pick<Persona, "name">, oldRole: string): string => `${next.name} is now the host. ${old.name} is now ${roleTitle(oldRole)}.`;

export const noHostText = "The office has no host to replace.";

export const sentHomeTail = "was sent home. Their history, notes and memory are kept.";

export const sentHomeText = (name: string): string => `${name} ${sentHomeTail}`;

export const hostStaysText = (name: string): string => `${name} is the host and stays on the floor. Make another persona host first to send ${name} home.`;

export function goingHome(persona: Persona, on: boolean): Persona {
  const { going_home: _previous, ...rest } = persona;
  return on ? { ...rest, going_home: true } : rest;
}

export function withSuggestion(persona: Persona, suggestion: GoalSuggestion): Persona {
  const previous = persona.suggestions ?? [];
  return previous.some((known) => known.id === suggestion.id) ? persona : { ...persona, suggestions: [...previous, suggestion] };
}

export function withoutSuggestion(persona: Persona, suggestionId: string): Persona {
  const { suggestions: previous = [], ...rest } = persona;
  const left = previous.filter((known) => known.id !== suggestionId);
  return left.length === 0 ? rest : { ...rest, suggestions: left };
}

export function waitingToHost(persona: Persona, oldHostRole: string | null): Persona {
  const { host_swap: _previous, ...rest } = persona;
  return oldHostRole === null ? rest : { ...rest, host_swap: { old_host_role: oldHostRole } };
}

export function changingRole(persona: Persona, role: string | null): Persona {
  const { next_role: _previous, ...rest } = persona;
  return role === null ? rest : { ...rest, next_role: role };
}

export const roleChangedText = (name: string, role: string): string => `${name} is now ${roleTitle(role)}.`;

export const roleKeptText = (name: string, role: string): string => `${name} stays ${roleTitle(role)}.`;

export const roleWaitsText = (name: string, role: string): string => `${name} becomes ${roleTitle(role)} when their current work ends.`;

const listed = (names: readonly string[]): string => (names.length < 2 ? names.join("") : `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`);

export const swapWaitingText = (names: readonly string[]): string => `The swap is waiting for ${listed(names)} to finish and happens by itself.`;

export const goingHomeText = (name: string): string => `${name} goes home when their current work ends. It happens by itself.`;

export type PendingChange = { text: string; cancel: string; cancelled: string };

export function pendingOf(persona: Persona, roster: readonly Persona[]): PendingChange | null {
  if (persona.host_swap !== undefined) {
    const host = roster.find((other) => other.role === "host");
    return {
      text: host === undefined ? `${persona.name} becomes the host once the host is free.` : `${persona.name} takes over as host from ${host.name} once both are free.${(host.suggestions?.length ?? 0) > 0 ? ` First accept or dismiss ${host.name}'s goal suggestions.` : ""}`,
      cancel: `Cancel making ${persona.name} the host`,
      cancelled: `${persona.name} will not become the host.`,
    };
  }
  if (persona.going_home === true) return { text: `${persona.name} goes home when their current work ends.`, cancel: `Cancel sending ${persona.name} home`, cancelled: `${persona.name} stays on the floor.` };
  if (persona.next_role !== undefined) return { text: roleWaitsText(persona.name, persona.next_role), cancel: `Cancel making ${persona.name} ${roleTitle(persona.next_role)}`, cancelled: roleKeptText(persona.name, persona.role) };
  return null;
}

export function pendingNote(event: AnyEvent, roster: readonly Persona[]): string | null {
  const known = (id: string) => roster.find((persona) => persona.id === id);
  if (event.type === "persona.role_changed" && event.data.from === "host") {
    const incoming = roster.find((persona) => persona.host_swap !== undefined);
    const old = known(event.data.persona_id);
    return incoming === undefined || old === undefined ? null : madeHostText(incoming, old, event.data.to);
  }
  if (event.type === "persona.role_changed") {
    const changed = known(event.data.persona_id);
    return changed?.next_role === event.data.to ? roleChangedText(changed.name, event.data.to) : null;
  }
  if (event.type === "persona.dismissed") {
    const leaving = known(event.data.persona_id);
    return leaving?.going_home === true ? sentHomeText(leaving.name) : null;
  }
  if (event.type === "persona.host_swap_dropped" && event.data.reason === "refused") {
    const name = known(event.data.persona_id)?.name;
    return name === undefined ? null : `${name} did not become the host. ${event.data.note}`.trim();
  }
  return null;
}

export type BriefStatus = { count: string; length: number; over: boolean; dirty: boolean; canSave: boolean; problem: string };

export function briefStatus(text: string, saved: string): BriefStatus {
  const length = [...text.trim()].length;
  const over = length > maxBrief;
  const dirty = text.trim() !== saved.trim();
  return {
    count: `${length.toLocaleString("en-US")} of ${maxBrief.toLocaleString("en-US")} characters`,
    length,
    over,
    dirty,
    canSave: dirty && !over,
    problem: over ? `The brief is ${length.toLocaleString("en-US")} characters. The limit is ${maxBrief.toLocaleString("en-US")}.` : "",
  };
}
