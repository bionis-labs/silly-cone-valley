import { outcomeOf, tagLine, titleOf } from "../askmodel.ts";
import { bdi, h, keepFocus } from "../dom.ts";
import { tabTitle, visible } from "../format.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { createAskDialog, type AskDialog } from "./askdialog.ts";
import { createAskList } from "./asklist.ts";
import { createConfirmList } from "./confirmlist.ts";
import { alertBox, emptyState, pageHead, sectionHead, skeleton, titleWithCount } from "./ui.ts";

const RECENT_SHOWN = 10;

export const emptyQuestionsText = "When someone on your team asks you a question or proposes a plan, it waits here.";

export function mountQuestions(host: HTMLElement, store: Store): () => void {
  const head = pageHead({ title: "Questions and plans", purpose: "Answer in any order. A question past its deadline stays open until you answer or dismiss it." });
  const heading = head.querySelector<HTMLElement>("h1")!;
  const loading = skeleton(3, "Loading the questions");
  const empty = emptyState({ icon: "inbox", title: "No questions waiting", body: emptyQuestionsText, action: h("a", { class: "link-button", href: hrefOf.inbox }, "Open the Inbox") });
  const open = createAskList(store, { level: 3, group: true, away: () => heading });
  const confirmHead = sectionHead("Confirm before it runs", { id: "questions-confirmations" });
  const confirms = createConfirmList(store, { level: 3, away: () => heading });
  const lateHead = sectionHead("Past their deadline");
  const late = createAskList(store, { level: 3, group: false, away: () => heading });
  const betweenHead = sectionHead("Between colleagues", { id: "questions-colleagues" });
  const betweenNote = h("p", { class: "hint" }, "Questions your team asked each other. Each goes to someone of the role it names; you can answer any of them first.");
  const between = createAskList(store, { level: 3, group: false, away: () => heading });
  const recentHead = sectionHead("Decided recently");
  const recent = h("ul", { class: "rows", "aria-label": "Decided recently", "data-arrivals": "decided" });
  host.append(head, loading, empty, open.element, confirmHead.head, confirms.element, lateHead.head, late.element, betweenHead.head, betweenNote, between.element, recentHead.head, recent);
  const show = (section: { head: HTMLElement; heading: HTMLElement }, title: string, count: number) => {
    section.head.hidden = section.heading.hidden = count === 0;
    titleWithCount(section.heading, title, count);
  };

  function render() {
    const waiting = open.render(store.asksWaiting);
    const confirming = confirms.render(store.openConfirmations);
    show(confirmHead, "Confirm before it runs", confirms.element.hidden ? 0 : confirming);
    const past = late.render(store.pastDeadlineAsks);
    show(lateHead, "Past their deadline", late.element.hidden ? 0 : past);
    const colleagues = between.render(store.colleagueAsks);
    show(betweenHead, "Between colleagues", between.element.hidden ? 0 : colleagues);
    betweenNote.hidden = betweenHead.head.hidden;
    const decided = (store.asks?.recent ?? []).slice(0, RECENT_SHOWN);
    const nameOf = (id: string) => store.nameOf(id);
    const signature = JSON.stringify(decided.map((ask) => [ask.id, ask.state, store.nameOf(ask.personaId), ask.answer?.by ? store.nameOf(ask.answer.by) : ""]));
    if (recent.dataset.shown !== signature) {
      recent.dataset.shown = signature;
      keepFocus(recent, () =>
        recent.replaceChildren(
          ...decided.map((ask) => h("li", { class: "row" }, h("a", { class: "row-title", href: hrefOf.question(ask.id) }, bdi(store.nameOf(ask.personaId)), ": ", bdi(tagLine(ask))), h("span", { class: "row-meta" }, bdi(outcomeOf(ask, store.nameOf(ask.personaId), nameOf))))),
        ),
      );
    }
    recent.hidden = decided.length === 0;
    recentHead.head.hidden = recentHead.heading.hidden = decided.length === 0;
    loading.hidden = store.desk !== null;
    empty.hidden = waiting + past + confirming + colleagues > 0 || !open.element.hidden || !late.element.hidden || !between.element.hidden || store.desk === null;
  }

  render();
  const stop = store.subscribe(render);
  return () => {
    stop();
    open.stop();
    late.stop();
    between.stop();
    confirms.stop();
  };
}

export function mountQuestion(host: HTMLElement, store: Store, id: string): () => void {
  const crumb = h("p", { class: "crumb" }, h("a", { href: hrefOf.questions }, "Questions and plans"));
  const place = h("div", { class: "ask-page" });
  host.append(crumb, place);
  let dialog: AskDialog | null = null;
  let missing = "";

  function render() {
    const ask = store.askById(id);
    if (ask === undefined) {
      store.lookUpAsk(id);
      const gone = store.askIsUnknown(id);
      const state = gone ? "gone" : "loading";
      if (state === missing) return;
      missing = state;
      const title = gone ? "Question not found" : "Loading the question";
      document.title = tabTitle(title);
      keepFocus(place, () =>
        place.replaceChildren(
          h("h1", { tabindex: -1 }, title),
          gone
            ? alertBox("warning", "Not found", "The engine has no question or plan with this address. It may have been made in another data folder.", h("a", { href: hrefOf.questions }, "See every open question"))
            : skeleton(3, "Reading it from the engine"),
        ),
      );
      return;
    }
    missing = "";
    if (dialog === null) {
      dialog = createAskDialog(store, ask, { level: 1, sent: () => dialog?.heading.focus() });
      place.replaceChildren(dialog.element);
    } else dialog.update(ask);
    document.title = tabTitle(`${store.nameOf(ask.personaId)}: ${visible(titleOf(ask))}`);
  }

  render();
  const stop = store.subscribe(render);
  return () => {
    stop();
    dialog?.stop();
  };
}
