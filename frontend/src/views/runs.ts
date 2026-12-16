import type { Run } from "../api.ts";
import { renderRuntimeBanner } from "./runtime.ts";
import { renderLane } from "./lane.ts";
import { chip, h, keepFocus } from "../dom.ts";
import { isActive, sessionText, stateLabel } from "../format.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { emptyState, pageHead, showHeadNumbers, skeleton } from "./ui.ts";

const OLDER_PAGE = 50;

const order: Record<string, number> = { live: 1, starting: 1, resuming: 1, interrupted: 2, hibernated: 2, ended: 3 };

function sorted(runs: Run[]): Run[] {
  return [...runs].sort((a, b) => Number(b.waiting) - Number(a.waiting) || (order[a.state] ?? 3) - (order[b.state] ?? 3));
}

function rowsOf(store: Store): Run[] {
  const onDesk = new Set(store.runs.map((run) => run.id));
  return [...sorted(store.runs), ...(store.runHistory?.runs ?? []).filter((run) => !onDesk.has(run.id))];
}

function runRow(run: Run, store: Store): HTMLElement {
  const chips: HTMLElement[] = [chip(stateLabel(run.state), run.state)];
  if (run.waiting) chips.push(chip("Needs you", "signal"));
  return h(
    "li",
    { class: "row" },
    h("a", { class: "row-title", href: hrefOf.run(run.id), "data-persona-id": run.persona_id }, store.nameOf(run.persona_id)),
    h("span", { class: "chips" }, ...chips),
    h("span", { class: "row-meta" }, `${run.turns} ${run.turns === 1 ? "turn" : "turns"}, ${run.model}. ${sessionText(run)}`),
  );
}

export function mountRuns(host: HTMLElement, store: Store): () => void {
  let shownRows = "";
  const claude = h("div", { class: "banner", hidden: true, "data-notice": "claude" });
  const lane = h("div", { class: "banner", hidden: true, "data-notice": "lane" });
  const head = pageHead({ title: "Activity", purpose: "Every process the engine started, whichever conversation it belongs to. To talk to someone, open them in the team.", numbers: [] });
  const heading = head.querySelector<HTMLElement>("h1")!;
  const loading = skeleton(4, "Loading runs");
  const list = h("ul", { class: "rows runs-list", "aria-label": "Runs", "data-arrivals": "runs" });
  const empty = emptyState({ icon: "activity", title: "No runs yet", body: "When someone answers a message or works on a task, the run appears here.", action: h("a", { class: "link-button", href: hrefOf.team }, "Open the team") });
  const older = h("button", { type: "button", class: "older-button" }, `Show up to ${OLDER_PAGE} older runs`);
  const olderRow = h("li", { class: "row older-row", hidden: true }, older);
  older.addEventListener("click", () => void store.loadRunHistory(true));
  let shownLive: string | null = null;

  function render() {
    renderRuntimeBanner(claude, store, store.bannerRuntime, () => heading.focus());
    renderLane(lane, store);
    const shown = rowsOf(store);
    const rows = JSON.stringify(shown.map((run) => [run.id, run.persona_id, run.state, run.waiting, run.turns, run.model, store.nameOf(run.persona_id)]));
    if (rows !== shownRows) {
      shownRows = rows;
      keepFocus(list, () => list.replaceChildren(...shown.map((run) => runRow(run, store)), olderRow));
    }
    const read = store.desk !== null && store.runHistory !== null;
    loading.hidden = read;
    empty.hidden = shown.length > 0 || !read;
    list.hidden = shown.length === 0;
    olderRow.hidden = !(store.runHistory?.more ?? false);
    showHeadNumbers(head, [{ label: "Live", value: store.runs.filter(isActive).length }, { label: "Need you", value: store.runs.filter((run) => run.waiting).length }]);
    const liveNow = store.runs.map((run) => run.id).join(",");
    if (liveNow !== shownLive && !store.historyBusy) {
      shownLive = liveNow;
      void store.loadRunHistory();
    }
  }

  host.append(head, claude, lane, loading, empty, list);
  render();
  return store.subscribe(render);
}
