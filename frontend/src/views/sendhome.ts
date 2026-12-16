import { dismissPersona, isSessionEnded, messageOf, type Persona } from "../api.ts";
import { announce } from "../dom.ts";
import { entryOf } from "../hiremodel.ts";
import type { Store } from "../store.ts";
import { goingHomeText, sentHomeText } from "../teammodel.ts";
import { hireOne } from "./hirecommon.ts";
import { toast } from "./ui.ts";

export type SendHomeHooks = {
  sent: (persona: Persona) => void;
  ended: () => void;
  hiredBack?: () => void;
};

export type SendHome = (persona: Pick<Persona, "id" | "name">) => Promise<string>;

export function createSendHome(store: Store, hooks: SendHomeHooks): SendHome {
  async function hireBack(id: string) {
    const entry = store.hirable.find((candidate) => candidate.id === id);
    if (entry === undefined) return;
    const failure = await hireOne(store, entryOf(entry));
    if (failure === "") hooks.hiredBack?.();
    else toast(failure, { tone: "problem" });
  }

  return async (person) => {
    const waited = store.personaOf(person.id)?.going_home === true;
    try {
      const sent = await dismissPersona(person.id);
      if (sent.going_home === true) {
        announce(goingHomeText(person.name));
        return "";
      }
      const told = waited && store.personaOf(person.id) === undefined;
      hooks.sent(sent);
      if (!told) toast(sentHomeText(person.name), { action: { label: `Hire ${person.name} back`, run: () => void hireBack(person.id) } });
      return "";
    } catch (error) {
      if (isSessionEnded(error)) {
        hooks.ended();
        return "";
      }
      const sentence = messageOf(error);
      announce(sentence);
      return sentence;
    }
  };
}
