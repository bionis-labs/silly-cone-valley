import { saveShareFile } from "../api.ts";
import { h, keepFocus, swapChildren } from "../dom.ts";
import type { Store } from "../store.ts";
import { keepSliders } from "./beforeafter.ts";
import { openerOf, sharePill } from "./sharepill.ts";
import { createShareViewer } from "./shareviewer.ts";

export type TaskShares = { node: HTMLElement; close(): void };

export const sharedTitle = "Shared with you";

export function createTaskShares(store: Store, taskId: string): TaskShares {
  const list = h("ul", { class: "share-list", "aria-label": sharedTitle });
  const viewer = createShareViewer(store, {
    findOpener: (id) => openerOf(list, id),
    shown: () => undefined,
  });
  const node = h("section", { class: "panel task-shares", "aria-labelledby": "task-shares-title", hidden: true }, h("h2", { id: "task-shares-title" }, sharedTitle), list, viewer.element);
  const sliders = keepSliders((share) => ({ save: (file) => saveShareFile(share.id, file.n) }));
  let shown = "";

  function render() {
    const shares = store.sharesOfTask(taskId);
    node.hidden = shares.length === 0;
    viewer.sync();
    const key = JSON.stringify(shares);
    if (key === shown) return;
    shown = key;
    const lines = shares.map((share) => {
      const who = store.nameOf(share.personaId);
      return sliders.line(share, who, { class: "share-line", "data-share": share.id }, () => [sharePill(share, who, (opened) => viewer.open(opened, store.nameOf(opened.personaId)))]);
    });
    keepFocus(list, () => swapChildren(list, lines));
  }

  const stop = store.subscribe(render);
  render();
  return {
    node,
    close() {
      stop();
      viewer.close();
    },
  };
}
