import {
  ApiError, deleteKnowledge, fetchKnowledge, fetchKnowledgeDiff, fetchKnowledgeEntry, messageOf, restoreKnowledge, retireKnowledge, saveKnowledge,
  type KnowledgeDetail, type KnowledgeEntry, type KnowledgeListing,
} from "../api.ts";
import { diffTextOf } from "../changesmodel.ts";
import { announce, bdi, chip, h, keepFocus, type Child } from "../dom.ts";
import { dateTime, tabTitle, visible } from "../format.ts";
import { onceKey } from "../idempotency.ts";
import {
  actionsOf, deletedOf, deletedText, emptyBody, emptyTitle, entryFailedText, factsOf, groupsOf, inOrder, listView, newDraft, openEdit, presetOf, projectsOf, queryOf, queryString, restoredText, restoreFailed,
  restoring, retiredText, retiredLabel, rootChipsOf, rowOf, savedText, staleLabel, stillRightPayload, stillRightText, switchLabel, tabsOf, undoLabel, withoutAuthor, authorWords,
  type Deleted, type Place, type Query, type Row,
} from "../knowledgemodel.ts";
import { refreshDelaysAfter } from "../recordsmodel.ts";
import { markdownBody } from "../markdown.ts";
import { hrefOf, type KnowledgeFilter } from "../router.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { historyNode } from "./records.ts";
import { changesControl } from "./changescontrol.ts";
import { knowledgeEditor, type KnowledgeEditor } from "./knowledgeedit.ts";
import { alertBox, emptyState, pageHead, skeleton, toast } from "./ui.ts";
import { webLinks } from "./weblink.ts";

const REFRESH_MS = 15000;
const SEARCH_DELAY_MS = 300;
const SOON_MS = 250;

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

const placesOf = (store: Store): Place[] => projectsOf(store.board?.projects ?? []);

const projectNameOf = (store: Store) => (id: string) => store.projectNameOf(id);

const canWrite = (store: Store) => store.can("knowledge.save");

function switchNode(id: string, label: HTMLElement, input: HTMLInputElement): HTMLElement {
  input.setAttribute("id", id);
  input.type = "checkbox";
  input.setAttribute("role", "switch");
  return h("div", { class: "filter filter-switch" }, h("label", { class: "check", for: id }, input, label));
}

function rowNode(entry: KnowledgeEntry, row: Row, busy: boolean, stillRight: (entry: KnowledgeEntry) => void): HTMLElement {
  const stale = row.stale === "" ? null : h("button", { type: "button", class: "still-right", "aria-disabled": String(busy), "aria-label": `Still right: ${visible(row.title)}` }, "Still right");
  stale?.addEventListener("click", () => stillRight(entry));
  return h(
    "li",
    { class: row.dimmed ? "record-row knowledge-row knowledge-retired" : "record-row knowledge-row" },
    h("a", { class: "row-title", href: hrefOf.knowledgeEntry(entry.id), title: visible(row.title) }, bdi(visible(row.title))),
    h("span", { class: "chips" }, chip(row.level, "idle"), row.stale === "" ? null : chip(row.stale, "interrupted"), row.dimmed ? chip("Retired", "idle") : null, stale),
    h("span", { class: "row-meta author" }, bdi(visible(row.author))),
    h("time", { class: "row-meta when", datetime: row.updated }, dateTime(row.updated)),
    row.when === "" ? null : h("p", { class: "snippet" }, bdi(visible(row.when))),
    row.retired === "" ? null : h("p", { class: "row-meta problem" }, bdi(visible(row.retired))),
  );
}

export function mountKnowledge(host: HTMLElement, store: Store, filter: KnowledgeFilter): () => void {
  let query: Query = queryOf(filter);
  let listing: KnowledgeListing | null = null;
  let listingQuery: Query = query;
  let failed = false;
  let shown = "";
  let typing = 0;
  let closed = false;
  let editor: KnowledgeEditor | null = null;
  const busy = new Set<string>();
  const loads = new Latest();
  const retry = later(() => void load(false));

  const newButton = h("button", { type: "button", id: "knowledge-new", class: "primary" }, "New entry");
  const emptyNew = h("button", { type: "button", id: "knowledge-new-empty", class: "primary" }, "New entry");
  const head = pageHead({ title: "Knowledge", actions: [newButton] });
  const slot = h("div", { class: "knowledge-editor-slot" });
  const authorLine = h("p", { class: "row-meta", id: "knowledge-author", hidden: true });
  const tabs = h("nav", { class: "type-tabs", "aria-label": "Level" });
  const chips = h("nav", { class: "type-tabs knowledge-roots", "aria-label": "Inside this project", hidden: true });
  const search = h("input", { id: "knowledge-search", type: "search", name: "q", autocomplete: "off", placeholder: "Words in a title, a when line or a text" });
  const stale = h("input", {});
  const retired = h("input", {});
  const staleText = h("span", {}, staleLabel);
  const retiredSwitch = h("span", {}, retiredLabel);
  const form = h(
    "form",
    { class: "records-filters", role: "search", "aria-label": "Search knowledge" },
    h("div", { class: "filter filter-search" }, h("label", { class: "field-label", for: "knowledge-search" }, "Search"), search),
    h("div", { class: "filter-switches" }, switchNode("knowledge-stale", staleText, stale), switchNode("knowledge-retired", retiredSwitch, retired)),
  );
  const notices = h("div", { class: "record-notices" });
  const stateBox = h("div", { class: "records-state", hidden: true });
  const groups = h("div", { class: "knowledge-groups" });
  host.append(head, slot, authorLine, tabs, chips, form, notices, stateBox, groups);

  const place = (): Place | null => placesOf(store).find((candidate) => candidate.id === query.filter.project) ?? null;

  function render() {
    if (closed) return;
    const places = placesOf(store);
    const view = listView({ listing, failed: failed && listing === null, query: listingQuery });
    const counts = listing?.counts ?? [];
    const tabList = tabsOf(counts, places, query.filter, projectNameOf(store));
    const chipList = rootChipsOf(counts, place(), query.filter);
    const key = JSON.stringify([listing, listingQuery, failed, tabList, chipList, places, store.everyone, [...busy], canWrite(store)]);
    stale.checked = query.stale;
    retired.checked = query.retired;
    staleText.textContent = switchLabel(staleLabel, listing?.stale ?? null);
    retiredSwitch.textContent = switchLabel(retiredLabel, listing?.retired ?? null);
    newButton.hidden = emptyNew.hidden = !canWrite(store) || editor !== null;
    if (key === shown) return;
    shown = key;
    authorLine.hidden = query.filter.author === "";
    authorLine.replaceChildren("Kept by ", bdi(visible(authorWords(query.filter.author, (id) => store.nameOf(id)))), " · ", h("a", { href: withoutAuthor(query.filter) }, "Show everyone"));
    keepFocus(tabs, () =>
      tabs.replaceChildren(
        ...tabList.map((tab) => h("a", { class: "type-tab link-button", href: tab.href, "aria-current": tab.current ? "page" : undefined }, tab.label, " ", h("span", { class: "count-quiet" }, String(tab.count)))),
      ),
    );
    chips.hidden = chipList.length === 0;
    keepFocus(chips, () =>
      chips.replaceChildren(
        ...chipList.map((chipItem) => h("a", { class: "type-tab link-button", href: chipItem.href, "aria-current": chipItem.current ? "page" : undefined }, chipItem.label, " ", h("span", { class: "count-quiet" }, String(chipItem.count)))),
      ),
    );
    notices.replaceChildren(...view.notices.map((text) => h("p", { class: "record-notice", "data-tone": "info" }, text)));
    const states = stateNodes(view.body, view.summary);
    stateBox.hidden = states.length === 0;
    keepFocus(stateBox, () => stateBox.replaceChildren(...states));
    const entries = view.body === "results" ? inOrder(listing?.entries ?? [], listingQuery) : [];
    const insideProject = query.filter.project !== "";
    const nameOf = (id: string) => store.nameOf(id);
    const built = groupsOf(entries, query.filter, place()).map((group) =>
      h(
        "section",
        { class: "knowledge-group", "aria-label": group.label === "" ? "Entries" : group.label },
        group.label === "" ? null : h("h2", { class: "knowledge-group-title" }, group.label),
        h("ul", { class: "rows record-rows", "aria-label": group.label === "" ? "Knowledge" : group.label }, ...group.entries.map((entry) => rowNode(entry, rowOf(entry, nameOf, projectNameOf(store), insideProject), busy.has(entry.id), (target) => void markStillRight(target)))),
      ),
    );
    keepFocus(groups, () => groups.replaceChildren(...built));
  }

  function stateNodes(body: ReturnType<typeof listView>["body"], text: string): HTMLElement[] {
    switch (body) {
      case "loading":
        return [skeleton(3, "Loading knowledge")];
      case "failed":
        return [alertBox("danger", "Knowledge could not be loaded", text)];
      case "empty":
        return [emptyState({ icon: "knowledge", title: emptyTitle, body: emptyBody, action: emptyNew })];
      case "none":
        return [emptyState({ icon: "knowledge", title: text, body: "Try other words, or switch the filters off." })];
      case "results":
        return [];
    }
  }

  async function load(announceResult: boolean) {
    const ticket = loads.begin();
    const asked = query;
    try {
      const next = await fetchKnowledge(queryString(asked));
      if (closed || !loads.accept(ticket)) return;
      listing = next;
      listingQuery = asked;
      failed = false;
    } catch {
      if (closed || !loads.isCurrent(ticket)) return;
      failed = true;
    }
    shown = "";
    render();
    if (announceResult) announce(listView({ listing, failed: failed && listing === null, query: listingQuery }).summary);
  }

  function apply(change: Partial<Query>) {
    window.clearTimeout(typing);
    query = { ...query, text: search.value, ...change };
    void load(true);
  }

  async function markStillRight(entry: KnowledgeEntry) {
    if (busy.has(entry.id)) return;
    busy.add(entry.id);
    render();
    try {
      await saveKnowledge(stillRightPayload(entry), onceKey().for(`still:${entry.id}:${entry.base_hash}`));
      toast(stillRightText);
    } catch (error) {
      toast(messageOf(error), { tone: "problem" });
    } finally {
      busy.delete(entry.id);
    }
    void load(false);
  }

  function startNew() {
    if (editor !== null) return;
    editor = knowledgeEditor({
      state: newDraft(presetOf(query.filter)),
      places: () => placesOf(store),
      heading: "New entry",
      save: (payload, key) => saveKnowledge(payload, key),
      onSaved(result) {
        endNew(false);
        toast(savedText);
        window.location.hash = hrefOf.knowledgeEntry(result.entry.id);
      },
      onClose: () => endNew(true),
      onLeave(to) {
        endNew(false);
        window.location.hash = to;
      },
    });
    slot.replaceChildren(editor.node);
    render();
    editor.focus();
  }

  function endNew(focusButton: boolean) {
    editor?.dispose();
    editor = null;
    slot.replaceChildren();
    render();
    if (focusButton) newButton.focus({ preventScroll: true });
  }

  search.addEventListener("input", () => {
    window.clearTimeout(typing);
    typing = window.setTimeout(() => apply({}), SEARCH_DELAY_MS);
  });
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    apply({});
  });
  stale.addEventListener("change", () => apply({ stale: stale.checked }));
  retired.addEventListener("change", () => apply({ retired: retired.checked }));
  newButton.addEventListener("click", () => startNew());
  emptyNew.addEventListener("click", () => startNew());

  render();
  void load(false);
  if (filter.create && canWrite(store)) startNew();
  const stopEvents = store.onEvent((event) => {
    const delays = refreshDelaysAfter(event);
    if (delays.length > 0) retry.after(delays);
  });
  let seenEpoch = store.epoch;
  const stop = store.subscribe(() => {
    if (store.epoch !== seenEpoch) {
      seenEpoch = store.epoch;
      retry.after([SOON_MS]);
    }
    render();
  });
  const poll = window.setInterval(() => void load(false), REFRESH_MS);
  return () => {
    closed = true;
    stopEvents();
    stop();
    editor?.dispose();
    window.clearInterval(poll);
    retry.cancel();
    window.clearTimeout(typing);
  };
}

function stripNode(items: ReturnType<typeof factsOf>): HTMLElement {
  return h(
    "dl",
    { class: "record-facts" },
    ...items.map((item) => {
      const value: Child = item.time ? h("time", { datetime: item.time }, dateTime(item.time)) : item.href ? h("a", { href: item.href, title: item.text }, bdi(visible(item.text))) : bdi(visible(item.text));
      return h("div", {}, h("dt", {}, item.label), h("dd", {}, value));
    }),
  );
}

type EntryOutcome = "loading" | "failed" | "notfound" | "ok";

export function mountKnowledgeEntry(host: HTMLElement, store: Store, id: string): () => void {
  const editButton = h("button", { type: "button", id: "knowledge-edit" }, "Edit");
  const stillRightButton = h("button", { type: "button", id: "knowledge-still-right" }, "Still right");
  const retireButton = h("button", { type: "button", id: "knowledge-retire", class: "quiet" }, "Retire");
  const restoreButton = h("button", { type: "button", id: "knowledge-restore" }, "Restore");
  const deleteButton = h("button", { type: "button", id: "knowledge-delete", class: "quiet-danger" }, "Delete");
  const head = pageHead({ title: "Loading…", actions: [editButton, stillRightButton, retireButton, restoreButton, deleteButton] });
  head.className = "page-head record-head";
  const title = head.querySelector<HTMLElement>("h1")!;
  const headActions = head.children[head.children.length - 1] as HTMLElement;
  const chips = h("div", { class: "chips" });
  const content = h("div", { class: "record" });
  host.append(h("p", { class: "crumb" }, h("a", { href: hrefOf.knowledge() }, "Knowledge")), head, chips, content);
  window.scrollTo(0, 0);

  let detail: KnowledgeDetail | null = null;
  let outcome: EntryOutcome = "loading";
  let deleted: Deleted | null = null;
  let retiring = false;
  let reason = "";
  let problem = "";
  let working = false;
  let editor: KnowledgeEditor | null = null;
  let frozen = false;
  let focusTitle = false;
  let shown = "";
  let closed = false;
  const loads = new Latest();
  const retry = later(() => void load());
  const attempts = onceKey();
  const ctl = changesControl({
    host: content,
    history: () => detail?.history ?? [],
    async fetch(commit) {
      const raw = await fetchKnowledgeDiff(id, commit);
      return diffTextOf({ type: "note", untrusted: false }, raw);
    },
    render: () => render(),
    closed: () => closed,
  });
  const reasonInput = h("input", { id: "knowledge-retire-reason", type: "text", autocomplete: "off", "aria-describedby": "knowledge-retire-hint" });
  const retireForm = h("form", { class: "panel knowledge-retire", "aria-labelledby": "knowledge-retire-title" });
  const undo = h("button", { type: "button", id: "knowledge-undo" }, undoLabel);

  async function load() {
    const ticket = loads.begin();
    try {
      const next = await fetchKnowledgeEntry(id);
      if (closed || !loads.accept(ticket)) return;
      detail = next;
      outcome = "ok";
      ctl.reconcile(next.history);
    } catch (error) {
      if (closed || !loads.isCurrent(ticket)) return;
      outcome = error instanceof ApiError && (error.status === 404 || error.code === "not_found" || error.code === "invalid") ? "notfound" : "failed";
    }
    render();
    if (focusTitle && outcome === "ok") {
      focusTitle = false;
      title.focus({ preventScroll: true });
    }
  }

  async function act(run: () => Promise<void>, failure?: (error: unknown) => void) {
    if (working) return;
    working = true;
    problem = "";
    render();
    try {
      await run();
    } catch (error) {
      if (failure) failure(error);
      else toast(messageOf(error), { tone: "problem" });
    } finally {
      working = false;
      render();
    }
  }

  function startEdit() {
    if (detail === null || editor !== null) return;
    const current = detail.entry;
    editor = knowledgeEditor({
      state: openEdit(current),
      places: () => projectsOf(store.board?.projects ?? []),
      heading: "Edit this entry",
      save: (payload, key) => saveKnowledge(payload, key),
      onSaved(result) {
        endEdit(false);
        toast(savedText);
        if (result.entry.id !== id) window.location.hash = hrefOf.knowledgeEntry(result.entry.id);
        else void load();
      },
      onClose: () => endEdit(true),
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

  function endEdit(focusButton: boolean) {
    editor?.dispose();
    editor = null;
    frozen = false;
    shown = "";
    render();
    if (focusButton) editButton.focus({ preventScroll: true });
  }

  const entryOf = (): KnowledgeEntry | null => detail?.entry ?? null;

  editButton.addEventListener("click", () => startEdit());
  stillRightButton.addEventListener("click", () => {
    const entry = entryOf();
    if (entry === null) return;
    void act(async () => {
      await saveKnowledge(stillRightPayload(entry), attempts.for(`still:${entry.base_hash}`));
      attempts.done();
      toast(stillRightText);
      await load();
    });
  });
  retireButton.addEventListener("click", () => {
    retiring = true;
    shown = "";
    render();
    reasonInput.focus({ preventScroll: true });
  });
  restoreButton.addEventListener("click", () => {
    void act(async () => {
      await restoreKnowledge(id, attempts.for("restore"));
      attempts.done();
      toast(restoredText);
      await load();
    });
  });
  deleteButton.addEventListener("click", () => {
    const entry = entryOf();
    if (entry === null) return;
    void act(async () => {
      await deleteKnowledge(id, attempts.for("delete"));
      attempts.done();
      deleted = deletedOf(entry);
      announce(deletedText(entry.title));
      shown = "";
      render();
      undo.focus({ preventScroll: true });
    });
  });
  undo.addEventListener("click", () => {
    const gone = deleted;
    if (gone === null || gone.restoring) return;
    deleted = restoring(gone);
    shown = "";
    render();
    void (async () => {
      try {
        await restoreKnowledge(gone.id, attempts.for("undo"));
        attempts.done();
        deleted = null;
        focusTitle = true;
        announce(restoredText);
        await load();
      } catch (error) {
        deleted = restoreFailed(gone, error);
        shown = "";
        render();
        undo.focus({ preventScroll: true });
      }
    })();
  });
  reasonInput.addEventListener("input", () => {
    reason = reasonInput.value;
  });
  retireForm.addEventListener("submit", (event) => {
    event.preventDefault();
    void act(
      async () => {
        await retireKnowledge(id, reason, attempts.for(`retire:${reason}`));
        attempts.done();
        retiring = false;
        reason = "";
        shown = "";
        toast(retiredText);
        await load();
        title.focus({ preventScroll: true });
      },
      (error) => {
        problem = messageOf(error);
        shown = "";
      },
    );
  });

  function retireNode(): HTMLElement {
    const cancel = h("button", { type: "button", id: "knowledge-retire-cancel", class: "quiet" }, "Cancel");
    cancel.addEventListener("click", () => {
      retiring = false;
      reason = "";
      shown = "";
      render();
      retireButton.focus({ preventScroll: true });
    });
    reasonInput.value = reason;
    const parts: (HTMLElement | null)[] = [
        h("h2", { id: "knowledge-retire-title" }, "Retire this entry"),
        h("p", { class: "hint", id: "knowledge-retire-hint" }, "Runs stop reading it."),
        h("div", { class: "field" }, h("label", { class: "field-label", for: "knowledge-retire-reason" }, "Why (optional, one line)"), reasonInput),
        problem === "" ? null : h("p", { class: "field-error", role: "alert" }, problem),
        h("div", { class: "actions" }, h("button", { type: "submit", id: "knowledge-retire-confirm", class: "primary" }, "Retire"), cancel),
    ];
    retireForm.replaceChildren(...parts.filter((node): node is HTMLElement => node !== null));
    return retireForm;
  }

  function deletedNode(gone: Deleted): HTMLElement {
    return h(
      "div",
      { class: "panel knowledge-deleted", role: "group", "aria-label": "Deleted entry" },
      h("p", { class: "knowledge-deleted-text" }, bdi(deletedText(gone.title))),
      gone.problem === "" ? null : h("p", { class: "field-error", role: "alert" }, gone.problem),
      h("div", { class: "actions" }, undo, h("a", { class: "link-button", href: hrefOf.knowledge() }, "Back to Knowledge")),
    );
  }

  function textNode(entry: KnowledgeEntry): HTMLElement {
    const node = markdownBody(entry.text, "record-body md", { link: webLinks });
    node.setAttribute("id", "knowledge-text");
    return node;
  }

  function render() {
    if (closed) return;
    if (frozen) {
      paintHistory();
      return;
    }
    const entry = entryOf();
    const allowed = canWrite(store);
    const actions = entry === null ? null : actionsOf(entry, allowed);
    const key = JSON.stringify([outcome, detail, deleted, retiring, problem, working, editor !== null, ctl.key(), store.everyone, allowed, store.tasks.length, store.projectNameOf(detail?.entry.project_id ?? "")]);
    if (key === shown) return;
    shown = key;
    const heading = deleted !== null ? visible(deleted.title) : entry !== null ? visible(entry.title) : outcome === "notfound" ? "Entry not found" : outcome === "failed" ? "Entry unavailable" : "Loading…";
    title.textContent = heading;
    document.title = tabTitle(heading);
    undo.setAttribute("aria-disabled", String(deleted?.restoring === true));
    const wanted = deleted !== null || actions === null || editor !== null || retiring ? [] : [actions.edit ? editButton : null, actions.stillRight ? stillRightButton : null, actions.retire ? retireButton : null, actions.restore ? restoreButton : null, actions.remove ? deleteButton : null].filter((node): node is HTMLButtonElement => node !== null);
    for (const node of wanted) node.setAttribute("aria-disabled", String(working));
    const mainAction = actions?.stillRight ? stillRightButton : actions?.restore ? restoreButton : editButton;
    for (const node of [editButton, stillRightButton, restoreButton]) node.className = node === mainAction ? "primary" : "";
    if (wanted.length !== headActions.children.length || wanted.some((node, i) => headActions.children[i] !== node)) headActions.replaceChildren(...wanted);
    chips.replaceChildren(...(entry === null || deleted !== null ? [] : [entry.status === "retired" ? chip("Retired", "idle") : null, entry.stale && entry.status !== "retired" ? chip(staleLabel, "interrupted") : null]).filter((node): node is HTMLElement => node !== null));
    keepFocus(content, () => content.replaceChildren(...pageNodes()));
  }

  function historySlot(current: KnowledgeDetail): HTMLElement {
    return h("div", { id: "knowledge-history-slot" }, historyNode(current, store, ctl.view()));
  }

  function paintHistory() {
    const slotNode = content.querySelector<HTMLElement>("#knowledge-history-slot");
    if (slotNode === null || detail === null) return;
    const current = detail;
    keepFocus(slotNode, () => slotNode.replaceChildren(historyNode(current, store, ctl.view())));
  }

  function pageNodes(): HTMLElement[] {
    if (deleted !== null) return [deletedNode(deleted)];
    if (detail === null) {
      if (outcome === "notfound") return [emptyState({ icon: "knowledge", title: "That entry doesn't exist", body: "It may have been deleted or moved.", action: h("a", { class: "link-button", href: hrefOf.knowledge() }, "Back to Knowledge") })];
      if (outcome === "failed") return [alertBox("danger", "Entry unavailable", entryFailedText)];
      return [skeleton(3, "Loading the entry")];
    }
    const entry = detail.entry;
    const facts = factsOf(entry, { nameOf: (personaId) => store.nameOf(personaId), projectName: projectNameOf(store), taskTitle: (taskId) => store.taskById(taskId)?.title ?? null });
    const present = (nodes: (HTMLElement | null)[]) => nodes.filter((node): node is HTMLElement => node !== null);
    return [
      h("div", { class: "record-main" }, ...present([retiring ? retireNode() : null, editor !== null ? editor.node : textNode(entry), historySlot(detail)])),
      h("aside", { class: "record-side", "aria-label": "About this entry" }, stripNode(facts)),
    ];
  }

  render();
  void load();
  const stopEvents = store.onEvent((event) => {
    const delays = refreshDelaysAfter(event);
    if (delays.length > 0) retry.after(delays);
  });
  let seenEpoch = store.epoch;
  const stop = store.subscribe(() => {
    if (store.epoch !== seenEpoch) {
      seenEpoch = store.epoch;
      retry.after([SOON_MS]);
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
