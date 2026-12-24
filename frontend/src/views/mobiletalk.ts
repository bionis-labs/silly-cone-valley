import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { createAwayNote } from "./awaynote.ts";
import { cornerLink } from "./mobilecorner.ts";
import { lastSearchHref } from "./search.ts";
import { createThreadPane } from "./threadpane.ts";
import { screenHead } from "./pagehead.ts";

export type MobileTalk = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileTalk(store: Store, personaId: string, at?: number): MobileTalk {
  const profile = cornerLink("profile", "Profile", routeHref("person", personaId));
  const floor = store.hostId() === personaId ? undefined : { to: "Floor", href: routeHref("floor") };
  const head = screenHead({
    title: store.nameOf(personaId),
    back: at === undefined ? floor : { to: "Search", href: lastSearchHref(store) },
    action: profile,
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
  const away = createAwayNote(store, personaId, () => heading.focus({ preventScroll: true }));
  const node = h("section", { class: "mobile-screen mobile-talk", "aria-labelledby": "mobile-title" }, head.node, away.node, pane.problem, gone, pane.node);

  function render() {
    heading.textContent = store.nameOf(personaId);
    pane.composer.form.hidden = profile.hidden = away.render();
    gone.hidden = !pane.notFound;
    pane.node.hidden = pane.notFound;
    pane.paint();
  }

  return { node, render, stop: pane.close };
}
