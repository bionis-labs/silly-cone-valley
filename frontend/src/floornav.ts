import type { PropId } from "./deskmodel.ts";
import { deskParts, stateWord, taskIn, type Desk, type FloorView, type LinePart, type Need, type Source, type StateKind } from "./floormodel.ts";
import { seatedOf } from "./floorscene.ts";
import { roomLabel, type Pack, type RoomId } from "./pack.ts";
import type { Progress } from "./progressmodel.ts";
import { hrefOf } from "./router.ts";
import { roleWord } from "./roommodel.ts";
import type { Look } from "./voxel.js";

export type Dir = "left" | "right" | "up" | "down";
export type Point = { id: string; x: number; y: number };

export function nearestId(points: Point[], from: string, dir: Dir): string | null {
  const origin = points.find((point) => point.id === from);
  if (origin === undefined) return null;
  let best: { id: string; score: number } | null = null;
  for (const point of points) {
    if (point.id === from) continue;
    const dx = point.x - origin.x;
    const dy = point.y - origin.y;
    const along = dir === "right" ? dx : dir === "left" ? -dx : dir === "down" ? dy : -dy;
    if (along <= 0.5) continue;
    const across = dir === "left" || dir === "right" ? Math.abs(dy) : Math.abs(dx);
    if (across > 2 * along) continue;
    const score = along + 2 * across;
    if (best === null || score < best.score) best = { id: point.id, score };
  }
  return best?.id ?? null;
}

export type Seat = { id: string; room: RoomId };

export function roomStep(seats: Seat[], from: string, step: 1 | -1): string | null {
  const here = seats.find((seat) => seat.id === from);
  if (here === undefined) return null;
  const rooms = [...new Set(seats.map((seat) => seat.room))];
  const next = rooms[rooms.indexOf(here.room) + step];
  return next === undefined ? null : (seats.find((seat) => seat.room === next)?.id ?? null);
}

export const edgeId = (ids: string[], end: "first" | "last"): string | null => (end === "first" ? ids[0] : ids[ids.length - 1]) ?? null;

export type Command =
  | { kind: "move"; dir: Dir }
  | { kind: "room"; step: 1 | -1 }
  | { kind: "edge"; end: "first" | "last" }
  | { kind: "clear" }
  | { kind: "list" }
  | { kind: "describe" }
  | { kind: "zoom"; way: "in" | "out" }
  | { kind: "fit" }
  | { kind: "turn"; way: "left" | "right" }
  | { kind: "move-desk" }
  | { kind: "monitor" }
  | { kind: "help" }
  | { kind: "menu" }
  | { kind: "needs" };

const arrows: Record<string, Dir> = { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "up", ArrowDown: "down" };

export function commandOf(key: string, mods: { ctrl: boolean; meta: boolean; alt: boolean }, shortcuts = true): Command | null {
  if (mods.ctrl || mods.meta || mods.alt) return null;
  if (!shortcuts && key.length === 1) return null;
  const dir = arrows[key];
  if (dir !== undefined) return { kind: "move", dir };
  switch (key) {
    case "PageUp":
      return { kind: "room", step: -1 };
    case "PageDown":
      return { kind: "room", step: 1 };
    case "Home":
      return { kind: "edge", end: "first" };
    case "End":
      return { kind: "edge", end: "last" };
    case "Escape":
      return { kind: "clear" };
    case "l":
    case "L":
      return { kind: "list" };
    case "d":
    case "D":
      return { kind: "describe" };
    case "?":
      return { kind: "help" };
    case "o":
    case "O":
      return { kind: "menu" };
    case "n":
    case "N":
      return { kind: "needs" };
    case "m":
    case "M":
      return { kind: "move-desk" };
    case "w":
    case "W":
      return { kind: "monitor" };
    case "+":
    case "=":
      return { kind: "zoom", way: "in" };
    case "-":
    case "_":
      return { kind: "zoom", way: "out" };
    case "0":
      return { kind: "fit" };
    case "q":
    case "Q":
      return { kind: "turn", way: "left" };
    case "e":
    case "E":
      return { kind: "turn", way: "right" };
    default:
      return null;
  }
}

export const floorHelp =
  "Arrow keys move between people. Page Up and Page Down move between rooms. Home and End go to the first and last person. Space selects a person and opens their details beside them, and Escape closes them. Enter opens the person's page, or the chat for the host. M opens Move to desk for the person you are on. W opens their monitor, the changes in the folder they are working in. N shows what waits for you, O opens the office menu and the question mark lists every key and gesture. L shows the list and D describes the floor. Plus and minus zoom in and out, zero fits the floor and turns it to fill the window, and Q and E turn the floor a quarter to the left or the right.";

export const floorHelpWithoutLetters =
  "Arrow keys move between people. Page Up and Page Down move between rooms. Home and End go to the first and last person. Space selects a person and opens their details beside them, and Escape closes them. Enter opens the person's page, or the chat for the host. Single-key shortcuts are off in Settings: the office menu, the button after Needs you, has the list, the zoom, the turns and the help.";

export type HelpLine = { keys: string; does: string };

export const floorKeys: readonly HelpLine[] = [
  { keys: "Arrow keys", does: "Move between people" },
  { keys: "Page Up, Page Down", does: "Move between rooms" },
  { keys: "Home, End", does: "First and last person" },
  { keys: "Space", does: "Select a person and open their details" },
  { keys: "Enter", does: "Open their page, or chat with the host" },
  { keys: "Escape", does: "Close what is open" },
  { keys: "M", does: "Move the person you are on to another desk" },
  { keys: "W", does: "Their monitor, the changes in the folder they are working in" },
  { keys: "N", does: "What waits for you" },
  { keys: "O", does: "The office menu" },
  { keys: "L", does: "Show the list" },
  { keys: "D", does: "Describe the floor" },
  { keys: "Plus, Minus", does: "Zoom in and out" },
  { keys: "0", does: "Fit the floor and turn it to fill the window" },
  { keys: "Q, E", does: "Turn the floor a quarter left or right" },
  { keys: "?", does: "This list" },
];

export const floorGestures: readonly HelpLine[] = [
  { keys: "Click a person", does: "Their details, beside them" },
  { keys: "Double-click a person", does: "Their page, or the chat for the host" },
  { keys: "Drag a person", does: "Move them to another desk" },
  { keys: "Point at an empty desk", does: "Hire someone there" },
  { keys: "Click the cone", does: "What waits for you" },
  { keys: "Click the console on your desk", does: "The office menu" },
  { keys: "Click the lamp", does: "Switch the office between day and night" },
  { keys: "Click the office pet", does: "Pet it; Enter or Space does the same on its button" },
  { keys: "Click the wall, the pizza boxes or the circle", does: "Tasks, usage or the Always Blue board" },
  { keys: "Mouse wheel or pinch", does: "Zoom in and out, down to the whole floor" },
  { keys: "Drag", does: "Move around when zoomed in" },
  { keys: "Right-click a person", does: "Shortcuts to their chat, task, monitor and a war room" },
  { keys: "Hold Alt over a person", does: "A quick peek at their state and what they are doing now" },
  { keys: "Right-drag, or Control and drag", does: "Turn the floor; it settles on the nearest quarter" },
  { keys: "Double-click the floor", does: "Fit the floor and turn it to fill the window" },
];

const persona = (count: number) => `${count} ${count === 1 ? "persona" : "personas"}`;

export const mapLabel = (view: FloorView): string => `Floor, ${persona(seatedOf(view).length)}`;

export function groupLabel(label: string, desks: Desk[]): string {
  const needs = desks.filter((desk) => desk.state.kind === "needs_you").length;
  const coned = desks.filter((desk) => desk.state.kind === "coned_off").length;
  return [label, persona(desks.length), ...(needs === 0 ? [] : [needs === 1 ? "1 needs you" : `${needs} need you`]), ...(coned === 0 ? [] : [`${coned} coned off`])].join(", ");
}

export const selectionOf = (view: FloorView, id: string | null): string | null => (id !== null && seatedOf(view).some(({ desk }) => desk.personaId === id) ? id : null);

export type DetailsNeed = { key: string; label: string; text: string; source: Source; href: string };
export type DetailsLink = { label: string; href: string };
export type DetailsRoom = { id: string; topic: string; role: string; with: string; href: string };
export type Details = {
  personaId: string;
  name: string;
  role: string;
  look: Look;
  title: string;
  props: PropId[];
  room: string;
  roomId: RoomId | null;
  state: StateKind;
  word: string;
  parts: LinePart[];
  activity: LinePart[];
  also: LinePart[];
  progress: Progress | null;
  needs: DetailsNeed[];
  warRooms: DetailsRoom[];
  links: DetailsLink[];
  runId: string | null;
};

const needLabel = (need: Need): string => need.label ?? (need.key.startsWith("card:") ? "Open the request" : need.key.startsWith("goal:") ? "Open the goal" : need.key.startsWith("room:") ? "Open the war room" : "Open the task");

export function detailsOf(desk: Desk, pack: Pack): Details {
  const needs = desk.needs.map((need) => ({ key: need.key, label: needLabel(need), text: need.text, source: need.source, href: need.href }));
  const taskId = taskIn(desk.state);
  const taskHref = taskId === null ? null : hrefOf.task(taskId);
  const links: DetailsLink[] = [{ label: "Open profile", href: hrefOf.profile(desk.personaId) }, { label: "Open conversation", href: hrefOf.persona(desk.personaId) }];
  if (taskHref !== null && !needs.some((need) => need.href === taskHref)) links.push({ label: "Open the task", href: taskHref });
  if (desk.role !== "host") links.push({ label: "Open a war room", href: hrefOf.roomNew(desk.personaId) });
  return {
    personaId: desk.personaId,
    name: desk.name,
    role: desk.role,
    look: desk.look,
    title: desk.title,
    props: desk.props,
    room: roomLabel(pack, desk.room),
    roomId: desk.room,
    state: desk.state.kind,
    word: stateWord(desk.state),
    parts: desk.state.kind === "needs_you" ? [] : deskParts(desk),
    activity: desk.doingNow === "" ? desk.activity : [{ kind: "model", text: desk.doingNow }],
    also: desk.doingNow === "" ? [] : desk.tool,
    progress: desk.progress,
    needs,
    warRooms: desk.warRooms.map((room) => ({ id: room.id, topic: room.topic, role: roleWord(room.role), with: room.with, href: hrefOf.room(room.id) })),
    links,
    runId: desk.runId,
  };
}
