import type { FloorView } from "./floormodel.ts";
import { roomLabel, type Pack, type PackDesk } from "./pack.ts";

export type Mover = { id: string; name: string; host: boolean; hire: boolean };
export type Holder = { id: string; name: string };
export type Verdict = "free" | "swap" | "here" | "blocked";
export type DeskTarget = { desk: PackDesk; place: string; verdict: Verdict; holder: Holder | null; text: string };

export const hostSits = "The host sits at the host desk.";
export const hostsDesk = "That is the host's desk.";
export const sitsThere = (name: string): string => `${name} sits there. Pick a free desk.`;

const grid = /-(\d+)-(\d+)$/;

export function deskPlace(pack: Pack, desk: PackDesk): string {
  const found = grid.exec(desk.id);
  const room = roomLabel(pack, desk.room);
  return found === null ? room : `${room}, desk ${found[1]}-${found[2]}`;
}

export const seatedMover = (id: string, name: string, role: string): Mover => ({ id, name, host: role === "host", hire: false });

export const newcomer = (id: string, name: string, role: string): Mover => ({ id, name, host: role === "host", hire: true });

export function targetsOf(pack: Pack, view: FloorView, mover: Mover): DeskTarget[] {
  const holders = new Map<string, Holder>(view.desks.flatMap((desk) => (desk.seat === null ? [] : [[desk.seat.id, { id: desk.personaId, name: desk.name }] as const])));
  return pack.desks.map((desk): DeskTarget => {
    const place = deskPlace(pack, desk);
    const holder = holders.get(desk.id) ?? null;
    const of = (verdict: Verdict, text: string): DeskTarget => ({ desk, place, verdict, holder, text });
    if (holder !== null && holder.id === mover.id) return of("here", `${mover.name} sits here.`);
    if (mover.host) return of("blocked", hostSits);
    if (desk.id === pack.hostDesk) return of("blocked", hostsDesk);
    if (holder === null) return of("free", mover.hire ? `Hire ${mover.name} at ${place}.` : `Move ${mover.name} to ${place}.`);
    if (mover.hire) return of("blocked", sitsThere(holder.name));
    return of("swap", `Swap ${mover.name} with ${holder.name} at ${place}.`);
  });
}

export type Move =
  | { kind: "set"; mover: Mover; desk: PackDesk; ids: string[]; done: string; failed: string }
  | { kind: "swap"; mover: Mover; other: Holder; desk: PackDesk; ids: string[]; done: string; failed: string }
  | { kind: "hire"; mover: Mover; desk: PackDesk; ids: string[]; done: string; failed: string };

export function moveOf(mover: Mover, target: DeskTarget): Move | null {
  if (target.verdict === "here") return null;
  const { desk, place, holder } = target;
  if (mover.hire) return { kind: "hire", mover, desk, ids: [mover.id], done: `${mover.name} is on the floor at ${place}.`, failed: `${mover.name} was not hired.` };
  if (target.verdict === "swap" && holder !== null) {
    return { kind: "swap", mover, other: holder, desk, ids: [mover.id, holder.id], done: `${mover.name} and ${holder.name} swapped desks.`, failed: `${mover.name} and ${holder.name} were not swapped.` };
  }
  return { kind: "set", mover, desk, ids: [mover.id], done: `${mover.name} moved to ${place}.`, failed: `${mover.name} was not moved.` };
}

export const hostKeeps = (name: string): string => `${name} is the host and keeps the host desk. Make someone else host first.`;

export const liftedLine = (name: string): string => `Dragging ${name}. Drop on a desk, a seat or the floor, or press Escape to put them back.`;

export const stayLine = (name: string, place: string): string => `${name} stays at ${place}.`;

export type Menu = { free: DeskTarget[]; swap: DeskTarget[]; note: string };

export function menuOf(targets: DeskTarget[], mover: Mover): Menu {
  if (mover.host) return { free: [], swap: [], note: hostKeeps(mover.name) };
  return { free: targets.filter((target) => target.verdict === "free"), swap: targets.filter((target) => target.verdict === "swap"), note: "" };
}

export const menuLabel = (target: DeskTarget): string => (target.verdict === "swap" && target.holder !== null ? `${target.place}: swap with ${target.holder.name}` : target.place);
