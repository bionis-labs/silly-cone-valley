import { ApiError, editRecord, fetchRecord, fetchRecordDiff, fetchRecords, messageOf, openSource, writeStandup, type RecordDetail, type RecordEntry, type RecordsListing, type RecordsQuery } from "../api.ts";
import { changesButtonLabel, diffTextOf } from "../changesmodel.ts";
import { announce, bdi, chip, fillSelect, h, keepFocus, type Child } from "../dom.ts";
import { dateTime, shortHash, tabTitle, visibleProse } from "../format.ts";
import { firstLine } from "../goalmodel.ts";
import {
  authorLabel, authorOptions, bodySegments, emptyQuery, headerStrip, historyView, listView, nextQuery, recordBody, recordFailedText, recordsQueryString, recordStatusLabel, recordTypeLabel, revisionSubject, refreshDelaysAfter,
  showsStandupNow, snippetParts, standupButton, standupDoneText, standupFollowUp, standupWriter, statusOptions, titleOf, typeTabs, unreadableText, type ListBody, type Notice, type RecordOutcome, type Resolvers, type StripItem, type TypeTab,
} from "../recordsmodel.ts";
import { savedDetail, savedText } from "../recordeditmodel.ts";
import { markdownBody } from "../markdown.ts";
import { webLinks } from "./weblink.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { createRecordsNotes } from "./recordsnotes.ts";
import { Latest } from "../snapshot.ts";
import { isUntrusted, openFollowUp, researchNotice, sourceOpener, sourceRows, inertLines } from "../sourcemodel.ts";
import { changesButtonId, changesPanel, changesPanelId } from "./changes.ts";
import { changesControl, type ChangesView } from "./changescontrol.ts";
import { recordEditor, type RecordEditor } from "./recordedit.ts";
import { noSources, sourcesSection, type SourcesState } from "./sources.ts";
import { alertBox, emptyState, pageHead, skeleton, toast } from "./ui.ts";

const REFRESH_MS = 15000;
const SEARCH_DELAY_MS = 300;
const SOON_MS = 250;
const INDEXING_RETRY_MS = 1000;

function later(run: () => void) {
  let timers: number[] = [];
  const cancel = () => {
    for (const timer of timers) window.clearTimeout(timer);
    timers = [];
  };
  return {
    after(delays: number[]) {
      cancel();
      timers = delays.map((delay) => window.setTimeout(run, delay));
    },
    cancel,
  };
}

const knowledgeLink = (): { node: HTMLElement; show: (count: number) => void } => {
  const count = h("span", { class: "count-quiet" }, "0");
  const node = h("a", { id: "records-knowledge", class: "link-button", href: hrefOf.knowledge() }, "Knowledge", " ", count);
  return { node, show: (value) => { count.textContent = String(value); } };
};

const typeChip = (type: string): HTMLElement => chip(recordTypeLabel(type), "idle");

let remembered: RecordsQuery = emptyQuery();

function resolvers(store: Store): Resolvers {
  return {
    nameOf: (id) => store.nameOf(id),
    projectName: (id) => (store.board?.projects.find((project) => project.id === id)?.name ?? null),
    goal: (id) => {
      const goal = store.goalById(id);
      return goal ? firstLine(goal.brief) : null;
    },
    task: (id) => store.taskById(id)?.title ?? null,
    room: (id) => store.roomById(id)?.topic ?? null,
  };
}

function withAlertRole(node: HTMLElement): HTMLElement {
  node.setAttribute("role", "alert");
  return node;
}

function noticeNode(notice: Notice): HTMLElement {
  return h("p", { class: "record-notice", "data-tone": notice.tone }, notice.text);
}

function row(entry: RecordEntry, store: Store): HTMLElement {
  const marks = snippetParts(entry);
  const readable = entry.readable;
  const status = readable && entry.status !== "" && entry.status !== "accepted" ? chip(recordStatusLabel(entry.status), "interrupted") : null;
  return h(
    "li",
    { class: "record-row" },
    h("a", { class: readable ? "row-title" : "row-title mono", href: hrefOf.record(entry.id), title: titleOf(entry) }, bdi(titleOf(entry))),
    h("span", { class: "chips" }, typeChip(entry.type), readable ? null : chip("Can't be read", "danger"), status),
    entry.author === "" ? null : h("span", { class: "row-meta author" }, bdi(authorLabel(entry.author, (id) => store.nameOf(id)))),
    entry.created === "" ? null : h("time", { class: "row-meta when", datetime: entry.created }, dateTime(entry.created)),
    entry.snippet === "" ? null : h("p", { class: "snippet" }, marks.before, marks.match === "" ? null : h("mark", {}, marks.match), marks.after),
    readable || entry.problem === "" ? null : h("p", { class: "row-meta problem" }, entry.problem),
  );
}

export function mountRecords(host: HTMLElement, store: Store, writtenBy = ""): () => void {
  if (writtenBy !== "") remembered = { ...emptyQuery(), author: writtenBy };
  let query: RecordsQuery = { ...remembered };
  let listingQuery: RecordsQuery = query;
  let listing: RecordsListing | null = null;
  let failed = false;
  let shownRows = "";
  let shownTabs = "";
  let typing = 0;
  let closed = false;
  const writer = standupWriter((key) => writeStandup(key));
  const loads = new Latest();
  const retry = later(() => void load(false));

  const search = h("input", { id: "records-search", type: "search", name: "q", autocomplete: "off", placeholder: "Words in a title or text" });
  const author = h("select", { id: "records-author" });
  const status = h("select", { id: "records-status" });
  const item = h("select", { id: "records-item" });
  const itemField = h("div", { class: "filter" }, h("label", { class: "field-label", for: "records-item" }, "Goal"), item);
  fillSelect(status, statusOptions);
  const summary = h("p", { class: "row-meta records-count", id: "records-summary" });
  const form = h(
    "form",
    { class: "records-filters", role: "search", "aria-label": "Search records" },
    h("div", { class: "filter filter-search" }, h("label", { class: "field-label", for: "records-search" }, "Search"), search),
    h("div", { class: "filter" }, h("label", { class: "field-label", for: "records-author" }, "Written by"), author),
    h("div", { class: "filter" }, h("label", { class: "field-label", for: "records-status" }, "Status"), status),
    itemField,
    summary,
  );
  const tabs = h("div", { class: "type-tabs", role: "group", "aria-label": "Type" });
  const knowledge = knowledgeLink();
  const standupNow = h("button", { type: "button", id: "standup-now", class: "primary", hidden: true }, "Standup now");
  const standupProblem = h("p", { class: "field-error", role: "alert", hidden: true });
  const head = pageHead({ title: "Records", actions: [knowledge.node, h("a", { class: "link-button", id: "records-wrap", href: hrefOf.wrap() }, "Weekly wrap"), standupNow] });
  const notices = h("div", { class: "record-notices" });
  const stateBox = h("div", { class: "records-state", hidden: true });
  const list = h("ul", { class: "rows record-rows", "aria-label": "Records", "data-arrivals": "records" });
  const vault = h("p", { class: "hint", hidden: true });
  const proposedNotes = createRecordsNotes(store, () => host.querySelector<HTMLElement>("h1"));

  host.append(
    head,
    standupProblem,
    proposedNotes.node,
    tabs,
    form,
    notices,
    stateBox,
    list,
    vault,
  );

  function currentView() {
    return listView({ listing, failed: failed && listing === null, query: listingQuery });
  }

  function renderFilters() {
    fillSelect(author, authorOptions(store.everyone));
    author.value = query.author;
    const goals = store.goals ?? [];
    fillSelect(item, [{ value: "", label: "Any goal" }, ...goals.map((goal) => ({ value: goal.id, label: firstLine(goal.brief) || "Untitled goal" }))]);
    item.value = query.item;
    itemField.hidden = goals.length === 0 && query.item === "";
    status.value = query.status;
    knowledge.show(listing?.counts.knowledge ?? 0);
    const next = typeTabs(listing?.counts ?? null, query.type);
    const key = JSON.stringify(next);
    if (key === shownTabs) return;
    shownTabs = key;
    keepFocus(tabs, () => tabs.replaceChildren(...next.map(tabNode)));
  }

  function tabNode(tab: TypeTab): HTMLElement {
    const button = h(
      "button",
      { type: "button", id: `records-type-${tab.value === "" ? "all" : tab.value}`, class: "type-tab", "aria-pressed": String(tab.pressed) },
      tab.label,
      " ",
      h("span", { class: "count-quiet" }, String(tab.count)),
    );
    button.addEventListener("click", () => apply({ type: tab.value }));
    return button;
  }

  function stateNodes(body: ListBody, text: string): HTMLElement[] {
    switch (body) {
      case "loading":
        return [skeleton(3, "Loading records")];
      case "failed":
        return [withAlertRole(alertBox("danger", "Records could not be loaded", text))];
      case "indexing":
        return [emptyState({ icon: "records", title: "Indexing records", body: "The vault is being read. Records show up here as soon as it is done." })];
      case "empty":
        return [emptyState({ icon: "records", title: "No records yet", body: "Notes, decisions and standups land here as the team works on its goals.", action: h("a", { class: "link-button", href: hrefOf.goals }, "Open Goals") })];
      case "none":
        return [emptyState({ icon: "records", title: text, body: "Try other words, or clear the filters.", action: clearButton() })];
      case "results":
        return [];
    }
  }

  function clearButton(): HTMLElement {
    const button = h("button", { type: "button", id: "records-clear" }, "Clear search and filters");
    button.addEventListener("click", () => {
      search.value = "";
      apply(emptyQuery());
      search.focus({ preventScroll: true });
    });
    return button;
  }

  function renderStandup() {
    standupNow.hidden = !showsStandupNow(query);
    const state = standupButton(writer.phase, store.can("standup.write"));
    standupNow.textContent = state.label;
    standupNow.disabled = state.unavailable;
    standupNow.setAttribute("aria-disabled", String(state.busy || state.unavailable));
    standupNow.setAttribute("aria-busy", String(state.busy));
  }

  async function writeStandupNow() {
    standupProblem.hidden = true;
    const pending = writer.click();
    renderStandup();
    const next = standupFollowUp(await pending, closed);
    if (next.kind === "navigate") {
      toast(standupDoneText);
      window.location.hash = hrefOf.record(next.id);
    } else if (next.kind === "show-failure") {
      standupProblem.textContent = messageOf(next.error);
      standupProblem.hidden = false;
      renderStandup();
    }
  }

  function render() {
    if (closed) return;
    renderFilters();
    renderStandup();
    const view = currentView();
    const states = stateNodes(view.body, view.summary);
    const key = JSON.stringify([listing, listingQuery, failed, store.everyone]);
    if (key === shownRows) return;
    shownRows = key;
    summary.textContent = view.body === "results" ? view.summary : "";
    summary.hidden = view.body !== "results";
    notices.replaceChildren(...view.notices.map(noticeNode));
    stateBox.hidden = states.length === 0;
    keepFocus(stateBox, () => stateBox.replaceChildren(...states));
    const records = view.body === "results" ? (listing?.records ?? []) : [];
    keepFocus(list, () => list.replaceChildren(...records.map((entry) => row(entry, store))));
    list.hidden = records.length === 0;
    const path = listing?.vault ?? "";
    vault.hidden = path === "";
    vault.replaceChildren("Vault folder: ", h("span", { class: "path mono" }, path));
  }

  async function load(announceResult: boolean) {
    const ticket = loads.begin();
    const asked = query;
    try {
      const next = await fetchRecords(recordsQueryString(asked));
      if (closed || !loads.accept(ticket)) return;
      listing = next;
      listingQuery = asked;
      failed = false;
    } catch {
      if (closed || !loads.isCurrent(ticket)) return;
      failed = true;
    }
    render();
    if (announceResult) announce(currentView().summary);
    if (listing?.indexing) reloadSoon(INDEXING_RETRY_MS);
  }

  function reloadSoon(delay = SOON_MS) {
    retry.after([delay]);
  }

  function apply(change: Partial<RecordsQuery>) {
    window.clearTimeout(typing);
    query = nextQuery(query, search.value, change);
    remembered = query;
    renderFilters();
    renderStandup();
    void load(true);
  }

  search.addEventListener("input", () => {
    window.clearTimeout(typing);
    typing = window.setTimeout(() => apply({}), SEARCH_DELAY_MS);
  });
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    apply({});
  });
  standupNow.addEventListener("click", () => void writeStandupNow());
  author.addEventListener("change", () => apply({ author: author.value }));
  status.addEventListener("change", () => apply({ status: status.value }));
  item.addEventListener("change", () => apply({ item: item.value }));

  let seenEpoch = store.epoch;
  search.value = query.q;
  render();
  void load(false);
  const stopEvents = store.onEvent((event) => {
    const delays = refreshDelaysAfter(event);
    if (delays.length > 0) retry.after(delays);
  });
  const stop = store.subscribe(() => {
    if (store.epoch !== seenEpoch) {
      seenEpoch = store.epoch;
      reloadSoon();
    }
    render();
  });
  const poll = window.setInterval(() => void load(false), REFRESH_MS);
  return () => {
    closed = true;
    stopEvents();
    stop();
    proposedNotes.close();
    window.clearInterval(poll);
    retry.cancel();
    window.clearTimeout(typing);
  };
}

function segmentNodes(detail: RecordDetail, run: string): Child[] {
  return bodySegments(run, detail.links).map((segment): Child => {
    if (segment.kind === "text") return segment.text;
    if (segment.kind === "link") return h("a", { href: hrefOf.record(segment.id), title: segment.id }, bdi(segment.text));
    return h("span", { class: "link-missing" }, bdi(segment.text), h("span", { class: "visually-hidden" }, " (no record has this name)"));
  });
}

function bodyNode(detail: RecordDetail, showSource: boolean): HTMLElement {
  if (detail.body.trim() === "") return h("p", { class: "hint" }, "This record has no text.");
  const untrusted = isUntrusted(detail.record);
  const text = untrusted ? inertLines(detail.body) : detail.body;
  if (showSource) return h("pre", { class: "command raw-text", id: "record-text", tabindex: 0, "aria-label": "Source" }, visibleProse(text));
  const trusted = !untrusted && detail.record.readable;
  const node = markdownBody(text, "record-body md", trusted ? { text: (run) => segmentNodes(detail, run), link: webLinks } : {});
  node.setAttribute("id", "record-text");
  return node;
}

function stripNode(items: StripItem[]): HTMLElement {
  return h(
    "dl",
    { class: "record-facts" },
    ...items.map((item) => {
      const value: Child = item.time ? h("time", { datetime: item.time }, dateTime(item.time)) : item.tone ? chip(item.text, item.tone) : item.href ? h("a", { href: item.href, title: item.text, class: item.mono ? "mono" : undefined }, bdi(item.text)) : bdi(item.text);
      return h("div", {}, h("dt", {}, item.label), h("dd", {}, value));
    }),
  );
}

function linkedFrom(detail: RecordDetail): HTMLElement {
  const items = detail.backlinks.map((b) => h("li", { class: "backlink" }, h("a", { class: "row-title", href: hrefOf.record(b.id) }, bdi(b.title === "" ? b.id : b.title)), h("span", { class: "chips" }, typeChip(b.type))));
  return h(
    "section",
    { "aria-labelledby": "record-linked-from" },
    h("h2", { id: "record-linked-from" }, "Linked from"),
    items.length === 0 ? h("p", { class: "hint" }, "No other record links here yet.") : h("ul", { class: "rows record-rows" }, ...items),
  );
}

export function historyNode(detail: Pick<RecordDetail, "history" | "history_problem">, store: Pick<Store, "nameOf">, changes: ChangesView): HTMLElement {
  const view = historyView(detail);
  const nameOf = (id: string) => store.nameOf(id);
  return h(
    "section",
    { "aria-labelledby": "record-history" },
    h("h2", { id: "record-history" }, "History"),
    view.kind === "list"
      ? h(
          "ol",
          { class: "history record-history" },
          ...detail.history.map((rev, index) => {
            const open = changes.state?.commit === rev.commit;
            const button = h(
              "button",
              { type: "button", class: "changes-open", id: changesButtonId(index), "aria-expanded": String(open), "aria-controls": open ? changesPanelId : undefined, "aria-label": changesButtonLabel(rev) },
              "Changes",
            );
            button.addEventListener("click", () => changes.toggle(rev.commit));
            const subject = revisionSubject(rev);
            return h(
              "li",
              {},
              h("time", { datetime: rev.at }, dateTime(rev.at)),
              h("span", { class: "rev-what", title: subject }, h("strong", {}, bdi(authorLabel(rev.author, nameOf))), ": ", bdi(subject)),
              h("code", { class: "mono" }, shortHash(rev.commit)),
              button,
              open && changes.state !== null ? changesPanel(changes.state, changes.diff, changes) : null,
            );
          }),
        )
      : h("p", { class: "hint" }, view.text),
  );
}

export function mountRecord(host: HTMLElement, store: Store, id: string): () => void {
  const sourceButton = h("button", { type: "button", id: "record-source" }, "Show source");
  const editButton = h("button", { type: "button", id: "record-edit" }, "Edit");
  const head = pageHead({ title: "Loading…", actions: [sourceButton, editButton] });
  head.className = "page-head record-head";
  const title = head.querySelector<HTMLElement>("h1")!;
  const headActions = head.children[head.children.length - 1] as HTMLElement;
  const chips = h("div", { class: "chips" });
  const content = h("div", { class: "record" });
  host.append(h("p", { class: "crumb" }, h("a", { href: hrefOf.records }, "Records")), head, chips, content);
  window.scrollTo(0, 0);

  let detail: RecordDetail | null = null;
  let outcome: RecordOutcome = "loading";
  let shown = "";
  let closed = false;
  const loads = new Latest();
  const retry = later(() => void load());
  const opener = sourceOpener((recordId, sourceId, expectHost, key) => openSource(recordId, sourceId, expectHost, key));
  let sourcesState: SourcesState = noSources;
  let editor: RecordEditor | null = null;
  let historySlot: HTMLElement | null = null;
  let frozen = false;
  let showSource = false;

  function startEdit() {
    if (detail === null || editor !== null || !detail.editable) return;
    const current = detail;
    editor = recordEditor({
      id,
      detail: current,
      save: (edit, key) => editRecord(edit, key),
      onSaved(result, state) {
        detail = savedDetail(current, state, result);
        endEdit();
        toast(savedText);
        void load();
      },
      onClose: () => endEdit(),
      onReload() {
        endEdit(false);
        void load();
      },
      onLeave(to) {
        endEdit(false);
        window.location.hash = to;
      },
    });
    shown = "";
    render();
    frozen = true;
    editor.focus();
  }

  function endEdit(focusButton = true) {
    editor?.dispose();
    editor = null;
    frozen = false;
    shown = "";
    render();
    if (focusButton) editButton.focus({ preventScroll: true });
  }


  const changesCtl = changesControl({
    host: content,
    history: () => detail?.history ?? [],
    async fetch(commit) {
      const raw = await fetchRecordDiff(id, commit);
      return detail === null ? null : diffTextOf(detail.record, raw);
    },
    render: () => render(),
    closed: () => closed,
  });

  const sourceHandlers = {
    async open(sourceId: string) {
      const target = sourceRows(detail?.sources ?? []).find((row) => row.id === sourceId)?.open;
      if (!target) return;
      const pending = opener.click(id, sourceId, target.host);
      sourcesState = { pending: sourceId, problem: null };
      render();
      const next = openFollowUp(await pending, target, closed);
      if (next.kind === "none") return;
      sourcesState = next.kind === "show-failure" ? { pending: "", problem: { id: sourceId, text: next.text } } : noSources;
      render();
      if (next.kind === "announce") announce(next.text);
    },
  };

  async function load() {
    const ticket = loads.begin();
    try {
      const next = await fetchRecord(id);
      if (closed || !loads.accept(ticket)) return;
      detail = next;
      outcome = "ok";
      changesCtl.reconcile(next.history);
      if (sourcesState.problem !== null && !next.sources.some((source) => source.id === sourcesState.problem?.id)) sourcesState = noSources;
    } catch (error) {
      if (closed || !loads.isCurrent(ticket)) return;
      outcome = error instanceof ApiError && (error.status === 404 || error.code === "invalid") ? "notfound" : "failed";
    }
    render();
  }

  function reloadSoon() {
    retry.after([SOON_MS]);
  }

  function paintHistory() {
    const slot = historySlot;
    if (slot === null || detail === null) return;
    const current = detail;
    keepFocus(slot, () => slot.replaceChildren(historyNode(current, store, changesCtl.view())));
  }

  function render() {
    if (closed) return;
    if (frozen) {
      paintHistory();
      return;
    }
    const body = recordBody(detail, outcome);
    const record = detail !== null && (body === "record" || body === "unreadable") ? detail.record : null;
    const strip = record ? headerStrip(record, resolvers(store)) : [];
    const key = JSON.stringify([body, detail, strip, store.everyone, sourcesState, changesCtl.key(), editor !== null, showSource, store.can("record.edit")]);
    if (key === shown) return;
    shown = key;
    const heading = record ? titleOf(record) : body === "notfound" ? "Record not found" : body === "failed" ? "Record unavailable" : "Loading…";
    title.textContent = heading;
    const canEdit = body === "record" && detail !== null && detail.editable && store.can("record.edit");
    const canRead = body === "record" && detail !== null && detail.body.trim() !== "";
    sourceButton.textContent = showSource ? "Show formatted text" : "Show source";
    const wanted = [canRead && editor === null ? sourceButton : null, canEdit && editor === null ? editButton : null].filter((node): node is HTMLButtonElement => node !== null);
    if (wanted.length !== headActions.children.length || wanted.some((node, i) => headActions.children[i] !== node)) headActions.replaceChildren(...wanted);
    document.title = tabTitle(heading);
    chips.replaceChildren(
      ...(record ? [typeChip(record.type), isUntrusted(record) ? chip("Untrusted", "interrupted") : null, body === "unreadable" ? chip("Can't be read", "danger") : null] : []).filter((c): c is HTMLElement => c !== null),
    );
    keepFocus(content, () => content.replaceChildren(...pageNodes(body, strip)));
  }

  function historySlotNode(current: RecordDetail): HTMLElement {
    historySlot = h("div", { id: "record-history-slot" }, historyNode(current, store, changesCtl.view()));
    return historySlot;
  }

  function pageNodes(body: ReturnType<typeof recordBody>, strip: StripItem[]): HTMLElement[] {
    switch (body) {
      case "loading":
        return [skeleton(3, "Loading the record")];
      case "failed":
        return [withAlertRole(alertBox("danger", "Record unavailable", recordFailedText))];
      case "notfound":
        return [emptyState({ icon: "records", title: "That record doesn't exist", body: "It may have been moved or deleted in the vault.", action: h("a", { class: "link-button", href: hrefOf.records }, "Back to Records") })];
      case "unreadable":
      case "record": {
        if (!detail) return [];
        const raw =
          body === "unreadable"
            ? h(
                "section",
                { class: "panel record-unreadable", "aria-label": "Unreadable record" },
                h("p", { class: "field-error" }, unreadableText),
                detail.record.problem === "" ? null : h("p", { class: "row-meta" }, detail.record.problem),
                h("pre", { class: "command raw-text", tabindex: 0, "aria-label": "Raw file" }, isUntrusted(detail.record) ? inertLines(detail.body) : detail.body),
              )
            : bodyNode(detail, showSource);
        const notice = researchNotice(detail);
        const present = (nodes: (HTMLElement | null)[]) => nodes.filter((node): node is HTMLElement => node !== null);
        return [
          h(
            "div",
            { class: "record-main" },
            ...present([
              notice === null ? null : h("p", { class: "record-notice", "data-tone": notice.tone, id: "research-notice" }, notice.text),
              editor !== null ? editor.node : raw,
              sourcesSection(sourceRows(detail.sources), sourcesState, sourceHandlers),
              historySlotNode(detail),
            ]),
          ),
          h("aside", { class: "record-side", "aria-label": "About this record" }, ...present([strip.length === 0 ? null : stripNode(strip), linkedFrom(detail)])),
        ];
      }
    }
  }

  editButton.addEventListener("click", () => startEdit());
  sourceButton.addEventListener("click", () => {
    showSource = !showSource;
    render();
  });
  render();
  void load();
  let seenEpoch = store.epoch;
  const stopEvents = store.onEvent((event) => {
    const delays = refreshDelaysAfter(event);
    if (delays.length > 0) retry.after(delays);
  });
  const stop = store.subscribe(() => {
    if (store.epoch !== seenEpoch) {
      seenEpoch = store.epoch;
      reloadSoon();
    }
    render();
  });
  const poll = window.setInterval(() => void load(), REFRESH_MS);
  return () => {
    closed = true;
    stopEvents();
    stop();
    window.clearInterval(poll);
    retry.cancel();
    editor?.dispose();
  };
}
