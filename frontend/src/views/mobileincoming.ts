import { bust, bustStateOf } from "../bust.ts";
import { itemOfFile, type DropItem } from "../dropmodel.ts";
import { h } from "../dom.ts";
import { clearShare, pendingShare, watchShare } from "../incoming.ts";
import { draftOf, fileLine, joinDraft, refusalText, sendable, shareTitle, type Share } from "../incomingmodel.ts";
import { rowsOf, routeHref, type PersonRow } from "../mobilemodel.ts";
import { showPack } from "../pack.ts";
import type { Store } from "../store.ts";
import { floorViewOf } from "./floorview.ts";
import { give } from "./givefiles.ts";
import { drafts } from "./threaddrafts.ts";
import { cornerButton } from "./mobilecorner.ts";
import { alertBox, emptyState, sectionHead } from "./ui.ts";

export type IncomingDeps = {
  fetchFile: (id: number) => Promise<Blob>;
  open: (hash: string) => void;
};

export type MobileIncoming = { node: HTMLElement; render: () => void; stop: () => void };

export const realIncomingDeps: IncomingDeps = {
  async fetchFile(id) {
    const response = await fetch(`/__scvshare__/${id}`);
    if (!response.ok) throw new Error(`The phone did not hand the file over (${response.status}).`);
    return response.blob();
  },
  open: (hash) => {
    window.location.hash = hash;
  },
};

export function createMobileIncoming(store: Store, deps: IncomingDeps = realIncomingDeps): MobileIncoming {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Send to");
  const cancel = cornerButton("close", "Cancel", "incoming-cancel", true);
  const head = h("div", { class: "mobile-head-row" }, heading, cancel);
  const preview = h("div", { class: "mobile-incoming-preview", hidden: true });
  const problem = h("div", { hidden: true });
  const list = h("ul", { class: "person-list" });
  const empty = emptyState({ icon: "team", title: "Nobody is on the floor yet.", body: "Hire a persona, then share again." });
  const nothing = emptyState({ icon: "records", title: "Nothing to send.", body: "Share a link or a file from another app." });
  const who = sectionHead("Choose a persona");
  const node = h("section", { class: "mobile-screen mobile-incoming", "aria-labelledby": "mobile-title" }, head, nothing, preview, problem, who.head, empty, list);
  let busy = false;
  let shown = "";
  let shownShare: Share | null = null;

  const leave = () => {
    clearShare();
    deps.open(routeHref("floor"));
  };
  cancel.addEventListener("click", leave);

  const paintPreview = (share: Share) => {
    const text = draftOf(share);
    preview.replaceChildren(
      ...[
        h("p", { class: "mobile-incoming-title" }, shareTitle(share)),
        text === "" ? null : h("p", { class: "mobile-incoming-text" }, text),
        share.files.length === 0 ? null : h("ul", { class: "plain mobile-incoming-files" }, ...share.files.map((file) => h("li", {}, fileLine(file)))),
        ...share.refused.map((refusal) => h("p", { class: "hint", role: "status" }, refusalText(refusal))),
      ].filter((child) => child !== null),
    );
  };

  async function pick(personaId: string, share: Share) {
    if (busy) return;
    busy = true;
    problem.hidden = true;
    node.setAttribute("aria-busy", "true");
    const items: DropItem[] = [];
    const lost: string[] = [];
    for (const file of share.files) {
      try {
        const blob = await deps.fetchFile(file.id);
        items.push({ ...itemOfFile({ name: file.name, size: blob.size }, false), file: blob });
      } catch {
        lost.push(file.name);
      }
    }
    busy = false;
    node.removeAttribute("aria-busy");
    if (lost.length > 0) {
      problem.replaceChildren(alertBox("danger", "Could not read the shared files", `${lost.join(", ")} did not arrive. Share them again from the other app.`));
      problem.hidden = false;
      return;
    }
    if (items.length > 0) give(personaId, items);
    const draft = draftOf(share);
    if (draft !== "") drafts.set(personaId, joinDraft(drafts.get(personaId) ?? "", draft));
    clearShare();
    deps.open(routeHref("talk", personaId));
  }

  const rowOf = (row: PersonRow): HTMLLIElement => {
    const button = h(
      "button",
      { type: "button", class: "person-row", "data-id": row.id, "data-state": row.state, "aria-label": `Send to ${row.name}` },
      bust(row.look, "md", bustStateOf(row.state)),
      h("span", { class: "person-name" }, row.name),
      h("span", { class: "person-line" }, row.word),
    );
    button.addEventListener("click", () => {
      const current = pendingShare();
      if (current !== null) void pick(row.id, current);
    });
    return h("li", {}, button);
  };

  const render = () => {
    const share = pendingShare();
    const loaded = store.desk !== null;
    nothing.hidden = share !== null;
    preview.hidden = share === null;
    who.head.hidden = share === null || !sendable(share);
    if (share === null) {
      list.hidden = true;
      empty.hidden = true;
      return;
    }
    if (share !== shownShare) {
      shownShare = share;
      paintPreview(share);
    }
    const rows = loaded && sendable(share) ? rowsOf(floorViewOf(store, showPack, store.now())) : [];
    empty.hidden = !loaded || !sendable(share) || rows.length > 0;
    list.hidden = rows.length === 0;
    const signature = JSON.stringify(rows);
    if (signature === shown) return;
    shown = signature;
    list.replaceChildren(...rows.map(rowOf));
  };

  const unwatch = watchShare(render);
  render();
  return {
    node,
    render,
    stop: () => {
      unwatch();
    },
  };
}
