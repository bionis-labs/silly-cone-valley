import { fetchFootprint, messageOf, type Footprint } from "../api.ts";
import { bytes, dateTime } from "../format.ts";
import { h } from "../dom.ts";
import { workFoldersOf } from "../rootsmodel.ts";
import type { Store } from "../store.ts";
import { mountLogCheck } from "./logcheck.ts";
import { alertBox, pageHead, sectionHead, showHeadNumbers, skeleton } from "./ui.ts";

type Checked = Footprint["checked"][number];

function checkedBlock(item: Checked): HTMLElement {
  const facts = item.supported
    ? h(
        "p",
        { class: "row-meta" },
        `Found ${item.found} of ${item.expected} run ${item.expected === 1 ? "folder" : "folders"}, ${bytes(item.size_bytes)}`,
        item.last_write ? `, last written ${dateTime(item.last_write)}` : "",
      )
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
    h("p", { class: "row-meta" }, "Each project has a .scv folder: the worktrees tasks run in, files tasks share, and the copies a builder keeps before it changes a folder's files. In a repository, git ignores it. You can delete it when no task of the project is open."),
    h("ul", { class: "places" }, ...folders.map((folder) => h("li", { class: "place" }, h("p", { class: "mono path" }, folder.path), h("p", {}, folder.holds)))),
  );
}

export function mountFootprint(host: HTMLElement, store: Store): () => void {
  const body = h("div", { class: "footprint" });
  const problem = h("div", { hidden: true });
  const refresh = h("button", { type: "button" }, "Check again");
  const loading = skeleton(4, "Reading the footprint");
  const head = pageHead({ title: "Footprint", purpose: "Where this app and the claude command write on your computer, and what the app does not look at.", actions: [refresh] });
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
        h("p", { class: "row-meta" }, `${bytes(data.app_folder.size_bytes)}`, data.app_folder.last_write ? `, last written ${dateTime(data.app_folder.last_write)}` : ""),
      ),
      ...[workPanel(store)].filter((node) => node !== null),
      h("section", { class: "panel" }, sectionHead("Checked", { count: data.checked.length }).head, h("p", { class: "row-meta" }, "The only places outside its own folder that the app looks at, and what it found there."), h("ul", { class: "places" }, ...data.checked.map(checkedBlock))),
      h(
        "section",
        { class: "panel" },
        sectionHead("Not checked", { count: data.unchecked.length }).head,
        h("p", { class: "row-meta" }, "The app knows about these places and does not look at them."),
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
