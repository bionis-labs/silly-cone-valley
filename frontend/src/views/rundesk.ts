import { ApiError, messageOf, moveRun, sendToRun, type Run } from "../api.ts";
import { tabTitle } from "../format.ts";
import { chip, h } from "../dom.ts";
import { closeLabel, interruptLabel, isActive, outcomeLabel, stateLabel, timeOfDay, whatItDoes } from "../format.ts";
import type { Feed, FeedEntry } from "../feed.ts";
import { markdownBody } from "../markdown.ts";
import { onceKey } from "../idempotency.ts";
import type { Store } from "../store.ts";
import { refreshExpiries, requestCard } from "./request.ts";
import { createRunBarcode } from "./runbarcode.ts";
import { createComposer, followScroll, liveReply, plainButton as button, shellNodes, watchLive } from "./shared.ts";
import { emptyState, sectionHead, pixelIcon, skeleton, toast } from "./ui.ts";

function describeEntry(entry: FeedEntry): { line: string; shell?: string; badge?: [string, string] } {
  const first = (entry.detail ?? "").split("\n")[0];
  switch (entry.kind) {
    case "tool": {
      const denied = entry.status === "denied";
      const what = whatItDoes(entry.title, denied ? first : entry.detail ?? "");
      const badge: [string, string] | undefined = denied ? ["Blocked by policy", "danger"] : entry.status === "failed" ? ["Failed", "danger"] : undefined;
      return entry.title === "Bash" ? { line: "Bash: ", shell: what, badge } : { line: `${entry.title}: ${what}`, badge };
    }
    case "request": {
      const what = whatItDoes(entry.title, entry.detail ?? "");
      const said = entry.title === "Bash" ? { line: "Asked to run ", shell: what } : { line: `Asked to use ${entry.title}: ${what}` };
      if (entry.status === "allowed") return { ...said, badge: ["You allowed it", "ok"] };
      if (entry.status === "denied") return { ...said, badge: ["You denied it", "danger"] };
      if (entry.status === "expired") return { ...said, badge: [closeLabel(entry.note ?? "expired"), "idle"] };
      return { ...said, badge: ["Waiting for you", "signal"] };
    }
    case "problem":
      return { line: entry.title + (entry.detail ? `: ${interruptLabel(entry.detail)}` : "") };
    case "notice":
      return { line: entry.title + (entry.detail && entry.title === "Run ended" ? `: ${outcomeLabel(entry.detail)}` : entry.detail ? `: ${entry.detail}` : "") };
    default:
      return { line: entry.title + (entry.detail ? `: ${entry.detail}` : "") };
  }
}

function entryNode(entry: FeedEntry): HTMLElement {
  const time = h("time", { datetime: entry.at }, timeOfDay(entry.at));
  if (entry.kind === "owner" || entry.kind === "assistant") {
    return h("li", { class: `msg ${entry.kind}`, "data-key": entry.key }, h("p", { class: "who" }, entry.title, " ", time), entry.kind === "owner" ? h("p", { class: "said" }, entry.detail ?? "") : markdownBody(entry.detail ?? "", "said md"));
  }
  const { line, shell, badge } = describeEntry(entry);
  const node = h("li", { class: `step is-${entry.kind}`, "data-key": entry.key }, time, h("span", { class: entry.mono ? "line mono" : "line" }, line, ...(shell === undefined ? [] : shellNodes(shell))));
  if (badge) node.append(chip(badge[0], badge[1]));
  return node;
}

function signatureOf(entry: FeedEntry): string {
  return `${entry.status ?? ""}|${entry.note ?? ""}`;
}

function failure(error: unknown): string {
  if (error instanceof ApiError && error.code === "conflict") return "The run can't take that right now. Check its state and try again.";
  return messageOf(error);
}

export type RunHead = {
  title: HTMLElement;
  purpose: HTMLElement | null;
  chips: HTMLElement;
  controls: HTMLElement;
  composerId: string;
  listHref: string;
  listLabel: string;
  setsTabTitle: boolean;
};

export type RunParts = {
  requests: HTMLElement;
  feedHead: HTMLElement;
  scroller: HTMLElement;
  jump: HTMLElement;
  composer: HTMLElement;
  factsHead: HTMLElement;
  facts: HTMLElement;
};

export type RunDesk = { barcode: HTMLElement; problem: HTMLElement; loading: HTMLElement; gone: HTMLElement; body: HTMLElement; render: () => void; stop: () => void };

export function createRunDesk(store: Store, runId: string, head: RunHead, layout: (parts: RunParts) => HTMLElement): RunDesk {
  const { title, purpose, chips, controls } = head;
  const loading = skeleton(4, "Loading the run");
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const barcode = createRunBarcode(store);
  const feedList = h("ol", { class: "feed", "aria-label": "Activity" });
  const reply = liveReply();
  const scroller = h("div", { class: "scroller", tabindex: 0, "aria-label": "Activity feed" }, feedList);
  const jump = h("button", { type: "button", class: "jump", hidden: true, "aria-label": "Jump to latest", title: "Jump to latest" }, pixelIcon("arrowDown"));
  const scroll = followScroll(scroller, jump);
  const requests = h("section", { class: "side-requests", "aria-label": "Requests waiting for you" });
  const facts = h("dl", { class: "facts" });
  const gone = emptyState({ icon: "activity", title: "That run doesn't exist", body: "Check the address, or go back to the list.", action: h("a", { class: "link-button", href: head.listHref }, head.listLabel) });
  gone.hidden = true;
  const requestsHead = sectionHead("Needs you");
  const feedHead = sectionHead("Feed");
  const factsHead = sectionHead("This run");
  const messageKey = onceKey();
  const composer = createComposer({
    id: head.composerId,
    placeholder: "Tell it what to do next",
    changed: () => render(),
    async deliver(value, clear) {
      clear();
      problem.hidden = true;
      try {
        await sendToRun(runId, value, messageKey.for(value));
        messageKey.done();
        await store.refresh(false);
      } catch (error) {
        const typed = composer.text.value;
        composer.text.value = typed === "" ? value : `${value}\n${typed}`;
        composer.fit();
        problem.textContent = failure(error);
        problem.hidden = false;
      }
    },
  });
  const body = layout({ requests, feedHead: feedHead.head, scroller, jump, composer: composer.form, factsHead: factsHead.head, facts });

  let rendered = 0;
  let lastRun: Run | undefined;
  let shownFeed: Feed | null = null;
  const shownRows = new Map<string, string>();
  let shownControls = "";
  let confirmingStop = false;
  const liveWatch = watchLive(store);
  let shownCards = "";
  let closed = false;
  let focusAfterDecision = false;

  function refocus() {
    if (document.activeElement === document.body) title.focus({ preventScroll: true });
  }

  async function act(work: () => Promise<unknown>, done = "") {
    problem.hidden = true;
    try {
      await work();
      await store.refresh(false);
      if (done !== "") toast(done);
    } catch (error) {
      problem.textContent = failure(error);
      problem.hidden = false;
    }
  }

  function renderControls(run: Run) {
    const signature = `${run.state}|${run.turn_running}|${confirmingStop}`;
    if (signature === shownControls) return;
    shownControls = signature;
    const active = isActive(run);
    const buttons: HTMLElement[] = [];
    if (run.state === "live" && run.turn_running) {
      buttons.push(button("Interrupt turn", "run-interrupt", () => void act(() => moveRun("interrupt", runId), "Turn interrupted.").then(refocus)));
    }
    if (run.state === "interrupted" || run.state === "hibernated") {
      buttons.push(button("Resume run", "run-resume", () => void act(() => moveRun("resume", runId), "Run resumed.").then(refocus), "primary"));
    }
    if (active && !confirmingStop) {
      buttons.push(button("Stop run", "run-stop", () => { confirmingStop = true; render(); controls.querySelector<HTMLElement>("#run-stop-keep")?.focus(); }, "quiet-danger"));
    }
    if (active && confirmingStop) {
      buttons.push(
        button("Stop run for good", "run-stop-yes", () => { confirmingStop = false; render(); void act(() => moveRun("stop", runId), "Run stopped.").then(refocus); }, "danger"),
        button("Keep it running", "run-stop-keep", () => { confirmingStop = false; render(); controls.querySelector<HTMLElement>("#run-stop")?.focus(); }),
        h("span", { class: "hint" }, "A stopped run can't be resumed."),
      );
    }
    controls.replaceChildren(...buttons);
  }

  function renderFacts(run: Run) {
    const row = (label: string, value: string, mono = false): Node[] => [h("dt", {}, label), h("dd", { class: mono ? "mono" : "", title: value }, value)];
    facts.replaceChildren(
      ...row("State", stateLabel(run.state)),
      ...row("Turns", String(run.turns)),
      ...row("Model", run.model),
      ...row("Session", run.confined ? "Only the app's tools" : "Your Claude session"),
      ...row("Folder", run.workspace, true),
    );
  }

  function renderRequests(run: Run) {
    const key = run.approvals.map((a) => a.id).join(",");
    if (key === shownCards) return;
    shownCards = key;
    requests.replaceChildren(...(run.approvals.length ? [requestsHead.head, ...run.approvals.map((a) => requestCard(run, a, (id) => store.nameOf(id), () => { focusAfterDecision = true; }, store))] : []));
    if (focusAfterDecision) {
      focusAfterDecision = false;
      const lost = document.activeElement === document.body || requests.contains(document.activeElement);
      if (lost) (requests.querySelector<HTMLElement>("pre.command") ?? title).focus({ preventScroll: true });
    }
  }

  function renderFeed() {
    const feed = store.feedFor(runId);
    if (feed !== shownFeed) {
      shownFeed = feed;
      feedList.replaceChildren();
      shownRows.clear();
      rendered = 0;
    }
    const entries = feed.entries;
    for (const entry of entries.slice(rendered)) {
      feedList.append(entryNode(entry));
      shownRows.set(entry.key, signatureOf(entry));
    }
    reply.show(store.liveTextOf(runId));
    feedList.append(reply.node);
    for (const entry of entries.slice(0, rendered)) {
      const signature = signatureOf(entry);
      if ((entry.kind === "tool" || entry.kind === "request") && shownRows.get(entry.key) !== signature) {
        shownRows.set(entry.key, signature);
        const node = feedList.querySelector(`[data-key="${entry.key}"]`);
        if (node) node.replaceWith(entryNode(entry));
      }
    }
    rendered = entries.length;
    scroll.stick();
  }

  function renderComposer(run: Run) {
    const open = run.state === "live" || run.state === "starting";
    composer.text.disabled = !open;
    composer.send.disabled = !open || composer.sending;
    composer.hint.textContent = open ? "" : run.state === "ended" ? "This run ended." : "Resume the run to send a message.";
  }

  function render() {
    if (closed) return;
    const found = store.runById(runId);
    if (found) lastRun = found;
    else store.lookUpRun(runId);
    const missing = !found && store.runIsUnknown(runId);
    const run = found ?? (missing ? undefined : lastRun);
    gone.hidden = !missing;
    loading.hidden = missing || run !== undefined;
    body.hidden = !run;
    if (!run) {
      title.textContent = missing ? "Run not found" : "Loading…";
      if (head.setsTabTitle) document.title = tabTitle(title.textContent ?? "");
      return;
    }
    const name = store.nameOf(run.persona_id);
    title.replaceChildren(h("span", { "data-persona-id": run.persona_id }, name));
    if (purpose !== null) purpose.textContent = `${run.turns} ${run.turns === 1 ? "turn" : "turns"} on ${run.model}`;
    if (head.setsTabTitle) document.title = tabTitle(name);
    const labels = [chip(stateLabel(run.state), run.state), chip(run.confined ? "Session: fewer tools" : "Session: your Claude session", "idle")];
    if (run.waiting) labels.splice(1, 0, chip("Needs you", "signal"));
    if (run.state === "ended") labels.push(chip(outcomeLabel(store.feedFor(runId).endedAs(run.ended_as)), "idle"));
    chips.replaceChildren(...labels);
    renderControls(run);
    renderFacts(run);
    renderRequests(run);
    renderComposer(run);
    renderFeed();
    barcode.paint(runId);
    liveWatch.watch(isActive(run) ? runId : "");
  }

  const stop = store.subscribe(render);
  const tick = window.setInterval(() => refreshExpiries(requests), 15000);
  return {
    barcode: barcode.node,
    problem,
    loading,
    gone,
    body,
    render,
    stop() {
      closed = true;
      stop();
      window.clearInterval(tick);
      liveWatch.close();
    },
  };
}
