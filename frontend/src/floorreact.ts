import type { OwnerFrame } from "./floorowner.ts";
import type { FloorView, Need } from "./floormodel.ts";
import type { Level } from "./floorusage.ts";
import type { OwnerPose } from "./voxelowner.ts";

export const CHEER_FLIP = 0.5;
export const REACTION_POSES: readonly OwnerPose[] = ["lookup", "slump", "cheer0", "cheer1"];

export type Cause = { push: boolean; level: Level | null; shipped: { what: "goal" } | null };
export type Reaction = { kind: "cheer" | "lookup" | "slump"; words: string };

const pushKey = /^(confirmation:|goal:.+:ship$)/;

export const pushWaiting = (view: Pick<FloorView, "desks" | "you">): boolean => [...view.desks.flatMap((desk) => desk.needs), ...view.you].some((need: Need) => pushKey.test(need.key));

export function reactionOf({ push, level, shipped }: Cause): Reaction | null {
  if (shipped !== null) return { kind: "cheer", words: `You are cheering: a ${shipped.what} was pushed.` };
  if (push) return { kind: "lookup", words: "You are looking up: a push is waiting." };
  if (level === "high" || level === "full") return { kind: "slump", words: "You are slumped: the usage stack is high." };
  return null;
}

export function reactionFrame(reaction: Reaction, seconds: number): OwnerFrame {
  const pose: OwnerPose = reaction.kind === "cheer" ? (Math.floor(seconds / CHEER_FLIP) % 2 === 0 ? "cheer0" : "cheer1") : reaction.kind;
  return { pose, heading: 0 };
}
