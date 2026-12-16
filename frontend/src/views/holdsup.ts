import { personaBust } from "../bust.ts";
import { h } from "../dom.ts";
import type { Store } from "../store.ts";
import { holdsText, holdsUp, type Held } from "../holdsmodel.ts";

const STACK = 3;

export const heldBy = (store: Store, personaId: string, taskId: string): Held => holdsUp(personaId, taskId, store.tasks);

export const heldTextOf = (store: Store, held: Held): string => holdsText(held, (id) => store.nameOf(id));

export function holdsLine(store: Store, held: Held): HTMLElement | null {
  const text = heldTextOf(store, held);
  if (text === "") return null;
  const busts = held.people.slice(0, STACK).map((id, at) => personaBust(store.bustOf(id), "sm", at === 0 ? "waiting" : "idle"));
  return h("p", { class: "holds-up" }, h("span", { class: "holds-stack" }, ...busts), h("span", {}, text));
}
