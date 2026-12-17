import type { Lane, Room, RoomDetail, RoomParty, RoomsUsage, RoomState, RoomStatement, Task } from "./api.ts";
import { clockTime, tokens } from "./format.ts";

export const ENDED_WINDOW_MS = 24 * 60 * 60 * 1000;
export const INBOX_ROOMS = 10;

const stateLabels: Record<RoomState, string> = { open: "Talking", deciding: "Deciding", decided: "Decided", escalated: "Needs you", closed: "Closed" };
const stateTones: Record<RoomState, string> = { open: "live", deciding: "live", decided: "ok", escalated: "signal", closed: "idle" };

export const roomStateLabel = (state: RoomState): string => stateLabels[state] ?? state;

export const roomStateTone = (state: RoomState): string => stateTones[state] ?? "idle";

export const isLive = (room: Pick<Room, "state">): boolean => room.state === "open" || room.state === "deciding";

export const roomsNeedingYou = (rooms: Room[]): Room[] => rooms.filter((room) => room.state === "escalated" && room.task_id === "");

export const roomsOfTask = (rooms: Room[], taskId: string): Room[] => rooms.filter((room) => room.task_id === taskId);

export function roomNeedingYouFor(rooms: Room[], task: Pick<Task, "id" | "attempts">): Room | undefined {
  return rooms.find((room) => room.task_id === task.id && room.attempt === task.attempts && (room.state === "escalated" || (room.state === "closed" && room.closed_by === "owner")));
}

export type Hold = { kind: "none" | "wait" | "need"; text: string };

export function holdOf(room: Room, task: Pick<Task, "id" | "attempts">): Hold {
  if (room.kind === "owner" || room.task_id !== task.id || task.attempts !== room.attempt) return { kind: "none", text: "" };
  switch (room.state) {
    case "open":
    case "deciding":
      return { kind: "wait", text: `in a war room: ${room.topic}` };
    case "escalated":
      return { kind: "need", text: `needs you: ${room.ending}` };
    case "closed":
      return room.closed_by === "owner" ? { kind: "need", text: "needs you: you closed the war room" } : { kind: "none", text: "" };
    default:
      return { kind: "none", text: "" };
  }
}

const seenAt = (room: Room): number => Date.parse(room.ended_at ?? room.opened_at);

export function inboxRooms(rooms: Room[], now: number): Room[] {
  const newestFirst = (a: Room, b: Room) => seenAt(b) - seenAt(a);
  const needs = rooms.filter((room) => room.state === "escalated").sort(newestFirst);
  const others = rooms.filter((room) => room.state !== "escalated" && (isLive(room) || now - seenAt(room) < ENDED_WINDOW_MS)).sort(newestFirst);
  return [...needs, ...others.slice(0, Math.max(0, INBOX_ROOMS - needs.length))];
}

const names = (parties: RoomParty[]): string => parties.map((party) => party.name).join(" and ");

export const partiesLine = (room: Pick<Room, "parties">): string => names(room.parties);

export type Role = "party" | "moderator";

export function roleIn(room: Pick<Room, "parties" | "moderator">, personaId: string): Role | null {
  if (room.moderator.id === personaId) return "moderator";
  return room.parties.some((party) => party.id === personaId) ? "party" : null;
}

export function liveRoomsOf(rooms: Room[], personaId: string): Room[] {
  return rooms.filter((room) => isLive(room) && roleIn(room, personaId) !== null);
}

export function withWhom(room: Pick<Room, "parties" | "moderator">, personaId: string, nameOf: (party: RoomParty) => string): string {
  if (room.moderator.id === personaId) return room.parties.map(nameOf).join(" and ");
  return room.parties.filter((party) => party.id !== personaId).map(nameOf).join(" and ");
}

export const roleWord = (role: Role): string => (role === "moderator" ? "Moderator" : "Party");

const openedBy: Record<string, string> = {
  owner: "You opened this war room.",
  review_pingpong: "It opened by itself: the reviewer asked for changes twice in a row in the same category.",
  work_block: "It opened by itself: a builder reported a block that names another task.",
  merge_conflict: "It opened by itself: two merges in a row conflicted.",
};

export function whyOpened(room: Pick<Room, "kind" | "conversed" | "ending">): string {
  const why = openedBy[room.kind] ?? "It opened by itself.";
  return room.conversed ? why : `${why} It opened sent to you, with no turns. ${room.ending}`;
}

export function endingLine(room: Pick<Room, "state" | "ending" | "closed_by">): string {
  if (room.state === "escalated") return `Sent to you: ${room.ending}`;
  if (room.state !== "closed") return "";
  const by = room.closed_by === "owner" ? "you" : "the engine";
  if (room.closed_by === "owner" && (room.ending === "" || room.ending === "you closed the war room")) return "You closed the war room.";
  return room.ending === "" ? `Closed by ${by}.` : `Closed by ${by}: ${room.ending}`;
}

const stanceWords: Record<string, string> = { propose: "proposes", support: "supports", object: "objects", question: "asks", agree: "agrees" };

export type Speaker = { name: string; detail: string; mine: boolean };

export function speakerOf(said: Pick<RoomStatement, "part" | "name" | "round" | "stance">): Speaker {
  const stance = stanceWords[said.stance] ?? said.stance;
  switch (said.part) {
    case "owner":
      return { name: "You", detail: "", mine: true };
    case "summary":
      return { name: said.name, detail: ", summary of round 1", mine: false };
    case "proposal":
      return { name: said.name, detail: ", proposed decision", mine: false };
    case "no_agreement":
      return { name: said.name, detail: ", found no agreement", mine: false };
    case "answer":
      return { name: said.name, detail: `, answer, ${stance}`, mine: false };
    default:
      return { name: said.name, detail: `, round ${said.round}, ${stance}`, mine: false };
  }
}

const turnSpeakers: ("a" | "b" | "host")[] = ["a", "a", "b", "host", "b", "a", "host", "a", "b"];

export function nextSpeakers(room: Pick<RoomDetail, "state" | "said" | "parties" | "moderator">): RoomParty[] {
  if (room.state !== "open" && room.state !== "deciding") return [];
  const spoke = new Set(room.said.filter((said) => said.part !== "owner").map((said) => said.turn));
  const turns = room.state === "open" ? [1, 2, 3, 4, 5, 6] : [7, 8];
  const pending = room.state === "open" ? turns.filter((turn) => !spoke.has(turn)).slice(0, 1) : turns.filter((turn) => !spoke.has(turn));
  return pending.map((turn) => (turnSpeakers[turn] === "host" ? room.moderator : turnSpeakers[turn] === "a" ? room.parties[0] : room.parties[1]));
}

type Turning = Pick<RoomDetail, "state" | "said" | "parties" | "moderator" | "waiting" | "turn_run_id">;

export function writingNow(room: Turning, runPersona = ""): RoomParty[] {
  if (room.turn_run_id === "") return [];
  const next = nextSpeakers(room);
  const known = next.filter((party) => party.id === runPersona);
  if (known.length > 0) return known;
  return next.length === 1 ? next : [];
}

export function waitingLine(room: Turning, lane: Lane | null, runPersona = ""): string {
  if (room.state !== "open" && room.state !== "deciding") return "";
  const next = nextSpeakers(room);
  const who = names(next);
  if (room.turn_run_id !== "") {
    const writing = writingNow(room, runPersona);
    return writing.length > 0 ? `${names(writing)} is writing now.` : "Waiting for both answers.";
  }
  switch (room.waiting) {
    case "":
      return "";
    case "runtime":
      return "Waiting: Claude Code cannot be used. Fix it on the Floor and the room goes on by itself.";
    case "paused":
      if (lane?.paused && lane.reason === "usage_limit" && lane.resumes_at) return `Waiting: the usage limit resets at ${clockTime(lane.resumes_at)}.`;
      return "Waiting: runs are paused. The room goes on when they resume.";
    case "persona":
      return next.length === 1 ? `Waiting for ${who}, who has another run live.` : "Waiting for a persona who has another run live.";
    case "slots":
      return "Waiting: every run slot is in use. The next turn starts when one frees up.";
    case "answer":
      return next.length === 1 ? `Waiting for your answer to ${who}'s question. The turn starts again when you answer.` : "Waiting for your answer to a question. The turn starts again when you answer.";
    default:
      return "Waiting for a free place to run the next turn.";
  }
}

export function announcementFor(room: Pick<Room, "state" | "ending" | "closed_by" | "topic">): string {
  switch (room.state) {
    case "open":
      return "The war room is talking.";
    case "deciding":
      return "The war room is deciding.";
    case "decided":
      return "The war room decided.";
    case "escalated":
      return `The war room needs you. ${room.ending}`;
    case "closed":
      return room.closed_by === "owner" ? "You closed the war room." : "The war room was closed.";
  }
}

export function needText(room: Pick<Room, "topic">): string {
  return `War room needs you: ${room.topic}`;
}

export const overruleNote = "An overrule applies from the task's next start. Stop the task and start it again to apply it now.";

export const noRoomsUsageText = "No war room opened in this period.";

export function roomsUsageFacts(rooms: RoomsUsage): { label: string; value: string }[] {
  if (rooms.opened === 0 && rooms.runs === 0) return [];
  return [
    { label: "Opened", value: String(rooms.opened) },
    { label: "Decided", value: String(rooms.decided) },
    { label: "Sent to you", value: String(rooms.to_you) },
    { label: "Closed", value: String(rooms.closed) },
    { label: "Runs used", value: String(rooms.runs) },
    { label: "Tokens in", value: tokens(rooms.input_tokens) },
    { label: "Tokens out", value: tokens(rooms.output_tokens) },
  ];
}

export const canDecide = (room: Pick<Room, "state">): boolean => room.state !== "closed";

export const canClose = (room: Pick<Room, "state">): boolean => room.state === "open" || room.state === "deciding" || room.state === "escalated";

export const decideLabel = (room: Pick<Room, "state">): string => (room.state === "decided" ? "Overrule" : "Decide");

export const decideSendLabel = (room: Pick<Room, "state">): string => (room.state === "decided" ? "Send overrule" : "Send decision");

export function pickablePersonas<P extends { id: string; role: string }>(roster: P[]): P[] {
  return roster.filter((persona) => persona.role !== "host");
}

export function openProblem(first: string, second: string, topic: string): string {
  if (first === "" || second === "") return "Pick two personas.";
  if (first === second) return "Pick two different personas.";
  if (topic.trim() === "") return "Write the topic they should settle.";
  return "";
}
