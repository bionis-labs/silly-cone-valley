import { messageOf, setPersonaDesk, swapPersonaDesks } from "../api.ts";
import { announce } from "../dom.ts";
import type { Move } from "../deskmove.ts";
import type { Store } from "../store.ts";
import { hireWith } from "./hirecommon.ts";
import { workingOf } from "./working.ts";

export type Outcome = { done: true } | { done: false; sentence: string };

export type DeskActions = {
  allowed: (move: Move["kind"]) => boolean;
  busy: (id: string) => boolean;
  run: (move: Move) => Promise<Outcome>;
  subscribe: (listener: () => void) => () => void;
};

const capability: Record<Move["kind"], string[]> = { set: ["persona.set_desk"], swap: ["persona.swap_desks"], hire: ["persona.hire"] };

export function createDeskActions(store: Store, speak: (text: string) => void = announce): DeskActions {
  const working = workingOf(store);

  async function send(move: Move) {
    switch (move.kind) {
      case "set":
        return store.seated([await setPersonaDesk(move.mover.id, move.desk.id)]);
      case "swap":
        return store.seated((await swapPersonaDesks(move.mover.id, move.other.id)).personas);
      case "hire":
        return hireWith(store, move.mover.id, move.desk.id);
    }
  }

  return {
    allowed: (kind) => capability[kind].every((name) => store.can(name)),
    busy: (id) => working.has(id),
    subscribe: working.subscribe,
    async run(move) {
      if (move.ids.some((id) => working.has(id))) return { done: false, sentence: "The last move is still being saved." };
      working.add(move.ids);
      let outcome: Outcome = { done: true };
      try {
        await send(move);
        speak(move.done);
      } catch (error) {
        const sentence = messageOf(error);
        speak(`${move.failed} ${sentence}`);
        outcome = { done: false, sentence };
      }
      working.remove(move.ids);
      return outcome;
    },
  };
}
