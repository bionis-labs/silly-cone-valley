import type { ThreadItem } from "./api.ts";
import { animates, FIGURE_FRAME_MS, poseFor } from "./floorpose.ts";
import { stateWord, type FloorView, type StateKind } from "./floormodel.ts";
import type { Pack } from "./pack.ts";
import { replyTextOf } from "./replyactions.ts";
import { itemKey } from "./threadmodel.ts";
import type { Look, Pose } from "./voxel.js";

export const PRESENCE_FRAME_MS = FIGURE_FRAME_MS;

export type Presence = { kind: StateKind; word: string; look: Look; frames: readonly [Pose, Pose]; animated: boolean };

export function presenceOf(view: FloorView, personaId: string, pack: Pack): Presence | null {
  const desk = view.desks.find((candidate) => candidate.personaId === personaId);
  if (desk === undefined) return null;
  const kind = desk.state.kind;
  const rest = pack.art.states[kind].pose;
  return { kind, word: stateWord(desk.state), look: desk.look, frames: [poseFor(kind, rest, 0, 0), poseFor(kind, rest, 1, 0)], animated: animates(kind) };
}

export const poseAt = (presence: Presence, tick: number, motion: boolean): Pose => presence.frames[motion && presence.animated ? tick & 1 : 0];

export const nextFrameIn = (presence: Presence | null, motion: boolean, visible: boolean): number | null => (presence !== null && presence.animated && motion && visible ? PRESENCE_FRAME_MS : null);

export const landedKey = (items: readonly ThreadItem[]): string => {
  for (let at = items.length - 1; at >= 0; at--) if (replyTextOf(items[at]) !== null) return itemKey(items[at]);
  return "";
};

export type Lean = { seen: string | null; lean: boolean };

export function leanStep(seen: string | null, key: string, loaded: boolean): Lean {
  if (!loaded) return { seen, lean: false };
  if (seen === null) return { seen: key, lean: false };
  return { seen: key === "" ? seen : key, lean: key !== "" && key !== seen };
}
