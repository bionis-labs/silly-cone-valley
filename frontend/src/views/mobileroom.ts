import { closeRoom, decideRoom, fetchRoom, inputMessage, isGone, postInRoom, type RoomDetail } from "../api.ts";
import { bdi, chip, h } from "../dom.ts";
import { onceKey } from "../idempotency.ts";
import { routeHref } from "../mobilemodel.ts";
import { canClose, canDecide, decideLabel, decideSendLabel, endingLine, overruleNote, partiesLine, roomStateLabel, roomStateTone, waitingLine, whyOpened } from "../roommodel.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { roomFailure, statementNode } from "./roomstatement.ts";
import { emptyState, sectionHead, skeleton, titleWithCount, toast } from "./ui.ts";

export type MobileRoom = { node: HTMLElement; render: () => void; stop: () => void };

const SOON_MS = 150;
const FALLBACK_POLL_MS = 30000;
const RECORD_RETRY_MS = [1000, 3000, 8000, 20000];

export function createMobileRoom(store: Store, id: string): MobileRoom {
  let room: RoomDetail | null = null;
  let missing = false;
  let loadProblem = "";
  let pending = false;
  let confirming = false;
  let deciding = false;
  let decidingTouched = false;
  let closed = false;
  let soon = 0;
  let recordTries = 0;
  let recordTimer = 0;
  let shownTranscript = "";
  const loads = new Latest();
  const postKey = onceKey();
  const decideKey = onceKey();

  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "War room");
  const back = h("a", { class: "mobile-back", href: routeHref("rooms") }, "Back to War rooms");
  const chips = h("p", { class: "chips" });
  const why = h("p", { class: "mobile-note" });
  const ending = h("p", { class: "banner", hidden: true });
  const status = h("p", { class: "mobile-note", role: "status", hidden: true });
  const problem = h("p", { class: "banner", role: "alert", hidden: true });
  const people = h("p", { class: "mobile-note" });
  const links = h("p", { class: "mobile-note", hidden: true });
  const decision = h("section", { class: "mobile-part", hidden: true });
  const facts = h("section", { class: "mobile-part", hidden: true });
  const transcriptHead = sectionHead("Transcript");
  const transcript = h("ol", { class: "feed room-transcript", "aria-label": "Transcript" });
  const quiet = h("p", { class: "mobile-note", hidden: true }, "Nobody has spoken yet.");
  const loading = skeleton(4, "Loading the war room");
  const gone = emptyState({ icon: "activity", title: "That war room doesn't exist.", body: "It may have been removed." });
  gone.hidden = true;

  const decideOpen = h("button", { type: "button" }, "Decide");
  const closeOpen = h("button", { type: "button", class: "quiet-danger" }, "Close the war room");
  const buttons = h("div", { class: "mobile-decide", hidden: true }, decideOpen, closeOpen);

  const closeBox = h("section", { class: "mobile-part", hidden: true });
  const closeYes = h("button", { type: "button", class: "danger" }, "Close it");
  const closeKeep = h("button", { type: "button", class: "primary" }, "Keep it open");
  closeBox.append(sectionHead("Close the war room?").head, h("p", { class: "mobile-note" }, "It stops at once and nobody speaks again. A task that waited for it waits for you. This cannot be undone."), h("div", { class: "mobile-decide" }, closeKeep, closeYes));

  const decideText = h("textarea", { id: "room-decide", rows: 3, placeholder: "For example: ship the smaller change first", autocomplete: "off" });
  const decideSend = h("button", { type: "button", class: "primary" }, "Send decision");
  const decideCancel = h("button", { type: "button", class: "quiet" }, "Cancel");
  const decideNote = h("p", { class: "mobile-note", hidden: true }, overruleNote);
  const decideProblem = h("p", { class: "field-error", role: "alert", hidden: true });
  const decideForm = h("form", { class: "mobile-part", hidden: true, "aria-label": "Decide" }, h("label", { class: "field-label", for: "room-decide" }, "Your decision"), decideText, h("p", { class: "mobile-note" }, "It ends the discussion and goes to the task as its next instruction."), h("div", { class: "mobile-decide" }, decideSend, decideCancel), decideNote, decideProblem);

  const postText = h("textarea", { id: "room-post", rows: 3, placeholder: "For example: the limiter must stay in the gateway", autocomplete: "off" });
  const postSend = h("button", { type: "button", class: "primary" }, "Post");
  const postProblem = h("p", { class: "field-error", role: "alert", hidden: true });
  const postForm = h("form", { class: "mobile-part", "aria-label": "Post in the room" }, h("label", { class: "field-label", for: "room-post" }, "Your post"), postText, h("div", { class: "mobile-decide" }, postSend), postProblem);

  const body = h("div", { class: "mobile-goal-body", hidden: true }, chips, why, ending, status, people, links, problem, decision, buttons, closeBox, decideForm, facts, transcriptHead.head, quiet, transcript, postForm);
  const node = h("section", { class: "mobile-screen mobile-goal", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), loading, gone, body);
  for (const form of [postForm, decideForm]) form.addEventListener("submit", (event) => event.preventDefault());

  const show = (target: HTMLElement, text: string) => {
    target.textContent = text;
    target.hidden = text === "";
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
    if (closed || room === null || room.state !== "decided" || room.decision === null || room.decision.record !== "" || recordTries >= RECORD_RETRY_MS.length) {
      recordTries = 0;
      return;
    }
    recordTimer = window.setTimeout(() => void load(), RECORD_RETRY_MS[recordTries++]);
  }

  async function act(work: () => Promise<unknown>, into: HTMLElement): Promise<boolean> {
    if (pending) return false;
    pending = true;
    show(into, "");
    show(problem, "");
    render();
    let reason = "";
    try {
      await work();
    } catch (error) {
      reason = roomFailure(error);
    }
    await load();
    pending = false;
    if (reason !== "") show(into.hidden ? problem : into, reason);
    render();
    return reason === "";
  }

  postSend.addEventListener("click", async () => {
    const value = postText.value.trim();
    if (value === "") return show(postProblem, "Write what you want the room to take into account.");
    postText.value = "";
    const sent = await act(async () => {
      await postInRoom(id, value, postKey.for(value));
      postKey.done();
    }, postProblem);
    if (sent) toast("Posted in the room.");
    else if (postText.value === "") postText.value = value;
  });

  decideSend.addEventListener("click", async () => {
    const value = decideText.value.trim();
    if (value === "") return show(decideProblem, "Write the decision first.");
    const label = room === null ? "Decide" : decideLabel(room);
    const sent = await act(async () => {
      await decideRoom(id, value, decideKey.for(value));
      decideKey.done();
      decideText.value = "";
      decidingTouched = false;
    }, decideProblem);
    if (sent) toast(label === "Overrule" ? "Decision overruled." : "Decision sent.");
  });

  decideOpen.addEventListener("click", () => {
    decidingTouched = true;
    deciding = !deciding;
    render();
    if (deciding) decideText.focus();
  });
  decideCancel.addEventListener("click", () => {
    decidingTouched = true;
    deciding = false;
    render();
    decideOpen.focus({ preventScroll: true });
  });
  closeOpen.addEventListener("click", () => {
    confirming = true;
    render();
    closeKeep.focus({ preventScroll: true });
  });
  closeKeep.addEventListener("click", () => {
    confirming = false;
    render();
    closeOpen.focus({ preventScroll: true });
  });
  closeYes.addEventListener("click", async () => {
    confirming = false;
    const done = await act(() => closeRoom(id), problem);
    if (done) toast("War room closed.");
  });

  function render() {
    if (closed) return;
    const failedLoad = room === null && !missing && loadProblem !== "";
    loading.hidden = room !== null || missing || failedLoad;
    gone.hidden = !missing;
    const present = room !== null && !missing;
    body.hidden = !present && !failedLoad;
    if (room === null || missing) {
      heading.textContent = missing ? "War room not found" : failedLoad ? "Could not load the war room" : "War room";
      for (const part of [chips, why, ending, status, people, links, decision, buttons, closeBox, decideForm, facts, transcriptHead.head, quiet, transcript, postForm]) part.hidden = true;
      show(problem, failedLoad ? loadProblem : "");
      return;
    }
    for (const part of [chips, why, people, transcriptHead.head, transcript, postForm]) part.hidden = false;
    const current = room;
    heading.replaceChildren(bdi(current.topic));
    chips.replaceChildren(chip(roomStateLabel(current.state), roomStateTone(current.state)));
    why.textContent = whyOpened(current);
    show(ending, endingLine(current));
    show(status, waitingLine(current, store.desk?.lane ?? null, store.personaOfRun(current.turn_run_id)));
    people.textContent = `${partiesLine(current)}, moderated by ${current.moderator.name}.`;
    links.hidden = current.task_id === "" && current.goal_id === "";
    links.replaceChildren(
      ...(current.task_id === "" ? [] : [h("a", { href: routeHref("task", current.task_id) }, "Open the task")]),
      ...(current.task_id !== "" && current.goal_id !== "" ? [" · "] : []),
      ...(current.goal_id === "" ? [] : [h("a", { href: routeHref("goal", current.goal_id) }, "Open the goal")]),
    );
    facts.hidden = current.facts === "";
    if (current.facts !== "") facts.replaceChildren(sectionHead("The facts").head, h("p", { class: "mobile-brief" }, current.facts));
    const made = current.decision;
    decision.hidden = made === null;
    if (made !== null) {
      decision.replaceChildren(
        sectionHead("Decision").head,
        h("p", { class: "mobile-brief" }, made.text),
        ...(made.rationale === "" ? [] : [h("p", { class: "mobile-note" }, `Why: ${made.rationale}`)]),
        h("p", { class: "mobile-note" }, made.by === "owner" ? "You decided this." : "Both parties agreed."),
        made.record === "" ? h("p", { class: "mobile-note" }, "The decision record is being written.") : h("a", { class: "link-button", href: routeHref("record", made.record) }, "Open the decision record"),
      );
    }
    titleWithCount(transcriptHead.heading, "Transcript", current.said.length);
    quiet.hidden = current.said.length > 0;
    const said = JSON.stringify(current.said);
    if (said !== shownTranscript) {
      shownTranscript = said;
      transcript.replaceChildren(...current.said.map(statementNode));
    }

    const can = canDecide(current);
    deciding = can && (decidingTouched ? deciding : current.state === "escalated");
    decideOpen.hidden = !can;
    decideOpen.textContent = decideLabel(current);
    decideOpen.className = current.state === "escalated" && !deciding ? "primary" : "";
    decideForm.hidden = !deciding;
    decideSend.textContent = decideSendLabel(current);
    decideNote.hidden = !(current.state === "decided" && current.task_id !== "");
    const closable = canClose(current);
    closeOpen.hidden = !closable;
    buttons.hidden = !can && !closable;
    closeBox.hidden = !(closable && confirming);
    for (const button of [postSend, decideSend, decideOpen, closeOpen, closeYes, closeKeep]) button.disabled = pending;
  }

  render();
  void load();
  const reloadSoon = () => {
    window.clearTimeout(soon);
    soon = window.setTimeout(() => void load(), SOON_MS);
  };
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
  return {
    node,
    render,
    stop() {
      closed = true;
      window.clearTimeout(soon);
      window.clearTimeout(recordTimer);
      window.clearInterval(poll);
      stopEvents();
      stopStore();
    },
  };
}
