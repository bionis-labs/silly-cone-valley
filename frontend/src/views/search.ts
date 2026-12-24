import { fetchChatSearch } from "../api.ts";
import { ageAgo, createSearcher, SEARCH_DELAY_MS, whoSaid, type ChatHit, type SearchState } from "../chatsearchmodel.ts";
import { bust, personaBust } from "../bust.ts";
import { announce, fillSelect, h, keepFocus } from "../dom.ts";
import { fullDateTime } from "../format.ts";
import { showPack } from "../pack.ts";
import { hrefOf, replaceHash } from "../router.ts";
import type { Store } from "../store.ts";
import { pageHead } from "./pagehead.ts";
import { alertBox, emptyState, skeleton } from "./ui.ts";

export type SearchPanelOptions = {
  q: string;
  persona: string;
  hitHref: (hit: ChatHit) => string;
};

export function createSearchPanel(store: Store, options: SearchPanelOptions) {
  const field = h("input", { id: "chat-search-words", type: "search", name: "q", autocomplete: "off", placeholder: "Words from a message" });
  const person = h("select", { id: "chat-search-person" });
  field.value = options.q;
  let chosen = options.persona;
  const form = h(
    "form",
    { class: "records-filters search-filters", role: "search", "aria-label": "Search chats" },
    h("div", { class: "filter filter-search" }, h("label", { class: "field-label", for: "chat-search-words" }, "Search"), field),
    h("div", { class: "filter" }, h("label", { class: "field-label", for: "chat-search-person" }, "Person"), person),
  );
  const count = h("p", { class: "row-meta search-count", role: "status" });
  const idle = emptyState({ icon: "search", title: "Nothing searched yet" });
  const nothing = emptyState({ icon: "search", title: "No messages match" });
  const looking = skeleton(3, "Looking");
  const retry = h("button", { type: "button" }, "Try again");
  const failed = h("div", { class: "search-failure", hidden: true });
  const list = h("ul", { class: "rows search-rows", "aria-label": "Results", hidden: true });
  const more = h("button", { type: "button", class: "older-button", hidden: true }, "Show more");

  let timer = 0;
  let closed = false;
  let shownRows = "";
  let shownFailure = "";
  let shownPhase = "";
  const searcher = createSearcher(fetchChatSearch, (state) => {
    if (!closed) paint(state);
  });

  const faceOf = (hit: ChatHit) => (hit.role === "owner" ? bust(store.ownerLook ?? showPack.youLook, "sm", "idle") : personaBust(store.everyone.find((persona) => persona.id === hit.persona) ?? { id: hit.persona }, "sm", "idle"));

  const rowOf = (hit: ChatHit): HTMLElement =>
    h(
      "li",
      {},
      h(
        "a",
        { class: "search-row", href: options.hitHref(hit) },
        h("span", { class: "search-face", "aria-hidden": "true" }, faceOf(hit)),
        h("span", { class: "search-who" }, whoSaid(hit, (id) => store.nameOf(id))),
        h("time", { class: "row-meta", datetime: hit.at, title: fullDateTime(hit.at) }, ageAgo(hit.at, store.now())),
        h("span", { class: "search-said" }, ...hit.snippet.map((part) => (part.match ? h("mark", {}, part.text) : part.text))),
      ),
    );

  function paint(state: SearchState) {
    const { phase, results, failure, next } = state;
    idle.hidden = phase !== "idle";
    looking.hidden = phase !== "looking";
    nothing.hidden = phase !== "none";
    if (phase === "none" && shownPhase !== "none") announce("No messages match");
    shownPhase = phase;
    failed.hidden = failure === "";
    if (failure !== shownFailure) {
      shownFailure = failure;
      failed.replaceChildren(...(failure === "" ? [] : [alertBox("danger", "Search did not load", failure, retry)]));
    }
    list.hidden = phase !== "results";
    count.textContent = phase !== "results" ? "" : next !== "" ? `${results.length}+ results` : results.length === 1 ? "1 result" : `${results.length} results`;
    more.hidden = phase !== "results" || next === "" || failure !== "";
    if (state.busy) more.setAttribute("aria-disabled", "true");
    else more.removeAttribute("aria-disabled");
    const rows = phase === "results" ? results : [];
    const key = JSON.stringify([rows.map((hit) => [hit.seq, hit.snippet, store.nameOf(hit.persona), ageAgo(hit.at, store.now())]), store.ownerLook]);
    if (key === shownRows) return;
    shownRows = key;
    keepFocus(list, () => list.replaceChildren(...rows.map(rowOf)));
  }

  function render() {
    fillSelect(person, [{ value: "", label: "Anyone" }, ...store.everyone.map((persona) => ({ value: persona.id, label: persona.name }))]);
    person.value = chosen;
    paint(searcher.state);
  }

  function want() {
    window.clearTimeout(timer);
    searcher.want(field.value, chosen);
    replaceHash(hrefOf.search(field.value, chosen));
  }

  function askNow() {
    want();
    searcher.ask();
  }

  field.addEventListener("input", () => {
    want();
    timer = window.setTimeout(() => searcher.ask(), SEARCH_DELAY_MS);
  });
  person.addEventListener("change", () => {
    chosen = person.value;
    askNow();
  });
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    askNow();
  });
  retry.addEventListener("click", () => {
    field.focus();
    searcher.ask();
  });
  more.addEventListener("click", () => searcher.more());

  searcher.want(options.q, chosen);
  searcher.ask();
  render();

  return {
    nodes: [form, count, failed, looking, idle, nothing, list, more],
    render,
    focus: () => field.focus({ preventScroll: true }),
    stop() {
      closed = true;
      window.clearTimeout(timer);
    },
  };
}

export function mountSearch(host: HTMLElement, store: Store, q: string, persona: string): () => void {
  const panel = createSearchPanel(store, { q, persona, hitHref: (hit) => (hit.kind === "room" ? hrefOf.room(hit.room) : hrefOf.persona(hit.persona, hit.seq)) });
  host.append(...pageHead({ title: "Search" }).nodes, ...panel.nodes);
  panel.focus();
  const unsubscribe = store.subscribe(panel.render);
  return () => {
    unsubscribe();
    panel.stop();
  };
}
