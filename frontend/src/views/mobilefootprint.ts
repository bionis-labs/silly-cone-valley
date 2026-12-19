import { fetchFootprint, messageOf, type Footprint } from "../api.ts";
import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { footprintSections } from "./footprintbody.ts";
import { mountLogCheck } from "./logcheck.ts";
import { alertBox, skeleton } from "./ui.ts";

export type MobileFootprint = { node: HTMLElement; render: () => void; stop: () => void };

export function createMobileFootprint(store: Store, load: () => Promise<Footprint> = fetchFootprint): MobileFootprint {
  const back = h("a", { class: "mobile-back", href: routeHref("more") }, "Back to More");
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Footprint");
  const refresh = h("button", { type: "button", id: "mobile-footprint-refresh" }, "Check again") as HTMLButtonElement;
  const loading = skeleton(4, "Reading the footprint");
  const problem = h("div", { hidden: true });
  const facts = h("dl", { class: "mobile-facts", hidden: true });
  const body = h("div", { class: "footprint" });
  const logCheck = mountLogCheck();
  const node = h("section", { class: "mobile-screen mobile-work", "aria-labelledby": "mobile-title" }, h("div", { class: "mobile-talk-head" }, back, heading), refresh, problem, loading, facts, body, logCheck.node);
  let closed = false;
  let data: Footprint | null = null;

  async function ask() {
    refresh.disabled = true;
    problem.hidden = true;
    try {
      const next = await load();
      if (closed) return;
      data = next;
      paint();
    } catch (error) {
      if (closed) return;
      problem.replaceChildren(alertBox("danger", "Could not read the footprint", messageOf(error)));
      problem.hidden = false;
    } finally {
      loading.hidden = true;
      refresh.disabled = false;
    }
  }

  function paint() {
    if (data === null) return;
    facts.hidden = false;
    facts.replaceChildren(
      h("dt", {}, "Places checked"),
      h("dd", {}, String(data.checked.filter((item) => item.supported).length)),
      h("dt", {}, "Places not checked"),
      h("dd", {}, String(data.unchecked.length)),
    );
    body.replaceChildren(...footprintSections(data, store));
  }

  refresh.addEventListener("click", () => void ask());
  void ask();

  return {
    node,
    render: paint,
    stop() {
      closed = true;
      logCheck.close();
    },
  };
}
