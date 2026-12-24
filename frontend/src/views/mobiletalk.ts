import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { cornerLink } from "./mobilecorner.ts";
import { createThreadPane } from "./threadpane.ts";
import { screenHead } from "./pagehead.ts";

export type MobileTalk = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileTalk(store: Store, personaId: string, at?: number): MobileTalk {
  const head = screenHead({
    title: store.nameOf(personaId),
    back: store.hostId() === personaId ? undefined : { to: "Floor", href: routeHref("floor") },
    action: cornerLink("profile", "Profile", routeHref("person", personaId)),
  });
  const heading = head.title;
  const gone = h("p", { class: "mobile-gone", hidden: true }, "That person is not on the floor any more.");
  const pane = createThreadPane(store, personaId, {
    composerId: "mobile-composer",
    render: () => render(),
    announceHolds: true,
    mobile: true,
    askHref: routeHref("inbox"),
    at,
  });
  const node = h("section", { class: "mobile-screen mobile-talk", "aria-labelledby": "mobile-title" }, head.node, pane.problem, gone, pane.node);

  function render() {
    heading.textContent = store.nameOf(personaId);
    gone.hidden = !pane.notFound;
    pane.node.hidden = pane.notFound;
    pane.paint();
  }

  return { node, render, stop: pane.close };
}
