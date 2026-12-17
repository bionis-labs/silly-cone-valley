import { ApiError, messageOf, removeShare, saveShareFile } from "../api.ts";
import { h } from "../dom.ts";
import { onceKey } from "../idempotency.ts";
import { removeWarning, viewOf, type Share, type ShareFile } from "../sharemodel.ts";
import type { Store } from "../store.ts";
import { createFilePanel } from "./sharefile.ts";
import { toast } from "./ui.ts";

export type ShareViewer = {
  readonly element: HTMLElement;
  readonly openId: string;
  open(share: Share, who: string): void;
  close(): void;
  sync(): void;
};

export type ViewerOptions = { findOpener: (shareId: string) => HTMLElement | null; shown: (open: boolean, title: string) => void };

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
  const panel = h("div", { class: "share-panel", id: "share-panel", role: "tabpanel", tabindex: -1 });
  const element = h("aside", { class: "share-pane", "aria-labelledby": "share-pane-title", hidden: true });
  const content = [h("div", { class: "ask-panel-head" }, heading, h("div", { class: "actions" }, closeButton)), meta, note, tabs, panel, problem, confirmRow, h("div", { class: "actions share-foot" }, removeButton)];

  let current: Share | null = null;
  const isPicture = (file: ShareFile) => ["image", "svg"].includes(viewOf(file));
  const filePanel = createFilePanel(panel, (file) => {
    const share = current;
    if (share === null) return { pictures: [file], save: null };
    return { pictures: share.files.filter(isPicture), save: (picture) => saveShareFile(share.id, picture.n) };
  });
  const attempt = onceKey();
  let busy = false;

  async function show(at: number, focusLabel = "") {
    if (current === null) return;
    const file = current.files[at];
    if (file === undefined) return panel.replaceChildren(h("p", { class: "hint" }, "This share has no files."));
    for (const [index, tab] of [...tabs.children].entries()) {
      tab.setAttribute("aria-selected", String(index === at));
      tab.setAttribute("tabindex", index === at ? "0" : "-1");
    }
    panel.setAttribute("aria-labelledby", `share-tab-${at}`);
    await filePanel.show(file, focusLabel);
  }

  function paintTabs(share: Share) {
    tabs.hidden = share.files.length < 2;
    tabs.replaceChildren(
      ...share.files.map((file, at) => {
        const tab = h("button", { type: "button", class: "share-tab", role: "tab", id: `share-tab-${at}`, "aria-controls": "share-panel", "aria-selected": "false", tabindex: -1, title: file.name }, file.name);
        tab.addEventListener("click", () => void show(at));
        tab.addEventListener("keydown", (event) => {
          const last = share.files.length - 1;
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
      resetConfirm();
      heading.textContent = share.title;
      meta.textContent = `Shared by ${who}`;
      note.textContent = share.note;
      note.hidden = share.note === "";
      paintTabs(share);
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
