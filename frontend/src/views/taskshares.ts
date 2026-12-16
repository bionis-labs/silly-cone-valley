import { h, keepFocus } from "../dom.ts";
import type { Store } from "../store.ts";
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
  let shown = "";

  function render() {
    const shares = store.sharesOfTask(taskId);
    node.hidden = shares.length === 0;
    viewer.sync();
    const key = JSON.stringify(shares);
    if (key === shown) return;
    shown = key;
    keepFocus(list, () =>
      list.replaceChildren(...shares.map((share) => h("li", { "data-share": share.id }, sharePill(share, store.nameOf(share.personaId), (opened) => viewer.open(opened, store.nameOf(opened.personaId)))))),
    );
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
