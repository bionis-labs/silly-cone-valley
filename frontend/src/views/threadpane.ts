import { ApiError, acceptSuggestion, dismissSuggestion, fetchThread, isGone, messageOf, sendToThread, type Goal, type GoalSuggestion, type Root, type Thread, type ThreadItem } from "../api.ts";
import { markerText, parseAskCard, type Ask } from "../askmodel.ts";
import { announce, bdi, chip, h, keepFocus, type Child } from "../dom.ts";
import { firstLine, goalStateLabel, goalStateTone, goalTaskStateLabel, progressOf, progressText } from "../goalmodel.ts";
import { dayKey, dayLabel, fullDateTime, minuteOfDay, verdictLabel } from "../format.ts";
import { onceKey } from "../idempotency.ts";
import { markdownBody } from "../markdown.ts";
import { imageRefs } from "./imageref.ts";
import { bust, personaBust } from "../bust.ts";
import { showPack } from "../pack.ts";
import { createPresenceBust } from "./presencebust.ts";
import { createShareViewer, type ShareViewer } from "./shareviewer.ts";
import { drafts } from "./threaddrafts.ts";
import { createThreadMinimap, type MinimapEntry } from "./threadminimap.ts";
import { parseShare, removedText, sizeText, type Share } from "../sharemodel.ts";
import { openerOf, sharePill } from "./sharepill.ts";
import { webLinks } from "./weblink.ts";
import { roleWord, roomStateLabel, roomStateTone } from "../roommodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { Latest } from "../snapshot.ts";
import { fold } from "./fold.ts";
import { callsLine, noteLine, type DetailOf } from "./callsline.ts";
import { placeCalls, recentRuns, skippedRuns, skippedText, type Anchor } from "../callsline.ts";
import { pixelIcon } from "./ui.ts";
import { createChips, heldFor, release, saved } from "./givefiles.ts";
import { createAttach } from "./attach.ts";
import { messageOf as withItems } from "../dropmodel.ts";
import { createComposer, followScroll, holdCountdown, holdPosition, holdStopButton, liveReply, plainButton as button, startHoldTicker, watchLive, type StopHold } from "./shared.ts";
import { approvedAutomatically, heldUntil, holdTransitions } from "../holdmodel.ts";
import { conversationFrom, sitePrefs, startConversationAfter } from "../prefs.ts";
import { runtimeBlocked } from "../runtimemodel.ts";
import { compactionText, conversationOf, eventTouchesOwnTalk, forgetGone, eventTouchesThread, itemKey, olderText, planningNote, remember, showOlderLabel, suggestionsKey, threadSignature, willQueue, type ConversationHistory, type ThreadScope } from "../threadmodel.ts";

const FALLBACK_POLL_MS = 30000;
const SOON_MS = 250;

const timeNode = (at: string): HTMLElement => h("time", { datetime: at, title: fullDateTime(at) }, minuteOfDay(at));

const dayDivider = (at: string, nowMs: number): HTMLElement => h("li", { class: "day-divider" }, h("time", { datetime: at }, dayLabel(at, nowMs)));

const named = (linked: boolean, href: string, label: Child): HTMLElement => (linked ? h("a", { href }, label) : h("span", {}, label));

function goalCard({ goal }: Extract<ThreadItem, { kind: "goal" }>, host: string, stop: (goal: Goal) => HTMLButtonElement, roots: readonly Root[], linked: boolean): HTMLElement {
  const planning = planningNote(goal, host);
  const until = heldUntil(goal);
  const title = firstLine(goal.brief);
  return h(
    "li",
    { class: "thread-card", "data-kind": "goal" },
    h("p", { class: "who" }, "Goal"),
    h("p", { class: "card-title" }, named(linked, hrefOf.goal(goal.id), title)),
    h("p", { class: "chips" }, chip(goalStateLabel(goal), goalStateTone(goal)), goal.total > 0 ? h("span", { class: "row-meta" }, progressText(progressOf(goal, [], roots))) : null),
    planning ? h("p", { class: "row-meta", role: "status" }, `${planning.title}. ${planning.text}`) : null,
    goal.problem && goal.state === "planning" ? h("p", { class: "field-error" }, goal.problem) : null,
    until ? h("p", { class: "row-meta hold-time" }, holdCountdown(until), ".") : null,
    until ? h("div", { class: "actions" }, stop(goal)) : null,
    approvedAutomatically(goal) ? h("p", { class: "row-meta approval-note" }, goal.auto_approval.note) : null,
  );
}

function taskCard({ task }: Extract<ThreadItem, { kind: "task" }>, linked: boolean): HTMLElement {
  const verdict = task.review_verdict;
  return h(
    "li",
    { class: "thread-card", "data-kind": "task" },
    h("p", { class: "who" }, "Task"),
    h("p", { class: "card-title" }, named(linked, hrefOf.task(task.id), task.title)),
    h(
      "p",
      { class: "chips" },
      chip(goalTaskStateLabel(task), task.state === "done" ? "ok" : task.state === "frozen" || task.state === "changes_requested" ? "danger" : "live"),
      task.attempts > 1 ? h("span", { class: "row-meta" }, `Attempt ${task.attempts}`) : null,
      verdict ? chip(`Review: ${verdictLabel(verdict)}`, verdict === "pass" ? "ok" : "danger") : null,
    ),
  );
}

function roomCard({ room }: Extract<ThreadItem, { kind: "room" }>, linked: boolean): HTMLElement {
  return h(
    "li",
    { class: "thread-card", "data-kind": "room" },
    h("p", { class: "who" }, `War room, ${roleWord(room.role).toLowerCase()}`),
    h("p", { class: "card-title" }, named(linked, hrefOf.room(room.id), bdi(room.topic))),
    h("p", { class: "chips" }, chip(roomStateLabel(room.state), roomStateTone(room.state))),
    room.decision === "" ? null : h("p", { class: "said" }, room.decision),
  );
}

function askLine(item: Extract<ThreadItem, { kind: "ask" }>, who: string, known: Ask | undefined, open: ((askId: string) => void) | undefined, nameOf: (id: string) => string, linked: boolean, needsHref: string | null): HTMLElement | null {
  const card = parseAskCard(item.ask);
  if (card === null) return null;
  const waiting = (known?.state ?? card.state) === "open";
  const what = card.kind === "plan" ? "the plan" : "the question";
  const action =
    waiting && open !== undefined
      ? h("button", { type: "button", class: "ask-open", "data-ask": card.id, onclick: () => open(card.id) }, card.kind === "plan" ? "Review the plan" : "Answer")
      : linked
        ? h("a", { href: hrefOf.question(card.id) }, `Open ${what}`)
        : waiting && needsHref !== null
          ? h("a", { href: needsHref }, card.kind === "plan" ? "Review the plan" : "Answer")
          : null;
  return h("li", { class: "step is-ask", "data-state": waiting ? "open" : "closed" }, item.at ? timeNode(item.at) : null, h("span", { class: "line" }, bdi(markerText(card, who, known, nameOf))), " ", action);
}

function shareLine(raw: unknown, who: string, known: Share | undefined, open: ((share: Share) => void) | null): HTMLElement | null {
  const parsed = parseShare(raw);
  if (parsed === null) return null;
  const share = known ?? parsed;
  if (share.removedAt !== null) return h("li", { class: "step is-notice share-line", "data-share": share.id, "data-state": "removed", tabindex: -1 }, h("span", { class: "line" }, bdi(removedText(share))));
  if (open === null) return shareCard(share, who);
  const pill = sharePill(share, who, open);
  return h("li", { class: "share-line", "data-share": share.id, "data-state": "open" }, pill);
}

function shareCard(share: Share, who: string): HTMLElement {
  return h(
    "li",
    { class: "thread-card share-line", "data-share": share.id, "data-state": "open", "data-kind": "share" },
    h("p", { class: "who" }, `${who} shared`),
    h("p", { class: "card-title" }, bdi(share.title)),
    share.note === "" ? null : h("p", { class: "said" }, share.note),
    h("ul", { class: "share-files" }, ...share.files.map((file) => h("li", {}, h("a", { href: `${file.url}?download=1`, download: file.name }, bdi(file.name)), " ", h("span", { class: "row-meta" }, sizeText(file.size))))),
  );
}

function compactionLine(item: ThreadItem): HTMLElement {
  return h("li", { class: "step is-notice" }, item.at ? timeNode(item.at) : null, h("span", { class: "line" }, compactionText(item.text)));
}

function messageNode(item: ThreadItem, who: string, phone: boolean, face: HTMLElement): HTMLElement {
  const queued = item.kind === "queued";
  const mine = item.kind === "owner" || queued;
  return h(
    "li",
    { class: `msg ${mine ? "owner" : "assistant"}${queued ? " queued" : ""}` },
    h("p", { class: "who" }, face, mine ? "You" : who, item.at ? " " : null, item.at ? timeNode(item.at) : null, queued ? " " : null, queued ? chip("Queued", "signal") : null),
    mine ? h("p", { class: "said" }, item.text) : markdownBody(item.text, "said md", { link: phone ? undefined : webLinks, image: imageRefs(item.run_id) }),
    queued ? h("p", { class: "row-meta" }, `Waits until ${who}'s current run ends.`) : null,
  );
}

export type ThreadPaneOptions = {
  composerId: string;
  render: () => void;
  announceHolds: boolean;
  lean?: () => boolean;
  labels?: { composer: string; conversation: string };
  openAsk?: (askId: string) => void;
  viewerShown?: (open: boolean, title: string) => void;
  mobile?: boolean;
  askHref?: string;
  suggestionsOutside?: boolean;
  presence?: boolean;
  dots?: number;
};

const anchorOf = (item: ThreadItem): Anchor | null => (item.run_id === "" ? null : { seq: item.seq, runId: item.run_id });

const shareIdOf = (raw: unknown): string => parseShare(raw)?.id ?? "";

function pendingMessage(face: HTMLElement) {
  const said = h("p", { class: "said" });
  const node = h("li", { class: "msg owner pending", hidden: true }, h("p", { class: "who" }, face, "You ", chip("Sending", "signal")), said);
  return {
    node,
    show(text: string) {
      said.textContent = text;
      node.hidden = false;
    },
    hide() {
      node.hidden = true;
    },
  };
}

export function createThreadPane(store: Store, personaId: string, options: ThreadPaneOptions) {
  const phone = options.mobile === true;
  let closed = false;
  const repaint = () => {
    if (!closed) options.render();
  };
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const conversation = options.labels?.conversation ?? "Conversation";
  const list = h("ol", { class: "feed", "aria-label": conversation });
  const ownerFace = () => bust(store.ownerLook ?? showPack.youLook, "sm", "idle");
  const personaFace = () => personaBust(store.roster.find((persona) => persona.id === personaId) ?? { id: personaId }, "sm", "idle");
  const reply = liveReply(personaFace());
  const pending = pendingMessage(ownerFace());
  const older = h("button", { type: "button", class: "older", hidden: true }, showOlderLabel);
  const olderBar = h("p", { class: "older-bar", hidden: true }, older);
  const scroller = h("div", { class: "scroller", tabindex: 0, "aria-label": conversation }, olderBar, list);
  const minimap = phone ? null : createThreadMinimap(scroller, list);
  const frame = minimap === null ? scroller : h("div", { class: "scroll-frame" }, scroller, minimap.node);
  const jump = h("button", { type: "button", class: "jump", hidden: true, "aria-label": "Jump to latest", title: "Jump to latest" }, pixelIcon("arrowDown"));
  const scroll = followScroll(scroller, jump, list);
  const empty = h("p", { class: "empty", hidden: true }, "Nothing here yet. Say hello below.");
  const messageKey = onceKey();
  const attach = createAttach(personaId, { phone, nameOf: () => store.nameOf(personaId) });
  const composer = createComposer({
    attach: attach.nodes,
    id: options.composerId,
    label: options.labels?.composer,
    status: true,
    changed: repaint,
    also: () => heldFor(personaId).length > 0,
    async deliver(value, clear) {
      problem.hidden = true;
      const typed = composer.text.value;
      let message: string;
      try {
        message = withItems(await saved(heldFor(personaId)), value);
      } catch (error) {
        problem.textContent = messageOf(error);
        problem.hidden = false;
        return;
      }
      clear();
      const cleared = typed !== "" && composer.text.value === "";
      if (cleared) drafts.delete(personaId);
      pending.show(value === "" ? message : value);
      scroll.follow();
      repaint();
      try {
        await sendToThread(personaId, message, messageKey.for(message));
        messageKey.done();
        release(personaId);
        void load().then(() => {
          if (!composer.sending) pending.hide();
          repaint();
        });
      } catch (error) {
        pending.hide();
        if (cleared) {
          composer.text.value = composer.text.value === "" ? typed : `${typed}\n${composer.text.value}`;
          composer.fit();
          drafts.set(personaId, composer.text.value);
        }
        problem.textContent = error instanceof ApiError && error.code === "lane_paused" ? "New runs are paused. Your message was not sent." : error instanceof ApiError && error.code === "runtime_unusable" ? "Claude Code cannot be used. Your message was not sent. Fix it on the Floor." : messageOf(error);
        problem.hidden = false;
      }
    },
  });
  const suggestions = h("ul", { class: "suggestions", "aria-label": "Goals suggested to you", hidden: true });
  if (phone) composer.text.setAttribute("enterkeyhint", "send");
  composer.text.value = drafts.get(personaId) ?? "";
  composer.fit();
  composer.text.addEventListener("input", () => {
    drafts.set(personaId, composer.text.value);
  });
  const viewer: ShareViewer = phone
    ? { element: h("div", { hidden: true }), openId: "", open() {}, close() {}, sync() {} }
    : createShareViewer(store, {
        findOpener: (id) => openerOf(list, id),
        shown: (open, title) => options.viewerShown?.(open, title),
      });
  const chips = createChips(personaId);
  const presence = options.presence === false ? null : createPresenceBust(store, personaId);
  const node = h("div", { class: "thread", "data-drop-persona": personaId }, frame, jump, empty, options.suggestionsOutside ? null : suggestions, chips.node, h("div", { class: "composer-row" }, presence?.node ?? null, composer.form));

  presence?.update();
  let thread: Thread | null = null;
  let shown = "";
  let notFound = false;
  let stopping = false;
  let shownSuggestions = "";
  let answering = "";
  const chosen = new Map<string, string>();
  let soon = 0;
  const liveWatch = watchLive(store);
  const loads = new Latest();
  const goalsOf = (t: Thread) => t.items.flatMap((item) => (item.kind === "goal" ? [item.goal] : []));
  const history: ConversationHistory = new Map();
  let olderCursor = "";
  let olderShown = false;
  let loadingOlder = false;

  async function load() {
    const ticket = loads.begin();
    try {
      const fresh = await fetchThread(personaId);
      if (!loads.accept(ticket)) return;
      const holds = holdTransitions(thread ? goalsOf(thread) : null, goalsOf(fresh));
      if (options.announceHolds && !stopping) for (const line of holds) announce(line);
      forgetGone(history, fresh.items, fresh.from_seq);
      remember(history, fresh.items);
      if (!olderShown) olderCursor = fresh.next ?? "";
      thread = { ...fresh, items: conversationOf(history, fresh.items, conversationFrom(personaId)) };
      notFound = false;
    } catch (error) {
      if (!loads.isCurrent(ticket)) return;
      if (isGone(error)) notFound = true;
    }
    repaint();
  }

  async function loadOlder() {
    if (loadingOlder || olderCursor === "" || thread === null) return;
    loadingOlder = true;
    older.setAttribute("aria-disabled", "true");
    problem.hidden = true;
    const heightBefore = scroller.scrollHeight;
    const topBefore = scroller.scrollTop;
    try {
      const page = await fetchThread(personaId, olderCursor);
      const added = remember(history, page.items);
      olderCursor = page.next ?? "";
      olderShown = true;
      thread = { ...thread, items: conversationOf(history, thread.items, conversationFrom(personaId)) };
      repaint();
      scroller.scrollTop = topBefore + scroller.scrollHeight - heightBefore;
      announce(olderText(added));
      if (olderCursor === "" && document.activeElement === older) scroller.focus({ preventScroll: true });
    } catch (error) {
      problem.textContent = `Could not read older conversation. ${messageOf(error)}`;
      problem.hidden = false;
    }
    loadingOlder = false;
    older.removeAttribute("aria-disabled");
    repaint();
  }
  older.addEventListener("click", () => void loadOlder());

  function reloadSoon() {
    window.clearTimeout(soon);
    soon = window.setTimeout(() => void load(), SOON_MS);
  }

  const stopAround: StopHold = {
    busy: (on) => void (stopping = on),
    problem: (text) => {
      problem.textContent = text;
      problem.hidden = text === "";
    },
    reload: load,
  };
  const stopButton = (goal: Goal) => holdStopButton(goal, "thread-stop", stopAround);

  async function answer(suggestionId: string, accept: boolean, projectId = "") {
    answering = suggestionId;
    problem.hidden = true;
    repaint();
    try {
      if (accept) await acceptSuggestion(personaId, suggestionId, projectId);
      else await dismissSuggestion(personaId, suggestionId);
      await load();
    } catch (error) {
      problem.textContent = messageOf(error);
      problem.hidden = false;
    }
    answering = "";
    repaint();
    if (document.activeElement === document.body) (suggestions.querySelector<HTMLElement>("select, button:not(:disabled)") ?? composer.text).focus({ preventScroll: true });
  }

  function suggestionCard(g: GoalSuggestion, who: string): HTMLElement {
    const projects = store.board?.projects ?? [];
    const select = h("select", { id: `suggestion-project-${g.id}`, "aria-label": "Project for this goal" }, h("option", { value: "" }, "Choose a project"), ...projects.map((p) => h("option", { value: p.id }, p.name)));
    select.value = chosen.get(g.id) ?? projects.find((p) => p.id === g.project_id)?.id ?? "";
    const start = button("Start goal", `suggestion-start-${g.id}`, () => void answer(g.id, true, select.value), "primary");
    const reason = h("span", { class: "hint", id: `suggestion-reason-${g.id}` }, "Choose a project to start it.");
    const sync = () => {
      start.disabled = !(answering === "" && select.value !== "" && store.can("suggestion.accept"));
      reason.hidden = select.value !== "" || projects.length === 0;
    };
    sync();
    select.addEventListener("change", () => {
      chosen.set(g.id, select.value);
      sync();
    });
    const dismiss = button("Dismiss", `suggestion-dismiss-${g.id}`, () => void answer(g.id, false));
    dismiss.disabled = answering !== "" || !store.can("suggestion.dismiss");
    const title = g.from ? `${store.nameOf(g.from)} asks ${who} for work` : `${who} suggests a goal`;
    const card = h(
      "div",
      { class: "thread-card", "data-kind": "suggestion" },
      h("p", { class: "who" }, title),
      h("p", { class: "said" }, g.brief),
      h("div", { class: "actions" }, projects.length === 0 ? h("span", { class: "hint" }, "Add a project first.") : select, start, dismiss, reason),
    );
    return fold(`goal:${g.id}`, card, () => `${title}: ${firstLine(g.brief)}`, "li").node;
  }

  function renderSuggestions(who: string) {
    const waiting = thread?.suggestions ?? [];
    suggestions.hidden = waiting.length === 0;
    const key = suggestionsKey(waiting, store.board?.projects ?? [], answering, who, { accept: store.can("suggestion.accept"), dismiss: store.can("suggestion.dismiss") });
    if (key === shownSuggestions) return;
    shownSuggestions = key;
    keepFocus(suggestions, () => suggestions.replaceChildren(...waiting.map((g) => suggestionCard(g, who))));
  }

  function nodeOf(item: ThreadItem, who: string, hostName: string): HTMLElement | null {
    if (item.kind === "goal") return goalCard(item, hostName, stopButton, store.rootsOf(item.goal.project_id), !phone);
    if (item.kind === "task") return taskCard(item, !phone);
    if (item.kind === "room") return roomCard(item, !phone);
    if (item.kind === "ask") return askLine(item, who, store.askById(item.ask.id), options.openAsk, (id) => store.nameOf(id), !phone, phone && options.askHref !== undefined && store.asksWaiting.some((ask) => ask.id === item.ask.id) ? options.askHref : null);
    if (item.kind === "share") return shareLine(item.share, who, store.shareById(shareIdOf(item.share)), phone ? null : (share) => viewer.open(share, who));
    if (item.kind === "compaction") return compactionLine(item);
    return messageNode(item, who, phone, item.kind === "owner" || item.kind === "queued" ? ownerFace() : personaFace());
  }

  function anchorsOf(items: readonly ThreadItem[]): (Anchor | null)[] {
    const anchors = items.map(anchorOf);
    const liveRun = thread?.live === true ? thread.live_run_id : "";
    return liveRun === "" || anchors.some((anchor) => anchor?.runId === liveRun) ? anchors : [...anchors, { seq: 0, runId: liveRun }];
  }

  function callsSignature(items: ThreadItem[]): string {
    return recentRuns(anchorsOf(items))
      .map((runId) => {
        const barcode = store.barcodeFor(runId);
        return barcode.isLoaded ? `${barcode.columns.length}/${barcode.columns.filter((column) => column.outcome === "running").length}/${barcode.notes.length}` : "-";
      })
      .join();
  }

  function paint() {
    if (closed || !thread) return;
    const who = store.nameOf(personaId);
    const hostName = store.hostName();
    const markers = thread.items.flatMap((item) => (item.kind === "ask" ? [item.ask.id] : []));
    const sharedIds = thread.items.flatMap((item) => (item.kind === "share" ? [shareIdOf(item.share)] : []));
    const signature = threadSignature(thread, who, hostName) + JSON.stringify(markers.map((id) => store.askById(id) ?? null)) + JSON.stringify(sharedIds.map((id) => store.shareById(id)?.removedAt ?? null)) + callsSignature(thread.items) + new Date(store.now()).toDateString() + JSON.stringify(store.ownerLook) + JSON.stringify(store.roster.find((persona) => persona.id === personaId)?.look ?? null);
    if (signature !== shown) {
      shown = signature;
      const built = thread.items.map((item) => ({ item, node: nodeOf(item, who, hostName) }));
      for (const { item, node } of built) node?.setAttribute("data-key", itemKey(item));
      const placed = built.filter((entry): entry is { item: ThreadItem; node: HTMLElement } => entry.node !== null);
      const anchors = anchorsOf(placed.map(({ item }) => item));
      const recent = recentRuns(anchors);
      const calls = placeCalls(anchors, (runId) => {
        if (!recent.includes(runId)) return [];
        const barcode = store.barcodeFor(runId);
        return barcode.isLoaded ? barcode.columns : [];
      });
      const detailOfRun = (runId: string): DetailOf | undefined => (phone ? undefined : (call) => store.barcodeFor(runId).detailOf(call));
      const lines = new Map(calls.map((group) => [`${group.index}:${group.before}`, callsLine(group.key, group.calls, options.dots, detailOfRun(group.runId), phone ? undefined : hrefOf.run(group.runId))]));
      const notes = placeCalls(anchors, (runId) => {
        if (!recent.includes(runId)) return [];
        const barcode = store.barcodeFor(runId);
        return barcode.isLoaded ? barcode.notes : [];
      });
      const noted = new Map<string, HTMLElement[]>();
      for (const group of notes) noted.set(`${group.index}:${group.before}`, group.calls.map(noteLine));
      const around = (slot: string): HTMLElement[] => [lines.get(slot), ...(noted.get(slot) ?? [])].filter((node): node is HTMLElement => node !== undefined);
      const nowMs = store.now();
      let day = "";
      const dividerFor = (at: string | null): HTMLElement[] => {
        if (!at || dayKey(at) === day) return [];
        day = dayKey(at);
        return [dayDivider(at, nowMs)];
      };
      const nodes = [...placed.flatMap(({ item, node }, index) => [...dividerFor(item.at), ...around(`${index}:true`), node, ...around(`${index}:false`)]), ...around(`${placed.length}:true`), ...around(`${placed.length}:false`)];
      const note = skippedRuns(anchors) > 0 ? [h("li", { class: "calls-note step is-notice" }, skippedText)] : [];
      const restore = scroll.isFollowing() ? null : holdPosition(scroller, list);
      keepFocus(list, () => list.replaceChildren(...note, ...nodes, pending.node, reply.node));
      restore?.();
      minimap?.update(placed.map(({ item, node }): MinimapEntry => ({ kind: item.kind, runId: item.run_id, node })));
    }
    viewer.sync();
    olderBar.hidden = older.hidden = olderCursor === "";
    renderSuggestions(who);
    empty.hidden = thread.items.length > 0;
    reply.show(thread.chat && thread.live_run_id ? store.liveTextOf(thread.live_run_id) : "");
    composer.queued(willQueue(thread, runtimeBlocked(store.desk?.runtimes, store.roster.find((persona) => persona.id === personaId)?.runtime)));
    scroll.stick();
    liveWatch.watch(thread.live && thread.chat ? thread.live_run_id : "");
    presence?.update();
  }

  const scope = (): ThreadScope => ({
    personaId,
    role: thread?.role ?? "",
    personaOfRun: (runId) => store.personaOfRun(runId),
    personaOfTask: (taskId) => store.taskById(taskId)?.persona_id ?? "",
    goalOfTask: (taskId) => store.taskById(taskId)?.goal_id ?? "",
    inRoom: (roomId) => {
      const room = store.roomById(roomId);
      return room !== undefined && (room.moderator.id === personaId || room.parties.some((party) => party.id === personaId));
    },
  });
  let seenEpoch = store.epoch;
  let seenPaused = store.desk?.lane_paused ?? false;
  void load();
  const stopEvents = store.onEvent((event) => {
    const touched = options.lean?.() === true ? eventTouchesOwnTalk(event, scope()) : eventTouchesThread(event, scope());
    if (touched) reloadSoon();
  });
  const stopStore = store.subscribe(() => {
    if (store.epoch !== seenEpoch) {
      seenEpoch = store.epoch;
      reloadSoon();
    }
    const paused = store.desk?.lane_paused ?? false;
    if (paused !== seenPaused) {
      seenPaused = paused;
      reloadSoon();
    }
    repaint();
  });
  const stopPrefs = sitePrefs.subscribe(repaint);
  const poll = window.setInterval(() => void load(), FALLBACK_POLL_MS);
  const stopTicker = startHoldTicker(node);

  return {
    node,
    viewer,
    suggestions,
    problem,
    empty,
    composer,
    scroll,
    load,
    startOver() {
      startConversationAfter(personaId, Math.max(0, ...history.keys().map((key) => history.get(key)!.seq)));
    },
    loadOlder,
    paint,
    get thread() {
      return thread;
    },
    get notFound() {
      return notFound;
    },
    close() {
      closed = true;
      chips.close();
      drafts.set(personaId, composer.text.value);
      stopTicker();
      stopEvents();
      stopStore();
      stopPrefs();
      window.clearInterval(poll);
      window.clearTimeout(soon);
      liveWatch.close();
      viewer.close();
      minimap?.close();
      presence?.close();
    },
  };
}

export function liveChip(thread: Thread): HTMLElement {
  return thread.live ? chip(thread.turn_running ? "Working" : "Listening", "live") : chip("Idle", "idle");
}

export type ThreadPane = ReturnType<typeof createThreadPane>;
