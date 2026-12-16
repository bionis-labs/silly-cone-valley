import { h } from "../dom.ts";
import type { Store } from "../store.ts";
import { createLookEditor, ownerLook } from "./lookeditor.ts";
import { pageHead } from "./ui.ts";

export function mountFigure(host: HTMLElement, store: Store): () => void {
  let shown = JSON.stringify(store.ownerLook);
  const heading = h("h2", { id: "figure-look", tabindex: -1 }, "Look");
  const editor = createLookEditor(ownerLook(store.ownerLook), {
    onSaved: (look) => store.setOwnerLook(look),
    onEnded: (error) => {
      throw error;
    },
    afterSave: () => heading.focus({ preventScroll: true }),
  });
  host.append(
    pageHead({ title: "Your figure", purpose: "How you look at your desk on the Floor. Kept by the engine, for every window." }),
    h("section", { class: "panel settings-section profile-section", "aria-labelledby": "figure-look" }, heading, editor.node),
  );
  const stop = store.subscribe(() => {
    const now = JSON.stringify(store.ownerLook);
    if (now === shown) return;
    shown = now;
    editor.setSubject(ownerLook(store.ownerLook));
  });
  return () => {
    stop();
    editor.close();
  };
}
