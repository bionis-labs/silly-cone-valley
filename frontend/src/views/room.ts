import { ApiError, closeRoom, decideRoom, fetchRoom, inputMessage, isGone, postInRoom, type RoomDetail, type RoomStatement } from "../api.ts";
import { personaBust } from "../bust.ts";
import { announce, bdi, chip, h, keepFocus } from "../dom.ts";
import { tabTitle, timeOfDay } from "../format.ts";
import { onceKey } from "../idempotency.ts";
import {
  announcementFor, canClose, canDecide, decideLabel, decideSendLabel, endingLine, overruleNote, roomStateLabel, roomStateTone, speakerOf, waitingLine, whyOpened, writingNow,
} from "../roommodel.ts";
import { hrefOf } from "../router.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { plainButton } from "./shared.ts";
import { alertBox, emptyState, pageHead, sectionHead, skeleton, titleWithCount, toast } from "./ui.ts";

const SOON_MS = 150;
const FALLBACK_POLL_MS = 30000;
const RECORD_RETRY_MS = [1000, 3000, 8000, 20000];

function roomFailure(error: unknown): string {
  if (error instanceof ApiError && error.code === "conflict") return "The war room changed while you were looking at it. It is shown again now, so try again if it still applies.";
  return inputMessage(error);
}

function statementNode(said: RoomStatement): HTMLElement {
  const speaker = speakerOf(said);
  return h(
    "li",
    { class: speaker.mine ? "msg owner" : "msg assistant", "data-part": said.part },
    h("p", { class: "who" }, speaker.mine ? "You" : bdi(said.name), speaker.detail, said.at ? " " : null, said.at ? h("time", { datetime: said.at }, timeOfDay(said.at)) : null),
    h("p", { class: "said" }, said.text),
    said.rationale === "" ? null : h("p", { class: "row-meta" }, `Why: ${said.rationale}`),
    said.refs.length === 0 ? null : h("p", { class: "row-meta mono" }, `Cites: ${said.refs.join(", ")}`),
  );
}

export function mountRoom(host: HTMLElement, store: Store, id: string): () => void {
  let room: RoomDetail | null = null;
  let missing = false;
  let loadProblem = "";
  let shownState = "";
  let shownTranscript = "";
  let shownPeople = "";
  let shownLinks = "";
  let shownFacts = "";
  let shownDecision = "";
  let shownClose = "";
  let confirming = false;
  let deciding = false;
  let decidingTouched = false;
  let ownAction = false;
  let pending = false;
  let closed = false;
  let soon = 0;
  let recordTries = 0;
  let recordTimer = 0;
  const loads = new Latest();
  const postKey = onceKey();
  const decideKey = onceKey();

  const crumb = h("p", { class: "crumb" }, h("a", { href: hrefOf.inbox }, "Inbox"));
  const decideOpen = plainButton("Decide", "room-decide-open", () => openDecide(), "");
  decideOpen.hidden = true;
  const closeButton = plainButton("Close the war room", "room-close", () => {
    confirming = true;
    renderClose();
    focusById("room-close-keep");
  }, "quiet-danger");
  closeButton.hidden = true;
  const head = pageHead({ title: "Loading…", purpose: " ", actions: [decideOpen, closeButton] });
  head.className = "page-head room-head";
  const title = head.querySelector<HTMLElement>("h1")!;
  const purpose = head.querySelector<HTMLElement>("p")!;
  const chips = h("div", { class: "chips" });
  purpose.parentElement!.append(chips);
  const loading = skeleton(4, "Loading the war room");
  const loadAlert = h("div", { hidden: true });
  const pageProblem = h("p", { class: "field-error", role: "alert", hidden: true });
  const gone = emptyState({ icon: "activity", title: "That war room doesn't exist", body: "It may have been removed, or the address is wrong.", action: h("a", { class: "link-button", href: hrefOf.inbox }, "Back to the Inbox") });
  gone.hidden = true;
  const people = h("ul", { class: "room-people", "aria-label": "Who is in the room" });
  const links = h("p", { class: "row-meta" });
  const about = h("div", { class: "room-about" }, h("h2", {}, "In the room"), people, links);
  const side = h("aside", { class: "record-side", "aria-label": "About this war room" }, about);
  const ending = h("p", { class: "banner", hidden: true });
  const status = h("p", { class: "waiting" });
  const facts = h("section", { class: "panel", "aria-label": "The facts", hidden: true });
  const transcriptHead = sectionHead("Transcript");
  const transcript = h("ol", { class: "feed room-transcript", "aria-label": "Transcript" });
  const quiet = h("p", { class: "hint", hidden: true }, "Nobody has spoken yet.");
  const decision = h("section", { class: "panel", "aria-label": "Decision", hidden: true });

  const postText = h("textarea", { id: "room-post", rows: 3, placeholder: "For example: the limiter must stay in the gateway", autocomplete: "off" });
  const postButton = plainButton("Post", "room-post-send", () => void post(), "primary");
  const postProblem = h("p", { class: "field-error", role: "alert", hidden: true });
  const postForm = h(
    "form",
    { class: "panel room-control", "aria-label": "Post in the room" },
    h("label", { class: "field-label", for: "room-post" }, "Your post"),
    postText,
    h("div", { class: "actions" }, postButton),
    postProblem,
  );

  const decideText = h("textarea", { id: "room-decide", rows: 2, placeholder: "For example: ship the smaller change first", autocomplete: "off", "aria-describedby": "room-decide-rule" });
  const decideButton = plainButton("Decide", "room-decide-send", () => void decide(), "primary");
  const decideCancel = plainButton("Cancel", "room-decide-cancel", () => {
    decidingTouched = true;
    deciding = false;
    renderControls();
    decideOpen.focus({ preventScroll: true });
  }, "quiet");
  const decideProblem = h("p", { class: "field-error", role: "alert", hidden: true });
  const decideNote = h("p", { class: "hint", hidden: true }, overruleNote);
  const decideForm = h(
    "form",
    { class: "panel room-control", id: "room-decide-form", "aria-label": "Decide" },
    h("label", { class: "field-label", for: "room-decide" }, "Your decision"),
    decideText,
    h("p", { class: "hint", id: "room-decide-rule" }, "It ends the discussion and goes to the task as its next instruction."),
    h("div", { class: "actions" }, decideButton, decideCancel),
    decideNote,
    decideProblem,
  );

  const closeProblem = h("p", { class: "field-error", role: "alert", hidden: true });
  const closeBox = h("section", { class: "panel room-control", "aria-label": "Close the war room", hidden: true });

  const main = h("div", { class: "record-main" }, ending, status, decision, closeBox, decideForm, facts, transcriptHead.head, quiet, transcript, postForm);
  const body = h("div", { class: "record room-body" }, main, side);
  host.append(crumb, head, loadAlert, pageProblem, loading, gone, body);
  decideOpen.setAttribute("aria-controls", decideForm.id);
  for (const form of [postForm, decideForm]) form.addEventListener("submit", (event) => event.preventDefault());

  const setProblem = (node: HTMLElement, text: string) => {
    node.textContent = text;
    node.hidden = text === "";
  };

  async function load() {
    const ticket = loads.begin();
    try {
      const fresh = await fetchRoom(id);
      if (!loads.accept(ticket)) return;
      room = fresh;
      missing = false;
      loadProblem = "";
    } catch (error) {
      if (!loads.isCurrent(ticket)) return;
      missing = isGone(error);
      if (!missing) loadProblem = inputMessage(error);
    }
    render();
    watchRecord();
  }

  function watchRecord() {
    window.clearTimeout(recordTimer);
    if (closed || room === null || room.state !== "decided" || room.decision === null || room.decision.record !== "") {
      recordTries = 0;
      return;
    }
    if (recordTries >= RECORD_RETRY_MS.length) return;
    recordTimer = window.setTimeout(() => void load(), RECORD_RETRY_MS[recordTries++]);
  }

  function reloadSoon() {
    window.clearTimeout(soon);
    soon = window.setTimeout(() => void load(), SOON_MS);
  }

  async function act(work: () => Promise<unknown>, problem: HTMLElement, box: HTMLElement, done: () => void): Promise<boolean> {
    if (pending) return false;
    pending = true;
    ownAction = true;
    setProblem(problem, "");
    setProblem(pageProblem, "");
    renderControls();
    let reason = "";
    try {
      await work();
      done();
    } catch (error) {
      reason = roomFailure(error);
    }
    await load();
    pending = false;
    ownAction = false;
    if (reason !== "") setProblem(box.hidden ? pageProblem : problem, reason);
    renderControls();
    return reason === "";
  }

  function focusById(id: string) {
    host.querySelector<HTMLElement>(`#${id}`)?.focus({ preventScroll: true });
  }

  function openDecide() {
    decidingTouched = true;
    deciding = !deciding;
    renderControls();
    if (deciding) decideText.focus();
  }

  function settleFocus(target: HTMLElement) {
    if (!host.contains(document.activeElement as HTMLElement | null)) target.focus({ preventScroll: true });
  }

  async function post() {
    const value = postText.value.trim();
    if (value === "") return setProblem(postProblem, "Write what you want the room to take into account.");
    postText.value = "";
    const sent = await act(() => postInRoom(id, value, postKey.for(value)), postProblem, postForm, () => postKey.done());
    if (!sent) postText.value = postText.value === "" ? value : `${value}\n${postText.value}`;
    if (sent) toast("Posted in the room.");
    settleFocus(sent ? postText : postButton);
  }

  async function decide() {
    const value = decideText.value.trim();
    if (value === "") return setProblem(decideProblem, "Write the decision first.");
    const label = room === null ? "Decide" : decideLabel(room);
    const sent = await act(() => decideRoom(id, value, decideKey.for(value)), decideProblem, decideForm, () => {
      decideKey.done();
      decideText.value = "";
      decidingTouched = false;
    });
    if (sent) toast(label === "Overrule" ? "Decision overruled." : "Decision sent.");
    if (sent && room !== null && room.state === "decided") title.focus({ preventScroll: true });
    else settleFocus(decideForm.hidden ? title : decideButton);
  }

  async function close() {
    confirming = false;
    const closedIt = await act(() => closeRoom(id), closeProblem, closeBox, () => undefined);
    if (closedIt) toast("War room closed.");
    if (closeButton.hidden) title.focus({ preventScroll: true });
    else focusById("room-close");
  }

  function renderClose() {
    const show = room !== null && canClose(room);
    closeButton.hidden = !show;
    closeBox.hidden = !(show && confirming);
    closeButton.disabled = pending;
    if (closeBox.hidden) {
      shownClose = "";
      return;
    }
    if (shownClose !== "confirm") {
      shownClose = "confirm";
      drawClose();
    }
    for (const button of closeBox.querySelectorAll<HTMLButtonElement>("button")) button.disabled = pending;
  }

  function drawClose() {
    closeBox.replaceChildren(
      sectionHead("Close the war room?").head,
      h("p", {}, "It stops at once and nobody speaks again. A task that waited for it waits for you. This cannot be undone."),
      h(
        "div",
        { class: "actions" },
        plainButton("Keep it open", "room-close-keep", () => {
          confirming = false;
          renderClose();
          focusById("room-close");
        }, "primary"),
        plainButton("Close it", "room-close-yes", () => void close(), "danger"),
      ),
      closeProblem,
    );
  }

  function renderControls() {
    if (room === null) return;
    const can = canDecide(room);
    deciding = can && (decidingTouched ? deciding : room.state === "escalated");
    decideOpen.hidden = !can;
    decideOpen.textContent = decideLabel(room);
    decideOpen.setAttribute("aria-expanded", String(deciding));
    decideOpen.className = room.state === "escalated" && !deciding ? "primary" : "";
    decideForm.className = room.state === "escalated" ? "request room-control" : "panel room-control";
    decideForm.hidden = !deciding;
    postButton.className = deciding || room.state === "escalated" ? "" : "primary";
    decideButton.textContent = decideSendLabel(room);
    decideNote.hidden = !(room.state === "decided" && room.task_id !== "");
    postButton.disabled = pending;
    decideButton.disabled = pending;
    decideOpen.disabled = pending;
    renderClose();
  }

  function renderPeople(current: RoomDetail) {
    const speaking = new Set(writingNow(current, store.personaOfRun(current.turn_run_id)).map((party) => party.id));
    const lookOf = (id: string) => store.bustOf(id).look ?? null;
    const key = JSON.stringify([current.parties, current.moderator, [...speaking], [...current.parties, current.moderator].map((party) => lookOf(party.id))]);
    if (key === shownPeople) return;
    shownPeople = key;
    const person = (party: { id: string; name: string }, role: string) =>
      h("li", {}, personaBust(store.bustOf(party.id), "md", speaking.has(party.id) ? "working" : "idle"), h("span", {}, h("a", { href: hrefOf.persona(party.id), "data-persona-id": party.id }, bdi(party.name)), h("span", { class: "row-meta" }, ` ${role}`)));
    keepFocus(people, () => people.replaceChildren(...current.parties.map((party) => person(party, "speaks")), person(current.moderator, "moderates")));
  }

  function renderLinks(current: RoomDetail) {
    links.hidden = current.task_id === "" && current.goal_id === "";
    const key = `${current.task_id}|${current.goal_id}`;
    if (key === shownLinks) return;
    shownLinks = key;
    keepFocus(links, () =>
      links.replaceChildren(
        ...(current.task_id === "" ? [] : [h("a", { href: hrefOf.task(current.task_id) }, "Open the task")]),
        ...(current.task_id !== "" && current.goal_id !== "" ? [" · "] : []),
        ...(current.goal_id === "" ? [] : [h("a", { href: hrefOf.goal(current.goal_id) }, "Open the goal")]),
      ),
    );
  }

  function renderFacts(current: RoomDetail) {
    facts.hidden = current.facts === "";
    if (current.facts === shownFacts) return;
    shownFacts = current.facts;
    facts.replaceChildren(sectionHead("The facts").head, h("p", { class: "said" }, current.facts));
  }

  function renderDecision(current: RoomDetail) {
    const made = current.decision;
    decision.hidden = made === null;
    const key = JSON.stringify(made);
    if (made === null || key === shownDecision) return;
    shownDecision = key;
    keepFocus(decision, () => decision.replaceChildren(
      sectionHead("Decision").head,
      h("p", { class: "said" }, made.text),
      ...(made.rationale === "" ? [] : [h("p", { class: "row-meta" }, `Why: ${made.rationale}`)]),
      h("p", { class: "row-meta" }, made.by === "owner" ? "You decided this." : "Both parties agreed."),
      made.record === "" ? h("p", { class: "hint" }, "The decision record is being written.") : h("p", {}, h("a", { id: "open-decision-record", href: hrefOf.record(made.record) }, "Open the decision record")),
    ));
  }

  function render() {
    if (closed) return;
    gone.hidden = !missing;
    const failedLoad = room === null && !missing && loadProblem !== "";
    loading.hidden = room !== null || missing || failedLoad;
    loadAlert.hidden = !failedLoad;
    if (failedLoad && loadAlert.dataset.shown !== loadProblem) {
      loadAlert.dataset.shown = loadProblem;
      const box = alertBox("danger", "Could not load the war room", loadProblem);
      box.setAttribute("role", "alert");
      loadAlert.replaceChildren(box);
    }
    const present = room !== null && !missing;
    body.hidden = !present;
    for (const node of [people, links, status, transcript, postForm, transcriptHead.head]) node.hidden = !present;
    if (room === null || missing) {
      title.textContent = missing ? "War room not found" : loadProblem === "" ? "Loading…" : "Could not load the war room";
      purpose.textContent = " ";
      chips.replaceChildren();
      ending.hidden = true;
      facts.hidden = true;
      decision.hidden = true;
      decideForm.hidden = true;
      decideOpen.hidden = true;
      closeButton.hidden = true;
      closeBox.hidden = true;
      quiet.hidden = true;
      return;
    }
    const current = room;
    title.replaceChildren(bdi(current.topic));
    document.title = tabTitle(current.topic);
    chips.replaceChildren(chip(roomStateLabel(current.state), roomStateTone(current.state)));
    purpose.textContent = whyOpened(current);
    titleWithCount(transcriptHead.heading, "Transcript", current.said.length);
    renderLinks(current);
    const line = endingLine(current);
    ending.hidden = line === "";
    ending.textContent = line;
    status.textContent = waitingLine(current, store.desk?.lane ?? null, store.personaOfRun(current.turn_run_id));
    status.hidden = status.textContent === "";
    renderPeople(current);
    renderFacts(current);
    const said = JSON.stringify(current.said);
    quiet.hidden = current.said.length > 0;
    if (said !== shownTranscript) {
      shownTranscript = said;
      keepFocus(transcript, () => transcript.replaceChildren(...current.said.map(statementNode)));
    }
    renderDecision(current);
    renderControls();
    if (shownState !== "" && shownState !== current.state && !ownAction) announce(announcementFor(current));
    shownState = current.state;
  }

  render();
  void load();
  const stopEvents = store.onRoomEvent((roomId) => {
    if (roomId === id) reloadSoon();
  });
  let seenEpoch = store.epoch;
  const stopStore = store.subscribe(() => {
    if (store.epoch !== seenEpoch) {
      seenEpoch = store.epoch;
      reloadSoon();
    }
    render();
  });
  const poll = window.setInterval(() => void load(), FALLBACK_POLL_MS);
  return () => {
    closed = true;
    window.clearTimeout(soon);
    window.clearTimeout(recordTimer);
    window.clearInterval(poll);
    stopEvents();
    stopStore();
  };
}
