import type { Run } from "../api.ts";
import { renderRuntimeBanner } from "./runtime.ts";
import { renderLane } from "./lane.ts";
import { chip, h, keepFocus } from "../dom.ts";
import { dateTime, isActive, outcomeLabel, sessionText, stateLabel } from "../format.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { pageHead } from "./pagehead.ts";
import { emptyState, skeleton } from "./ui.ts";

const OLDER_PAGE = 50;

const order: Record<string, number> = { live: 1, starting: 1, resuming: 1, interrupted: 2, hibernated: 2, ended: 3 };

function sorted(runs: Run[]): Run[] {
  return [...runs].sort((a, b) => Number(b.waiting) - Number(a.waiting) || (order[a.state] ?? 3) - (order[b.state] ?? 3));
}

function rowsOf(store: Store): Run[] {
  const onDesk = new Set(store.runs.map((run) => run.id));
  return [...sorted(store.runs), ...(store.runHistory?.runs ?? []).filter((run) => !onDesk.has(run.id))];
}

const outcomeTone: Record<string, string> = { handed_in: "ok", completed: "ok", start_failed: "danger", auth_failed: "danger", crashed: "danger" };

function sessionNodes(run: Run): (Node | string)[] {
  const short = run.session.slice(0, 8);
  const text = sessionText(run);
  const [lead, tail] = short === "" ? [text] : text.split(short);
  return tail === undefined ? [lead] : [lead, h("code", { class: "mono" }, short), tail];
}

function metaLine(run: Run): HTMLElement {
  const parts: (Node | string)[][] = [[`${run.turns} ${run.turns === 1 ? "turn" : "turns"}`], [h("code", { class: "mono" }, run.model)], sessionNodes(run)];
  if (run.ended_at !== "") parts.push([`Ended ${dateTime(run.ended_at)}`]);
  if (run.started_at !== "") parts.unshift([`Started ${dateTime(run.started_at)}`]);
  if (run.state === "ended" && run.ended_as !== "") parts.unshift([outcomeLabel(run.ended_as)]);
  return h("span", { class: "row-meta run-meta" }, ...parts.map((part) => h("span", {}, ...part)));
}

function runRow(run: Run, store: Store): HTMLElement {
  const chips: HTMLElement[] = [chip(stateLabel(run.state), run.state === "ended" ? (outcomeTone[run.ended_as] ?? run.state) : run.state)];
  if (run.waiting) chips.push(chip("Needs you", "signal"));
  return h(
    "li",
    { class: "row" },
    h("a", { class: "row-title", href: hrefOf.run(run.id), "data-persona-id": run.persona_id }, store.nameOf(run.persona_id)),
    h("span", { class: "chips" }, ...chips),
    metaLine(run),
  );
}

export function mountRuns(host: HTMLElement, store: Store): () => void {
  let shownRows = "";
  const claude = h("div", { class: "banner", hidden: true, "data-notice": "claude" });
  const lane = h("div", { class: "banner", hidden: true, "data-notice": "lane" });
  const head = pageHead({ title: "Activity", numbers: ["Live", "Need you"] });
  const heading = head.title;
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
    const rows = JSON.stringify(shown.map((run) => [run.id, run.persona_id, run.state, run.waiting, run.turns, run.model, run.ended_as, run.session, run.resumes_session, store.nameOf(run.persona_id)]));
    if (rows !== shownRows) {
      shownRows = rows;
      keepFocus(list, () => list.replaceChildren(...shown.map((run) => runRow(run, store)), olderRow));
    }
    const read = store.desk !== null && store.runHistory !== null;
    loading.hidden = read;
    empty.hidden = shown.length > 0 || !read;
    list.hidden = shown.length === 0;
    olderRow.hidden = !(store.runHistory?.more ?? false);
    head.showNumbers([{ label: "Live", value: store.runs.filter(isActive).length }, { label: "Need you", value: store.runs.filter((run) => run.waiting).length }]);
    const liveNow = store.runs.map((run) => run.id).join(",");
    if (liveNow !== shownLive && !store.historyBusy) {
      shownLive = liveNow;
      void store.loadRunHistory();
    }
  }

  host.append(...head.nodes, claude, lane, loading, empty, list);
  render();
  return store.subscribe(render);
}
