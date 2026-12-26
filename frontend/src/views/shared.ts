import { ApiError, inputMessage, messageOf, stopAutoApproval, type FileChange, type FolderChanges, type Landing, type LinkKind, type TaskKind } from "../api.ts";
import { announce, h, pathText, sendsOnEnter, type Child } from "../dom.ts";
import { pixelIcon } from "../pixelsvg.ts";
import { conflictText, goalFailureText, isActive, noRemoteText, noteParts, visible } from "../format.ts";
import { firstLine, kindLabel } from "../goalmodel.ts";
import { countdownText, secondsLeft, type HoldVerb } from "../holdmodel.ts";
import { changedFilesOf, headingOf, pushedLinesOf, type PushLine } from "../rootsmodel.ts";
import { shellTokens } from "../shellsyntax.ts";
import type { Store } from "../store.ts";
import { toast } from "./ui.ts";

const NEAR_BOTTOM = 24;

export function kindChip(kind: TaskKind | undefined): HTMLElement | null {
  const label = kindLabel(kind);
  return label === "" ? null : h("span", { class: "chip", "data-tone": "idle", title: `Kind of the task: ${label.toLowerCase()}` }, label);
}

export function goalFailure(error: unknown): string {
  if (error instanceof ApiError && error.code !== "invalid") return goalFailureText(error.code, error.message);
  return inputMessage(error);
}

export const personaBusy = (store: Store, personaId: string): boolean =>
  store.runs.some((run) => run.persona_id === personaId && isActive(run)) || store.tasks.some((task) => task.persona_id === personaId && task.state === "active");

export function taskFailure(error: unknown): string {
  if (!(error instanceof ApiError)) return messageOf(error);
  switch (error.code) {
    case "base_missing":
      return "The commit this task started from is gone from the repository. Cancel the task and create it again.";
    case "run_busy":
      return "That persona already has a live run, or every slot is in use. Try again when one finishes.";
    case "being_updated":
      return "The CLI is being updated. Try again in a moment.";
    case "no_remote":
      return noRemoteText;
    case "conflict":
      return conflictText("task");
    default:
      return error.message;
  }
}

function outsideLink(label: string, href: string, open: () => Promise<unknown>): HTMLElement {
  const anchor = h("a", { href, target: "_blank", rel: "noreferrer noopener" }, label);
  anchor.addEventListener("click", (event) => {
    event.preventDefault();
    open().catch(() => window.open(href, "_blank", "noopener"));
  });
  return anchor;
}

export function pushList(lines: readonly PushLine[]): HTMLElement | null {
  if (lines.length < 2) return null;
  return h(
    "ul",
    { class: "check-list", "aria-label": headingOf(lines) },
    ...lines.map((line) => h("li", { class: "check-line" }, h("span", { class: "check-name mono" }, line.root), h("span", { class: "row-meta" }, line.text))),
  );
}

export function withBranchName(text: string, branch: string): Child[] {
  const at = branch === "" ? -1 : text.indexOf(branch);
  if (at < 0) return [text];
  return [text.slice(0, at), h("code", { class: "mono branch-name" }, branch), text.slice(at + branch.length)];
}

export function pushedPanel(landings: readonly Landing[], note: string, open: (root: string, link: LinkKind) => Promise<unknown>, reviewed: ReadonlySet<string> = new Set(), ...extra: Child[]): HTMLElement {
  const { headline, detail } = noteParts(visible(note));
  const heading = landings.length > 0 && landings.every((l) => !l.pushed) ? "Committed locally" : "Pushed";
  const lines = pushedLinesOf(landings).map((line, index) => [
    h("p", {}, ...withBranchName(line.text, landings[index]?.branch ?? "")),
    line.pullRequest && !reviewed.has(line.root) ? h("p", {}, outsideLink(line.pullLabel, line.pullRequest, () => open(line.root, "pull_request"))) : null,
    !line.pullRequest && line.compare && landings[index]?.pushed ? h("p", {}, outsideLink(line.compareLabel, line.compare, () => open(line.root, "compare")), " to open a pull request.") : null,
    !line.pullRequest && !line.compare && landings[index]?.pushed ? h("p", { class: "hint" }, "No pull request was opened. Open one from the branch when you are ready.") : null,
  ]);
  return h(
    "section",
    { class: "panel", "aria-label": heading },
    h("h2", {}, heading),
    ...(lines.length > 1 ? [h("ul", { class: "rows pushed-roots" }, ...lines.map((parts) => h("li", {}, ...parts)))] : lines.flat()),
    headline ? h("p", { class: "hint" }, headline) : null,
    detail ? h("details", { class: "note-detail" }, h("summary", {}, "Details"), h("pre", { class: "command raw-text", tabindex: 0 }, detail)) : null,
    ...extra,
  );
}

export function publishedPanel(records: Child, done: string, title = "Published"): HTMLElement {
  return h("section", { class: "panel", "aria-label": title }, h("h2", {}, title), h("p", {}, done), records);
}

const inPlaceKind: Record<string, string> = { added: "added", modified: "changed", deleted: "removed" };

export const fileMeta = (f: FileChange): string => (f.in_place ? (inPlaceKind[f.kind] ?? f.kind) : `${f.kind}, +${f.added} −${f.removed}`);

export function fileList(files: FileChange[]): HTMLElement {
  return h("ul", { class: "files" }, ...files.map((f) => h("li", {}, h("span", { class: "mono" }, ...pathText(f.path)), h("span", { class: "row-meta" }, fileMeta(f)))));
}

export function folderFileList(changes: FolderChanges): HTMLElement {
  return h(
    "details",
    {},
    h("summary", {}, "Show the files"),
    h("ul", { class: "files" }, ...changedFilesOf(changes).map((f) => h("li", {}, h("span", { class: "mono" }, ...pathText(f.path)), h("span", { class: "row-meta" }, f.kind)))),
    changes.left === 0 ? null : h("p", { class: "hint" }, `${changes.left} more ${changes.left === 1 ? "file" : "files"} changed and ${changes.left === 1 ? "is" : "are"} not listed.`),
  );
}

export function holdPosition(scroller: HTMLElement, list: HTMLElement): () => void {
  if (typeof scroller.getBoundingClientRect !== "function") return () => {};
  const top = scroller.getBoundingClientRect().top;
  const keyed = () => Array.from(list.children).filter((child) => child.getAttribute("data-key") !== null);
  const anchor = keyed().find((child) => child.getBoundingClientRect().bottom > top);
  if (anchor === undefined) return () => {};
  const key = anchor.getAttribute("data-key");
  const offset = anchor.getBoundingClientRect().top - top;
  return () => {
    const same = keyed().find((child) => child.getAttribute("data-key") === key);
    if (same !== undefined) scroller.scrollTop += same.getBoundingClientRect().top - scroller.getBoundingClientRect().top - offset;
  };
}

export function followScroll(scroller: HTMLElement, jump: HTMLElement, content?: HTMLElement) {
  let following = true;
  let pinned: (() => void) | null = null;
  scroller.addEventListener("scroll", () => {
    following = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < NEAR_BOTTOM;
    jump.hidden = following;
  });
  jump.addEventListener("click", () => {
    following = true;
    scroller.scrollTop = scroller.scrollHeight;
    jump.hidden = true;
  });
  const stick = () => {
    if (following) scroller.scrollTop = scroller.scrollHeight;
  };
  let height = scroller.clientHeight;
  const anchorBottom = () => {
    const next = scroller.clientHeight;
    if (pinned === null && !following && height > 0) scroller.scrollTop += height - next;
    height = next;
    stick();
    pinned?.();
  };
  if (typeof ResizeObserver === "function") {
    const watcher = new ResizeObserver(anchorBottom);
    watcher.observe(scroller);
    if (content !== undefined) watcher.observe(content);
  }
  return {
    follow() {
      following = true;
    },
    hold() {
      following = false;
    },
    pin(show: (() => void) | null) {
      pinned = show;
      show?.();
    },
    isFollowing: () => following,
    stick,
  };
}

export function watchLive(store: Store) {
  let source: EventSource | null = null;
  let watching = "";
  let epoch = 0;
  function close() {
    source?.close();
    source = null;
    watching = "";
  }
  return {
    watch(runId: string) {
      if (runId === "") return close();
      if (runId === watching && epoch === store.epoch && source && source.readyState !== EventSource.CLOSED) return;
      source?.close();
      watching = runId;
      epoch = store.epoch;
      source = new EventSource(`/api/v1/live/${encodeURIComponent(runId)}`);
      source.addEventListener("delta", (message) => {
        try {
          const delta = JSON.parse((message as MessageEvent<string>).data) as { text: string; at: string };
          store.appendLive(runId, delta.text, delta.at);
        } catch {
          return;
        }
      });
    },
    close,
  };
}

export function createComposer(options: { id: string; placeholder?: string; label?: string; status?: boolean; deliver: (value: string, clear: () => void) => Promise<void>; changed: () => void; also?: () => boolean; attach?: readonly HTMLElement[] }) {
  const text = h("textarea", { id: options.id, rows: 2, "aria-label": options.label ?? "Message", autocomplete: "off" });
  if (options.placeholder !== undefined) text.setAttribute("placeholder", options.placeholder);
  const send = h("button", { type: "button", class: "primary send-button", "aria-label": "Send", title: "Send" }, pixelIcon("arrowUp"));
  const hint = h("p", { class: "hint", role: options.status ? "status" : undefined });
  const form = h("form", { class: "composer" }, text, options.attach === undefined ? send : h("div", { class: "composer-actions" }, ...options.attach, send), hint);
  function fit() {
    form.style.minHeight = `${form.offsetHeight}px`;
    text.style.height = "auto";
    const height = Number(text.scrollHeight) + (Number(text.offsetHeight) - Number(text.clientHeight) || 0);
    if (Number.isFinite(height) && height > 0) text.style.height = `${height}px`;
    form.style.minHeight = "";
    if (text.selectionEnd === text.value.length) text.scrollTop = text.scrollHeight;
  }
  let sending = false;
  let queuing = false;
  function nameSend() {
    const name = sending ? "Sending" : queuing ? "Queue" : "Send";
    send.setAttribute("aria-label", name);
    send.setAttribute("title", name);
  }
  function queued(on: boolean) {
    if (on === queuing) return;
    queuing = on;
    send.replaceChildren(pixelIcon(on ? "hourglass" : "arrowUp"));
    nameSend();
  }
  async function submit(sentence?: string) {
    const value = (sentence ?? text.value).trim();
    if ((!value && options.also?.() !== true) || sending) return;
    sending = true;
    nameSend();
    options.changed();
    try {
      await options.deliver(value, () => {
        if (sentence === undefined) text.value = "";
        fit();
      });
    } finally {
      sending = false;
      nameSend();
      options.changed();
    }
  }
  text.addEventListener("input", fit);
  send.addEventListener("click", () => void submit());
  form.addEventListener("submit", (event) => event.preventDefault());
  text.addEventListener("keydown", (event) => {
    if (!sendsOnEnter(event)) return;
    event.preventDefault();
    void submit();
  });
  return { form, text, send, hint, submit, fit, queued, get sending() { return sending; } };
}

type ButtonNames = { id: string; aria?: string; classes?: string };

export const notDone = Symbol("not done");

export function createActions(options: { render: () => void; reload: () => Promise<void>; fail: (error: unknown) => string; focus: () => void; onSuccess?: () => void }) {
  const state = { busy: false, problem: "" };
  async function run(work: () => Promise<unknown>, done: string, focusId = "") {
    state.busy = true;
    state.problem = "";
    options.render();
    try {
      if ((await work()) === notDone) {
        state.busy = false;
        options.render();
        document.getElementById(focusId)?.focus();
        return;
      }
      toast(done);
      options.onSuccess?.();
      await options.reload();
    } catch (error) {
      state.problem = options.fail(error);
    }
    state.busy = false;
    options.render();
    options.focus();
  }
  function button(label: string, work: () => Promise<unknown>, done: string, names: ButtonNames): HTMLButtonElement {
    const node = h("button", { type: "button", id: names.id, class: names.classes, "aria-label": names.aria }, label);
    node.addEventListener("click", () => void run(work, done, names.id));
    node.disabled = state.busy;
    return node;
  }
  return { state, run, button };
}

export function holdCountdown(until: string, verb: HoldVerb = "start"): HTMLElement {
  return h("span", { class: "countdown", role: "timer", "data-hold-until": until, "data-hold-verb": verb }, countdownText(secondsLeft(until, Date.now()), verb));
}

export function startHoldTicker(root: HTMLElement): () => void {
  const tick = window.setInterval(() => {
    for (const node of root.querySelectorAll<HTMLElement>("[data-hold-until]")) {
      const until = node.dataset.holdUntil;
      if (until === undefined) continue;
      const text = countdownText(secondsLeft(until, Date.now()), node.dataset.holdVerb === "apply" ? "apply" : "start");
      if (node.textContent !== text) node.textContent = text;
    }
  }, 1000);
  return () => window.clearInterval(tick);
}

export type StopHold = { busy: (on: boolean) => void; problem: (text: string) => void; reload: () => Promise<unknown> };

export function holdStopButton(goal: { id: string; brief: string }, idPrefix: string, around: StopHold): HTMLButtonElement {
  const node = plainButton("Stop", `${idPrefix}-${goal.id}`, async () => {
    node.disabled = true;
    around.busy(true);
    around.problem("");
    try {
      await stopAutoApproval(goal.id);
      announce("Auto-approval stopped. The plan waits for you.");
    } catch (error) {
      around.problem(`The automatic approval was not stopped. ${goalFailure(error)}`);
    }
    node.disabled = false;
    await around.reload().catch(() => undefined);
    around.busy(false);
  });
  node.setAttribute("aria-label", `Stop the automatic approval: ${firstLine(goal.brief) || "Untitled goal"}`);
  return node;
}

export function plainButton(label: string, id: string, onClick: () => void, className = ""): HTMLButtonElement {
  const node = h("button", { type: "button", id, class: className }, label);
  node.addEventListener("click", onClick);
  return node;
}

export function liveReply(face: HTMLElement | null = null) {
  const said = h("p", { class: "said" });
  const node = h("li", { class: "msg assistant live", hidden: true }, h("p", { class: "who" }, face, "Replying…"), said);
  let shown = "";
  return {
    node,
    show(text: string) {
      node.hidden = text === "";
      if (text === shown) return;
      shown = text;
      said.textContent = text;
    },
  };
}

export function shellNodes(command: string): (Node | string)[] {
  return shellTokens(command).map((token) => (token.kind === "text" ? token.text : h("span", { class: `sh-${token.kind}` }, token.text)));
}
