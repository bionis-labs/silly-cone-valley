import { h } from "../dom.ts";
import { personaBust } from "../bust.ts";
import { onLongPress } from "../longpress.ts";
import { openRemotes } from "../remotepicker.ts";
import { currentTab, parseRoute, resolveRoute, tabCounts, tabsOf, type MobileRoute, type MobileScreen, type Tab, type WorkPart } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { createMobileGoal } from "./mobilegoal.ts";
import { createMobileInbox } from "./mobileinbox.ts";
import { createMobileEditRecord, createMobileEditTask } from "./mobileedit.ts";
import { createMobileFloor } from "./mobilefloor.ts";
import { createMobileMore } from "./mobilemore.ts";
import { createMobileNewGoal, createMobileNewPerson, createMobileNewProject, createMobileNewRoom, createMobileNewTask } from "./mobilenew.ts";
import { createMobilePerson } from "./mobileperson.ts";
import { createMobileProject } from "./mobileproject.ts";
import { createMobileProjects } from "./mobileprojects.ts";
import { createMobileRecord } from "./mobilerecord.ts";
import { createMobileRecords } from "./mobilerecords.ts";
import { createMobileRoom } from "./mobileroom.ts";
import { createMobileRooms } from "./mobilerooms.ts";
import { createMobileEntry } from "./mobileentry.ts";
import { createMobileBrief } from "./mobilebrief.ts";
import { createMobileIncoming } from "./mobileincoming.ts";
import { createMobileFootprint } from "./mobilefootprint.ts";
import { createMobileSkillNew } from "./mobileskillnew.ts";
import { createMobileSkills } from "./mobileskills.ts";
import { createMobileEntryEdit } from "./mobileentryedit.ts";
import { createMobileKnowledge } from "./mobileknowledge.ts";
import { createMobileRun } from "./mobilerun.ts";
import { createMobileRuns } from "./mobileruns.ts";
import { createMobileSearch } from "./mobilesearch.ts";
import { createMobileSchedules } from "./mobileschedules.ts";
import { createMobileSettings } from "./mobilesettings.ts";
import { createMobileTalk } from "./mobiletalk.ts";
import { createMobileTask } from "./mobiletask.ts";
import { createMobileWork } from "./mobilework.ts";
import { createMobileNotice } from "./mobilenotice.ts";
import { clearToasts, phoneToastShelf, pixelIcon, showCount } from "./ui.ts";

type Screen = { element: HTMLElement; stop: () => void; focus?: () => void };
type ScreenBuilder = (store: Store, persona: string | null, part: WorkPart | null, item: string | null) => Screen;

type Followed = { node: HTMLElement; render: () => void; stop: () => void; focus?: () => void };

const followed = (build: (store: Store, persona: string | null, part: WorkPart | null, item: string | null) => Followed): ScreenBuilder => (store, persona, part, item) => {
  const view = build(store, persona, part, item);
  view.render();
  const unsubscribe = store.subscribe(view.render);
  return {
    element: view.node,
    focus: view.focus,
    stop() {
      unsubscribe();
      view.stop();
    },
  };
};

const talkScreen: ScreenBuilder = (store, persona, _part, item) => {
  const talk = createMobileTalk(store, persona ?? "", item === null ? undefined : Number(item));
  talk.render();
  return { element: talk.node, stop: talk.stop };
};

const screens: Record<MobileScreen, ScreenBuilder> = {
  inbox: followed((store) => createMobileInbox(store)),
  floor: followed((store) => createMobileFloor(store)),
  talk: talkScreen,
  search: followed((store) => createMobileSearch(store)),
  work: followed((store, _persona, part) => createMobileWork(store, part ?? "goals")),
  more: followed((store) => createMobileMore(store)),
  settings: followed((store) => createMobileSettings(store)),
  goal: (store, _persona, _part, item) => {
    const view = createMobileGoal(store, item ?? "");
    view.render();
    return { element: view.node, stop: view.stop };
  },
  task: followed((store, _persona, _part, item) => createMobileTask(store, item ?? "")),
  person: followed((store, persona) => createMobilePerson(store, persona ?? "")),
  projects: followed((store) => createMobileProjects(store)),
  project: followed((store, _persona, _part, item) => createMobileProject(store, item ?? "")),
  projectnew: followed((store) => createMobileNewProject(store)),
  rooms: followed((store) => createMobileRooms(store)),
  room: (store, _persona, _part, item) => {
    const view = createMobileRoom(store, item ?? "");
    return { element: view.node, stop: view.stop };
  },
  knowledge: followed((store, _persona, _part, item) => createMobileKnowledge(store, item)),
  entry: followed((store, _persona, _part, item) => createMobileEntry(store, item ?? "")),
  entrynew: (store) => {
    const view = createMobileEntryEdit(store, null);
    return { element: view.node, stop: view.stop };
  },
  entryedit: (store, _persona, _part, item) => {
    const view = createMobileEntryEdit(store, item ?? "");
    return { element: view.node, stop: view.stop };
  },
  footprint: followed((store) => createMobileFootprint(store)),
  brief: followed((store) => createMobileBrief(store)),
  incoming: followed((store) => createMobileIncoming(store)),
  skills: followed((store) => createMobileSkills(store)),
  skillnew: followed((store) => createMobileSkillNew(store)),
  runs: followed((store) => createMobileRuns(store)),
  schedules: (store) => {
    const view = createMobileSchedules(store);
    return { element: view.node, stop: view.stop };
  },
  run: (store, _persona, _part, item) => {
    const view = createMobileRun(store, item ?? "");
    view.render();
    return { element: view.node, stop: view.stop };
  },
  records: followed((store) => createMobileRecords(store)),
  record: followed((store, _persona, _part, item) => createMobileRecord(store, item ?? "")),
  goalnew: followed((store) => createMobileNewGoal(store)),
  tasknew: followed((store) => createMobileNewTask(store)),
  roomnew: followed((store) => createMobileNewRoom(store)),
  personnew: followed((store) => createMobileNewPerson(store)),
  taskedit: followed((store, _persona, _part, item) => createMobileEditTask(store, item ?? "")),
  recordedit: followed((store, _persona, _part, item) => createMobileEditRecord(store, item ?? "")),
};

type TabView = { id: Tab["id"]; link: HTMLAnchorElement; count: HTMLElement | null; face: HTMLElement | null };

const tabView = (tab: Tab): TabView => {
  const count = tab.id === "inbox" ? h("span", { class: "count", "aria-hidden": "true" }) : null;
  const face = tab.icon === null ? h("span", { class: "mobile-tab-face" }) : null;
  const link = h("a", { class: "mobile-tab", href: tab.href, "data-tab": tab.id, ...(tab.icon === null ? { "aria-label": tab.label } : {}) }, tab.icon === null ? face : pixelIcon(tab.icon), tab.icon === null ? null : h("span", { class: "mobile-tab-label" }, tab.label), count);
  if (tab.id === "host") onLongPress(link, () => void openRemotes());
  return { id: tab.id, link, count, face };
};

export function mountMobile(root: HTMLElement, store: Store): () => void {
  const notice = createMobileNotice(store, document);
  const toasts = phoneToastShelf();
  const tabs = h("nav", { class: "mobile-tabs", "aria-label": "Screens" });
  const tabsSize = typeof ResizeObserver === "function" ? new ResizeObserver(() => document.documentElement.style.setProperty("--mobile-tabs", `${tabs.offsetHeight}px`)) : null;
  tabsSize?.observe(tabs);
  let tabKey = "";
  let views: TabView[] = [];
  let shown: { key: string; screen: Screen } | null = null;

  const routeNow = (): MobileRoute => resolveRoute(parseRoute(window.location.hash), store.desk === null ? null : new Set(store.roster.map((persona) => persona.id)));

  const showTabs = (route: MobileRoute) => {
    const hostId = store.hostId();
    const loaded = store.desk !== null;
    const list = tabsOf(hostId, tabCounts(store).inbox, store.hostName(), loaded);
    const key = list.map((tab) => `${tab.id}=${tab.href}`).join(" ");
    if (key !== tabKey) {
      tabKey = key;
      views = list.map(tabView);
      tabs.replaceChildren(...views.map((view) => view.link));
    }
    const active = !loaded && hostId === "" && (route.screen === "talk" || route.screen === "person") ? "" : currentTab(route, hostId);
    for (const [index, view] of views.entries()) {
      if (view.face !== null) {
        const host = store.personaOf(hostId);
        if (host !== undefined) view.face.replaceChildren(personaBust(host, "md", "idle"));
      }
      if (view.id === active) view.link.setAttribute("aria-current", "page");
      else view.link.removeAttribute("aria-current");
      if (view.count !== null) {
        const waiting = list[index]!.count;
        showCount(view.count, waiting, "");
        view.count.removeAttribute("aria-label");
        if (waiting === 0) view.link.removeAttribute("aria-label");
        else view.link.setAttribute("aria-label", `${list[index]!.label}, ${waiting} waiting for you`);
      }
    }
  };

  const render = (moved: boolean) => {
    const route = routeNow();
    const key = `${route.screen}/${route.persona ?? ""}/${route.part ?? ""}/${route.item ?? ""}`;
    root.setAttribute("data-screen", route.screen);
    if (shown === null || shown.key !== key) {
      const active = document.activeElement;
      const keepsFocus = shown !== null && active !== null && active !== document.body && !shown.screen.element.contains(active);
      shown?.screen.stop();
      const screen = screens[route.screen](store, route.persona, route.part, route.item);
      if (shown === null) root.replaceChildren(toasts, notice.node, screen.element, tabs);
      else {
        clearToasts(toasts);
        shown.screen.element.replaceWith(screen.element);
        window.scrollTo(0, 0);
      }
      shown = { key, screen };
      if (moved && !keepsFocus) {
        if (screen.focus) screen.focus();
        else screen.element.querySelector<HTMLElement>("h1")?.focus({ preventScroll: true });
      }
    }
    showTabs(route);
  };

  const onStore = () => render(false);
  const onHash = () => render(true);
  render(false);
  const stop = store.subscribe(onStore);
  window.addEventListener("hashchange", onHash);
  return () => {
    stop();
    window.removeEventListener("hashchange", onHash);
    notice.stop();
    tabsSize?.disconnect();
    shown?.screen.stop();
    root.replaceChildren();
  };
}
