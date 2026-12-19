import { h } from "../dom.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { createRoomForm } from "./roomform.ts";
import { pageHead } from "./ui.ts";

export function mountRoomNew(host: HTMLElement, store: Store, personaId: string): () => void {
  let closed = false;
  const { form, fill } = createRoomForm(store, {
    personaId,
    onOpened: (room) => {
      if (!closed) window.location.hash = hrefOf.room(room.id);
    },
    onCancel: () => {
      window.location.hash = hrefOf.floor;
    },
  });
  host.append(h("p", { class: "crumb" }, h("a", { href: hrefOf.inbox }, "Inbox")), pageHead({ title: "Open a war room" }), form);
  const stop = store.subscribe(fill);
  return () => {
    closed = true;
    stop();
  };
}
