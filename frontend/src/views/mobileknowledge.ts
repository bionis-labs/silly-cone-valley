import { fetchKnowledge, type KnowledgeEntry, type KnowledgeListing } from "../api.ts";
import { bdi, chip, h } from "../dom.ts";
import { dateTime, visible } from "../format.ts";
import {
  authorWords, groupsOf, inOrder, listView, projectsOf, queryOf, queryString, retiredLabel, rootChipsOf, rowOf, staleLabel, switchLabel, tabsOf, withoutAuthor,
  type Place, type Query,
} from "../knowledgemodel.ts";
import { routeHref } from "../mobilemodel.ts";
import { hrefOf, parseKnowledge, type KnowledgeFilter } from "../router.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { alertBox, emptyState, skeleton, switchNode } from "./ui.ts";

export type MobileKnowledge = { node: HTMLElement; render: () => void; stop: () => void };

const SEARCH_DELAY_MS = 300;
const REFRESH_MS = 15000;

const filterOf = (query: string | null): KnowledgeFilter => {
  const parsed = parseKnowledge(query === null ? "#/knowledge" : `#/knowledge?${query}`);
  return parsed?.name === "knowledge" ? parsed.filter : queryOf({ level: "", project: "", root: "", author: "", create: false }).filter;
};

export function createMobileKnowledge(store: Store, route: string | null, load: (query: string) => Promise<KnowledgeListing> = fetchKnowledge): MobileKnowledge {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Knowledge");
  const back = h("a", { class: "mobile-back", href: routeHref("more") }, "Back to More");
  const search = h("input", { id: "knowledge-search", type: "search", name: "q", autocomplete: "off", "aria-label": "Search knowledge", placeholder: "Words in a title, a when line or a text" });
  const staleBox = h("input", {}) as HTMLInputElement;
  const retiredBox = h("input", {}) as HTMLInputElement;
  const staleText = h("span", {}, staleLabel);
  const retiredText = h("span", {}, retiredLabel);
  const switches = h("div", { class: "filter-switches" }, switchNode("knowledge-stale", staleText, staleBox), switchNode("knowledge-retired", retiredText, retiredBox));
  const tabs = h("div", { class: "type-tabs", role: "group", "aria-label": "Level" });
  const roots = h("div", { class: "type-tabs", role: "group", "aria-label": "Inside this project", hidden: true });
  const author = h("p", { class: "row-meta", hidden: true });
  const summary = h("p", { class: "row-meta", role: "status" });
  const notices = h("div", { class: "mobile-notices" });
  const loading = skeleton(3, "Loading knowledge");
  const failure = alertBox("danger", "Knowledge could not be loaded", "");
  failure.hidden = true;
  const empty = emptyState({ icon: "knowledge", title: "No knowledge kept yet.", body: "Agents keep entries as they work, and you can add one yourself." });
  const none = emptyState({ icon: "knowledge", title: "Nothing matches.", body: "Try other words, or switch the filters off." });
  const groups = h("div", { class: "knowledge-groups" });
  const add = h("button", { type: "button", class: "primary", id: "mobile-knowledge-new" }, "New entry");
  add.addEventListener("click", () => {
    window.location.hash = routeHref("entrynew");
  });
  const searchForm = h("form", { role: "search" }, search);
  const node = h(
    "section",
    { class: "mobile-screen mobile-work", "aria-labelledby": "mobile-title" },
    h("div", { class: "mobile-talk-head" }, back, heading),
    add,
    searchForm,
    author,
    tabs,
    roots,
    switches,
    summary,
    notices,
    failure,
    loading,
    empty,
    none,
    groups,
  );

  const loads = new Latest();
  let query: Query = queryOf(filterOf(route));
  let listingQuery = query;
  let listing: KnowledgeListing | null = null;
  let failed = false;
  let timer = 0;
  let shown = "";
  let seenEpoch = store.epoch;

  const places = (): Place[] => projectsOf(store.board?.projects ?? []);
  const projectName = (id: string) => store.projectNameOf(id);
  const placeOf = (): Place | null => places().find((candidate) => candidate.id === query.filter.project) ?? null;

  const ask = async () => {
    const ticket = loads.begin();
    const asked = query;
    try {
      const next = await load(queryString(asked));
      if (!loads.accept(ticket)) return;
      listing = next;
      listingQuery = asked;
      failed = false;
    } catch {
      if (!loads.isCurrent(ticket)) return;
      failed = true;
    }
    shown = "";
    render();
  };

  const change = (next: Partial<Query>) => {
    window.clearTimeout(timer);
    query = { ...query, text: search.value, ...next };
    void ask();
    shown = "";
    render();
  };

  search.addEventListener("input", () => {
    window.clearTimeout(timer);
    timer = window.setTimeout(() => change({}), SEARCH_DELAY_MS);
  });
  searchForm.addEventListener("submit", (event) => {
    event.preventDefault();
    change({});
  });
  staleBox.addEventListener("change", () => change({ stale: staleBox.checked }));
  retiredBox.addEventListener("change", () => change({ retired: retiredBox.checked }));

  const tabButton = (label: string, count: number, current: boolean, href: string): HTMLButtonElement => {
    const button = h("button", { type: "button", class: "type-tab", "aria-pressed": String(current) }, label, " ", h("span", { class: "count-quiet" }, String(count)));
    button.addEventListener("click", () => {
      const parsed = parseKnowledge(href);
      if (parsed?.name === "knowledge") change({ filter: { ...parsed.filter, create: false } });
    });
    return button;
  };

  const rowNode = (entry: KnowledgeEntry, insideProject: boolean): HTMLLIElement => {
    const row = rowOf(entry, (id) => store.nameOf(id), projectName, insideProject);
    const line = [row.author === "" ? "" : visible(row.author), dateTime(row.updated)].filter((part) => part !== "").join(" · ");
    return h(
      "li",
      {},
      h(
        "a",
        { class: row.dimmed ? "work-row knowledge-retired" : "work-row", "data-id": entry.id, href: hrefOf.knowledgeEntry(entry.id), "aria-label": [visible(row.title), row.level, row.stale, row.dimmed ? "Retired" : "", line].filter((part) => part !== "").join(", ") },
        h("span", { class: "work-title" }, bdi(visible(row.title))),
        h("span", { class: "chips" }, chip(row.level, "idle"), row.stale === "" ? null : chip(row.stale, "interrupted"), row.dimmed ? chip("Retired", "idle") : null),
        h("span", { class: "work-line" }, ...[row.when === "" ? null : h("span", {}, bdi(visible(row.when))), h("span", {}, line), row.retired === "" ? null : h("span", {}, bdi(visible(row.retired)))].filter((part): part is HTMLElement => part !== null)),
      ),
    );
  };

  function render() {
    if (store.epoch !== seenEpoch) {
      seenEpoch = store.epoch;
      void ask();
    }
    const view = listView({ listing, failed: failed && listing === null, query: listingQuery });
    const counts = listing?.counts ?? [];
    const tabList = tabsOf(counts, places(), query.filter, projectName);
    const rootList = rootChipsOf(counts, placeOf(), query.filter);
    const key = JSON.stringify([listing, listingQuery, failed, tabList, rootList, places(), store.everyone]);
    staleBox.checked = query.stale;
    retiredBox.checked = query.retired;
    staleText.textContent = switchLabel(staleLabel, listing?.stale ?? null);
    retiredText.textContent = switchLabel(retiredLabel, listing?.retired ?? null);
    add.hidden = !store.can("knowledge.save");
    if (key === shown) return;
    shown = key;
    const results = view.body === "results";
    loading.hidden = view.body !== "loading";
    failure.hidden = view.body !== "failed";
    if (view.body === "failed") (failure.children[2] as HTMLElement | undefined)?.replaceChildren(view.summary);
    empty.hidden = view.body !== "empty";
    none.hidden = view.body !== "none";
    summary.hidden = !results;
    summary.textContent = results ? view.summary : "";
    notices.replaceChildren(...view.notices.map((text) => h("p", { class: "mobile-note" }, text)));
    author.hidden = query.filter.author === "";
    const everyone = h("button", { type: "button", class: "link-button" }, "Show everyone");
    everyone.addEventListener("click", () => {
      const parsed = parseKnowledge(withoutAuthor(query.filter));
      if (parsed?.name === "knowledge") change({ filter: parsed.filter });
    });
    author.replaceChildren("Kept by ", bdi(visible(authorWords(query.filter.author, (id) => store.nameOf(id)))), " · ", everyone);
    tabs.hidden = counts.length === 0 && !results;
    tabs.replaceChildren(...tabList.map((tab) => tabButton(tab.label, tab.count, tab.current, tab.href)));
    roots.hidden = rootList.length === 0;
    roots.replaceChildren(...rootList.map((item) => tabButton(item.label, item.count, item.current, item.href)));
    const entries = results ? inOrder(listing?.entries ?? [], listingQuery) : [];
    const insideProject = query.filter.project !== "";
    groups.replaceChildren(
      ...groupsOf(entries, query.filter, placeOf()).map((group) =>
        h("section", { class: "knowledge-group", "aria-label": group.label === "" ? "Entries" : group.label }, group.label === "" ? null : h("h2", { class: "knowledge-group-title" }, group.label), h("ul", { class: "work-list" }, ...group.entries.map((entry) => rowNode(entry, insideProject)))),
      ),
    );
  }

  void ask();
  const poll = window.setInterval(() => void ask(), REFRESH_MS);
  return {
    node,
    render,
    stop() {
      window.clearTimeout(timer);
      window.clearInterval(poll);
    },
  };
}
