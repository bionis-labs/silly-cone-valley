import type { ConnectionState } from "../connection.ts";
import { h } from "../dom.ts";
import { currentTab, parseRoute, resolveRoute, tabCounts, tabsOf, type MobileRoute, type MobileScreen, type Tab } from "../mobilemodel.ts";
import type { Store } from "../store.ts";
import { createMobileNeeds } from "./mobileneeds.ts";
import { createMobilePeople } from "./mobilepeople.ts";
import { createMobileTalk } from "./mobiletalk.ts";
import { showCount } from "./ui.ts";

const stateText: Record<ConnectionState, string> = {
  connecting: "Connecting…",
  live: "Connected.",
  reconnecting: "The engine isn't responding. It keeps trying.",
  ended: "Your session ended. Reopen the app to continue.",
};

type Screen = { element: HTMLElement; stop: () => void };
type ScreenBuilder = (store: Store, persona: string | null) => Screen;

const needsScreen: ScreenBuilder = (store) => {
  const needs = createMobileNeeds(store);
  needs.render();
  const unsubscribe = store.subscribe(needs.render);
  return {
    element: needs.node,
    stop() {
      unsubscribe();
      needs.stop();
    },
  };
};

const peopleScreen: ScreenBuilder = (store) => {
  const people = createMobilePeople(store);
  people.render();
  const unsubscribe = store.subscribe(people.render);
  return {
    element: people.node,
    stop() {
      unsubscribe();
      people.stop();
    },
  };
};

const talkScreen: ScreenBuilder = (store, persona) => {
  const talk = createMobileTalk(store, persona ?? "");
  talk.render();
  return { element: talk.node, stop: talk.stop };
};

const screens: Record<MobileScreen, ScreenBuilder> = {
  needs: needsScreen,
  people: peopleScreen,
  talk: talkScreen,
};

type TabView = { id: Tab["id"]; link: HTMLAnchorElement; count: HTMLElement | null };

const tabView = (tab: Tab): TabView => {
  const count = tab.id === "needs" ? h("span", { class: "count", "aria-hidden": "true" }) : null;
  return { id: tab.id, link: h("a", { class: "mobile-tab", href: tab.href, "data-tab": tab.id }, h("span", { class: "mobile-tab-label" }, tab.label), count), count };
};

export function mountMobile(root: HTMLElement, store: Store): () => void {
  const state = h("p", { class: "mobile-state" });
  const tabs = h("nav", { class: "mobile-tabs", "aria-label": "Screens" });
  let tabKey = "";
  let views: TabView[] = [];
  let shown: { key: string; screen: Screen } | null = null;

  const routeNow = (): MobileRoute => resolveRoute(parseRoute(window.location.hash), store.desk === null ? null : new Set(store.roster.map((persona) => persona.id)));

  const showTabs = (route: MobileRoute) => {
    const hostId = store.hostId();
    const list = tabsOf(hostId, tabCounts(store).needs);
    const key = list.map((tab) => `${tab.id}=${tab.href}`).join(" ");
    if (key !== tabKey) {
      tabKey = key;
      views = list.map(tabView);
      tabs.replaceChildren(...views.map((view) => view.link));
    }
    const active = currentTab(route, hostId);
    for (const [index, view] of views.entries()) {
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
    state.textContent = stateText[store.connection];
    state.hidden = store.connection === "live";
    const key = `${route.screen}/${route.persona ?? ""}`;
    root.setAttribute("data-screen", route.screen);
    if (shown === null || shown.key !== key) {
      const active = document.activeElement;
      const keepsFocus = shown !== null && active !== null && active !== document.body && !shown.screen.element.contains(active);
      shown?.screen.stop();
      const screen = screens[route.screen](store, route.persona);
      if (shown === null) root.replaceChildren(state, screen.element, tabs);
      else {
        shown.screen.element.replaceWith(screen.element);
        window.scrollTo(0, 0);
      }
      shown = { key, screen };
      if (moved && !keepsFocus) screen.element.querySelector<HTMLElement>("h1")?.focus({ preventScroll: true });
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
    shown?.screen.stop();
    root.replaceChildren();
  };
}
