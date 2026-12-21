import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { cornerLink } from "./mobilecorner.ts";
import { createThreadPane } from "./threadpane.ts";

export type MobileTalk = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileTalk(store: Store, personaId: string): MobileTalk {
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, store.nameOf(personaId));
  const back = h("a", { class: "mobile-back", href: routeHref("floor") }, "Back to Floor");
  const gone = h("p", { class: "mobile-gone", hidden: true }, "That person is not on the floor any more.");
  const pane = createThreadPane(store, personaId, {
    composerId: "mobile-composer",
    render: () => render(),
    announceHolds: true,
    mobile: true,
    askHref: routeHref("inbox"),
  });
  const node = h("section", { class: "mobile-screen mobile-talk", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, ...(store.hostId() === personaId ? [] : [back]), h("div", { class: "mobile-talk-line" }, heading, cornerLink("profile", "Profile", routeHref("person", personaId)))), pane.problem, gone, pane.node);

  function render() {
    heading.textContent = store.nameOf(personaId);
    gone.hidden = !pane.notFound;
    pane.node.hidden = pane.notFound;
    pane.paint();
  }

  return { node, render, stop: pane.close };
}
