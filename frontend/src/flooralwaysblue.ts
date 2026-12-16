import { BALL_SPINS, type BallState } from "./floorball.ts";
import type { Rng } from "./flooridle.ts";
import { facingOf, type Facing, type Waypoint } from "./floorpath.ts";
import type { Pose } from "./voxel.js";

export const BLUE_CHANCE = 0.8;
export const MIN_PLAYERS = 2;
export const MAX_PLAYERS = 4;
export const CATCH_CAP = 40;
export const FIRST_WINDUP = 1.2;
export const WINDUP = 0.7;
export const HOLD = 1.3;
export const CHEER = 2.4;
export const FLIGHT = 1.6;
export const TOSS = 14;
export const CHANT_BEAT = 2;
export const THROW_ARM = 0.45;
export const CATCH_ARM = 0.8;
export const OPENS = 0.1;
export const CLOSES = 0.9;
export const HAND_Z = 13;
export const MAX_SECONDS = FIRST_WINDUP + CATCH_CAP * (WINDUP + FLIGHT + HOLD) + CHEER;

const HAND_RIGHT = 0.55;
const HAND_FRONT = 0.1;

export type Colour = "blue" | "yellow";
export type Catch = { persona: string; colour: Colour };
export type GameRecord = { game_id: string; players: string[]; catches: Catch[] };
export type End = "yellow" | "capped" | "abandoned";

type Windup = { kind: "windup"; start: number; until: number };
type Flight = { kind: "flight"; colour: Colour; start: number; until: number };
type Hold = { kind: "hold"; colour: Colour; until: number };
type Done = { kind: "done" };
export type Phase = Windup | Flight | Hold | Done;

export type Game = {
  id: string;
  players: readonly string[];
  ring: readonly string[];
  thrower: string;
  places: ReadonlyMap<string, Waypoint>;
  middle: Waypoint;
  catches: readonly Catch[];
  phase: Phase;
  end: End | null;
  posted: boolean;
};

export type Ball = { pos: Waypoint; z: number; rise: number; state: BallState; spin: number };
export type Stance = { facing: Facing; pose: Pose };

const clamp = (value: number, low: number, high: number): number => Math.min(high, Math.max(low, value));

const FRAMES: readonly ((right: number, front: number) => Waypoint)[] = [(r, f) => [r, f], (r, f) => [-f, r], (r, f) => [-r, -f], (r, f) => [f, -r]];

export function handOf(place: Waypoint, facing: Facing): Waypoint {
  const [dx, dy] = FRAMES[facing](HAND_RIGHT, HAND_FRONT);
  return [place[0] + dx, place[1] + dy];
}

const placeOf = (game: Game, id: string): Waypoint => game.places.get(id) ?? [0, 0];

const facingIn = (game: Game, id: string): Facing => facingOf(placeOf(game, id), game.middle);

const handFor = (game: Game, id: string): Waypoint => handOf(placeOf(game, id), facingIn(game, id));

const middleOf = (places: readonly Waypoint[]): Waypoint => [places.reduce((sum, place) => sum + place[0], 0) / places.length, places.reduce((sum, place) => sum + place[1], 0) / places.length];

const pick = (ids: readonly string[], rng: Rng): string => ids[Math.min(ids.length - 1, Math.floor(rng() * ids.length))];

export function startGame(id: string, places: ReadonlyMap<string, Waypoint>, now: number, rng: Rng): Game | null {
  const ids = [...places.keys()].sort().slice(0, MAX_PLAYERS);
  if (ids.length < MIN_PLAYERS) return null;
  return { id, players: ids, ring: ids, thrower: pick(ids, rng), places, middle: middleOf(ids.map((player) => places.get(player)!)), catches: [], phase: windupOf(now, FIRST_WINDUP), end: null, posted: false };
}

const windupOf = (start: number, length = WINDUP): Windup => ({ kind: "windup", start, until: start + length });

export function stepGame(game: Game, now: number, rng: Rng): Game {
  let next = game;
  for (;;) {
    const phase = next.phase;
    if (phase.kind === "done" || now < phase.until) return next;
    switch (phase.kind) {
      case "windup": {
        const colour: Colour = rng() < BLUE_CHANCE ? "blue" : "yellow";
        next = { ...next, phase: { kind: "flight", colour, start: phase.until, until: phase.until + FLIGHT } };
        break;
      }
      case "flight": {
        const catches = [...next.catches, { persona: next.thrower, colour: phase.colour }];
        const end: End | null = phase.colour === "yellow" ? "yellow" : catches.length >= CATCH_CAP ? "capped" : null;
        next = { ...next, catches, end, phase: { kind: "hold", colour: phase.colour, until: phase.until + (end === null ? HOLD : CHEER) } };
        break;
      }
      case "hold": {
        next = { ...next, phase: next.end !== null ? { kind: "done" } : windupOf(phase.until) };
        break;
      }
    }
  }
}

export function leaveGame(game: Game, id: string, now: number, rng: Rng): Game {
  if (!game.ring.includes(id)) return game;
  const ring = game.ring.filter((member) => member !== id);
  const threw = id === game.thrower;
  if (game.phase.kind === "done") return { ...game, ring };
  if (game.end !== null) return { ...game, ring, phase: threw ? { kind: "done" } : game.phase };
  if (ring.length < MIN_PLAYERS) return { ...game, ring, end: "abandoned", phase: { kind: "done" } };
  if (!threw) return { ...game, ring };
  return { ...game, ring, thrower: pick(ring, rng), phase: windupOf(now) };
}

export function recordOf(game: Game): GameRecord | null {
  if (game.posted || (game.end !== "yellow" && game.end !== "capped")) return null;
  return { game_id: game.id, players: [...game.players], catches: game.catches.map((entry) => ({ ...entry })) };
}

export const posted = (game: Game): Game => ({ ...game, posted: true });

export const finished = (game: Game): boolean => game.phase.kind === "done";

export function ballAt(game: Game, now: number): Ball | null {
  const phase = game.phase;
  switch (phase.kind) {
    case "done":
      return null;
    case "windup":
      return { pos: handFor(game, game.thrower), z: HAND_Z, rise: 0, state: "blue", spin: 0 };
    case "hold":
      return { pos: handFor(game, game.thrower), z: HAND_Z, rise: 0, state: phase.colour, spin: 0 };
    case "flight": {
      const t = clamp((now - phase.start) / (phase.until - phase.start), 0, 1);
      const rise = TOSS * 4 * t * (1 - t);
      const state: BallState = t < OPENS ? "blue" : t > CLOSES ? phase.colour : "open";
      return { pos: handFor(game, game.thrower), z: HAND_Z + rise, rise, state, spin: Math.floor(t * 14) % BALL_SPINS };
    }
  }
}

const chantPose = (game: Game, id: string, now: number): Pose => ((Math.floor(now * CHANT_BEAT) + game.ring.filter((member) => member !== game.thrower).indexOf(id)) % 2 === 0 ? "wave0" : "wave1");

function throwPose(phase: Windup | Flight | Hold, now: number): Pose {
  if (phase.kind === "flight") return now - phase.start < THROW_ARM ? "wave1" : phase.until - now <= CATCH_ARM ? "wave0" : "still";
  return phase.kind === "windup" ? "wave1" : "wave0";
}

export function stancesOf(game: Game, now: number): Map<string, Stance> {
  const out = new Map<string, Stance>();
  const phase = game.phase;
  for (const id of game.ring) out.set(id, { facing: facingIn(game, id), pose: phase.kind === "done" ? "still" : id === game.thrower ? throwPose(phase, now) : chantPose(game, id, now) });
  return out;
}

export function namesText(names: readonly string[]): string {
  if (names.length <= 1) return names.join("");
  return `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`;
}

export const chantWords = "Always Blue!";

export const throwText = (others: readonly string[]): string => `Playing Always Blue with ${namesText(others)}: throwing until the first yellow, ${others.length === 1 ? "the other chants" : "the others chant"} "${chantWords}"`;

export const chantText = (thrower: string, others: readonly string[]): string => {
  const chant = `chanting "${chantWords}" for ${thrower}`;
  return others.every((name) => name === thrower) ? `Playing Always Blue: ${chant}` : `Playing Always Blue with ${namesText(others)}: ${chant}`;
};

export const waitText = "Waiting for someone to play Always Blue";
