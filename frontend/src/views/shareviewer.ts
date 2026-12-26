import { ApiError, messageOf, removeShare, saveShareFile } from "../api.ts";
import { h } from "../dom.ts";
import { onceKey } from "../idempotency.ts";
import { pairsOf, plainFilesOf, removeWarning, viewOf, type Share, type ShareFile, type SharePair } from "../sharemodel.ts";
import type { Store } from "../store.ts";
import { beforeAfter } from "./beforeafter.ts";
import { createFilePanel } from "./sharefile.ts";
import { createTabStrip } from "./tabstrip.ts";
import { toast } from "./ui.ts";

export type ShareViewer = {
  readonly element: HTMLElement;
  readonly openId: string;
  open(share: Share, who: string): void;
  close(): void;
  sync(): void;
};

export type ViewerOptions = { findOpener: (shareId: string) => HTMLElement | null; shown: (open: boolean, title: string) => void };

type Tab = { name: string; at: number } & ({ file: ShareFile; pair?: never } | { pair: SharePair; file?: never });

const tabsOf = (share: Share): Tab[] =>
  [...plainFilesOf(share).map((file): Tab => ({ name: file.name, at: file.n, file })), ...pairsOf(share).map((pair): Tab => ({ name: pair.label, at: Math.min(pair.before.n, pair.after.n), pair }))].sort((a, b) => a.at - b.at);

export function createShareViewer(store: Store, options: ViewerOptions): ShareViewer {
  const heading = h("h2", { class: "share-title", id: "share-pane-title", tabindex: -1 });
  const meta = h("p", { class: "hint share-meta" });
  const note = h("p", { class: "share-note", hidden: true });
  const closeButton = h("button", { type: "button", class: "quiet pane-close", id: "share-close" }, "Close");
  const removeButton = h("button", { type: "button", class: "quiet-danger", id: "share-remove" }, "Remove");
  const confirmText = h("p", { class: "hint" }, removeWarning);
  const confirmYes = h("button", { type: "button", class: "danger", id: "share-remove-yes" }, "Remove share");
  const confirmNo = h("button", { type: "button", id: "share-remove-no" }, "Cancel");
  const confirmRow = h("div", { class: "actions share-confirm", hidden: true }, confirmText, confirmYes, confirmNo);
  const problem = h("p", { class: "field-error", role: "alert", hidden: true });
  const tabs = h("div", { class: "share-tabs", role: "tablist", "aria-label": "Files in this share" });
  const strip = createTabStrip(tabs, "files");
  const panel = h("div", { class: "share-panel", id: "share-panel", role: "tabpanel", tabindex: -1 });
  const element = h("aside", { class: "share-pane", "aria-labelledby": "share-pane-title", hidden: true });
  const content = [h("div", { class: "ask-panel-head" }, heading, h("div", { class: "actions" }, closeButton)), meta, note, strip.element, panel, problem, confirmRow, h("div", { class: "actions share-foot" }, removeButton)];

  let current: Share | null = null;
  let entries: Tab[] = [];
  const compared = new Map<number, HTMLElement>();
  const filePanel = createFilePanel(panel, (file) => {
    const share = current;
    if (share === null) return { files: [file], save: null };
    return { files: plainFilesOf(share).filter((other) => viewOf(other) !== "file"), save: (other) => saveShareFile(share.id, other.n) };
  });
  const attempt = onceKey();
  let busy = false;

  async function show(at: number, focusLabel = "") {
    const share = current;
    if (share === null) return;
    const entry = entries[at];
    if (entry === undefined) return panel.replaceChildren(h("p", { class: "hint" }, "This share has no files."));
    for (const [index, tab] of [...tabs.children].entries()) {
      tab.setAttribute("aria-selected", String(index === at));
      tab.setAttribute("tabindex", index === at ? "0" : "-1");
    }
    if (tabs.children[at] !== undefined) strip.reveal(tabs.children[at]);
    panel.setAttribute("aria-labelledby", `share-tab-${at}`);
    const { pair, file } = entry;
    if (pair === undefined) return filePanel.show(file, focusLabel);
    filePanel.leave();
    const slider = compared.get(pair.n) ?? beforeAfter(pair, { save: (picture) => saveShareFile(share.id, picture.n) });
    compared.set(pair.n, slider);
    panel.replaceChildren(slider);
  }

  function paintTabs() {
    tabs.hidden = entries.length < 2;
    tabs.replaceChildren(
      ...entries.map(({ name }, at) => {
        const tab = h("button", { type: "button", class: "share-tab", role: "tab", id: `share-tab-${at}`, "aria-controls": "share-panel", "aria-selected": "false", tabindex: -1, title: name }, name);
        tab.addEventListener("click", () => void show(at));
        tab.addEventListener("keydown", (event) => {
          const last = entries.length - 1;
          const next = event.key === "ArrowRight" ? (at === last ? 0 : at + 1) : event.key === "ArrowLeft" ? (at === 0 ? last : at - 1) : event.key === "Home" ? 0 : event.key === "End" ? last : -1;
          if (next < 0) return;
          event.preventDefault();
          void show(next);
          (tabs.children[next] as HTMLElement).focus();
        });
        return tab;
      }),
    );
  }

  function resetConfirm() {
    confirmRow.hidden = true;
    removeButton.hidden = false;
    problem.hidden = true;
  }

  function close() {
    if (current === null) return;
    const id = current.id;
    current = null;
    filePanel.reset();
    resetConfirm();
    panel.replaceChildren();
    element.replaceChildren();
    element.hidden = true;
    options.shown(false, "");
    const back = options.findOpener(id);
    if (back !== null) back.focus({ preventScroll: true });
  }

  removeButton.addEventListener("click", () => {
    removeButton.hidden = true;
    confirmRow.hidden = false;
    confirmNo.focus({ preventScroll: true });
  });
  confirmNo.addEventListener("click", () => {
    resetConfirm();
    removeButton.focus({ preventScroll: true });
  });
  confirmYes.addEventListener("click", async () => {
    if (current === null || busy) return;
    const share = current;
    busy = true;
    confirmYes.setAttribute("aria-disabled", "true");
    problem.hidden = true;
    try {
      const removed = await removeShare(share.id, attempt.for(share.id));
      attempt.done();
      store.shareRemoved(removed ?? { ...share, removedAt: new Date(store.now()).toISOString() });
      toast(`Removed ${share.title}. Its files are deleted.`);
      close();
    } catch (error) {
      problem.textContent = error instanceof ApiError && error.code === "not_found" ? "That share is already gone." : `Could not remove it. ${messageOf(error)}`;
      problem.hidden = false;
    } finally {
      busy = false;
      confirmYes.removeAttribute("aria-disabled");
    }
  });
  closeButton.addEventListener("click", close);
  element.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || event.isComposing || current === null) return;
    event.preventDefault();
    event.stopPropagation();
    close();
  });

  return {
    element,
    get openId() {
      return current?.id ?? "";
    },
    open(share, who) {
      if (current?.id === share.id) return void heading.focus({ preventScroll: true });
      current = share;
      filePanel.reset();
      compared.clear();
      entries = tabsOf(share);
      resetConfirm();
      heading.textContent = share.title;
      meta.textContent = `Shared by ${who}`;
      note.textContent = share.note;
      note.hidden = share.note === "";
      paintTabs();
      element.replaceChildren(...content);
      element.hidden = false;
      options.shown(true, share.title);
      void show(0);
      heading.focus({ preventScroll: true });
    },
    close,
    sync() {
      if (current === null) return;
      const known = store.shareById(current.id);
      if (known?.removedAt != null) close();
    },
  };
}
