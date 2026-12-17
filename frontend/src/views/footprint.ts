import { fetchFootprint, messageOf, type Footprint } from "../api.ts";
import { bytes, dateTime } from "../format.ts";
import { h } from "../dom.ts";
import { workFoldersOf } from "../rootsmodel.ts";
import type { Store } from "../store.ts";
import { mountLogCheck } from "./logcheck.ts";
import { alertBox, pageHead, sectionHead, showHeadNumbers, skeleton } from "./ui.ts";

type Checked = Footprint["checked"][number];

type FactItem = { label: string; value: string };

function factList(items: readonly FactItem[]): HTMLElement {
  return h("dl", { class: "facts place-facts" }, ...items.map((item) => h("div", {}, h("dt", {}, item.label), h("dd", { class: "mono" }, item.value))));
}

function writtenFact(lastWrite: string | null): FactItem[] {
  return lastWrite ? [{ label: "Last written", value: dateTime(lastWrite) }] : [];
}

function checkedBlock(item: Checked): HTMLElement {
  const facts = item.supported
    ? factList([{ label: item.expected === 1 ? "Run folder found" : "Run folders found", value: `${item.found} of ${item.expected}` }, { label: "Size", value: bytes(item.size_bytes) }, ...writtenFact(item.last_write)])
    : h("p", { class: "row-meta" }, "Not checked on this system.");
  return h("li", { class: "place" }, h("h3", {}, item.title), h("p", {}, item.reason), item.supported ? h("p", { class: "mono path" }, item.base) : null, facts);
}

function workPanel(store: Store): HTMLElement | null {
  const folders = workFoldersOf(store.board?.projects ?? []);
  if (folders.length === 0) return null;
  return h(
    "section",
    { class: "panel" },
    sectionHead("In your projects", { count: folders.length }).head,
    h("p", { class: "row-meta" }, "Delete a .scv folder only when no task of its project is open."),
    h("ul", { class: "places" }, ...folders.map((folder) => h("li", { class: "place" }, h("p", { class: "mono path" }, folder.path), h("p", {}, folder.holds)))),
  );
}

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
    body.replaceChildren(
      h(
        "section",
        { class: "panel" },
        sectionHead("This app's folder").head,
        h("p", { class: "mono path" }, data.app_folder.path),
        factList([{ label: "Size", value: bytes(data.app_folder.size_bytes) }, ...writtenFact(data.app_folder.last_write)]),
      ),
      ...[workPanel(store)].filter((node) => node !== null),
      h("section", { class: "panel" }, sectionHead("Checked", { count: data.checked.length }).head, h("ul", { class: "places" }, ...data.checked.map(checkedBlock))),
      h(
        "section",
        { class: "panel" },
        sectionHead("Not checked", { count: data.unchecked.length }).head,
        h("ul", { class: "places" }, ...data.unchecked.map((u) => h("li", { class: "place" }, h("p", { class: "mono path" }, u.path), h("p", {}, u.reason)))),
      ),
    );
  }

  refresh.addEventListener("click", () => void load());
  void load();
  return () => {
    closed = true;
    logCheck.close();
  };
}
