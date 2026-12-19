import assert from "node:assert/strict";
import { test } from "node:test";

import type { GithubWire, Lane } from "../api.ts";
import { parseRoute, routeHref, currentTab } from "../mobilemodel.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { engineSettings, notifySnapshot } from "../testing/settingskit.ts";
import type { TestElement } from "../testing/testdom.ts";
import { createMobileMore } from "./mobilemore.ts";
import { createMobileSettings } from "./mobilesettings.ts";

const page = installPage();

const wire = (edit: Partial<GithubWire> = {}): GithubWire => ({ watch: true, host_acts: false, personas_act: false, delivery: "draft_pr", login: "zhad", checked_at: null, failure: "", open: 2, events: [], ...edit });
const running: Lane = { paused: false, reason: "", resumes_at: null } as Lane;

const storeWith = (lane: Lane = running) => {
  const store = new Store();
  store.load(deskOf([], lane), null, { board: boardOf([]), usage: {} as never, goals: [] });
  store.github = wire();
  return store;
};

const open = (store = storeWith()) => {
  page.reset({
    "/api/v1/commands": () => ({ status: 200, body: { accepted: true, result: null } }),
    "/api/v1/snapshot/settings": () => ({ status: 200, body: engineSettings }),
    "/api/v1/snapshot/notify": () => ({ status: 200, body: notifySnapshot() }),
    "/api/v1/snapshot/github": () => ({ status: 200, body: wire() }),
    "/api/v1/snapshot/weather": () => ({ status: 200, body: { set: false, place: "" } }),
  });
  const screen = createMobileSettings(store);
  screen.render();
  return { screen, node: screen.node as unknown as TestElement, store };
};

test("Settings is a place under More, reached at #/settings", () => {
  assert.deepEqual(parseRoute("#/settings"), { screen: "settings", persona: null, part: null, item: null });
  assert.equal(routeHref("settings"), "#/settings");
  assert.equal(currentTab(parseRoute("#/settings"), ""), "more");
  const more = createMobileMore(storeWith());
  more.render();
  const links = (more.node as unknown as TestElement).find("a").map((link) => link.getAttribute("href"));
  assert.ok(links.includes("#/settings"));
});

test("the screen has one heading, a way back to More and the engine's sections in order", async () => {
  const { screen, node } = open();
  await page.settle();
  assert.deepEqual(node.find("h1").map((heading) => heading.textContent), ["Settings"]);
  assert.equal(node.find("a").find((link) => link.className === "mobile-back")!.getAttribute("href"), "#/more");
  assert.deepEqual(node.find("h2").map((heading) => heading.textContent), ["GitHub", "Lane", "Notifications", "Weather", "Engine"]);
  screen.stop();
});

test("the phone has no browser-notification permission to ask for", async () => {
  const { screen, node } = open();
  await page.settle();
  assert.equal(node.find("button").some((button) => button.textContent === "Allow notifications in this browser"), false);
  assert.equal(node.find("h3").some((heading) => heading.textContent === "Where they show"), false);
  assert.ok(node.find("input").some((input) => input.id === "notify-kind-approval"));
  screen.stop();
});

test("choosing a delivery stage on the phone saves it with the other GitHub switches", async () => {
  const { screen, node } = open();
  await page.settle();
  const select = node.find("select").find((field) => field.id === "settings-github-delivery")!;
  select.value = "open_pr";
  select.fire("change");
  await page.settle();
  assert.deepEqual(page.commands().map((call) => JSON.parse(String(call.body))), [{ type: "github.set", payload: { watch: true, host_acts: false, personas_act: false, delivery: "open_pr" } }]);
  screen.stop();
});

test("Pause new runs on the Lane holds the lane", async () => {
  const { screen, node } = open();
  await page.settle();
  node.find("button").find((button) => button.textContent === "Pause new runs")!.fire("click");
  await page.settle();
  assert.equal(page.commands().some((call) => JSON.parse(String(call.body)).type === "lane.hold"), true);
  screen.stop();
});

test("the Engine section keeps the settings that can be changed and leaves out the read-only ones", async () => {
  const { screen, node } = open();
  await page.settle();
  const labels = node.find("dt").map((term) => term.textContent);
  assert.ok(labels.includes("Fast model"));
  assert.equal(labels.includes("Host model"), false);
  assert.equal(node.find("code").some((code) => code.textContent === "SCV_MODEL_HOST"), false);
  screen.stop();
});
