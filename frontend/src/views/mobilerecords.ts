import { fetchRecords, type RecordsListing, type RecordsQuery } from "../api.ts";
import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import { authorLabel, emptyQuery, listView, nextQuery, recordsQueryString, recordTypeLabel, snippetParts, titleOf, typeTabs } from "../recordsmodel.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { emptyState, skeleton } from "./ui.ts";

export type MobileRecords = { node: HTMLElement; render: () => void; stop: () => void };

const SEARCH_DELAY_MS = 300;

export function createMobileRecords(store: Store, load: (query: string) => Promise<RecordsListing> = fetchRecords): MobileRecords {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Records");
  const back = h("a", { class: "mobile-back", href: routeHref("more") }, "Back to More");
  const search = h("input", { id: "records-search", type: "search", name: "q", autocomplete: "off", "aria-label": "Search records", placeholder: "Words in a title or text" });
  const tabs = h("div", { class: "type-tabs", role: "group", "aria-label": "Type" });
  const summary = h("p", { class: "row-meta", role: "status" });
  const loading = skeleton(3, "Loading records");
  const empty = emptyState({ icon: "records", title: "No records yet.", body: "Notes, decisions and standups land here as the team works." });
  const none = emptyState({ icon: "records", title: "Nothing matches.", body: "Try other words or another type." });
  const failure = h("p", { class: "banner", role: "alert", hidden: true }, "Records could not be loaded.");
  const list = h("ul", { class: "work-list", "aria-label": "Records" });
  const node = h("section", { class: "mobile-screen mobile-work", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), h("form", { role: "search" }, search), tabs, summary, failure, loading, empty, none, list);

  const loads = new Latest();
  let query: RecordsQuery = emptyQuery();
  let listingQuery = query;
  let listing: RecordsListing | null = null;
  let failed = false;
  let timer = 0;
  let shownRows = "";
  let shownTabs = "";

  const ask = async () => {
    const ticket = loads.begin();
    const asked = query;
    try {
      const next = await load(recordsQueryString(asked));
      if (!loads.isCurrent(ticket)) return;
      listing = next;
      listingQuery = asked;
      failed = false;
    } catch {
      if (!loads.isCurrent(ticket)) return;
      failed = true;
    }
    render();
  };

  const choose = (type: RecordsQuery["type"]) => {
    query = nextQuery(query, search.value, { type });
    void ask();
    render();
  };

  search.addEventListener("input", () => {
    window.clearTimeout(timer);
    timer = window.setTimeout(() => {
      query = nextQuery(query, search.value, {});
      void ask();
    }, SEARCH_DELAY_MS);
  });
  node.querySelector("form")?.addEventListener("submit", (event) => event.preventDefault());

  const rowOf = (entry: RecordsListing["records"][number]): HTMLLIElement => {
    const parts = snippetParts(entry);
    const line = [recordTypeLabel(entry.type), entry.author === "" ? "" : authorLabel(entry.author, (id) => store.nameOf(id))].filter((part) => part !== "").join(" · ");
    return h(
      "li",
      {},
      h(
        "a",
        { class: "work-row", "data-id": entry.id, href: routeHref("record", entry.id), "aria-label": [titleOf(entry), line].join(", ") },
        h("span", { class: "work-title" }, titleOf(entry)),
        h("span", { class: "work-line" }, line),
        parts.before + parts.match + parts.after === "" ? null : h("span", { class: "work-line" }, parts.before, parts.match === "" ? "" : h("mark", {}, parts.match), parts.after),
      ),
    );
  };

  function render() {
    const view = listView({ listing, failed: failed && listing === null, query: listingQuery });
    const results = view.body === "results";
    loading.hidden = view.body !== "loading";
    failure.hidden = view.body !== "failed";
    empty.hidden = !(view.body === "empty" || view.body === "indexing");
    none.hidden = view.body !== "none";
    summary.hidden = !results;
    summary.textContent = results ? view.summary : "";
    list.hidden = !results;
    const nextTabs = typeTabs(listing?.counts ?? null, query.type);
    const tabKey = JSON.stringify(nextTabs);
    if (tabKey !== shownTabs) {
      shownTabs = tabKey;
      tabs.replaceChildren(
        ...nextTabs.map((tab) => {
          const button = h("button", { type: "button", class: "type-tab", "aria-pressed": String(tab.pressed) }, tab.label, " ", h("span", { class: "count-quiet" }, String(tab.count)));
          button.addEventListener("click", () => choose(tab.value));
          return button;
        }),
      );
    }
    const rows = results ? listing?.records ?? [] : [];
    const rowKey = JSON.stringify(rows.map((entry) => [entry.id, entry.title, entry.author, entry.snippet]));
    if (rowKey === shownRows) return;
    shownRows = rowKey;
    list.replaceChildren(...rows.map(rowOf));
  }

  void ask();
  return { node, render, stop: () => window.clearTimeout(timer) };
}
