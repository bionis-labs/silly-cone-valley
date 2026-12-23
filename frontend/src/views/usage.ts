import { h } from "../dom.ts";
import { hrefOf } from "../router.ts";
import { noRoomsUsageText, roomsUsageFacts } from "../roommodel.ts";
import type { Store } from "../store.ts";
import { highestShare, metersOf, usageColumns, usageRowOf, type Meter } from "../usagemodel.ts";
import { renderLane } from "./lane.ts";
import { pageHead } from "./pagehead.ts";
import { emptyState, pixelIcon, sectionHead, skeleton, titleWithCount } from "./ui.ts";

function meterNode(meter: Meter): HTMLElement {
  const fill = meter.known ? h("span", { class: "meter-fill" }) : null;
  fill?.style.setProperty("--share", String(Math.round(meter.fraction * 100)));
  return h(
    "li",
    { class: "meter", "data-level": meter.level },
    h("p", { class: "meter-name" }, meter.label),
    h("p", { class: "meter-share" }, meter.cue === "" ? null : pixelIcon("alert"), meter.share),
    h("div", { class: "meter-bar", role: "img", "aria-label": meter.words }, fill),
    h("p", { class: "row-meta meter-reset" }, meter.cue === "" ? meter.reset : `${meter.cue}. ${meter.reset}`),
  );
}

export function mountUsage(host: HTMLElement, store: Store): () => void {
  const head = pageHead({ title: "Usage", numbers: ["Highest window, % used", "Limits hit"] });
  const lane = h("div", { class: "banner", hidden: true });
  const loading = skeleton(3, "Loading usage");
  const windowsHead = sectionHead("Windows");
  const meters = h("ul", { class: "meters", "aria-label": "Usage windows" });
  const noWindows = emptyState({ icon: "usage", title: "No window reported yet", body: "The engine asks the Claude CLI every few minutes. A window appears here when it answers.", action: h("a", { class: "link-button", href: hrefOf.team }, "Open the team") });
  const summary = h("p", { class: "hint" });
  const personasHead = sectionHead("By persona");
  const personas = h("table", { class: "table stack-table" });
  const personasBox = h("div", { class: "table-box" }, personas);
  const roomsHead = sectionHead("War rooms");
  const rooms = h("div", { id: "usage-rooms" });
  const body = [windowsHead.head, meters, noWindows, summary, personasHead.head, personasBox, roomsHead.head, rooms];
  for (const node of body) node.hidden = true;
  let shownMeters = "";

  function render() {
    renderLane(lane, store);
    const usage = store.usage;
    if (!usage) return;
    loading.hidden = true;
    const shown = metersOf(usage, Date.now());
    const signature = JSON.stringify(shown);
    if (signature !== shownMeters) {
      shownMeters = signature;
      meters.replaceChildren(...shown.map(meterNode));
    }
    titleWithCount(windowsHead.heading, "Windows", shown.length);
    meters.hidden = shown.length === 0;
    noWindows.hidden = shown.length > 0;
    windowsHead.head.hidden = summary.hidden = personasHead.head.hidden = roomsHead.head.hidden = rooms.hidden = false;
    summary.textContent = usage.limits === 0 ? "No usage limit was hit since the engine started." : `Usage limits hit since the engine started: ${usage.limits}.`;
    const highest = highestShare(shown);
    head.showNumbers([{ label: "Highest window, % used", value: highest }, { label: "Limits hit", value: usage.limits }]);
    titleWithCount(personasHead.heading, "By persona", usage.personas.length);
    personas.replaceChildren(
      h("thead", {}, h("tr", {}, ...usageColumns.map((label) => h("th", { scope: "col" }, label)))),
      h(
        "tbody",
        {},
        ...usage.personas.map((p) => {
          const [who, ...rest] = usageRowOf(p, store.nameOf(p.persona_id)).cells;
          return h("tr", {}, h("th", { scope: "row" }, who.text), ...rest.map((cell) => h("td", { "data-label": cell.label }, cell.text)));
        }),
      ),
    );
    personasBox.hidden = personasHead.head.hidden = usage.personas.length === 0;
    const roomFacts = usage.rooms ? roomsUsageFacts(usage.rooms) : [];
    rooms.replaceChildren(
      roomFacts.length > 0
        ? h("dl", { class: "facts usage-facts" }, ...roomFacts.flatMap((fact) => [h("dt", {}, fact.label), h("dd", { class: "mono" }, fact.value)]))
        : usage.rooms
          ? h("p", { class: "hint" }, noRoomsUsageText)
          : "",
    );
  }

  host.append(...head.nodes, lane, loading, ...body);
  render();
  const unfollowUsage = store.followUsage();
  const stop = store.subscribe(render);
  return () => {
    stop();
    unfollowUsage();
  };
}
