import { ApiError, messageOf, newConversation } from "../api.ts";
import { personaBust, personaRing } from "../bust.ts";
import { chip, h } from "../dom.ts";
import { isActive, tabTitle, tokens } from "../format.ts";
import { pendingOf, toAcceptText } from "../proposalsmodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { createAskList } from "./asklist.ts";
import { createConfirmList } from "./confirmlist.ts";
import { createAwayNote } from "./awaynote.ts";
import { createPersonaKnowledge } from "./personaknowledge.ts";
import { createProgressLine } from "./progress.ts";
import { createRunBarcode } from "./runbarcode.ts";
import { plainButton as button } from "./shared.ts";
import { crumbLine, pageHead } from "./pagehead.ts";
import { emptyState, moreActions } from "./ui.ts";
import { createSidePane } from "./sidepane.ts";
import { createThreadPane, liveChip } from "./threadpane.ts";
import type { Look } from "../voxel.js";
import { contextParts, controlsKey, newConversationWarning } from "../threadmodel.ts";

const WAITING = "Waiting for you";

export function mountPersona(host: HTMLElement, store: Store, personaId: string, at?: number): () => void {
  const profileLink = h("a", { class: "link-button quiet", id: "open-profile", href: hrefOf.profile(personaId) }, "Open profile");
  const tasksLink = h("a", { class: "link-button quiet", id: "open-persona-tasks", href: hrefOf.tasksWhere({ persona: personaId }) }, "Their tasks");
  const recordsLink = h("a", { class: "link-button quiet", id: "open-persona-records", href: hrefOf.recordsOf(personaId) }, "Records");
  const runLink = h("a", { class: "link-button quiet", id: "open-persona-run", hidden: true });
  const links = h("nav", { class: "persona-links", "aria-label": "More about this persona" }, profileLink, tasksLink, recordsLink, runLink);
  const controls = h("div", { class: "persona-menu" });
  const confirmRow = h("div", { class: "actions new-conversation-confirm", hidden: true });
  const personaNow = (): { id: string; look?: Look } => store.bustOf(personaId);
  let portrait = personaBust(personaNow(), "xl", "idle");
  let portraitLook = JSON.stringify(personaNow().look ?? null);
  const chips = h("div", { class: "chips" });
  const size = h("span", { class: "persona-size" }, "Conversation size: ");
  const progress = createProgressLine("persona-progress");
  const barcode = createRunBarcode(store);
  const kept = createPersonaKnowledge(store, personaId);
  const notesWaiting = h("span", { id: "persona-notes-waiting", hidden: true });
  const meta = h("p", { class: "row-meta persona-meta" }, size, kept.node, notesWaiting);
  const head = pageHead({ title: null, kind: "name", actions: [links, controls], under: [chips, meta] });
  const { title, purpose: jobTitle } = head;
  const gone = emptyState({ icon: "team", title: "That persona doesn't exist", body: "It may have been sent home or never added.", action: h("a", { class: "link-button", href: hrefOf.team }, "Back to the team") });
  gone.hidden = true;
  const pane = createThreadPane(store, personaId, { composerId: "thread-composer", render: () => render(), announceHolds: true, openAsk: (askId) => openAsk(askId), viewerShown: (open, shared) => showFile(open, shared), suggestionsOutside: true, at });
  const { problem, composer } = pane;
  const asksHeading = h("h2", { id: "persona-asks-title", tabindex: -1 }, WAITING);
  const closeAsks = h("button", { type: "button", class: "pane-close", id: "persona-asks-close" }, "Close");
  const asks = createAskList(store, { level: 3, group: false, escape: () => hideAsks(), away: () => composer.text });
  const confirms = createConfirmList(store, { level: 3, away: () => composer.text });
  const asksPanel = h("aside", { class: "ask-panel", "aria-labelledby": asksHeading.id, hidden: true }, h("div", { class: "ask-panel-head" }, asksHeading, closeAsks), asks.element, confirms.element, pane.suggestions);
  const side = createSidePane("Beside the conversation");
  side.define({ id: "asks", label: WAITING, node: asksPanel, onClose: () => hideAsks() });
  side.define({ id: "file", label: "File", node: pane.viewer.element, onClose: () => pane.viewer.close() });
  const body = h("div", { class: "persona-body" }, pane.node, side.element);
  const waitingPill = h("button", { type: "button", class: "waiting-pill", id: "persona-asks-reopen", hidden: true });
  waitingPill.addEventListener("click", () => {
    asksHidden = false;
    render();
    side.show("asks");
    asksHeading.focus({ preventScroll: true });
  });
  let asksHidden = false;
  let seenAsks = new Set<string>();
  let trigger: HTMLElement | null = null;
  closeAsks.addEventListener("click", () => hideAsks());

  function hideAsks() {
    asksHidden = true;
    render();
    const back = trigger !== null && trigger.isConnected ? trigger : composer.text;
    trigger = null;
    back.focus({ preventScroll: true });
  }

  function showFile(open: boolean, shared: string) {
    if (open) side.label("file", shared);
    side.present("file", open);
    if (open) side.show("file");
  }

  function openAsk(askId: string) {
    pane.viewer.close();
    trigger = document.activeElement as HTMLElement | null;
    asksHidden = false;
    render();
    side.show("asks");
    asks.open(askId);
  }

  function renderAsks() {
    const mine = store.asksOf(personaId);
    const sure = store.confirmationsOf(personaId);
    const goals = pane.thread?.suggestions ?? [];
    const ids = [...mine.map((ask) => ask.id), ...sure.map((confirmation) => confirmation.id), ...goals.map((goal) => `goal:${goal.id}`)];
    if (ids.some((id) => !seenAsks.has(id))) asksHidden = false;
    seenAsks = new Set(ids);
    const open = asks.render(mine);
    const confirming = confirms.render(sure);
    const waiting = open + confirming + goals.length;
    const waitingTitle = waiting === 0 ? WAITING : `${WAITING} (${waiting})`;
    asksHeading.textContent = waitingTitle;
    asksPanel.hidden = (asks.element.hidden && confirms.element.hidden && goals.length === 0) || asksHidden;
    side.label("asks", waitingTitle, side.shown() !== "asks");
    side.present("asks", !asksPanel.hidden);
    waitingPill.hidden = !(asksHidden && waiting > 0);
    waitingPill.textContent = `${WAITING} (${waiting})`;
  }
  const away = createAwayNote(store, personaId, () => title.focus({ preventScroll: true }));
  host.append(crumbLine(h("a", { href: hrefOf.team }, "Team")), h("div", { class: "desk-head" }, portrait, head.node), confirmRow, away.node, progress.element, barcode.node, problem, gone, waitingPill, body);

  let shownControls = "";
  let confirming = false;

  let starting = false;

  async function startOver() {
    if (starting) return;
    starting = true;
    confirming = false;
    problem.hidden = true;
    render();
    try {
      await newConversation(personaId);
      pane.startOver();
      await pane.load();
    } catch (error) {
      problem.textContent = error instanceof ApiError && error.code === "run_busy" ? "It has a live run. Stop that run first, then start a new conversation." : messageOf(error);
      problem.hidden = false;
    }
    starting = false;
    render();
    if (document.activeElement === document.body) focusMenu();
  }

  function focusMenu() {
    controls.querySelector<HTMLElement>("summary")?.focus({ preventScroll: true });
  }

  function renderRunLink() {
    const live = store.runs.find((run) => run.persona_id === personaId && isActive(run));
    const run = live ?? store.latestRunOf(personaId) ?? null;
    runLink.hidden = run === null;
    if (run === null) return;
    runLink.setAttribute("href", hrefOf.run(run.id));
    const text = live === undefined ? "Latest run" : "Watch the run";
    if (runLink.textContent !== text) runLink.textContent = text;
  }

  function renderControls() {
    const thread = pane.thread;
    const key = controlsKey(thread, confirming);
    if (key === shownControls) return;
    shownControls = key;
    if (!thread) {
      controls.replaceChildren();
      return confirmRow.replaceChildren();
    }
    const warRoom = thread.role === "host" ? [] : [h("a", { class: "link-button quiet", id: "open-war-room", href: hrefOf.roomNew(personaId) }, "Open a war room")];
    controls.replaceChildren(moreActions("More", [button("New conversation", "new-conversation", () => { confirming = true; render(); confirmRow.querySelector<HTMLElement>("#new-conversation-keep")?.focus({ preventScroll: true }); }, "quiet-danger"), ...warRoom]));
    confirmRow.replaceChildren(
      button("Start a new conversation", "new-conversation-yes", () => void startOver(), "danger"),
      button("Keep this one", "new-conversation-keep", () => { confirming = false; render(); focusMenu(); }),
      h("span", { class: "hint" }, newConversationWarning(thread.role)),
    );
  }

  function render() {
    const sentHome = away.render();
    composer.form.hidden = sentHome;
    controls.hidden = sentHome;
    gone.hidden = !pane.notFound;
    const thread = pane.thread;
    body.hidden = pane.notFound || thread === null;
    const lookNow = JSON.stringify(personaNow().look ?? null);
    if (lookNow !== portraitLook) {
      const next = personaBust(personaNow(), "xl", "idle");
      portrait.replaceWith(next);
      portrait = next;
      portraitLook = lookNow;
    }
    portrait.hidden = pane.notFound;
    const known = store.personaOf(personaId);
    const heldTitle = store.titleOf(personaId);
    jobTitle.textContent = heldTitle;
    jobTitle.hidden = heldTitle === "";
    if (!thread) {
      title.textContent = pane.notFound ? "Persona not found" : (known?.name ?? "Loading…");
      if (known) chips.replaceChildren(chip(known.role, "idle"));
      meta.hidden = pane.notFound;
      return;
    }
    const who = store.nameOf(personaId);
    title.textContent = who;
    document.title = tabTitle(who);
    portrait.setAttribute("data-state", personaRing(thread));
    chips.replaceChildren(chip(thread.role, "idle"), liveChip(thread));
    renderControls();
    confirmRow.hidden = sentHome || !confirming;
    renderRunLink();
    const { count, rest } = contextParts(thread, tokens);
    size.replaceChildren("Conversation size: ", count === "" ? "" : h("span", { class: "mono" }, count), rest);
    progress.render(store.progressOf(personaId));
    barcode.paint(thread.live && thread.live_run_id !== "" ? thread.live_run_id : (store.latestRunOf(personaId)?.id ?? ""));
    const waiting = pendingOf(store.proposals ?? [], personaId).length;
    notesWaiting.replaceChildren(h("a", { href: hrefOf.inbox }, toAcceptText(waiting)));
    notesWaiting.hidden = waiting === 0;
    meta.hidden = false;
    renderAsks();
    pane.paint();
    pane.empty.hidden = pane.empty.hidden || sentHome;
  }

  render();
  return () => {
    asks.stop();
    confirms.stop();
    pane.close();
    kept.close();
  };
}
