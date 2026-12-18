import type { LeisureSpot } from "./pack.ts";

export type Refusal = "busy" | "taken" | "closed";
export type Visit = { spot: LeisureSpot; refusal: Refusal | null; text: string };

const sentence = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1);

const refusalText = (name: string, spot: LeisureSpot, refusal: Refusal): string => {
  if (refusal === "busy") return `${name} is busy and walks back to the desk.`;
  if (refusal === "closed") return `${sentence(spot.where)} already has a game on. ${name} walks back to the desk.`;
  return `${sentence(spot.where)} is taken. ${name} walks back to the desk.`;
};

export const visitOf = (name: string, spot: LeisureSpot, refusal: Refusal | null): Visit => ({ spot, refusal, text: refusal === null ? `${name} goes to ${spot.where}.` : refusalText(name, spot, refusal) });

export const downLine = (name: string, visit: Visit | null): string => (visit === null ? `${name} walks back to the desk.` : visit.text);
