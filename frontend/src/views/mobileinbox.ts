import type { Task } from "../api.ts";
import { bdi, chip, h } from "../dom.ts";
import { attentionLabel } from "../format.ts";
import { goalStateLabel, goalStateTone, goalTitle, taskNeedText } from "../goalmodel.ts";
import { phoneHrefOf, routeHref } from "../mobilemodel.ts";
import { unconfirmedCards } from "../confirmmodel.ts";
import { goalLabel, roomLabel, taskLabel } from "../needlabel.ts";
import { needKeyOf, taskNeedKey } from "../notifymodel.ts";
import { sectionTitle } from "../proposalsmodel.ts";
import type { Store } from "../store.ts";
import { createAskList } from "./asklist.ts";
import { createConfirmList } from "./confirmlist.ts";
import { createHireCards } from "./hirecards.ts";
import { createNoteCards } from "./notecards.ts";
import { createRedPulls } from "./redpulls.ts";
import { createSuggestionCards } from "./suggestioncards.ts";
import { refreshExpiries, requestCard } from "./request.ts";
import { keepSnoozeFocus, snoozeRow, snoozedFold } from "./snooze.ts";
import { partiesLine } from "../roommodel.ts";
import { screenHead } from "./pagehead.ts";
import { emptyState, sectionHead, skeleton, titleWithCount } from "./ui.ts";

export type MobileInbox = { node: HTMLElement; render: () => void; stop: () => void };

const EXPIRY_REFRESH_MS = 15000;

const elsewhereText = (count: number): string => `${count} more ${count === 1 ? "needs" : "need"} you. Open the desktop app for ${count === 1 ? "it" : "them"}.`;

export function createMobileInbox(store: Store): MobileInbox {
  const head = screenHead({ title: "Inbox" });
  const heading = head.title;
  const loading = skeleton(3, "Loading what needs you");
  const empty = emptyState({ icon: "inbox", title: "Nothing needs you.", body: "Requests, questions, plans and people to hire show up here while they wait for you." });
  const confirmHead = sectionHead("Confirm before it runs");
  const confirms = createConfirmList(store, { level: 3, away: () => heading, snoozing: true });
  const requestsHead = sectionHead("Requests from Claude Code");
  const requests = h("div", { class: "mobile-requests" });
  const asksHead = sectionHead("Questions and plans");
  const asks = createAskList(store, { level: 3, group: false, away: () => heading, snoozing: true });
  const hiresHead = sectionHead("People to hire");
  const hires = createHireCards(store, () => heading, true);
  const goalsHead = sectionHead("Goals that need you");
  const goalsList = h("ul", { class: "work-list" });
  const redHead = sectionHead("Red pull requests");
  const redPulls = createRedPulls(store, { phone: true, away: () => heading });
  const suggestionsHead = sectionHead("Suggested goals");
  const suggestions = createSuggestionCards(store, { prefix: "phone-suggestion", away: () => heading, phone: true });
  const notesHead = sectionHead(sectionTitle);
  const notes = createNoteCards(store, () => heading, "phone-note", "row");
  const roomsHead = sectionHead("War rooms that need you");
  const roomsList = h("ul", { class: "work-list" });
  const tasksHead = sectionHead("Tasks that need you");
  const tasksList = h("ul", { class: "work-list" });
  const elsewhere = h("p", { class: "mobile-elsewhere", hidden: true });
  const shownCards = new Map<string, HTMLElement>();
  const snoozed = snoozedFold(store, { away: () => heading });
  const node = h("section", { class: "mobile-screen mobile-inbox", "aria-labelledby": "mobile-title" }, head.node, loading, empty, confirmHead.head, confirms.element, requestsHead.head, requests, asksHead.head, asks.element, hiresHead.head, hires.list, goalsHead.head, goalsList, redHead.head, redPulls.list, suggestionsHead.head, suggestions.list, notesHead.head, notes.list, roomsHead.head, roomsList, tasksHead.head, tasksList, elsewhere, snoozed.element);
  const snooze = (place: string, key: string, about: () => string) => snoozeRow(key, { now: () => store.now(), place, about, snoozed: () => heading.focus({ preventScroll: true }) });

  const show = (section: { head: HTMLElement; heading: HTMLElement }, title: string, count: number) => {
    section.head.hidden = section.heading.hidden = count === 0;
    titleWithCount(section.heading, title, count);
  };

  const paintCards = () => {
    const cards = store.openCards;
    const open = new Set(cards.map(({ approval }) => approval.id));
    for (const [id, card] of shownCards)
      if (!open.has(id)) {
        card.remove();
        shownCards.delete(id);
      }
    for (const { run, approval } of cards) {
      if (shownCards.has(approval.id)) continue;
      const card = requestCard(run, approval, (id) => store.nameOf(id), () => heading.focus({ preventScroll: true }), store, true);
      shownCards.set(approval.id, card);
      requests.append(card);
    }
    requests.hidden = cards.length === 0;
    refreshExpiries(requests);
    return cards.length;
  };

  const plainLinks = () => {
    for (const link of node.querySelectorAll<HTMLAnchorElement>("a")) {
      const href = link.getAttribute("href");
      if (link.className === "work-row" || href?.startsWith("#/") !== true) continue;
      const phone = phoneHrefOf(href);
      if (phone === null) link.replaceWith(bdi(link.textContent ?? ""));
      else if (phone !== href) link.setAttribute("href", phone);
    }
  };

  const paint = (list: HTMLElement, signature: unknown, build: () => HTMLElement[]) => {
    const shown = JSON.stringify(signature);
    if (list.dataset.shown === shown) return;
    list.dataset.shown = shown;
    keepSnoozeFocus(list, () => list.replaceChildren(...build()));
  };

  const render = () => {
    const confirming = confirms.render(store.openConfirmations);
    show(confirmHead, "Confirm before it runs", confirming);
    const cards = paintCards();
    show(requestsHead, "Requests from Claude Code", cards);
    const questions = asks.render(store.asksWaiting);
    show(asksHead, "Questions and plans", questions);
    const hiring = hires.render();
    hires.list.hidden = hiring === 0;
    show(hiresHead, "People to hire", hiring);
    loading.hidden = store.desk !== null;
    const waitingGoals = store.goalsWaiting;
    paint(goalsList, waitingGoals.map(({ goal, need }) => [goal.id, goalTitle(goal.brief), goalStateLabel(goal), goalStateTone(goal), need.kind, need.text]), () =>
      waitingGoals.map(({ goal, need }) =>
        h("li", {}, h("a", { class: "work-row", href: routeHref("goal", goal.id) }, h("span", { class: "work-title" }, goalTitle(goal.brief)), chip(goalStateLabel(goal), goalStateTone(goal)), h("span", { class: "work-line" }, need.text)), snooze("goals", needKeyOf.goal(goal.id, need.kind), () => goalLabel(goal))),
      ),
    );
    goalsList.hidden = waitingGoals.length === 0;
    show(goalsHead, "Goals that need you", waitingGoals.length);
    const red = redPulls.render();
    redPulls.list.hidden = red === 0;
    show(redHead, "Red pull requests", red);
    const suggested = suggestions.render();
    suggestions.list.hidden = suggested === 0;
    show(suggestionsHead, "Suggested goals", suggested);
    const noted = notes.render();
    notes.list.hidden = noted === 0;
    show(notesHead, sectionTitle, noted);
    const waitingTasks = store.tasksWaiting;
    const taskLine = (task: Task) => [store.projectNameOf(task.project_id), task.goal_id !== "" ? taskNeedText(task) : ""].filter((part) => part !== "").join(". ");
    paint(tasksList, waitingTasks.map((task) => [task.id, task.title, task.attention, task.goal_id, taskLine(task), taskNeedKey(task, store.rooms ?? [])]), () =>
      waitingTasks.map((task) =>
        h("li", {}, h("a", { class: "work-row", href: routeHref("task", task.id) }, h("span", { class: "work-title" }, task.title), chip(task.attention !== "" || task.goal_id === "" ? attentionLabel(task.attention || "approve") : "Needs you", task.attention === "approve" ? "signal" : "interrupted"), h("span", { class: "work-line" }, taskLine(task))), snooze("tasks", taskNeedKey(task, store.rooms ?? []), () => taskLabel(task, store.rooms ?? []))),
      ),
    );
    tasksList.hidden = waitingTasks.length === 0;
    show(tasksHead, "Tasks that need you", waitingTasks.length);
    const waitingRooms = store.roomsWaiting;
    paint(roomsList, waitingRooms.map((room) => [room.id, room.topic, partiesLine(room)]), () =>
      waitingRooms.map((room) => h("li", {}, h("a", { class: "work-row", href: routeHref("room", room.id) }, h("span", { class: "work-title" }, room.topic), chip("Needs you", "signal"), h("span", { class: "work-line" }, partiesLine(room))), snooze("rooms", needKeyOf.room(room.id), () => roomLabel(room)))),
    );
    roomsList.hidden = waitingRooms.length === 0;
    show(roomsHead, "War rooms that need you", waitingRooms.length);
    const listed = waitingRooms.length + waitingGoals.length + waitingTasks.length + unconfirmedCards(store.openCards, store.openConfirmations).length + store.openConfirmations.length + store.asksWaiting.length + store.hiresWaiting.length + red + suggested + noted;
    const others = Math.max(0, store.attentionCount - listed);
    elsewhere.hidden = others === 0;
    elsewhere.textContent = elsewhereText(others);
    empty.hidden = store.desk === null || confirming + cards + questions + hiring + waitingRooms.length + waitingGoals.length + waitingTasks.length + red + suggested + noted + others > 0;
    snoozed.render();
    plainLinks();
  };

  const watcher = typeof MutationObserver === "undefined" ? null : new MutationObserver(plainLinks);
  watcher?.observe(node, { childList: true, subtree: true });

  const tick = window.setInterval(() => refreshExpiries(node), EXPIRY_REFRESH_MS);

  return {
    node,
    render,
    stop() {
      watcher?.disconnect();
      window.clearInterval(tick);
      asks.stop();
      confirms.stop();
    },
  };
}
