import type { Approval, Goal, Run, Task } from "../api.ts";
import { announce, bdi, chip, h, keepFocus } from "../dom.ts";
import { holdNotices, holdTransitions, noticeText, type Notice } from "../holdmodel.ts";
import { askedLine, attentionLabel, duration, perHour, wrapsInList } from "../format.ts";
import { goalStateLabel, goalTitle, goalTitleFull, goalStateTone, taskNeedText } from "../goalmodel.ts";
import { inboxRooms, partiesLine, roomNeedingYouFor, roomStateLabel, roomStateTone } from "../roommodel.ts";
import { goalLabel, roomLabel, taskLabel } from "../needlabel.ts";
import { needKeyOf, taskNeedKey } from "../notifymodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { renderRuntimeBanner } from "./runtime.ts";
import { createAskList } from "./asklist.ts";
import { nextOpenHeading } from "./confirmdialog.ts";
import { createConfirmList } from "./confirmlist.ts";
import { createHireCards } from "./hirecards.ts";
import { createNoteCards } from "./notecards.ts";
import { createRedPulls } from "./redpulls.ts";
import { createSuggestionCards } from "./suggestioncards.ts";
import { sectionTitle, toAcceptText } from "../proposalsmodel.ts";
import { refreshExpiries, requestCard } from "./request.ts";
import { holdCountdown, holdStopButton, startHoldTicker } from "./shared.ts";
import { keepSnoozeFocus, snoozeButton, snoozedFold } from "./snooze.ts";
import { createTriage } from "./triage.ts";
import { clearedNow } from "../triagemodel.ts";
import { sitePrefs } from "../prefs.ts";
import type { AwayWatch } from "../away.ts";
import { createAwayStrip } from "./awaystrip.ts";
import { pageHead } from "./pagehead.ts";
import { emptyState, sectionHead, skeleton, titleWithCount } from "./ui.ts";

export function mountInbox(host: HTMLElement, store: Store, away: AwayWatch | null = null): () => void {
  let selected = "";
  const triage = createTriage(store, {
    host,
    shortcuts: () => sitePrefs.get().shortcuts,
    modalOpen: () => document.querySelector("dialog[open]") !== null,
    keys: typeof document.addEventListener === "function" ? document : null,
  });
  const head = pageHead({ title: "Inbox", numbers: ["Waiting for you"], actions: [triage.toggle] });
  const heading = head.title;
  const claude = h("div", { class: "banner", hidden: true, "data-notice": "claude" });
  const claudeTop = h("div", { class: "inbox-claude" }, claude);
  const claudeFoot = h("div", { class: "inbox-claude" });
  const figures = h("dl", { class: "figures" });
  const list = h("ul", { class: "rows cards", "aria-label": "Requests waiting for you", "data-arrivals": "requests" });
  const detail = h("div", { class: "detail", role: "region", "aria-label": "The selected request" });
  const loading = skeleton(3, "Loading the inbox");
  const empty = emptyState({ icon: "inbox", title: "Nothing needs you", body: "Pushes to confirm, requests from Claude Code, questions and plans wait here until you decide.", action: h("a", { class: "link-button", href: hrefOf.floor }, "Open the Floor") });
  const confirmHead = sectionHead("Confirm before it runs", { id: "inbox-confirmations" });
  const confirms = createConfirmList(store, { level: 3, away: () => heading, snoozing: true });
  const requestsHead = sectionHead("Requests from Claude Code", { id: "inbox-requests-title" });
  const asksHead = sectionHead("Questions and plans", { id: "inbox-asks-title" });
  const asks = createAskList(store, { level: 4, group: true, away: () => heading, snoozing: true });
  const lateHead = sectionHead("Past their deadline", { id: "inbox-late-title" });
  const lateAsks = createAskList(store, { level: 3, group: false, away: () => heading });
  const goalsHead = sectionHead("Goals that need you");
  const goalsList = h("ul", { class: "rows", "aria-label": "Goals that need you", "data-arrivals": "goals" });
  const redHead = sectionHead("Red pull requests", { id: "inbox-red-title" });
  const redPulls = createRedPulls(store, { phone: false, away: () => heading });
  const suggestionsHead = sectionHead("Suggested goals", { id: "inbox-suggestions-title" });
  const suggestionCards = createSuggestionCards(store, { prefix: "inbox-suggestion", away: () => heading, phone: false });
  const hiresHead = sectionHead("People to hire");
  const hireCards = createHireCards(store, () => heading, true);
  const hiresList = hireCards.list;
  const notesHead = sectionHead(sectionTitle, { id: "inbox-notes-title" });
  const noteCards = createNoteCards(store, () => heading, "inbox-note", "button");
  const notesList = noteCards.list;
  const tasksHead = sectionHead("Tasks that need you");
  const tasksList = h("ul", { class: "rows", "aria-label": "Tasks that need you", "data-arrivals": "tasks" });
  const roomsHead = sectionHead("War rooms");
  const roomsList = h("ul", { class: "rows", "aria-label": "War rooms", "data-arrivals": "rooms" });
  const noticesHead = sectionHead("Plans approved automatically");
  const noticesList = h("ul", { class: "rows notices", "aria-label": "Plans approved automatically", "data-arrivals": "notices" });
  const panes = h("div", { class: "panes" }, h("section", { "aria-labelledby": requestsHead.heading.id }, list), detail);
  const noticeProblem = h("p", { class: "field-error", id: "inbox-stop-problem", role: "alert", hidden: true });
  const askedHead = sectionHead("How often you are asked", { id: "inbox-asked-title" });
  const welcome = away === null ? null : createAwayStrip(away, store);
  const snoozed = snoozedFold(store, { away: () => heading });
  host.append(
    ...head.nodes,
    ...(welcome === null ? [] : [welcome.element]),
    claudeTop,
    triage.element,
    loading,
    empty,
    confirmHead.head,
    confirms.element,
    requestsHead.head,
    panes,
    asksHead.head,
    asks.element,
    lateHead.head,
    lateAsks.element,
    goalsHead.head,
    goalsList,
    redHead.head,
    redPulls.list,
    suggestionsHead.head,
    suggestionCards.list,
    tasksHead.head,
    tasksList,
    hiresHead.head,
    hiresList,
    notesHead.head,
    notesList,
    roomsHead.head,
    roomsList,
    noticesHead.head,
    noticesList,
    noticeProblem,
    askedHead.head,
    figures,
    snoozed.element,
    claudeFoot,
  );
  const show = (section: { head: HTMLElement; heading: HTMLElement }, title: string, count: number) => {
    section.head.hidden = section.heading.hidden = count === 0;
    titleWithCount(section.heading, title, count);
  };
  const setProblem = (text: string) => {
    noticeProblem.textContent = text;
    noticeProblem.hidden = text === "";
  };
  let seenGoals: Goal[] | null = null;
  let stopping = false;
  const stopAround = {
    busy: (on: boolean) => void (stopping = on),
    problem: setProblem,
    reload: () => store.refreshGoals(),
  };

  function noticeRow(notice: Notice): HTMLElement {
    const link = h("a", { class: "row-title", href: hrefOf.goal(notice.goal.id) }, noticeText(notice));
    if (notice.kind === "held") return h("li", { class: "row notice" }, link, h("span", { class: "row-meta hold-time" }, holdCountdown(notice.until)), holdStopButton(notice.goal, "inbox-stop", stopAround));
    return h("li", { class: "row notice" }, link, h("span", { class: "row-meta approval-note" }, notice.note));
  }

  function renderNotices() {
    const goals = store.goals ?? [];
    if (store.goals !== null) {
      const lines = holdTransitions(seenGoals, goals);
      if (!stopping) for (const line of lines) announce(line);
      seenGoals = goals;
    }
    const notices = holdNotices(goals);
    const signature = JSON.stringify(notices.map((n) => [n.goal.id, n.goal.brief, n.kind, n.kind === "held" ? n.until : n.note]));
    if (noticesList.dataset.shown !== signature) {
      noticesList.dataset.shown = signature;
      keepFocus(noticesList, () => noticesList.replaceChildren(...notices.map(noticeRow)));
    }
    noticesList.hidden = notices.length === 0;
    show(noticesHead, "Plans approved automatically", notices.length);
  }

  const snooze = (place: string, key: string, about: () => string) => snoozeButton(key, { now: () => store.now(), place, about, snoozed: () => heading.focus({ preventScroll: true }) });

  function renderRooms() {
    const waitingKeys = new Set([...store.roomsWaiting.map((room) => needKeyOf.room(room.id)), ...store.tasksWaiting.map((task) => taskNeedKey(task, store.rooms ?? []))]);
    const rooms = inboxRooms(store.rooms ?? [], Date.now()).filter((room) => !store.isSnoozed(needKeyOf.room(room.id)));
    const signature = JSON.stringify(rooms.map((room) => [room.id, room.topic, room.state, room.parties, waitingKeys.has(needKeyOf.room(room.id))]));
    if (roomsList.dataset.shown !== signature) {
      roomsList.dataset.shown = signature;
      keepSnoozeFocus(roomsList, () =>
        roomsList.replaceChildren(
          ...rooms.map((room) =>
            h("li", { class: "row row-snoozable" }, h("a", { class: "row-title", href: hrefOf.room(room.id) }, bdi(room.topic)), chip(roomStateLabel(room.state), roomStateTone(room.state)), h("span", { class: "row-meta" }, bdi(partiesLine(room))), waitingKeys.has(needKeyOf.room(room.id)) ? snooze("rooms", needKeyOf.room(room.id), () => roomLabel(room)) : null),
          ),
        ),
      );
    }
    roomsList.hidden = rooms.length === 0;
    show(roomsHead, "War rooms", rooms.length);
  }

  function warRoomLink(task: Task): (HTMLElement | string)[] {
    const room = roomNeedingYouFor(store.rooms ?? [], task);
    return room === undefined ? [] : [" ", h("a", { href: hrefOf.room(room.id) }, "Open the war room")];
  }

  function figure(label: string, value: string, note?: string): Node {
    return h("div", { class: "figure" }, h("dt", {}, label), h("dd", {}, value), note ? h("p", { class: "row-meta" }, note) : null);
  }

  function renderFigures() {
    const m = store.metrics;
    head.showNumbers([{ label: "Waiting for you", value: store.attentionCount }]);
    figures.replaceChildren(
      m?.cards_per_agent_hour != null
        ? figure("Requests per agent-hour", perHour(m.cards_per_agent_hour), `${m.cards_opened} asked over ${duration(m.active_seconds)} of run time`)
        : figure("Requests per agent-hour", "—"),
      m?.median_decision_seconds != null
        ? figure("Median time to decide", duration(m.median_decision_seconds), `${m.cards_decided} decided`)
        : figure("Median time to decide", "—"),
    );
  }

  let lastAttention: number | null = null;
  const roomCleared = h("span", { class: "stamp stamp-rest", "aria-hidden": "true" }, "ROOM CLEARED");

  function markCleared() {
    const attention = store.attentionCount;
    if (clearedNow(lastAttention, attention)) empty.append(roomCleared);
    else if (attention > 0) roomCleared.remove();
    lastAttention = attention;
  }

  let shownList = "";
  let focusAfterDecision = false;
  const picks = new Map<string, HTMLButtonElement>();
  const focusNext = () => (picks.get(selected) ?? nextOpenHeading() ?? heading).focus();

  function pickFor(run: Run, approval: Approval): HTMLButtonElement {
    const pick = h("button", { type: "button", id: `pick-${approval.id}`, class: "pick" },
      h("strong", { "data-persona-id": run.persona_id }, store.nameOf(run.persona_id)),
      h("span", { class: wrapsInList(approval.tool, approval.input) ? "row-meta address" : "row-meta" }, askedLine(approval.tool, approval.input)),
    );
    pick.addEventListener("click", () => {
      selected = approval.id;
      render();
    });
    return pick;
  }

  function render() {
    renderRuntimeBanner(claude, store, store.bannerRuntime, () => heading.focus(), true);
    const claudeHome = claude.className === "banner" ? claudeTop : claudeFoot;
    if (claude.parentElement !== claudeHome) claudeHome.append(claude);
    renderFigures();
    const confirming = confirms.render(store.openConfirmations);
    show(confirmHead, "Confirm before it runs", confirms.element.hidden ? 0 : confirming);
    renderNotices();
    renderRooms();
    const waitingAsks = asks.render(store.asksWaiting);
    show(asksHead, "Questions and plans", asks.element.hidden ? 0 : waitingAsks);
    const late = lateAsks.render(store.pastDeadlineAsks);
    show(lateHead, "Past their deadline", lateAsks.element.hidden ? 0 : late);
    const cards = store.openCards;
    const waitingGoals = store.goalsWaiting;
    const goalSignature = JSON.stringify(waitingGoals.map(({ goal, need }) => [goal.id, goal.brief, goal.state, need.kind, need.text]));
    if (goalsList.dataset.shown !== goalSignature) {
      goalsList.dataset.shown = goalSignature;
      keepSnoozeFocus(goalsList, () => goalsList.replaceChildren(
        ...waitingGoals.map(({ goal, need }) =>
          h("li", { class: "row row-snoozable" }, h("a", { class: "row-title", href: hrefOf.goal(goal.id), title: goalTitleFull(goal.brief) === goalTitle(goal.brief) ? undefined : goalTitleFull(goal.brief) }, goalTitle(goal.brief)), chip(goalStateLabel(goal), goalStateTone(goal)), h("span", { class: "row-meta" }, need.text), snooze("goals", needKeyOf.goal(goal.id, need.kind), () => goalLabel(goal))),
        ),
      ));
    }
    goalsList.hidden = waitingGoals.length === 0;
    show(goalsHead, "Goals that need you", waitingGoals.length);
    const red = redPulls.render();
    redPulls.list.hidden = red === 0;
    show(redHead, "Red pull requests", red);
    const suggested = suggestionCards.render();
    suggestionCards.list.hidden = suggested === 0;
    show(suggestionsHead, "Suggested goals", suggested);
    const hires = hireCards.render();
    hiresList.hidden = hires === 0;
    show(hiresHead, "People to hire", hires);
    const notes = noteCards.render();
    notesList.hidden = notes === 0;
    show(notesHead, sectionTitle, notes);
    notesList.setAttribute("aria-label", toAcceptText(notes));
    const waitingTasks = store.tasksWaiting;
    const taskSignature = JSON.stringify(waitingTasks.map((t) => [t.id, t.title, t.state, t.attention, t.waiting, t.waiting_needs_you, roomNeedingYouFor(store.rooms ?? [], t)?.id ?? "", taskNeedKey(t, store.rooms ?? [])]));
    if (tasksList.dataset.shown !== taskSignature) {
      tasksList.dataset.shown = taskSignature;
      keepSnoozeFocus(tasksList, () => tasksList.replaceChildren(
        ...waitingTasks.map((task) =>
          h("li", { class: "row row-snoozable" }, h("a", { class: "row-title", href: hrefOf.task(task.id) }, task.title), chip(task.attention !== "" || task.goal_id === "" ? attentionLabel(task.attention || "approve") : "Needs you", task.attention === "approve" ? "signal" : "interrupted"), h("span", { class: "row-meta" }, [store.projectNameOf(task.project_id), task.goal_id !== "" ? taskNeedText(task) : ""].filter((part) => part !== "").join(". "), ...warRoomLink(task)), snooze("tasks", taskNeedKey(task, store.rooms ?? []), () => taskLabel(task, store.rooms ?? []))),
        ),
      ));
    }
    tasksList.hidden = waitingTasks.length === 0;
    show(tasksHead, "Tasks that need you", waitingTasks.length);
    empty.hidden = cards.length > 0 || store.ownerAsks.some((ask) => !store.isSnoozed(needKeyOf.ask(ask.id))) || waitingTasks.length > 0 || waitingGoals.length > 0 || red > 0 || suggested > 0 || hires > 0 || notes > 0 || confirming > 0 || store.roomsWaiting.length > 0 || store.desk === null || store.blockedRuntimes.length > 0;
    loading.hidden = store.desk !== null;
    panes.hidden = cards.length === 0;
    show(requestsHead, "Requests from Claude Code", cards.length);
    if (!cards.some(({ approval }) => approval.id === selected)) selected = cards[0]?.approval.id ?? "";
    const signature = cards.map(({ run, approval }) => `${approval.id}:${run.persona_id}`).join(",");
    if (signature !== shownList) {
      shownList = signature;
      picks.clear();
      keepFocus(list, () => list.replaceChildren(
        ...cards.map(({ run, approval }) => {
          const pick = pickFor(run, approval);
          picks.set(approval.id, pick);
          return h("li", { class: "pick-row" }, pick);
        }),
      ));
    }
    for (const [id, pick] of picks) pick.setAttribute("aria-pressed", String(id === selected));
    const current = cards.find(({ approval }) => approval.id === selected);
    const shown = detail.firstElementChild?.getAttribute("data-approval");
    if (current && shown !== current.approval.id) {
      const card = requestCard(current.run, current.approval, (id) => store.nameOf(id), () => {
        if (card.isConnected) focusAfterDecision = true;
        else focusNext();
      }, store, true);
      detail.replaceChildren(card, h("p", { class: "row-meta" }, h("a", { href: hrefOf.run(current.run.id) }, "Open the run")));
      detail.scrollTop = 0;
    }
    if (!current) detail.replaceChildren();
    if (focusAfterDecision && shown !== current?.approval.id) {
      focusAfterDecision = false;
      focusNext();
    }
    snoozed.render();
    markCleared();
    triage.render();
  }

  render();
  const stop = store.subscribe(render);
  const tick = window.setInterval(() => {
    refreshExpiries(host);
  }, 15000);
  const stopTicker = startHoldTicker(host);
  const unfollowMetrics = store.followMetrics();
  return () => {
    stop();
    welcome?.stop();
    triage.stop();
    asks.stop();
    lateAsks.stop();
    confirms.stop();
    unfollowMetrics();
    stopTicker();
    window.clearInterval(tick);
  };
}
