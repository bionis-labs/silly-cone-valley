import { fetchFootprint, messageOf, type Footprint } from "../api.ts";
import { h } from "../dom.ts";
import type { Store } from "../store.ts";
import { mountLogCheck } from "./logcheck.ts";
import { footprintSections } from "./footprintbody.ts";
import { alertBox, pageHead, showHeadNumbers, skeleton } from "./ui.ts";

export function mountFootprint(host: HTMLElement, store: Store): () => void {
  const body = h("div", { class: "footprint" });
  const problem = h("div", { hidden: true });
  const refresh = h("button", { type: "button" }, "Check again");
  const loading = skeleton(4, "Reading the footprint");
  const head = pageHead({ title: "Footprint", actions: [refresh] });
  const logCheck = mountLogCheck();
  host.append(head, problem, loading, body, logCheck.node);
  let closed = false;

  async function load() {
    refresh.disabled = true;
    problem.hidden = true;
    try {
      const data = await fetchFootprint();
      if (!closed) render(data);
    } catch (error) {
      problem.replaceChildren(alertBox("danger", "Could not read the footprint", messageOf(error)));
      problem.hidden = false;
    } finally {
      loading.hidden = true;
      refresh.disabled = false;
    }
  }

  function render(data: Footprint) {
    showHeadNumbers(head, [{ label: "Places checked", value: data.checked.filter((item) => item.supported).length }, { label: "Places not checked", value: data.unchecked.length }]);
    body.replaceChildren(...footprintSections(data, store));
  }

  refresh.addEventListener("click", () => void load());
  void load();
  return () => {
    closed = true;
    logCheck.close();
  };
}
