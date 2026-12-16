import type { Task } from "./api.ts";
import { blockedTargets, isOffer, moveTargets, stageOf, stageTitle, type MoveTarget, type Offer, type Stage } from "./board.ts";

export type Point = { x: number; y: number };

export type Rect = { left: number; top: number; right: number; bottom: number };

export type Zone = { group: string; stage: Stage | Offer; rect: Rect };

export type PointerKind = "mouse" | "pen" | "touch";

export const slop: Record<PointerKind, number> = { mouse: 5, pen: 5, touch: 8 };

export const holdMs = 500;

export const edgeBand = 56;

export const edgeStep = 18;

export type Drag =
  | { phase: "idle" }
  | { phase: "pressed"; id: string; group: string; pointer: number; kind: PointerKind; origin: Point }
  | { phase: "dragging"; id: string; group: string; pointer: number; kind: PointerKind; origin: Point; at: Point; over: Zone | null };

export type Abort = "escape" | "cancelled" | "capture" | "released" | "gone" | "unmounted";

export type Input = { type: "move"; at: Point } | { type: "hold" } | { type: "look" } | { type: "release"; at: Point } | { type: "abort"; why: Abort };

export type Outcome =
  | { kind: "none" }
  | { kind: "lifted" }
  | { kind: "moved" }
  | { kind: "tap" }
  | { kind: "scroll" }
  | { kind: "drop"; on: Zone | null }
  | { kind: "abort"; why: Abort; lifted: boolean };

export type Step = { state: Drag; outcome: Outcome };

export const pointerKind = (pointerType: string): PointerKind => (pointerType === "touch" || pointerType === "pen" ? pointerType : "mouse");

export const press = (id: string, group: string, pointer: number, kind: PointerKind, origin: Point): Drag => ({ phase: "pressed", id, group, pointer, kind, origin });

export function zoneAt(zones: Zone[], at: Point): Zone | null {
  return zones.find(({ rect }) => at.x >= rect.left && at.x < rect.right && at.y >= rect.top && at.y < rect.bottom) ?? null;
}

const none: Outcome = { kind: "none" };

export function step(state: Drag, input: Input, zones: () => Zone[]): Step {
  if (state.phase === "idle") return { state, outcome: none };
  if (input.type === "abort") return { state: { phase: "idle" }, outcome: { kind: "abort", why: input.why, lifted: state.phase === "dragging" } };
  if (state.phase === "pressed") return pressedStep(state, input, zones);
  switch (input.type) {
    case "move":
      return { state: { ...state, at: input.at, over: zoneAt(zones(), input.at) }, outcome: { kind: "moved" } };
    case "look":
      return { state: { ...state, over: zoneAt(zones(), state.at) }, outcome: { kind: "moved" } };
    case "release":
      return { state: { phase: "idle" }, outcome: { kind: "drop", on: zoneAt(zones(), input.at) } };
    default:
      return { state, outcome: none };
  }
}

function lifted(state: Extract<Drag, { phase: "pressed" }>, at: Point, zones: () => Zone[]): Step {
  return { state: { ...state, phase: "dragging", at, over: zoneAt(zones(), at) }, outcome: { kind: "lifted" } };
}

function pressedStep(state: Extract<Drag, { phase: "pressed" }>, input: Input, zones: () => Zone[]): Step {
  switch (input.type) {
    case "move":
      if (Math.hypot(input.at.x - state.origin.x, input.at.y - state.origin.y) < slop[state.kind]) return { state, outcome: none };
      return state.kind === "touch" ? { state: { phase: "idle" }, outcome: { kind: "scroll" } } : lifted(state, input.at, zones);
    case "hold":
      return state.kind === "touch" ? lifted(state, state.origin, zones) : { state, outcome: none };
    case "release":
      return { state: { phase: "idle" }, outcome: { kind: "tap" } };
    default:
      return { state, outcome: none };
  }
}

export function edgeScroll(y: number, height: number): number {
  const band = Math.min(edgeBand, height / 4);
  if (y < band) return -Math.ceil(edgeStep * Math.min(1, (band - y) / band));
  if (y > height - band) return Math.ceil(edgeStep * Math.min(1, (y - (height - band)) / band));
  return 0;
}

export type Verdict = { kind: "home" } | { kind: "legal"; target: MoveTarget } | { kind: "refused"; reason: string };

export const otherProjectReason = "A task stays in its own project's columns.";

export const offerReasons: Record<Offer, string> = { deferred: "Only a ready task can be set aside.", cancelled: "A done, cancelled or running task can't be cancelled here." };

export function verdictFor(task: Task, group: string, zone: Zone): Verdict {
  if (isOffer(zone.stage)) {
    const target = moveTargets(task).find((candidate) => candidate.to === zone.stage);
    return target === undefined ? { kind: "refused", reason: offerReasons[zone.stage] } : { kind: "legal", target };
  }
  if (zone.group !== group) return { kind: "refused", reason: otherProjectReason };
  if (zone.stage === stageOf(task)) return { kind: "home" };
  const target = moveTargets(task).find((candidate) => candidate.to === zone.stage);
  if (target !== undefined) return { kind: "legal", target };
  return { kind: "refused", reason: blockedTargets(task).find((entry) => entry.stage === zone.stage)!.reason };
}

export const dropHint = "Drop on a highlighted column, or on its own column to leave it.";

export const offerLabels: Record<Offer, string> = { deferred: "Defer", cancelled: "Cancel" };

export const offerCaptions: Record<Offer, string> = { deferred: "Drop to set it aside for later. Bring it back from Off the board.", cancelled: "Drop to cancel it. You confirm first, and it can't be undone." };

export const zoneTitle = (stage: Stage | Offer): string => (isOffer(stage) ? offerLabels[stage] : stageTitle(stage));

export function captionFor(zone: Zone, verdict: Verdict): string {
  switch (verdict.kind) {
    case "home":
      return "Drop to leave it where it is.";
    case "legal":
      if (isOffer(zone.stage)) return offerCaptions[zone.stage];
      return `Drop to move to ${stageTitle(zone.stage)}.${verdict.target.move === "start" ? " You pick who works on it." : verdict.target.move === "approve" ? " You confirm first." : ""}`;
    case "refused":
      return `${zoneTitle(zone.stage)}: ${verdict.reason}`;
  }
}

export const offerHint = (offers: Offer[]): string => ` At the bottom of the screen: ${offers.map((offer) => offerLabels[offer]).join(" and ")}.`;

export const liftedText = (title: string, kind: PointerKind, offers: Offer[] = []): string =>
  `Dragging ${title}. ${dropHint}${offers.length === 0 ? "" : offerHint(offers)}${kind === "touch" ? "" : " Press Escape to put it back."}`;

export const stayText = (task: Task): string => `${task.title} stays in ${stageTitle(stageOf(task))}.`;

export const goneText = (title: string): string => `${title} is no longer on the board. Nothing was moved.`;

export const movingText = (title: string): string => `${title} is already moving. Wait for the board to update.`;
