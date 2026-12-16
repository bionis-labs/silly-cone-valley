import { fetchKnowledge, type KnowledgeEntry } from "../api.ts";
import { bdi, chip, h } from "../dom.ts";
import { visible } from "../format.ts";
import { hrefOf } from "../router.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";

export type TaskKnowledge = { node: HTMLElement; reload(): void; close(): void };

export const keptTitle = "Knowledge this task kept";

export function createTaskKnowledge(store: Pick<Store, "subscribe" | "epoch">, taskId: string): TaskKnowledge {
  let entries: KnowledgeEntry[] = [];
  let closed = false;
  const loads = new Latest();
  const node = h("section", { class: "panel task-knowledge", "aria-labelledby": "task-knowledge-title", hidden: true });

  function render() {
    node.hidden = entries.length === 0;
    node.replaceChildren(
      h("h2", { id: "task-knowledge-title" }, keptTitle),
      h(
        "ul",
        { class: "rows", "aria-label": keptTitle },
        ...entries.map((entry) =>
          h("li", {}, h("a", { class: "row-title", href: hrefOf.knowledgeEntry(entry.id) }, bdi(visible(entry.title))), " ", entry.status === "retired" ? chip("Retired", "idle") : null),
        ),
      ),
    );
  }

  async function load() {
    const ticket = loads.begin();
    try {
      const next = await fetchKnowledge(`?item=${encodeURIComponent(taskId)}&retired=1&limit=500`);
      if (closed || !loads.accept(ticket)) return;
      entries = next.entries;
    } catch {
      if (closed || !loads.isCurrent(ticket)) return;
    }
    render();
  }

  let seenEpoch = store.epoch;
  const stop = store.subscribe(() => {
    if (store.epoch === seenEpoch) return;
    seenEpoch = store.epoch;
    void load();
  });
  return {
    node,
    reload: () => void load(),
    close() {
      closed = true;
      stop();
    },
  };
}
