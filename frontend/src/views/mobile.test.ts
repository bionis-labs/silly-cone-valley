import assert from "node:assert/strict";
import { test } from "node:test";

import { tabCounts } from "../mobilemodel.ts";
import { Store } from "../store.ts";
import { approval, boardOf, deskOf, run, team } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { TestElement } from "../testing/testdom.ts";
import { mountMobile } from "./mobile.ts";

const page = installPage();
const { fake } = page;
Object.assign(fake, { hidden: false });
const fakeWindow = (globalThis as unknown as { window: { location: { hash: string } } }).window;

const roster = team("erlich\tErlich\thost\ndinesh\tDinesh\tbuilder");

function open(hash: string, personas = roster, runs = [run("r1", "dinesh", { approvals: [approval("a1")] })]) {
  page.reset({});
  fakeWindow.location.hash = hash;
  const store = new Store();
  store.setPersonas(personas);
  store.load(deskOf(runs), null, { board: boardOf([]), usage: {} as never, goals: [] });
  store.setConnection("live");
  const root = new TestElement("main", fake);
  const stop = mountMobile(root as unknown as HTMLElement, store);
  const tabs = () => root.find("nav")[0]!.find("a");
  return { store, root, stop, tabs };
}

test("the tab bar is a nav of real links, the active one is the current page and the Needs tab shows the Inbox's count", () => {
  const { store, root, tabs } = open("#/inbox");
  const nav = root.find("nav")[0]!;
  assert.equal(nav.className, "mobile-tabs");
  assert.equal(nav.getAttribute("aria-label"), "Screens");
  assert.deepEqual(tabs().map((tab) => tab.getAttribute("href")), ["#/inbox", "#/floor", "#/talk/erlich", "#/work/goals", "#/more"]);
  assert.deepEqual(tabs().map((tab) => tab.getAttribute("aria-current")), ["page", null, null, null, null]);
  assert.equal(tabs()[0]!.find("span").find((node) => node.className === "count")!.dataset.count, "1");
  assert.equal(tabCounts(store).inbox, store.attentionCount);
  assert.equal(tabs()[0]!.find("span").find((node) => node.className === "count")!.dataset.count, String(store.attentionCount));
});

test("a hash change swaps the screen and the current tab", () => {
  const { root, tabs } = open("#/inbox");
  const section = () => root.find("section");
  assert.equal(section().length, 1);
  assert.equal(section()[0]!.find("h1")[0]!.textContent, "Inbox");

  fakeWindow.location.hash = "#/floor";
  page.fireWindow("hashchange");
  assert.equal(section().length, 1);
  assert.equal(section()[0]!.find("h1")[0]!.textContent, "Floor");
  assert.deepEqual(tabs().map((tab) => tab.getAttribute("aria-current")), [null, "page", null, null, null]);

  fakeWindow.location.hash = "#/talk/erlich";
  page.fireWindow("hashchange");
  assert.equal(section()[0]!.find("h1")[0]!.textContent, "Erlich");
  assert.deepEqual(tabs().map((tab) => tab.getAttribute("aria-current")), [null, null, "page", null, null]);

  fakeWindow.location.hash = "#/talk/dinesh";
  page.fireWindow("hashchange");
  assert.deepEqual(tabs().map((tab) => tab.getAttribute("aria-current")), [null, "page", null, null, null]);
});

test("a screen swap puts the page back at the top, and a store event does not", () => {
  const { store } = open("#/inbox");
  const calls: number[][] = [];
  Object.assign(fakeWindow, { scrollTo: (...position: number[]) => calls.push(position) });
  store.setConnection("reconnecting");
  assert.deepEqual(calls, []);
  fakeWindow.location.hash = "#/floor";
  page.fireWindow("hashchange");
  assert.deepEqual(calls, [[0, 0]]);
});

test("a talk link for someone who is not on the floor shows the people list, and a deep link survives until the roster is known", () => {
  const ghost = open("#/talk/ghost");
  assert.equal(ghost.root.find("section")[0]!.find("h1")[0]!.textContent, "Floor");

  page.reset({});
  fakeWindow.location.hash = "#/talk/dinesh";
  const store = new Store();
  const root = new TestElement("main", fake);
  mountMobile(root as unknown as HTMLElement, store);
  assert.equal(root.find("section")[0]!.className, "mobile-screen mobile-talk");
  store.setPersonas(roster);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.equal(root.find("section")[0]!.find("h1")[0]!.textContent, "Dinesh");
  assert.equal(root.find("section")[0]!.find("a").find((link) => link.className === "mobile-back")!.getAttribute("href"), "#/floor");
});

test("the page says which screen is showing, so the talk screen can fill the viewport", () => {
  const { root } = open("#/inbox");
  assert.equal(root.getAttribute("data-screen"), "inbox");
  fakeWindow.location.hash = "#/talk/erlich";
  page.fireWindow("hashchange");
  assert.equal(root.getAttribute("data-screen"), "talk");
  fakeWindow.location.hash = "#/floor";
  page.fireWindow("hashchange");
  assert.equal(root.getAttribute("data-screen"), "floor");
});

test("the Host tab is left out when nobody is host", () => {
  const { tabs } = open("#/inbox", team("dinesh\tDinesh\tbuilder"), []);
  assert.deepEqual(tabs().map((tab) => tab.getAttribute("href")), ["#/inbox", "#/floor", "#/work/goals", "#/more"]);
});

test("the Needs tab count follows the store and is hidden at zero", () => {
  const { store, tabs } = open("#/inbox");
  const count = () => tabs()[0]!.find("span").find((node) => node.className === "count")!;
  assert.equal(count().hidden, false);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.equal(count().hidden, true);
});

test("the session-ended state still shows and a stop removes the listeners and the page", () => {
  const { store, root, stop } = open("#/inbox");
  store.setConnection("ended");
  assert.match(root.textContent, /Your session ended\. Reopen the app to continue\./);
  const before = page.listeners(page.windowListeners, "hashchange");
  assert.equal(before, 1);
  stop();
  assert.equal(page.listeners(page.windowListeners, "hashchange"), 0);
  assert.equal(root.find("section").length, 0);
});

test("a screen change replaces the screen only, so a focused tab keeps its place", () => {
  const { root, tabs } = open("#/inbox");
  const nav = root.find("nav")[0]!;
  const first = tabs()[0]!;
  fakeWindow.location.hash = "#/floor";
  page.fireWindow("hashchange");
  assert.equal(root.find("nav")[0], nav);
  assert.equal(tabs()[0], first);
  assert.equal(root.find("section").length, 1);
});

test("a tapped tab keeps the focus when the screen swaps, and a link inside the old screen hands it to the new heading", () => {
  const { root, tabs } = open("#/inbox");
  const tab = tabs()[1]!;
  tab.focus();
  fakeWindow.location.hash = "#/floor";
  page.fireWindow("hashchange");
  assert.equal(page.fake.activeElement, tab);

  const inside = new TestElement("a", fake);
  inside.setAttribute("href", "#/talk/erlich");
  root.find("section")[0]!.append(inside);
  inside.focus();
  fakeWindow.location.hash = "#/talk/erlich";
  page.fireWindow("hashchange");
  assert.equal(page.fake.activeElement, root.find("section")[0]!.find("h1")[0]);

  page.fake.activeElement = null;
  fakeWindow.location.hash = "#/floor";
  page.fireWindow("hashchange");
  assert.equal(page.fake.activeElement, root.find("section")[0]!.find("h1")[0]);
});

test("the Needs tab says how many wait on the link itself, with the Inbox's words, and the count span is hidden from a screen reader", () => {
  const { store, tabs } = open("#/inbox");
  const link = tabs()[0]!;
  assert.equal(link.getAttribute("aria-label"), "Inbox, 1 waiting for you");
  const count = link.find("span").find((node) => node.className === "count")!;
  assert.equal(count.getAttribute("aria-label"), null);
  assert.equal(count.getAttribute("aria-hidden"), "true");

  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.equal(link.getAttribute("aria-label"), null);
});

test("the Needs screen is the real one: it lists what waits and updates with the store", () => {
  const { store, root } = open("#/inbox");
  assert.equal(root.find("article").length, 1);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  assert.equal(root.find("article").length, 0);
});

test("the People screen lists the roster as links to Talk and follows the store while it is shown", () => {
  const { store, root } = open("#/floor");
  const rows = () => root.find("a").filter((link) => link.className === "person-row");
  assert.deepEqual(rows().map((row) => row.getAttribute("href")), ["#/talk/dinesh", "#/talk/erlich"]);
  store.dismissed("dinesh");
  assert.deepEqual(rows().map((row) => row.getAttribute("href")), ["#/talk/erlich"]);
  const list = root.find("ul")[0]!;
  const before = list.children.slice();
  fakeWindow.location.hash = "#/inbox";
  page.fireWindow("hashchange");
  store.hired({ id: "jared", name: "Jared", role: "builder" });
  assert.deepEqual(list.children, before);
  assert.equal(root.find("a").filter((link) => link.className === "person-row").length, 0);
});

test("holding the Host tab asks the phone to list the remotes, and the tap that ends the hold goes nowhere", async () => {
  const asked: string[] = [];
  Object.assign(fakeWindow, { scvRemotes: { pick: () => asked.push("pick") } });
  const { tabs } = open("#/inbox");
  const host = tabs()[2]!;
  assert.equal(host.getAttribute("data-tab"), "host");
  host.fire("pointerdown", { clientX: 4, clientY: 4 });
  await new Promise((resolve) => setTimeout(resolve, 450));
  host.fire("pointerup");
  assert.deepEqual(asked, ["pick"]);
  assert.equal(host.fire("click").defaultPrevented, true);
  tabs()[1]!.fire("pointerdown", { clientX: 4, clientY: 4 });
  await new Promise((resolve) => setTimeout(resolve, 450));
  assert.deepEqual(asked, ["pick"]);
  delete (fakeWindow as { scvRemotes?: unknown }).scvRemotes;
});
