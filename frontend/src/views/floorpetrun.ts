import { clamp } from "../colour.ts";
import type { FloorView } from "../floormodel.ts";
import { officeOf } from "../flooroffice.ts";
import { seeded, type Rng } from "../flooridle.ts";
import type { PetDraw } from "../floorpet.ts";
import type { PathFinder } from "../floorpath.ts";
import { arrive, begin, deadlineOf, frameOf, goingOf, groundOf, pat, sleepPlace, stepPet, wordsOf, type Ground, type PetDesk, type PetFrame, type PetState } from "../floorpetlife.ts";
import { walkOf } from "../floorwalk.ts";
import { advance, emptyWalk, HIDDEN_SNAP, MAX_FRAME, placed, reached, walkingOf, type Target, type WalkState } from "../floorwalker.ts";
import type { Pack } from "../pack.ts";
import { animalWord, choiceKey, type PetChoice } from "../petmodel.ts";

export const PET_FRAME_MS = 1000 / 30;
const WAKE_MIN_MS = 50;

export type PetEnv = { clock: () => number; later: (ms: number, run: () => void) => () => void; wander: Rng | null };

export type PetRun = {
  configure: (choice: PetChoice) => void;
  sync: (view: FloorView | null, open: boolean, moving: boolean) => void;
  draw: () => PetDraw | null;
  key: () => string;
  words: () => string | null;
  name: () => string | null;
  label: () => string | null;
  sentence: () => string | null;
  pat: () => string | null;
  petted: () => boolean;
  stop: () => void;
};

export function petDesksOf(view: FloorView): PetDesk[] {
  return view.desks.flatMap((desk) => (desk.state.kind === "working" && desk.at !== null && desk.seat !== null && !desk.atWarRoom && desk.room !== null ? [{ id: desk.personaId, name: desk.name, at: desk.at, since: desk.workingSince }] : []));
}

const targetOf = (place: { stand: readonly [number, number] }): Target => ({ place: place.stand, facing: 0, seated: false });

export function createPetRun(pack: Pack, env: PetEnv, finder: () => PathFinder, changed: () => void): PetRun {
  let choice: PetChoice = { kind: "none" };
  let ground: Ground | null = null;
  let rng: Rng | null = null;
  let state: PetState | null = null;
  let walk: WalkState = emptyWalk;
  let desks: PetDesk[] = [];
  let last: readonly [number, number] = [0, 0];
  let lastAt: number | null = null;
  let hiddenAt: number | null = null;
  let live = false;
  let cancel: (() => void) | null = null;
  const now = (): number => env.clock() / 1000;

  const groundNow = (): Ground => (ground ??= groundOf(pack, walkOf(officeOf(pack)), finder()));
  const rngNow = (): Rng => (rng ??= seeded(Math.floor((env.wander ?? seeded(1))() * 4294967296)));

  function clear() {
    cancel?.();
    cancel = null;
    lastAt = null;
  }

  function home() {
    const place = sleepPlace(desks, groundNow(), null);
    const next = begin(desks, groundNow(), now(), rngNow());
    state = next;
    walk = place === null ? emptyWalk : { figures: new Map([["pet", placed(targetOf(place))]]), unreachable: [] };
    if (place !== null) last = place.stand;
  }

  function stillAsleep() {
    const current = state === null || state.phase === "pet" ? null : state.place;
    const want = sleepPlace(desks, groundNow(), current);
    const kept = state !== null && state.phase === "rest" && state.sleeping && want !== null && want.id === state.place.id && state.place.here === want.here;
    if (!kept) home();
  }

  function planned(): ReadonlyMap<string, Target> {
    if (state === null) return new Map();
    const place = (state.phase === "pet" ? state.then : state).place;
    return new Map([["pet", targetOf(place)]]);
  }

  function step(): boolean {
    if (state === null) return false;
    const at = now();
    const before = state;
    state = stepPet(state, at, desks, groundNow(), rngNow());
    const seconds = lastAt === null ? 0 : clamp(at - lastAt, 0, MAX_FRAME);
    lastAt = at;
    const targets = planned();
    if (state.phase !== "pet") walk = advance(walk, seconds, targets, finder());
    const going = goingOf(state);
    if (going !== null && reached(walk, "pet", targetOf(going))) state = arrive(state, at, rngNow());
    const moving = walkingOf(walk).get("pet");
    if (moving !== undefined) last = moving.pos;
    return before !== state || moving !== undefined;
  }

  function schedule() {
    cancel?.();
    cancel = null;
    if (!live || state === null) return;
    const walking = walkingOf(walk).has("pet") || goingOf(state) !== null;
    if (walking) {
      cancel = env.later(PET_FRAME_MS, tick);
      return;
    }
    const due = deadlineOf(state);
    if (due !== null) cancel = env.later(Math.max(WAKE_MIN_MS, due * 1000 - env.clock()), tick);
  }

  function tick() {
    cancel = null;
    if (!live) return;
    step();
    changed();
    schedule();
  }

  return {
    configure(next) {
      if (choiceKey(next) === choiceKey(choice)) return;
      const was = choice.kind;
      choice = next;
      if (next.kind === "none" || was === "none") {
        clear();
        state = null;
        walk = emptyWalk;
        live = false;
      }
    },
    sync(view, open, moving) {
      if (choice.kind === "none" || view === null) return;
      desks = petDesksOf(view);
      if (groundNow().nap === null && groundNow().spots.length === 0) return;
      if (!moving) {
        clear();
        live = false;
        stillAsleep();
        return;
      }
      if (!open) {
        clear();
        live = false;
        hiddenAt ??= env.clock();
        return;
      }
      const gone = hiddenAt === null ? 0 : (env.clock() - hiddenAt) / 1000;
      hiddenAt = null;
      const resumed = live;
      live = true;
      if (state === null || gone > HIDDEN_SNAP || !resumed) {
        if (state === null || gone > HIDDEN_SNAP || state.phase !== "rest" || !state.sleeping) home();
        else stillAsleep();
      }
      lastAt ??= now();
      step();
      schedule();
    },
    draw() {
      if (choice.kind === "none" || state === null) return null;
      const frame: PetFrame = frameOf(state, walkingOf(walk).get("pet"), last);
      return { animal: choice.kind, colour: choice.colour, ...frame };
    },
    key() {
      const draw = this.draw();
      return draw === null ? "" : [choiceKey(choice), Math.round(draw.pos[0] * 80), Math.round(draw.pos[1] * 80), draw.z, draw.facing, draw.heading === undefined ? "" : Math.round(draw.heading * 40), draw.pose].join(",");
    },
    words() {
      return choice.kind === "none" || state === null ? null : wordsOf(state);
    },
    name: () => (choice.kind === "none" ? null : choice.name),
    label() {
      return choice.kind === "none" || state === null ? null : `${choice.name}, ${animalWord(choice.kind)}, ${wordsOf(state)}`;
    },
    sentence() {
      return choice.kind === "none" || state === null ? null : `${choice.name} is ${wordsOf(state)}.`;
    },
    pat() {
      if (choice.kind === "none" || state === null) return null;
      if (live) {
        state = pat(state, now());
        schedule();
        changed();
      }
      return `${choice.name} purrs.`;
    },
    petted: () => state?.phase === "pet",
    stop() {
      clear();
      live = false;
    },
  };
}
