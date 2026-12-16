import { fetchKnowledge } from "../api.ts";
import { h } from "../dom.ts";
import { keptLine } from "../knowledgemodel.ts";
import { hrefOf } from "../router.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";

export type PersonaKnowledge = { node: HTMLElement; close(): void };

export function createPersonaKnowledge(store: Pick<Store, "subscribe" | "epoch">, personaId: string): PersonaKnowledge {
  let closed = false;
  const loads = new Latest();
  const link = h("a", { id: "persona-knowledge-link", href: hrefOf.knowledge({ author: personaId }) });
  const node = h("p", { class: "hint", id: "persona-knowledge", hidden: true }, link);

  async function load() {
    const ticket = loads.begin();
    try {
      const next = await fetchKnowledge(`?author=${encodeURIComponent(personaId)}&limit=1`);
      if (closed || !loads.accept(ticket)) return;
      link.textContent = keptLine(next.matched);
      node.hidden = next.matched === 0;
    } catch {
      if (closed || !loads.isCurrent(ticket)) return;
    }
  }

  let seenEpoch = store.epoch;
  const stop = store.subscribe(() => {
    if (store.epoch === seenEpoch) return;
    seenEpoch = store.epoch;
    void load();
  });
  void load();
  return {
    node,
    close() {
      closed = true;
      stop();
    },
  };
}
