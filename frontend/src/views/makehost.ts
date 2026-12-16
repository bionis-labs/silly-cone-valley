import { isSessionEnded, makeHost, messageOf, type HostSwap, type Persona } from "../api.ts";
import { announce } from "../dom.ts";
import { onceKey } from "../idempotency.ts";
import type { Store } from "../store.ts";
import { toast } from "./ui.ts";
import { madeHostText, noHostText, oldHostRoleFor, planFailure, swapWaitingText } from "../teammodel.ts";

export type MakeHostHooks = {
  swapped: (swap: HostSwap) => void;
  ended: () => void;
};

export type MakeHost = (persona: Persona) => Promise<string>;

export function createMakeHost(store: Store, hooks: MakeHostHooks): MakeHost {
  const attempt = onceKey();

  return async (next) => {
    const old = store.roster.find((persona) => persona.role === "host");
    if (old === undefined) {
      announce(noHostText);
      return noHostText;
    }
    const oldRole = oldHostRoleFor(next.role);
    const waited = store.personaOf(next.id)?.host_swap !== undefined;
    try {
      const swap = await makeHost(next.id, oldRole, attempt.for(`${next.id}:${oldRole}`));
      attempt.done();
      if (swap.waiting_for !== undefined && swap.waiting_for.length > 0) {
        announce(swapWaitingText(swap.waiting_for));
        return "";
      }
      const told = waited && store.personaOf(next.id)?.host_swap === undefined;
      hooks.swapped(swap);
      if (!told) toast(madeHostText(swap.new_host, swap.old_host, swap.old_host.role));
      return "";
    } catch (error) {
      if (isSessionEnded(error)) {
        hooks.ended();
        return "";
      }
      const sentence = planFailure(error, messageOf);
      announce(sentence);
      return sentence;
    }
  };
}
