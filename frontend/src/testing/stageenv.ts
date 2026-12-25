import { HAND_STATES } from "../floorhand.ts";
import type { Prefs } from "../prefs.ts";
import { tintOf } from "../floortint.ts";
import { choiceOf } from "../petmodel.ts";
import type { HandArt } from "../views/floorcursor.ts";
import type { FloorEnv } from "../views/floor.ts";
import { memoryPrefs } from "./prefskit.ts";
import { recordingFactory } from "./recording.ts";
import type { installDocument } from "./testdom.ts";

export type Settings = { origin: { x: number; y: number }; width: number; height: number; dpr: number; dark: boolean; narrow: boolean; reduced: boolean; visible: boolean; wall: number; time: number | null; wander: (() => number) | null; fidget: (() => number) | null; gameId: (() => string) | null; art: boolean };

export type Timer = { id: number; at: number; run: () => void };

export function testStage(fake: ReturnType<typeof installDocument>, settings: Partial<Settings> = {}, stored: Partial<Prefs> = {}) {
  const { prefs } = memoryPrefs({ pet: "none", ...stored });
  (globalThis as { window?: unknown }).window ??= { setInterval: () => 0, clearInterval: () => {} };
  const state: Settings = { origin: { x: 0, y: 0 }, width: 1000, height: 760, dpr: 1, dark: true, narrow: false, reduced: true, visible: true, wall: Date.parse("2026-11-28T12:00:00Z"), time: null, wander: null, fidget: null, gameId: null, art: true, ...settings };
  const timers: Timer[] = [];
  let timerId = 0;
  let timerNow = 0;
  const { make, made } = recordingFactory(fake);
  const frames: (() => void)[] = [];
  const watchers = new Set<() => void>();
  const altWatchers = new Set<(held: boolean) => void>();
  let clock = 0;
  let games = 0;
  const draws: number[] = [];
  const labels: number[] = [];
  const opened: string[] = [];
  const spoken: string[] = [];
  const guards: boolean[] = [];
  const chats = { count: 0 };
  fake.sizeOf = (element) => {
    if (element.getAttribute("data-level") === "card") return { width: 200, height: 56 };
    if (element.getAttribute("data-level") === "pill") return { width: 143, height: 34 };
    return { width: 25, height: 25 };
  };
  const env: FloorEnv = {
    measure: () => ({ width: state.width, height: state.height }),
    origin: () => state.origin,
    guardTouch: (guarded) => void guards.push(guarded),
    ratio: () => state.dpr,
    dark: () => state.dark,
    tint: () => tintOf(prefs.get().primary, prefs.get().accent),
    frame: (run) => void frames.push(run),
    clock: () => state.time ?? (clock += 1),
    alt: (changed) => {
      altWatchers.add(changed);
      return () => void altWatchers.delete(changed);
    },
    watch: (_stage, changed) => {
      watchers.add(changed);
      return () => void watchers.delete(changed);
    },
    canvas: make,
    narrow: () => state.narrow,
    drawn: (ms) => void draws.push(ms),
    laid: (ms) => void labels.push(ms),
    open: (href) => void opened.push(href),
    speak: (text) => void spoken.push(text),
    later: (ms, run) => {
      const timer = { id: (timerId += 1), at: timerNow + ms, run };
      timers.push(timer);
      return () => void timers.splice(0, timers.length, ...timers.filter((candidate) => candidate.id !== timer.id));
    },
    reduced: () => state.reduced,
    visible: () => state.visible,
    get wander() {
      return state.wander;
    },
    get fidget() {
      return state.fidget;
    },
    pet: () => choiceOf(prefs.get()),
    gameId: () => state.gameId?.() ?? `game-${(games += 1)}`,
    wall: () => state.wall,
    hands: () => prefs.get().hands,
    sprites: (ready) => {
      if (state.art) ready(Object.fromEntries(HAND_STATES.map((sprite) => [sprite, { sprite }])) as unknown as HandArt);
    },
    prefs,
    chat: () => void (chats.count += 1),
  };
  return {
    env,
    prefs,
    chats,
    state,
    made,
    frames,
    draws,
    labels,
    opened,
    spoken,
    guards,
    watchers,
    alt: (held: boolean) => [...altWatchers].forEach((changed) => changed(held)),
    timers,
    advance: (ms: number) => {
      const from = timerNow;
      const wall = state.wall;
      const until = from + ms;
      for (;;) {
        const due = timers.filter((timer) => timer.at <= until).sort((a, b) => a.at - b.at || a.id - b.id)[0];
        if (due === undefined) break;
        timers.splice(timers.indexOf(due), 1);
        timerNow = due.at;
        state.wall = wall + (timerNow - from);
        due.run();
      }
      timerNow = until;
      state.wall = wall + ms;
    },
    flush: () => frames.splice(0).forEach((run) => run()),
    changed: () => [...watchers].forEach((changed) => changed()),
  };
}
