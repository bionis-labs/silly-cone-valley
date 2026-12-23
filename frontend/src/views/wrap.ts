import { bdi, chip, h } from "../dom.ts";
import { bustUrl, personaBust } from "../bust.ts";
import { fetchWrap, messageOf } from "../api.ts";
import { lookOfPersona, showPack } from "../pack.ts";
import { hrefOf } from "../router.ts";
import { Latest } from "../snapshot.ts";
import type { Store } from "../store.ts";
import { tabTitle } from "../format.ts";
import {
  barsOf, biggestOf, busiestLine, endingLabel, fileNameOf, headNumbers, isQuiet, longestLabel, longestLine, pageHtml, parseWrap, quietText, reviewerLine, roomsSummary, roomTitle, shipmentLine, tokensFrom, triggerLabel, weekTitle, type Wrap,
} from "../wrapmodel.ts";
import { pageHead } from "./pagehead.ts";
import { alertBox, emptyState, sectionHead, skeleton, toast } from "./ui.ts";

export type WrapEnv = {
  save: (fileName: string, html: string) => void;
  token: (name: string) => string;
  face: (look: ReturnType<typeof lookOfPersona>) => string | null;
};

export function browserWrapEnv(): WrapEnv {
  return {
    save(fileName, html) {
      const url = URL.createObjectURL(new Blob([html], { type: "text/html" }));
      const link = h("a", { href: url, download: fileName });
      document.body.append(link);
      link.click();
      link.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    },
    token: (name) => getComputedStyle(document.documentElement).getPropertyValue(name),
    face: (look) => bustUrl(look, "md"),
  };
}

function leaderRow(store: Store, ids: string[], line: string): HTMLElement {
  return h("li", { class: "wrap-person" }, ...ids.map((id) => h("a", { href: hrefOf.persona(id), tabindex: -1, "aria-hidden": "true" }, personaBust(store.bustOf(id), "md", "idle"))), h("p", { class: "wrap-person-line" }, line));
}

function barStrip(wrap: Wrap): HTMLElement {
  const bars = barsOf(wrap.days);
  return h(
    "ul",
    { class: "wrap-bars", "aria-label": "Task runs started, by day" },
    ...bars.map((bar) => {
      const fill = h("span", { class: "wrap-bar-fill" });
      fill.style.height = `${bar.percent}%`;
      return h(
        "li",
        { class: "wrap-bar", "data-empty": bar.value === 0 ? "true" : undefined },
        h("span", { class: "visually-hidden" }, bar.spoken),
        h("span", { class: "wrap-bar-column", "aria-hidden": "true" }, fill),
        h("span", { class: "wrap-bar-value", "aria-hidden": "true" }, String(bar.value)),
        h("span", { class: "wrap-bar-day", "aria-hidden": "true" }, bar.label),
      );
    }),
  );
}

function shippedSection(wrap: Wrap): HTMLElement[] {
  if (wrap.shipments.length === 0) return [];
  const biggest = biggestOf(wrap);
  return [
    sectionHead("Shipped", { id: "wrap-shipped", count: wrap.shipments.length }).head,
    h(
      "ul",
      { class: "rows", "aria-labelledby": "wrap-shipped" },
      ...wrap.shipments.map((shipment) =>
        h("li", { class: "row" }, h("a", { class: "row-title", href: hrefOf.goal(shipment.goal) }, bdi(shipmentLine(shipment))), shipment === biggest && wrap.shipments.length > 1 ? chip("Biggest", "working") : null),
      ),
    ),
  ];
}

function peopleSection(wrap: Wrap, store: Store): HTMLElement[] {
  const busy = busiestLine(wrap.busiest, store.nameOf.bind(store));
  const review = reviewerLine(wrap.reviewers, store.nameOf.bind(store));
  if (busy === null && review === null) return [];
  return [
    sectionHead("People").head,
    h("ul", { class: "wrap-people" }, busy === null ? null : leaderRow(store, wrap.busiest.personas, busy), review === null ? null : leaderRow(store, wrap.reviewers.personas, review)),
  ];
}

function roomsSection(wrap: Wrap, store: Store): HTMLElement[] {
  if (wrap.rooms.length === 0) return [];
  return [
    sectionHead("War rooms", { id: "wrap-rooms", count: wrap.rooms.length }).head,
    h("p", { class: "hint" }, roomsSummary(wrap.rooms)),
    h(
      "ul",
      { class: "rows", "aria-labelledby": "wrap-rooms" },
      ...wrap.rooms.map((room) =>
        h(
          "li",
          { class: "row wrap-room" },
          h("a", { class: "row-title", href: hrefOf.room(room.id), title: roomTitle(room) }, bdi(roomTitle(room))),
          h("span", { class: "row-meta" }, `${triggerLabel(room.kind)}, ${room.parties.map((id) => store.nameOf(id)).join(" and ")}`),
          chip(endingLabel(room.ending), room.ending === "escalated" ? "signal" : room.ending === "open" ? "idle" : "done"),
        ),
      ),
    ),
  ];
}

function decisionsSection(wrap: Wrap): HTMLElement[] {
  if (wrap.decisions.length === 0) return [];
  return [
    sectionHead("Decisions", { id: "wrap-decisions", count: wrap.decisions.length }).head,
    h("ul", { class: "rows", "aria-labelledby": "wrap-decisions" }, ...wrap.decisions.map((decision) => h("li", { class: "row" }, h("a", { class: "row-title", href: hrefOf.record(decision.id) }, bdi(decision.title))))),
  ];
}

function blueSection(wrap: Wrap, store: Store): HTMLElement[] {
  if (wrap.longest === null) return [];
  return [sectionHead("Always Blue").head, h("p", { class: "wrap-blue" }, h("strong", {}, longestLabel(wrap.longest)), h("span", { class: "row-meta" }, longestLine(wrap.longest, store.nameOf.bind(store))))];
}

export function mountWrap(host: HTMLElement, store: Store, week: string, env: WrapEnv = browserWrapEnv()): () => void {
  const save = h("button", { type: "button", id: "wrap-save", disabled: true }, "Save as page");
  const head = pageHead({ title: "Weekly wrap", purpose: null, numbers: ["Goals shipped", "Tasks verified", "War rooms"], actions: [save] });
  const { purpose } = head;
  const previous = h("a", { class: "link-button quiet", id: "wrap-previous", href: hrefOf.wrap(week) }, "Previous week");
  const next = h("a", { class: "link-button quiet", id: "wrap-next", href: hrefOf.wrap(week), hidden: true }, "Next week");
  const weeks = h("nav", { class: "wrap-weeks", "aria-label": "Week", hidden: true }, previous, next);
  const loading = skeleton(4, "Reading the week");
  const problem = h("div", { hidden: true });
  const content = h("div", { class: "wrap-content" });
  host.append(...head.nodes, weeks, loading, problem, content);
  const latest = new Latest();
  let current: Wrap | null = null;
  let closed = false;

  function show(wrap: Wrap) {
    current = wrap;
    document.title = tabTitle(`Weekly wrap, ${weekTitle(wrap)}`);
    purpose.textContent = weekTitle(wrap);
    head.showNumbers(headNumbers(wrap));
    previous.setAttribute("href", hrefOf.wrap(wrap.previous));
    next.setAttribute("href", hrefOf.wrap(wrap.next));
    next.hidden = wrap.next === "";
    weeks.hidden = false;
    save.disabled = false;
    const quiet = isQuiet(wrap);
    content.replaceChildren(
      ...(wrap.partial ? [alertBox("warning", "Only part of this week was read", "The event log took too long to read, so these counts may be low.")] : []),
      ...(quiet
        ? [emptyState({ icon: "records", title: "A quiet week", body: quietText(wrap) })]
        : [sectionHead("Task runs started, by day", { id: "wrap-days" }).head, barStrip(wrap), ...shippedSection(wrap), ...peopleSection(wrap, store), ...roomsSection(wrap, store), ...decisionsSection(wrap)]),
      ...blueSection(wrap, store),
    );
  }

  async function load() {
    const ticket = latest.begin();
    loading.hidden = false;
    problem.hidden = true;
    try {
      const wrap = parseWrap(await fetchWrap(week));
      if (closed || !latest.accept(ticket)) return;
      loading.hidden = true;
      if (wrap === null) throw new Error("unreadable");
      show(wrap);
    } catch (error) {
      if (closed || !latest.isCurrent(ticket)) return;
      loading.hidden = true;
      const retry = h("button", { type: "button" }, "Try again");
      retry.addEventListener("click", () => void load());
      problem.replaceChildren(alertBox("danger", "The week could not be read", error instanceof Error && error.message === "unreadable" ? "The engine sent something this page does not understand." : messageOf(error), retry));
      problem.hidden = false;
    }
  }

  save.addEventListener("click", () => {
    if (current === null) return;
    const wrap = current;
    const html = pageHtml(wrap, {
      nameOf: (id) => store.nameOf(id),
      bustOf: (id) => env.face(lookOfPersona(showPack, store.bustOf(id))),
      tokens: tokensFrom(env.token),
    });
    env.save(fileNameOf(wrap), html);
    toast(`Saved ${fileNameOf(wrap)}.`, { tone: "done" });
  });

  void load();
  return () => {
    closed = true;
  };
}
