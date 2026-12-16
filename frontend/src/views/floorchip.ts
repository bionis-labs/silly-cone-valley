import { glyph, h } from "../dom.ts";
import { stateWord, type StateKind } from "../floormodel.ts";
import type { Pack } from "../pack.ts";

export const stateTones: Record<StateKind, string> = {
  needs_you: "signal",
  coned_off: "warning",
  working: "live",
  in_war_room: "live",
  done: "ok",
  in_review: "live",
  away: "idle",
  idle: "idle",
};

export const stateChip = (kind: StateKind, pack: Pack): HTMLElement => h("span", { class: "chip", "data-tone": stateTones[kind] }, glyph(pack.glyphs[kind]), stateWord({ kind }));
