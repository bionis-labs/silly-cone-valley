import { clamp } from "./colour.ts";
import type { Rng } from "./flooridle.ts";
import { headingFoot, type Scene } from "./floorscene.ts";
import type { OwnerPose } from "./voxelowner.ts";

export const REST_MIN = 25;
export const REST_MAX = 75;
export const FIDGET_FPS = 30;

export const FIDGET_ACTS = ["stretch", "sip", "lean", "phone", "music", "glance", "spin"] as const;
export type FidgetAct = (typeof FIDGET_ACTS)[number];
export type OwnerFrame = { pose: OwnerPose | "still"; heading: number };
export type Fidget = { phase: "resting"; until: number; last: FidgetAct | null } | { phase: "acting"; act: FidgetAct; since: number };

type Key = OwnerFrame & { at: number };

const TURN = Math.PI * 2;
const LOOK = 0.75;

const key = (at: number, pose: OwnerFrame["pose"], heading = 0): Key => ({ at, pose, heading });

const beats = (count: number, every: number, up: OwnerPose, down: OwnerPose): Key[] => Array.from({ length: count }, (_, k) => key(k * every, k % 2 === 0 ? up : down));

export const ACTS: Record<FidgetAct, { words: string; keys: readonly Key[] }> = {
  stretch: { words: "You are stretching.", keys: [key(0, "stretch0"), key(0.35, "stretch1"), key(2.4, "stretch0"), key(2.8, "still")] },
  sip: { words: "You are sipping your coffee.", keys: [key(0, "sip0"), key(0.5, "sip1"), key(2.1, "sip0"), key(3, "sip1"), key(3.9, "sip0"), key(4.4, "still")] },
  lean: { words: "You are leaning back, hands behind your head.", keys: [key(0, "lean"), key(5, "still")] },
  phone: { words: "You are checking your phone.", keys: [key(0, "phone0"), key(0.6, "phone1"), key(0.9, "phone0"), key(1.6, "phone1"), key(1.9, "phone0"), key(2.3, "phone1"), key(2.6, "phone0"), key(4.2, "still")] },
  music: { words: "You are nodding along to music.", keys: [...beats(14, 0.3, "nod0", "nod1"), key(4.2, "still")] },
  glance: { words: "You are looking around the office.", keys: [key(0, "still"), key(0.45, "still", LOOK), key(1.5, "still", LOOK), key(2.2, "still", -LOOK), key(3.2, "still", -LOOK), key(3.65, "still")] },
  spin: { words: "You are spinning in your chair.", keys: [key(0, "still"), key(2.4, "still", TURN)] },
};

export const STILL: OwnerFrame = { pose: "still", heading: 0 };

export const lengthOf = (act: FidgetAct): number => ACTS[act].keys[ACTS[act].keys.length - 1].at;

const between = (rng: Rng, low: number, high: number): number => low + rng() * (high - low);

const resting = (now: number, rng: Rng, last: FidgetAct | null): Fidget => ({ phase: "resting", until: now + between(rng, REST_MIN, REST_MAX), last });

export function stepFidget(fidget: Fidget | null, now: number, rng: Rng): Fidget {
  if (fidget === null) return resting(now, rng, null);
  if (fidget.phase === "acting") return now < fidget.since + lengthOf(fidget.act) ? fidget : resting(now, rng, fidget.act);
  if (now < fidget.until) return fidget;
  const choices = FIDGET_ACTS.filter((act) => act !== fidget.last);
  return { phase: "acting", act: choices[Math.min(choices.length - 1, Math.floor(rng() * choices.length))], since: now };
}

function segmentOf(fidget: Fidget | null, now: number): { from: Key; to: Key; t: number } | null {
  if (fidget === null || fidget.phase === "resting") return null;
  const keys = ACTS[fidget.act].keys;
  const next = keys.findIndex((candidate) => fidget.since + candidate.at > now);
  return next <= 0 ? null : { from: keys[next - 1], to: keys[next], t: now - fidget.since };
}

const level = (heading: number): number => {
  const turned = Math.atan2(Math.sin(heading), Math.cos(heading));
  return Math.abs(turned) < 1e-9 ? 0 : turned;
};

export function frameOf(fidget: Fidget | null, now: number): OwnerFrame {
  const segment = segmentOf(fidget, now);
  if (segment === null) return STILL;
  const { from, to, t } = segment;
  if (from.heading === to.heading) return { pose: from.pose, heading: level(from.heading) };
  const shown = Math.floor(t * FIDGET_FPS) / FIDGET_FPS;
  const k = clamp((shown - from.at) / (to.at - from.at), 0, 1);
  return { pose: from.pose, heading: level(from.heading + (to.heading - from.heading) * k * k * (3 - 2 * k)) };
}

export const turningAt = (fidget: Fidget | null, now: number): boolean => {
  const segment = segmentOf(fidget, now);
  return segment !== null && segment.from.heading !== segment.to.heading;
};

export function dueOf(fidget: Fidget | null, now: number): number | null {
  if (fidget === null) return null;
  if (fidget.phase === "resting") return fidget.until;
  const segment = segmentOf(fidget, now);
  return fidget.since + (segment === null ? lengthOf(fidget.act) : segment.to.at);
}

export const fidgetText = (fidget: Fidget | null): string | null => (fidget?.phase === "acting" ? ACTS[fidget.act].words : null);

export const ownerKey = (frame: OwnerFrame): string => (frame.heading === 0 ? frame.pose : `${frame.pose}@${frame.heading.toFixed(4)}`);

export function withFidget(scene: Scene, frame: OwnerFrame): Scene {
  if (frame.pose === "still" && frame.heading === 0) return scene;
  const turned = frame.heading === 0 ? {} : { heading: frame.heading };
  const objects = scene.objects.map((object) => (object.kind === "figure" && object.personaId === null ? { ...object, pose: frame.pose, ...turned, foot: headingFoot(object.x, object.y, frame.heading) } : object));
  return { ...scene, objects };
}
