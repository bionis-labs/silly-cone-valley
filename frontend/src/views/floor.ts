import { messageOf, moveRun, startTask } from "../api.ts";
import type { AwayWatch } from "../away.ts";
import { startedText } from "../personadrop.ts";
import { taskFailure } from "./shared.ts";
import { toast } from "./ui.ts";
import { bust, bustStateOf } from "../bust.ts";
import { bdi, h, keepFocus, partNode } from "../dom.ts";
import { isActive } from "../format.ts";
import { activityDue } from "../floordoing.ts";
import { progressDue, type Progress } from "../progressmodel.ts";
import { byAttention, deskHref, deskParts, doneDue, describeFloor, floorSignature, loadingText, stateWord, waitingText, type Desk, type FloorView, type StateKind } from "../floormodel.ts";
import { roomLabel, showPack, type Pack } from "../pack.ts";
import { nightOn, sitePrefs, type PrefStore } from "../prefs.ts";
import { needsFirstProject } from "../firstrunmodel.ts";
import { presetOf } from "../colour.ts";
import { emptyFloorLine, emptyFloorSign, hiringNeeded } from "../hiremodel.ts";
import { hrefOf } from "../router.ts";
import type { Store } from "../store.ts";
import { createAlwaysBlue } from "./alwaysblue.ts";
import { createAskList } from "./asklist.ts";
import { createRequestList } from "./requestlist.ts";
import { createConfirmList } from "./confirmlist.ts";
import { renderRuntimeBanner } from "./runtime.ts";
import { renderLane } from "./lane.ts";
import { stateChip } from "./floorchip.ts";
import { floorViewOf } from "./floorview.ts";
import { createFloorMap } from "./floormap.ts";
import { createDeskActions } from "./deskactions.ts";
import { createHireList } from "./hirelist.ts";
import { createPendingLine, createPendingList } from "./pending.ts";
import { createPetSign } from "./floorpetcard.ts";
import { createUsageSign, createWallSign } from "./floorsigns.ts";
import { choiceOf } from "../petmodel.ts";
import { browserEnv, type StageEnv } from "./floorstage.ts";

export type FloorEnv = StageEnv & { narrow: () => boolean; prefs: PrefStore; chat: () => void; chatWith?: (personaId: string) => void; away?: AwayWatch };
export type FloorMode = "map" | "list";

export const browserFloorEnv = (prefs: PrefStore = sitePrefs): FloorEnv => ({
  ...browserEnv(prefs),
  narrow: () => window.matchMedia("(max-width: 46rem)").matches,
  prefs,
  chat: () => {},
});

export const lampLine = (night: boolean): string => (night ? "The office is set to night." : "The office is set to daylight.");

const columns = [
  { name: "Name", only: "" },
  { name: "Role", only: "wide" },
  { name: "Room", only: "wide" },
  { name: "State", only: "" },
  { name: "Details", only: "" },
];

function lineCell(desk: Desk): HTMLElement {
  const parts = deskParts(desk);
  const href = deskHref(desk);
  return h("td", { class: "line" }, parts.length > 0 && href !== null ? h("a", { id: `line-${desk.personaId}`, href }, ...parts.map(partNode)) : parts.map(partNode).join(""));
}

function deskRow(desk: Desk, pack: Pack, names: Map<string, HTMLElement>): HTMLElement {
  const name = h("a", { id: `who-${desk.personaId}`, href: hrefOf.persona(desk.personaId), "data-persona-id": desk.personaId }, bdi(desk.name));
  names.set(desk.personaId, name);
  return h(
    "tr",
    { "data-state": desk.state.kind, "data-drop-persona": desk.personaId },
    h(
      "th",
      { scope: "row", class: "who" },
      h("span", { class: "who-cell" }, bust(desk.look, "sm", bustStateOf(desk.state.kind)), h("span", { class: "who-text" }, name, desk.title === "" ? null : h("span", { class: "meta row-job-title" }, bdi(desk.title)), h("span", { class: "meta row-meta" }, `${desk.role}, ${roomLabel(pack, desk.room)}`))),
    ),
    h("td", { "data-only": "wide" }, desk.role),
    h("td", { "data-only": "wide" }, roomLabel(pack, desk.room)),
    h("td", {}, stateChip(desk.state.kind, pack)),
    lineCell(desk),
  );
}

function groupBody(group: { state: StateKind; desks: Desk[] }, pack: Pack, names: Map<string, HTMLElement>): HTMLElement {
  return h(
    "tbody",
    { "data-state": group.state },
    h("tr", { class: "group" }, h("th", { scope: "rowgroup", colspan: columns.length }, stateWord({ kind: group.state }), " ", h("span", { class: "count-quiet" }, `(${group.desks.length})`))),
    ...group.desks.map((desk) => deskRow(desk, pack, names)),
  );
}

export function mountFloor(host: HTMLElement, store: Store, env: FloorEnv = browserFloorEnv()): () => void {
  const pack = showPack;
  const desks = createDeskActions(store);
  const board = createAlwaysBlue(store);
  let askList = createAskList(store, { level: 3, group: false });
  let confirmList = createConfirmList(store, { level: 3 });
  const asksBox: HTMLElement = h("section", { class: "floor-asks", "aria-label": "Requests, questions, plans and confirmations", hidden: true });
  const requestList = createRequestList(store, { snoozing: true, away: () => asksBox.parentElement?.querySelector<HTMLElement>("h2") ?? null });
  asksBox.append(requestList.element, askList.element, confirmList.element);
  let asker: string | null = null;
  const showAsks = () => {
    requestList.render(asker);
    if (mapBox.hidden) requestList.pause();
    askList.render(asker === null ? [] : store.asksOf(asker));
    confirmList.render(asker === null ? [] : store.confirmationsOf(asker));
    asksBox.hidden = requestList.element.hidden && askList.element.hidden && confirmList.element.hidden;
  };
  const map = createFloorMap(pack, env, {
    asks: {
      element: asksBox,
      show: (personaId) => {
        if (personaId !== asker) {
          askList.stop();
          confirmList.stop();
          askList = createAskList(store, { level: 3, group: false });
          confirmList = createConfirmList(store, { level: 3 });
          asksBox.replaceChildren(requestList.element, askList.element, confirmList.element);
          asker = personaId;
        }
        showAsks();
      },
    },
    desks,
    board: board.element,
    played: (game) => board.record(game),
    taskStore: store,
    startTask: async (task, persona) => {
      try {
        await startTask(task.id, persona.id);
        toast(startedText(persona, task), { tone: "done" });
      } catch (error) {
        env.speak(`${persona.name} did not start ${task.title}. ${taskFailure(error)}`);
      }
    },
    unavailable: () => {
      mapBroken = true;
      mapButton.setAttribute("disabled", "");
      arrange();
    },
    list: () => {
      choose("list");
      heading.focus({ preventScroll: true });
    },
    shortcuts: () => env.prefs.get().shortcuts,
    shortcutActions: {
      stop: (runId, name) =>
        void moveRun("stop", runId).then(
          () => env.speak(`Stopped ${name}'s current run.`),
          (error) => env.speak(messageOf(error)),
        ),
      chat: (personaId) => (env.chatWith === undefined ? env.open(hrefOf.persona(personaId)) : env.chatWith(personaId)),
    },
    watchMonitor: (personaId, update) => {
      const push = () => {
        const run = store.runs.find((candidate) => candidate.persona_id === personaId && isActive(candidate));
        const barcode = run === undefined ? null : store.barcodeFor(run.id);
        update(barcode !== null && barcode.isLoaded ? barcode : null);
      };
      push();
      return store.subscribe(push);
    },
    host: () => store.hostId(),
    chat: () => env.chat(),
    lamp: () => {
      const night = !nightOn(env.prefs.get().theme, env.dark());
      env.prefs.set({ theme: night ? "night" : "daylight" });
      return lampLine(night);
    },
    hireList: (spot, fallback) => createHireList(store, "floor-map", fallback, spot),
    colours: {
      get: () => presetOf(env.prefs.get().primary, env.prefs.get().accent),
      set: (preset) => env.prefs.set({ primary: preset.primary, accent: preset.accent }),
    },
    pending: (restoreFocus) => {
      const line = createPendingLine(store, "floor-details", restoreFocus);
      return {
        element: line.element,
        show: (personaId) =>
          line.show(
            store.roster.find((persona) => persona.id === personaId),
            store.roster,
          ),
      };
    },
    motion: {
      get: () => env.prefs.get().motion !== "reduced",
      set: (on) => env.prefs.set({ motion: on ? "full" : "reduced" }),
    },
  });
  const summary = h("p", { class: "floor-summary" });
  const youLink = h("a", { href: hrefOf.inbox });
  const waiting = h("p", { class: "floor-waiting", hidden: true }, youLink);
  const claude = h("div", { class: "banner", hidden: true, "data-notice": "claude" });
  const lane = h("div", { class: "banner", hidden: true, "data-notice": "lane" });
  const firstChat = h("button", { type: "button", class: "primary", onclick: () => env.chat() });
  const noProject = h(
    "section",
    { class: "panel setup-prompt", hidden: true, "data-notice": "first-project", "aria-labelledby": "no-project-title" },
    h("h2", { id: "no-project-title" }, "Nobody is working yet"),
    h("p", {}, "Say what you want to make, or add a project yourself."),
    h("div", { class: "actions" }, firstChat, h("a", { class: "link-button quiet", href: hrefOf.projects }, "Add a project"), h("a", { class: "link-button quiet", href: hrefOf.welcome() }, "Setup guide")),
  );
  const heading = h("h1", { tabindex: -1 }, "Floor");
  const table = h("table", { class: "table floor-table" });
  const tableBox = h("div", { class: "table-box", hidden: true }, table);
  const mapBox = h("div", { class: "floor-map", hidden: true }, map.element);
  const mapButton = h("button", { type: "button", class: "floor-show-map", onclick: () => toMap() }, "Show the map");
  const teamLine = h("p", { class: "floor-team-line", hidden: true });
  const pendingList = createPendingList(store, () => heading.focus({ preventScroll: true }));
  const wallSign = createWallSign(pack, "h3");
  const usageSign = createUsageSign(pack, "h3");
  const petSign = createPetSign(pack, "h3");
  const hireTitle = h("h2", { id: "floor-hire-title", tabindex: "-1" }, "Hire people");
  const hireList = createHireList(store, "floor-list", () => hireTitle);
  const box = h(
    "div",
    { class: "floor-list", hidden: true },
    h("div", { class: "floor-bar" }, mapButton),
    waiting,
    teamLine,
    pendingList.element,
    tableBox,
    h("section", { class: "panel floor-list-signs", "aria-labelledby": "floor-signs-title" }, h("h2", { id: "floor-signs-title" }, "Office"), wallSign.element, usageSign.element, petSign.element),
    h("section", { class: "panel floor-list-hire", "aria-labelledby": "floor-hire-title" }, hireTitle, hireList.root),
  );
  host.append(heading, claude, lane, noProject, summary, mapBox, box);

  let shown = "";
  let mapBroken = false;
  const storedView = env.prefs.get().floorView;
  let current: FloorMode = storedView === "automatic" ? (env.narrow() ? "list" : "map") : storedView;
  let latest: FloorView | null = null;

  function arrange() {
    const filled = latest !== null && latest.desks.length > 0;
    const showing = mapBroken ? "list" : current;
    box.hidden = showing !== "list";
    tableBox.hidden = !filled;
    summary.hidden = showing === "map" && filled;
    mapBox.hidden = showing !== "map" || !filled;
    if (showing === "map") host.setAttribute("data-floor", "map");
    else host.removeAttribute("data-floor");
    heading.className = showing === "map" ? "visually-hidden" : "";
    map.show(!mapBox.hidden);
    showAsks();
  }

  function choose(mode: FloorMode) {
    current = mode;
    env.prefs.set({ floorView: mode });
    arrange();
  }

  function toMap() {
    choose("map");
    mapBox.querySelector<HTMLElement>("#tag-console")?.focus({ preventScroll: true });
  }

  function drawLoading() {
    summary.textContent = loadingText(store.connection);
    waiting.hidden = true;
    latest = null;
    arrange();
  }

  function draw(view: FloorView) {
    const names = new Map<string, HTMLElement>();
    const active = document.activeElement as HTMLElement | null;
    const focused = active !== null && box.contains(active) ? active.id : "";
    latest = view;
    summary.textContent = describeFloor(view);
    youLink.textContent = waitingText(view.waiting);
    waiting.hidden = false;
    keepFocus(box, () =>
      table.replaceChildren(
        h("caption", { class: "visually-hidden" }, "The team, grouped by what needs attention"),
        h("thead", { class: "floor-head" }, h("tr", {}, ...columns.map((column) => h("th", { scope: "col", "data-only": column.only || undefined }, column.name)))),
        ...byAttention(view).map((group) => groupBody(group, pack, names)),
      ),
    );
    const now = document.activeElement as HTMLElement | null;
    if (focused.startsWith("line-") && (now === null || !box.contains(now))) names.get(focused.slice("line-".length))?.focus({ preventScroll: true });
    map.render(view);
    wallSign.render(view);
    usageSign.render(view);
    petSign.render(view, choiceOf(env.prefs.get()));
    arrange();
  }

  let cancelDone: (() => void) | null = null;
  let dueAt: number | null = null;
  let cancelDoing: (() => void) | null = null;
  let doingAt: number | null = null;

  function watchDoing(now: number, lists: readonly Progress[]) {
    const due = [activityDue(store.activityMarks, now), progressDue(lists, now)].filter((at): at is number => at !== null);
    const next = due.length === 0 ? null : Math.min(...due);
    if (next === null || (doingAt !== null && next >= doingAt)) return;
    cancelDoing?.();
    doingAt = next;
    cancelDoing = env.later(next - now, () => {
      doingAt = null;
      cancelDoing = null;
      render();
    });
  }

  function watchDone(now: number) {
    const next = doneDue(store.doneMarks, now);
    if (next === null || (dueAt !== null && next >= dueAt)) return;
    cancelDone?.();
    dueAt = next;
    cancelDone = env.later(next - now, () => {
      dueAt = null;
      cancelDone = null;
      render();
    });
  }

  function offerAway() {
    if (env.away === undefined || mapBox.hidden || latest === null) return;
    const found = env.away.claimToast();
    if (found === null) return;
    map.away(found.text);
    const said = env.away.claimAnnouncement();
    if (said !== null) env.speak(said);
  }

  function render() {
    renderRuntimeBanner(claude, store, store.bannerRuntime, () => heading.focus());
    renderLane(lane, store);
    noProject.hidden = !needsFirstProject(store.setupFacts);
    firstChat.textContent = `Chat with ${store.hostName()}`;
    board.sync();
    const loaded = store.desk !== null;
    const line = loaded ? emptyFloorLine(store.roster, (store.goals ?? []).length, store.hostName()) : "";
    teamLine.textContent = line;
    teamLine.hidden = line === "";
    pendingList.render();
    hireList.render();
    map.hiring(loaded && (line !== "" || hiringNeeded(store.hiresWaiting, store.goals ?? [], store.roster)));
    map.alone(loaded && noProject.hidden ? emptyFloorSign(store.roster, (store.goals ?? []).length, store.hostName()) : null);
    const now = env.wall();
    const progress = store.progressFacts;
    const view = loaded
      ? floorViewOf(store, pack, now, progress)
      : null;
    showAsks();
    watchDone(now);
    watchDoing(now, progress.lists);
    const signature = view === null ? `loading ${store.connection}` : floorSignature(view);
    if (signature !== shown) {
      shown = signature;
      if (view === null) drawLoading();
      else draw(view);
    }
    offerAway();
  }

  arrange();
  render();
  const stopStore = store.subscribe(render);
  const unfollowUsage = store.followUsage();
  const unfollowWeather = store.followWeather();
  return () => {
    stopStore();
    unfollowUsage();
    unfollowWeather();
    cancelDone?.();
    cancelDoing?.();
    host.removeAttribute("data-floor");
    hireList.stop();
    board.stop();
    requestList.stop();
    askList.stop();
    confirmList.stop();
    map.stop();
  };
}
