import { fetchKnowledge, type KnowledgeListing } from "../api.ts";
import { bdi, h } from "../dom.ts";
import { visible } from "../format.ts";
import { projectsOf, tallyFor, type Place } from "../knowledgemodel.ts";
import { hrefOf } from "../router.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";

export const NEWEST = 5;

export type ProjectKnowledge = { node: HTMLElement; close(): void };

export function newestOf(listing: KnowledgeListing, count = NEWEST) {
  return [...listing.entries].filter((entry) => entry.status !== "retired").sort((a, b) => Date.parse(b.updated) - Date.parse(a.updated)).slice(0, count);
}

export function createProjectKnowledge(store: Store, projectId: string): ProjectKnowledge {
  let listing: KnowledgeListing | null = null;
  let failed = false;
  let closed = false;
  let shown = "";
  const loads = new Latest();
  const heading = h("h2", { id: "project-knowledge-title", tabindex: -1 }, "Knowledge");
  const body = h("div", { class: "project-knowledge-body" });
  const node = h("section", { class: "panel project-knowledge", "aria-labelledby": "project-knowledge-title" }, heading, body);

  const placeOf = (): Place | null => projectsOf(store.board?.projects ?? []).find((place) => place.id === projectId) ?? null;

  function render() {
    if (closed) return;
    const place = placeOf();
    const key = JSON.stringify([listing, failed, place, store.can("knowledge.save")]);
    if (key === shown) return;
    shown = key;
    const links = h(
      "div",
      { class: "actions" },
      store.can("knowledge.save") ? h("a", { class: "link-button", id: "project-knowledge-new", href: hrefOf.knowledge({ project: projectId, create: true }) }, "New entry for this project") : null,
      h("a", { class: "link-button quiet", id: "project-knowledge-open", href: hrefOf.knowledge({ project: projectId }) }, "Open in Knowledge"),
    );
    if (listing === null) {
      body.replaceChildren(h("p", { class: "hint" }, failed ? "Knowledge could not be loaded." : "Loading knowledge…"), links);
      return;
    }
    const mine = place === null ? [] : tallyFor(listing.counts, place);
    const total = mine.reduce((sum, tally) => sum + tally.count, 0);
    const newest = newestOf(listing);
    const parts: (HTMLElement | null)[] = [
        total === 0 ? h("p", { class: "hint" }, "Nothing is kept for this project yet.") : h("ul", { class: "project-knowledge-counts chips" }, ...mine.filter((tally) => tally.count > 0).map((tally) => h("li", { class: "chip", "data-tone": "idle" }, `${tally.label}: ${tally.count}`))),
        newest.length === 0 ? null : h("ul", { class: "rows", "aria-label": "Newest entries" }, ...newest.map((entry) => h("li", {}, h("a", { class: "row-title", href: hrefOf.knowledgeEntry(entry.id), title: visible(entry.title) }, bdi(visible(entry.title)))))),
        links,
    ];
    body.replaceChildren(...parts.filter((node): node is HTMLElement => node !== null));
  }

  async function load() {
    const ticket = loads.begin();
    try {
      const next = await fetchKnowledge(`?project=${encodeURIComponent(projectId)}&limit=500`);
      if (closed || !loads.accept(ticket)) return;
      listing = next;
      failed = false;
    } catch {
      if (closed || !loads.isCurrent(ticket)) return;
      failed = true;
    }
    render();
  }

  let seenEpoch = store.epoch;
  const stop = store.subscribe(() => {
    if (store.epoch !== seenEpoch) {
      seenEpoch = store.epoch;
      void load();
    }
    render();
  });
  render();
  void load();
  return {
    node,
    close() {
      closed = true;
      stop();
    },
  };
}
