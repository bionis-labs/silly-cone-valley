import type { Thread } from "./api.ts";
import { detailsOf } from "./floornav.ts";
import type { FloorView, LinePart, StateKind } from "./floormodel.ts";
import type { Pack } from "./pack.ts";
import { plainSendHint, sendHint } from "./threadmodel.ts";
import type { Look } from "./voxel.js";

export const CARD_DELAY_MS = 400;
export const CARD_LEAVE_MS = 200;

export type PersonCard = { personaId: string; name: string; sub: string; look: Look; state: StateKind; word: string; line: LinePart[]; doing: LinePart[]; label: string };

export function personCardOf(view: FloorView, personaId: string, pack: Pack): PersonCard | null {
  const desk = view.desks.find((candidate) => candidate.personaId === personaId);
  if (desk === undefined) return null;
  const details = detailsOf(desk, pack);
  const sub = details.title === "" ? details.role : `${details.role}, ${details.title}`;
  return { personaId, name: details.name, sub, look: details.look, state: details.state, word: details.word, line: details.parts, doing: details.activity, label: `${details.name}, ${sub}, ${details.word}` };
}

export const hoverAllowed = (pointerType: string, onFloorMap: boolean): boolean => pointerType === "mouse" && !onFloorMap;

export const quickUnavailable = "Sending messages is not available right now.";

export const quickHintOf = (thread: Thread | null, blocked: boolean): string => {
  if (thread === null) return "";
  const hint = sendHint(thread, blocked);
  return hint === plainSendHint ? "" : hint;
};

export const quickSendLabel = (name: string): string => `Message to ${name}`;
