import { fetchRecord, fetchRecords, fetchWrap, messageOf, writeStandup } from "../api.ts";
import { BRIEF_SECTIONS, dayLabel, digestOf, digestRows, greetingAt, moreText, needsLine, type DigestRow } from "../briefmodel.ts";
import { h } from "../dom.ts";
import { routeHref } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { headNumbers, parseWrap, weekTitle, type Wrap } from "../wrapmodel.ts";
import { alertBox, emptyState, sectionHead, skeleton } from "./ui.ts";

export type LatestStandup = { id: string; title: string; body: string };

export type BriefLoaders = {
  standup: () => Promise<LatestStandup | null>;
  wrap: () => Promise<Wrap | null>;
  write: () => Promise<{ record_id: string }>;
};

export type MobileBrief = { node: HTMLElement; render: () => void; stop: () => void };

export const realBriefLoaders: BriefLoaders = {
  async standup() {
    const listing = await fetchRecords("?type=standup");
    const newest = listing.records.filter((entry) => entry.readable).sort((a, b) => b.created.localeCompare(a.created))[0];
    if (newest === undefined) return null;
    const detail = await fetchRecord(newest.id);
    return { id: newest.id, title: newest.title, body: detail.body };
  },
  async wrap() {
    return parseWrap(await fetchWrap(""));
  },
  write: () => writeStandup(),
};

export function createMobileBrief(store: Store, loaders: BriefLoaders = realBriefLoaders): MobileBrief {
  const back = h("a", { class: "mobile-back", href: routeHref("more") }, "Back to More");
  const heading = h("h1", { id: "mobile-title", tabindex: -1 }, "Morning brief");
  const today = h("p", { class: "hint" });
  const lede = h("blockquote", { class: "mobile-lede", hidden: true });
  const loading = skeleton(4, "Reading the brief");
  const problem = h("div", { hidden: true });
  const needsHead = sectionHead("Needs you");
  const needs = h("p", { class: "mobile-needs" });
  const inbox = h("a", { class: "link-button", href: routeHref("inbox") }, "Open Inbox");
  const standupBody = h("div", { class: "mobile-brief-standup" });
  const weekHead = sectionHead("This week");
  const weekFacts = h("dl", { class: "mobile-facts" });
  const weekProblem = h("p", { class: "hint", hidden: true });
  const week = h("div", { hidden: true }, weekHead.head, weekFacts, weekProblem);
  const head = h("div", { class: "mobile-talk-head" }, back, heading);
  const node = h("section", { class: "mobile-screen mobile-work", "aria-labelledby": "mobile-title" }, head, today, lede, problem, loading, needsHead.head, needs, inbox, standupBody, week);
  let closed = false;
  let latest: LatestStandup | null = null;
  let settled = false;

  const paintNeeds = () => {
    const count = store.attentionCount;
    needs.textContent = needsLine(count);
    inbox.hidden = count === 0;
    today.textContent = `${greetingAt(new Date(store.now()).getHours())}, ${dayLabel(store.now())}.`;
  };

  const rowNode = (row: DigestRow): HTMLElement => {
    const parts = sectionHead(row.title, { count: row.count, level: "h3" });
    const lines = row.lines.map((line) => h("li", { class: "mobile-brief-line" }, line));
    const more = row.more > 0 ? h("li", { class: "mobile-brief-line hint" }, moreText(row.more)) : null;
    return h("section", { class: "mobile-brief-row" }, parts.head, row.count === 0 ? h("p", { class: "hint" }, "Nothing.") : h("ul", { class: "mobile-brief-lines" }, ...lines, more));
  };

  const paintStandup = () => {
    if (!settled) return;
    if (latest === null) {
      const write = h("button", { type: "button", class: "primary", id: "brief-write" }, "Write the standup") as HTMLButtonElement;
      write.disabled = !store.can("standup.write");
      write.addEventListener("click", () => void writeNow(write));
      standupBody.replaceChildren(emptyState({ icon: "records", title: "No standup yet.", body: "Today's has not been written.", action: write }));
      lede.hidden = true;
      return;
    }
    const digest = digestOf(latest.body);
    lede.hidden = digest.lede === null;
    lede.textContent = digest.lede ?? "";
    const link = h("a", { class: "work-row", href: routeHref("record", latest.id) }, h("span", { class: "work-title" }, latest.title), h("span", { class: "work-line" }, "Read the standup"));
    standupBody.replaceChildren(sectionHead("Since the last standup").head, ...digestRows(digest, BRIEF_SECTIONS).map(rowNode), link);
  };

  const paintWeek = (wrap: Wrap | null) => {
    week.hidden = false;
    weekProblem.hidden = wrap !== null;
    weekFacts.hidden = wrap === null;
    if (wrap === null) {
      weekProblem.textContent = "The week could not be read.";
      return;
    }
    weekHead.heading.textContent = weekTitle(wrap);
    weekFacts.replaceChildren(...headNumbers(wrap).flatMap((number) => [h("dt", {}, number.label), h("dd", {}, String(number.value))]));
  };

  async function writeNow(button: HTMLButtonElement) {
    button.disabled = true;
    button.textContent = "Writing the standup…";
    try {
      await loaders.write();
      if (!closed) await loadStandup();
    } catch (error) {
      if (closed) return;
      button.disabled = false;
      button.textContent = "Write the standup";
      problem.replaceChildren(alertBox("danger", "Could not write the standup", messageOf(error)));
      problem.hidden = false;
    }
  }

  async function loadStandup() {
    try {
      const next = await loaders.standup();
      if (closed) return;
      latest = next;
      problem.hidden = true;
    } catch (error) {
      if (closed) return;
      problem.replaceChildren(alertBox("danger", "Could not read the standup", messageOf(error)));
      problem.hidden = false;
    }
    settled = true;
    loading.hidden = true;
    paintStandup();
  }

  async function loadWrap() {
    try {
      const next = await loaders.wrap();
      if (!closed) paintWeek(next);
    } catch {
      if (!closed) paintWeek(null);
    }
  }

  paintNeeds();
  void loadStandup();
  void loadWrap();

  return {
    node,
    render() {
      paintNeeds();
    },
    stop() {
      closed = true;
    },
  };
}
