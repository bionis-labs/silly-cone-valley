import assert from "node:assert/strict";
import { test } from "node:test";

import type { GithubWire } from "../api.ts";
import { needsListOf } from "../floorneeds.ts";
import { showPack } from "../pack.ts";
import { Store } from "../store.ts";
import { boardOf, deskOf } from "../testing/floorkit.ts";
import { installPage } from "../testing/pageenv.ts";
import { installPopovers, TestElement } from "../testing/testdom.ts";
import { floorViewOf } from "./floorview.ts";
import { mountInbox } from "./inbox.ts";
import { createMobileInbox } from "./mobileinbox.ts";

const page = installPage();
installPopovers();

const wire: GithubWire = {
  watch: true, host_acts: false, personas_act: false, delivery: "draft_pr", login: "me", checked_at: null, failure: "", open: 1, events: [],
  red: [{ address: "https://github.com/acme/shop/pull/12", repo: "acme/shop", number: 12, title: "Add a cache", tries: 0, reason: "host_off" }],
};

function storeWith(github: GithubWire | null) {
  page.reset({ "/api/v1/snapshot/github": () => ({ status: 200, body: wire }) });
  const store = new Store();
  store.setCapabilities(["pull.fix", "snapshot.github"]);
  store.load(deskOf([]), null, { board: boardOf([]), usage: {} as never, goals: [] });
  store.github = github;
  return store;
}

const heading = (root: TestElement) => root.find("h2").find((node) => node.textContent.startsWith("Red pull requests"))!;
const empty = (root: TestElement) => root.find("div").find((node) => node.className.includes("empty-state"))!;

const mac = (store: Store) => {
  const root = new TestElement("section", page.fake);
  return { root, stop: mountInbox(root as unknown as HTMLElement, store) };
};

const phone = (store: Store) => {
  const screen = createMobileInbox(store);
  screen.render();
  return { root: screen.node as unknown as TestElement, stop: screen.stop };
};

for (const [name, open] of [["Mac", mac], ["phone", phone]] as const) {
  test(`the ${name} Inbox lists the red pull request, counts it and does not say nothing needs you`, () => {
    const store = storeWith(wire);
    const { root, stop } = open(store);

    assert.equal(store.attentionCount, 1);
    assert.equal(heading(root).hidden, false);
    assert.equal(heading(root).textContent, "Red pull requests (1)");
    assert.equal(empty(root).hidden, true);
    assert.equal(root.find("p").some((node) => node.className === "mobile-elsewhere" && !node.hidden), false);
    stop();
  });

  test(`the ${name} Inbox hides the section when there is none`, () => {
    const store = storeWith({ ...wire, red: [] });
    const { root, stop } = open(store);

    assert.equal(store.attentionCount, 0);
    assert.equal(root.find("h2").some((node) => !node.hidden && node.textContent.startsWith("Red pull requests")), false);
    assert.equal(empty(root).hidden, false);
    stop();
  });
}

test("a read that started before a fix does not bring the card back", async () => {
  const store = storeWith(wire);
  const reading = store.refreshGithub();
  store.redFixed(wire.red[0]!.address);
  await reading;

  assert.deepEqual(store.redPulls, []);
});

test("a goal event reads the pull requests again", async () => {
  const store = storeWith({ ...wire, red: [] });
  store.ingest({ seq: 1000, at: "2026-12-24T10:00:00Z", type: "goal.submitted", data: { goal_id: "g1" } } as never);
  await page.settle();

  assert.equal(store.redPulls.length, 1);
});

test("two equal reads notify once, whatever the time of the check", async () => {
  const store = storeWith(null);
  let times = 0;
  page.answers["/api/v1/snapshot/github"] = () => ({ status: 200, body: { ...wire, checked_at: `2026-12-24T10:00:0${times++}Z` } });
  let told = 0;
  store.subscribe(() => told++);

  await store.refreshGithub();
  await store.refreshGithub();

  assert.equal(told, 1);
});

test("the Floor counts what the Inbox counts and lists the red pull request", () => {
  const store = storeWith(wire);
  const view = floorViewOf(store, showPack, Date.parse("2026-12-24T12:00:00Z"));

  assert.equal(view.waiting, store.attentionCount);
  const [line] = needsListOf(view).lines;
  assert.equal(line!.href, "#/inbox");
  assert.equal(line!.about, "acme/shop#12");
});
